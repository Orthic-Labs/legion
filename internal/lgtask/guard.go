package lgtask

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/planstate"
	"github.com/Orthic-Labs/legion/internal/state"
)

// lg-guard, ported from bin/lg-guard.

const guardProg = "lg-guard"

const guardUsage = `legion guard status
legion guard freeze DIR            edits outside DIR are denied by the edit hook and flagged by the stop gate
legion guard unfreeze              owner only (rule change)
legion guard careful on|off        off is an owner-only rule change
legion guard plan FILE|off         FILE must pass the slice-table check; off is an owner-only rule change
legion guard plan check FILE       run the plan check only; changes nothing
legion guard plan status           state of each slice of the active plan, and which are ready now
                               (a plan file literally named "status" is not supported)
legion guard lane GLOB...|off      limit this checkout's edits to the globs (one lane's owned paths)
legion guard pending               list calls waiting for approval
legion guard approve [KEY]         allow ONE blocked call once; run it in your own terminal
legion guard reset-failures [all]  owner only (rule change): clear failure history and release a halt
legion guard config set [--user] KEY JSON | config unset [--user] KEY | config show
legion guard signer enroll | signer unsign | signer status
legion guard push-check             the pre-push decision; reads the pushed refs git writes on stdin
legion guard commit-check           the pre-commit decision; scans the index for secrets
`

// guardRefused is a refusal that lg-guard reports as "lg-guard: <message>".
type guardRefused struct{ message string }

func (g *guardRefused) Error() string { return g.message }

type guard struct {
	env  *Env
	st   *state.Store
	lst  *lifecycle.Store
	proj string
	cfg  map[string]any
}

func (g *guard) fail(format string, args ...any) int {
	g.env.errf(guardProg, format, args...)
	return 1
}

func (g *guard) terminal() bool { return g.env.terminal() }

func (g *guard) requireTerminal(what string) error {
	if !g.terminal() {
		return &guardRefused{what + " runs only from the owner's terminal"}
	}
	return nil
}

func (g *guard) get(key string) (string, bool) {
	row, err := g.st.One(g.env.ctx(), "SELECT value FROM guards WHERE key = ?", key)
	if err != nil || row == nil {
		return "", false
	}
	return row.Str("value"), true
}

func (g *guard) getAny(key string) any {
	if v, ok := g.get(key); ok {
		return v
	}
	return nil
}

func (g *guard) set(key, value string) error {
	_, err := g.st.Exec(g.env.ctx(), "lg-guard",
		"INSERT OR REPLACE INTO guards (key, value, set_by, ts) VALUES (?, ?, 'lg-guard', ?)", key, value, time.Now().Unix())
	return err
}

func (g *guard) del(key string) error {
	_, err := g.st.Exec(g.env.ctx(), "lg-guard", "DELETE FROM guards WHERE key = ?", key)
	return err
}

// authorize decides an owner-only rule change: signed when a signer is
// enrolled, else from the owner's terminal.
func (g *guard) authorize(action string, args map[string]any, before, after any) (string, error) {
	if args == nil {
		args = map[string]any{}
	}
	key := lifecycle.RepoKey(g.proj)
	digest := lifecycle.SignerActionDigest(action, key, args, before, after)
	request := lifecycle.NewRequestID()
	ctx := g.env.ctx()
	if signerMode(g.cfg) == "signed" {
		res := lifecycle.VerifySignature(digest, g.cfg, action, request, "legion:"+key)
		if !res.OK {
			_, _ = lifecycle.RecordSignature(ctx, g.st, request, action, digest, args, lifecycle.SignResult{}, "signer")
			reason := ""
			if res.Reason != "" {
				reason = ": " + res.Reason
			}
			return "", &guardRefused{"the owner signer declined" + reason}
		}
		if _, err := lifecycle.RecordSignature(ctx, g.st, request, action, digest, args, res, "signer"); err != nil {
			return "", &guardRefused{"the signature was not accepted: " + err.Error()}
		}
		if err := lifecycle.ConsumeSignature(ctx, g.st, request); err != nil {
			return "", &guardRefused{"the signature was not accepted: " + err.Error()}
		}
		return "signed", nil
	}
	if !g.terminal() {
		return "", &guardRefused{"this is a rule change: it runs only from the owner's terminal (rule changes unsigned)"}
	}
	if _, err := lifecycle.RecordSignature(ctx, g.st, request, action, digest, args, lifecycle.SignResult{OK: true}, "terminal"); err != nil {
		return "", err
	}
	return "terminal", nil
}

func (g *guard) activeTask() (*lifecycle.Task, string) {
	row, err := g.st.One(g.env.ctx(), "SELECT * FROM tasks WHERE active = 1 AND status = 'open' LIMIT 1")
	if err != nil || row == nil {
		return nil, ""
	}
	task, _ := g.lst.GetTask(row.Str("id"))
	life, _ := g.lst.StateOf(row.Str("id"))
	return task, life
}

func (g *guard) taskKey(task *lifecycle.Task) string {
	if task != nil {
		return "task:" + task.ID
	}
	branch := g.env.ladderEnv().CurrentBranch(g.proj)
	if branch == "" {
		branch = "detached"
	}
	return "branch:" + branch
}

func (g *guard) pendingRows() []state.Row {
	rows, _ := g.st.Rows(g.env.ctx(), "SELECT * FROM approvals WHERE status = 'pending' AND requested_at >= ? ORDER BY id", time.Now().Unix()-86400)
	return rows
}

func (g *guard) cmdStatus(argv []string) (int, error) {
	task, life := g.activeTask()
	failures, _ := g.st.ScalarInt(g.env.ctx(), 0, "SELECT COALESCE(SUM(n), 0) FROM failures WHERE task_key = ?", g.taskKey(task))
	freeze, plan, lane := "off", "none", "off"
	if v, ok := g.get("freeze"); ok && v != "" {
		freeze = v
	}
	careful := "off"
	if v, ok := g.get("careful"); ok && v != "" {
		careful = "on"
	}
	if v, ok := g.get("plan"); ok && v != "" {
		plan = v
	}
	if v, ok := g.get("lane"); ok && v != "" {
		lane = v
	}
	taskID := "none"
	if task != nil {
		taskID = task.ID
	}
	g.env.out("freeze: %s   careful: %s   active plan: %s   lane: %s   task: %s   lifecycle: %s   pending approvals: %d   recorded failures on this task: %d   signer: %s\n",
		freeze, careful, plan, lane, taskID, orNoneWord(life), len(g.pendingRows()), failures, signerMode(g.cfg))
	return 0, nil
}

func orNoneWord(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func (g *guard) relInside(arg string) (string, bool) {
	abs, err := filepath.Abs(filepath.Join(g.proj, arg))
	if err != nil {
		return "", false
	}
	root, err := filepath.Abs(g.proj)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func (g *guard) cmdFreeze(argv []string) (int, error) {
	if len(argv) == 0 {
		return g.fail("freeze needs a directory"), nil
	}
	rel, ok := g.relInside(argv[0])
	if !ok || strings.HasPrefix(rel, "..") {
		return g.fail("directory must be inside the project"), nil
	}
	if err := g.set("freeze", rel); err != nil {
		return 1, err
	}
	g.env.out("freeze: edits restricted to %s/\n", rel)
	return 0, nil
}

func (g *guard) cmdUnfreeze(argv []string) (int, error) {
	if _, err := g.authorize("guard.unfreeze", nil, g.getAny("freeze"), nil); err != nil {
		return 1, err
	}
	if err := g.del("freeze"); err != nil {
		return 1, err
	}
	g.env.outln("freeze: off")
	return 0, nil
}

func (g *guard) cmdCareful(argv []string) (int, error) {
	if len(argv) == 0 || (argv[0] != "on" && argv[0] != "off") {
		return g.fail("careful takes on or off"), nil
	}
	if argv[0] == "on" {
		if err := g.set("careful", "on"); err != nil {
			return 1, err
		}
	} else {
		if _, err := g.authorize("guard.careful_off", nil, g.getAny("careful"), nil); err != nil {
			return 1, err
		}
		if err := g.del("careful"); err != nil {
			return 1, err
		}
	}
	g.env.out("careful: %s\n", argv[0])
	return 0, nil
}

func (g *guard) cmdPlan(argv []string) (int, error) {
	if len(argv) == 0 {
		return g.fail("plan needs a file or off"), nil
	}
	if argv[0] == "status" {
		return g.planStatus(argv[1:]), nil
	}
	if argv[0] == "off" {
		if _, err := g.authorize("guard.plan_off", nil, g.getAny("plan"), nil); err != nil {
			return 1, err
		}
		if err := g.del("plan"); err != nil {
			return 1, err
		}
		if err := g.del(planstate.KeySlices); err != nil {
			return 1, err
		}
		g.env.outln("active plan: none")
		return 0, nil
	}
	checkOnly := argv[0] == "check" && len(argv) > 1
	if checkOnly {
		argv = argv[1:]
	}
	rel, _ := g.relInside(argv[0])
	if info, err := os.Stat(filepath.Join(g.proj, filepath.FromSlash(rel))); err != nil || !info.Mode().IsRegular() {
		return g.fail("no such plan file: %s", rel), nil
	}
	raw, err := os.ReadFile(filepath.Join(g.proj, filepath.FromSlash(rel)))
	if err != nil {
		return g.fail("cannot read plan file %s: %s", rel, err), nil
	}
	slices, defects := planstate.Parse(string(raw))
	task, _ := g.activeTask()
	var criteria []string
	if task != nil {
		for _, c := range task.Criteria {
			criteria = append(criteria, lifecycle.CritString(c, "id"))
		}
	}
	if len(slices) > 0 {
		defects = append(defects, planstate.Validate(slices, criteria, task != nil, planstate.Exists(g.proj))...)
	}
	if task != nil && len(task.Scope) > 0 {
		for _, sl := range slices {
			for _, file := range sl.Files {
				if !scopeCovers(task.Scope, file) {
					defects = append(defects, fmt.Sprintf("%s: writes %s, which is outside the scope of the active task", sl.ID, file))
				}
			}
		}
	}
	if len(defects) > 0 {
		for _, d := range defects {
			fmt.Fprintf(g.env.Stderr, "plan: %s\n", d)
		}
		fmt.Fprintf(g.env.Stderr, "plan refused: %d defect(s)\n", len(defects))
		return 1, nil
	}
	if !checkOnly && (task == nil || task.Implicit || len(task.Criteria) == 0) {
		return g.fail("activating a plan needs an active task with at least one acceptance criterion, so that coverage is checked: create one with legion task new. legion guard plan check %s runs without one", rel), nil
	}
	sum := sha256.Sum256(raw)
	plan := planstate.Doc{Schema: 1, Plan: rel, SHA256: hex.EncodeToString(sum[:]), Slices: slices}
	proofs := sliceProofs(g.env.ctx(), g.st, plan)
	inputs := planstate.Inputs(g.proj, plan)
	if !checkOnly {
		doc, err := json.Marshal(plan)
		if err != nil {
			return 1, err
		}
		if err := g.set("plan", rel); err != nil {
			return 1, err
		}
		if err := g.set(planstate.KeySlices, string(doc)); err != nil {
			return 1, err
		}
		var stale []string
		for _, sl := range slices {
			if p, ok := proofs[sl.ID]; ok && p.Result == "pass" && !p.Stale && (p.CommandSHA != planstate.CommandSHA(sl) || p.InputsSHA != inputs(sl)) {
				stale = append(stale, sl.ID)
			}
		}
		if err := markSlicesStale(g.lst, plan, stale); err != nil {
			return 1, err
		}
		g.env.out("active plan: %s (the stop gate flags changed files this plan never mentions)\n", rel)
	}
	states := planstate.Derive(plan, proofs, heavyOf(g.cfg), inputs)
	g.env.out("plan check: %d slices, %s\n", len(slices), readyLine(states))
	if task == nil {
		g.env.outln("plan check: criterion coverage was not checked because no task is active")
	}
	return 0, nil
}

func (g *guard) planStatus(extra []string) int {
	if len(extra) > 0 {
		return g.fail("plan status takes no arguments")
	}
	raw, _ := g.get(planstate.KeySlices)
	doc, ok := planstate.LoadDoc(raw)
	if !ok {
		return g.fail("no active plan with slices")
	}
	states := g.env.sliceStates(g.proj, g.cfg, g.st, doc)
	for _, line := range stateLines(states) {
		g.env.outln(line)
	}
	g.env.outln(readyLine(states))
	return 0
}

func (g *guard) cmdLane(argv []string) (int, error) {
	if len(argv) == 0 {
		lane := "off"
		if v, ok := g.get("lane"); ok && v != "" {
			lane = v
		}
		g.env.out("lane: %s\n", lane)
		return 0, nil
	}
	if len(argv) == 1 && argv[0] == "off" {
		if _, err := g.authorize("guard.unfreeze", map[string]any{"lane": true}, g.getAny("lane"), nil); err != nil {
			return 1, err
		}
		if err := g.del("lane"); err != nil {
			return 1, err
		}
		g.env.outln("lane: off")
		return 0, nil
	}
	if err := g.set("lane", state.PyJSON(argv, state.DefaultStyle)); err != nil {
		return 1, err
	}
	g.env.out("lane: edits restricted to %s\n", strings.Join(argv, ", "))
	return 0, nil
}

func (g *guard) cmdPending(argv []string) (int, error) {
	rows := g.pendingRows()
	if len(rows) == 0 {
		g.env.outln("no pending approvals")
	}
	for _, r := range rows {
		g.env.out("%s  %s  %s\n          why: %s\n", r.Str("key"), localStamp(r.Int("requested_at"), "15:04"),
			state.TruncateRunes(r.Str("what"), 120), state.TruncateRunes(r.Str("why"), 160))
	}
	return 0, nil
}

func (g *guard) cmdApprove(argv []string) (int, error) {
	if err := g.requireTerminal("approve"); err != nil {
		return 1, err
	}
	rows := g.pendingRows()
	if len(rows) == 0 {
		return g.fail("nothing is waiting for approval"), nil
	}
	var pick state.Row
	if len(argv) > 0 {
		for _, r := range rows {
			if r.Str("key") == argv[0] {
				pick = r
				break
			}
		}
	} else {
		pick = rows[len(rows)-1]
	}
	if pick == nil {
		return g.fail("no pending approval %s (see `legion guard pending`)", argv[0]), nil
	}
	ttl := int64(900)
	if n, ok := state.AsInt(state.CfgGet(g.cfg, "approvals.ttl_s", nil)); ok && n != 0 {
		ttl = n
	}
	now := time.Now().Unix()
	if _, err := g.st.Exec(g.env.ctx(), "lg-guard",
		"UPDATE approvals SET status = 'approved', approved_at = ?, expires_at = ? WHERE id = ? AND status = 'pending'",
		now, now+ttl, pick.Int("id")); err != nil {
		return 1, err
	}
	g.env.out("approved once for %d min: %s\n", ttl/60, state.TruncateRunes(pick.Str("what"), 160))
	return 0, nil
}

func (g *guard) cmdResetFailures(argv []string) (int, error) {
	everything := len(argv) > 0 && argv[0] == "all"
	task, life := g.activeTask()
	taskKey := g.taskKey(task)
	scope := taskKey
	if everything {
		scope = "all"
	}
	if _, err := g.authorize("guard.reset_failures", map[string]any{"scope": scope}, nil, nil); err != nil {
		return 1, err
	}
	rk := lifecycle.RepoKey(g.proj)
	last, _ := g.st.ScalarInt(g.env.ctx(), 0, "SELECT MAX(id) FROM runs WHERE repo_key = ?", rk)
	var err error
	if everything {
		_, err = g.st.Exec(g.env.ctx(), "lg-guard", "DELETE FROM failures")
	} else {
		_, err = g.st.Exec(g.env.ctx(), "lg-guard", "DELETE FROM failures WHERE task_key = ?", taskKey)
	}
	if err != nil {
		return 1, err
	}
	g.st.AppendEvent(g.env.ctx(), "run_halt_reset", map[string]any{"last_run_id": last, "scope": scope}, "", "lg-guard", "")
	if task != nil && life == "halted" {
		g.lst.Move(task.ID, "active", "the owner reset failures")
	}
	if everything {
		g.env.outln("failure history cleared for every task")
	} else {
		g.env.out("failure history cleared for %s\n", taskKey)
	}
	return 0, nil
}

// readLayerStrict reads a config layer and fails on invalid JSON.
func readLayerStrict(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	v, err := state.DecodeJSON(string(raw))
	if err != nil {
		return nil, fmt.Errorf("ValueError: %v", err)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("ValueError: config file is not a JSON object")
	}
	return m, nil
}

func effectiveTree(layers ...map[string]any) map[string]any {
	tree := DefaultTree()
	var problems Problems
	for _, layer := range layers {
		flat := Sanitize(layer, &problems)
		for _, k := range schema {
			if v, has := flat[k.Key]; has {
				SetPath(tree, k.Key, v)
			}
		}
	}
	return tree
}

func dropPath(tree map[string]any, dotted string) {
	parts := strings.Split(dotted, ".")
	node := tree
	for _, part := range parts[:len(parts)-1] {
		next, ok := node[part].(map[string]any)
		if !ok {
			return
		}
		node = next
	}
	delete(node, parts[len(parts)-1])
	for i := len(parts) - 1; i > 0; i-- {
		holder, _ := GetPath(tree, strings.Join(parts[:i], "."))
		hm, ok := holder.(map[string]any)
		if !ok || len(hm) != 0 {
			continue
		}
		var up map[string]any = tree
		if i > 1 {
			upAny, _ := GetPath(tree, strings.Join(parts[:i-1], "."))
			upMap, isMap := upAny.(map[string]any)
			if !isMap {
				continue
			}
			up = upMap
		}
		delete(up, parts[i-1])
	}
}

func (g *guard) cmdConfig(argv []string) (int, error) {
	if len(argv) == 0 {
		return g.fail("config needs show, set or unset"), nil
	}
	action, rest := argv[0], argv[1:]
	user := false
	var filtered []string
	for _, x := range rest {
		if x == "--user" {
			user = true
		} else {
			filtered = append(filtered, x)
		}
	}
	rest = filtered
	proj := g.proj
	if action == "show" {
		cfg, _ := g.env.LoadConfig(proj)
		g.env.outln(state.PyJSON(cfg, state.IndentSortedStyle))
		return 0, nil
	}
	if (action != "set" && action != "unset") || len(rest) == 0 {
		return g.fail("usage: config set [--user] KEY JSON | config unset [--user] KEY"), nil
	}
	key := rest[0]
	if !KnownKey(key) {
		return g.fail("unknown key %s", key), nil
	}
	if key == "signer.mode" {
		return g.fail("signer.mode changes only through `legion guard signer enroll` or `legion guard signer unsign`"), nil
	}
	path := RepoConfigPath(proj)
	if user {
		path = g.env.UserConfigPath()
	}
	mine, err := readLayerStrict(path)
	if err != nil {
		return 1, err
	}
	updated := deepCopy(mine).(map[string]any)
	if action == "set" {
		if len(rest) < 2 {
			return g.fail("config set needs KEY and a JSON value"), nil
		}
		value, jerr := state.DecodeJSON(rest[1])
		if jerr != nil {
			return g.fail("the value is not valid JSON"), nil
		}
		if tag := KeyTag(key); !TypeOK(tag, value) {
			return g.fail("value does not match the type %s", tag), nil
		}
		SetPath(updated, key, value)
	} else {
		dropPath(updated, key)
	}
	var before, after any
	if user {
		repoLayer, rerr := readLayerStrict(RepoConfigPath(proj))
		if rerr != nil {
			return 1, rerr
		}
		before, _ = GetPath(effectiveTree(mine, repoLayer), key)
		after, _ = GetPath(effectiveTree(updated, repoLayer), key)
	} else {
		userLayer, uerr := readLayerStrict(g.env.UserConfigPath())
		if uerr != nil {
			return 1, uerr
		}
		before, _ = GetPath(effectiveTree(userLayer, mine), key)
		after, _ = GetPath(effectiveTree(userLayer, updated), key)
	}
	needed := lifecycle.ClassifyChange(key, ProtectedKey(key), before, after)
	if needed != "" {
		layer := "repo"
		if user {
			layer = "user"
		}
		if _, aerr := g.authorize(needed, map[string]any{"key": key, "layer": layer}, before, after); aerr != nil {
			return 1, aerr
		}
	}
	if werr := writeFileAtomic(path, []byte(state.PyJSON(updated, state.IndentSortedStyle)+"\n")); werr != nil {
		return 1, werr
	}
	if err := g.set("config_digest", lifecycle.ConfigDigest(RepoConfigPath(proj))); err != nil {
		return 1, err
	}
	verb := "set"
	if action == "unset" {
		verb = "unset"
	}
	suffix := ""
	if needed != "" {
		suffix = " (" + needed + ")"
	}
	g.env.out("%s %s%s\n", key, verb, suffix)
	return 0, nil
}

func (g *guard) writeUserLayer(path string, layer map[string]any, atomic bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(state.PyJSON(layer, state.IndentSortedStyle)+"\n"), 0o644)
}

func (g *guard) cmdSigner(argv []string) (int, error) {
	sub := "status"
	if len(argv) > 0 {
		sub = argv[0]
	}
	mode := signerMode(g.cfg)
	switch sub {
	case "status":
		command := "none"
		if c, ok := state.AsStrings(state.CfgGet(g.cfg, "signer.command", nil)); ok && len(c) > 0 {
			command = "set"
		}
		g.env.out("signer: mode=%s command=%s\n", mode, command)
		if mode == "unsigned" {
			g.env.outln(lifecycle.UnsignedNotice)
		}
		return 0, nil
	case "enroll":
		if err := g.requireTerminal("signer enroll"); err != nil {
			return 1, err
		}
		if mode == "signed" {
			return g.fail("this host already uses a signer"), nil
		}
		if c, ok := state.AsStrings(state.CfgGet(g.cfg, "signer.command", nil)); !ok || len(c) == 0 {
			return g.fail("set signer.command first: legion guard config set --user signer.command '[\"...\"]'"), nil
		}
		key := lifecycle.RepoKey(g.proj)
		request := lifecycle.NewRequestID()
		digest := lifecycle.SignerActionDigest("signer.enroll", key, nil, nil, "signed")
		signedCfg := deepCopy(g.cfg).(map[string]any)
		SetPath(signedCfg, "signer.mode", "signed")
		res := lifecycle.VerifySignature(digest, signedCfg, "signer.enroll", request, "legion:"+key)
		if !res.OK {
			return g.fail("the signing round trip failed: %s", orNone(res.Reason)), nil
		}
		ctx := g.env.ctx()
		if _, err := lifecycle.RecordSignature(ctx, g.st, request, "signer.enroll", digest, nil, res, "signer"); err != nil {
			return g.fail("the signature was not accepted: %s", err), nil
		}
		if err := lifecycle.ConsumeSignature(ctx, g.st, request); err != nil {
			return g.fail("the signature was not accepted: %s", err), nil
		}
		path := g.env.UserConfigPath()
		layer, err := readLayerStrict(path)
		if err != nil {
			return 1, err
		}
		SetPath(layer, "signer.mode", "signed")
		if err := g.writeUserLayer(path, layer, false); err != nil {
			return 1, err
		}
		g.env.outln("signer: enrolled; rule changes now need a signature")
		return 0, nil
	case "unsign":
		if mode != "signed" {
			return g.fail("this host is already unsigned"), nil
		}
		if _, err := g.authorize("signer.unsign", nil, "signed", "unsigned"); err != nil {
			return 1, err
		}
		path := g.env.UserConfigPath()
		layer, err := readLayerStrict(path)
		if err != nil {
			return 1, err
		}
		SetPath(layer, "signer.mode", "unsigned")
		if err := g.writeUserLayer(path, layer, false); err != nil {
			return 1, err
		}
		g.env.outln("signer: unsigned")
		return 0, nil
	}
	return g.fail("signer takes enroll, unsign or status"), nil
}

// RunGuard runs lg-guard and returns its exit status.
func RunGuard(env *Env, args []string) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(env.Stdout, guardUsage)
		return 0
	}
	name := "status"
	if len(args) > 0 {
		name = args[0]
	}
	switch name {
	case "push-check":
		return runPushCheck(env)
	case "commit-check":
		return runCommitCheck(env)
	}
	commands := map[string]func(*guard, []string) (int, error){
		"status": (*guard).cmdStatus, "freeze": (*guard).cmdFreeze, "unfreeze": (*guard).cmdUnfreeze,
		"careful": (*guard).cmdCareful, "plan": (*guard).cmdPlan, "lane": (*guard).cmdLane,
		"pending": (*guard).cmdPending, "approve": (*guard).cmdApprove, "reset-failures": (*guard).cmdResetFailures,
		"config": (*guard).cmdConfig, "signer": (*guard).cmdSigner,
	}
	run, known := commands[name]
	if !known {
		fmt.Fprint(env.Stderr, guardUsage)
		return 2
	}
	proj := env.Project()
	cfg, _ := env.LoadConfig(proj)
	st, err := state.OpenRepo(env.ctx(), env.Driver, env.Home, proj)
	if err != nil {
		env.errf(guardProg, "cannot open the state store: %s", err)
		return 1
	}
	defer st.Close()
	g := &guard{env: env, st: st, lst: lifecycle.Wrap(env.ctx(), st, "lg-guard"), proj: proj, cfg: cfg}
	g.lst.Proj = proj
	if st.Newer {
		env.errf(guardProg, "the state database is newer than this code")
		return 1
	}
	code, runErr := run(g, args[min(1, len(args)):])
	if runErr != nil {
		var refused *guardRefused
		if errors.As(runErr, &refused) {
			env.errf(guardProg, "%s", refused.message)
		} else {
			env.errf(guardProg, "%s", runErr)
		}
		return 1
	}
	return code
}

func scopeCovers(scope []string, file string) bool {
	file = strings.TrimSuffix(strings.TrimSuffix(filepath.ToSlash(strings.TrimSpace(file)), "/**"), "/")
	for _, raw := range scope {
		g := filepath.ToSlash(strings.TrimSpace(raw))
		base := strings.TrimRight(strings.TrimRight(g, "*"), "/")
		if (strings.HasSuffix(g, "*") || strings.HasSuffix(g, "/")) && (file == base || strings.HasPrefix(file, base+"/") || base == "") {
			return true
		}
		if file == g || ladder.GlobMatch(file, g) {
			return true
		}
	}
	return false
}
