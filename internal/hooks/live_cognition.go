package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/cognition"
	"github.com/Orthic-Labs/legion/internal/evidence"
	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/planstate"
	"github.com/Orthic-Labs/legion/internal/state"
)

const (
	cognitionScan     = 1000
	cognitionCarryMax = 3
)

func storeOf(db *sql.DB) *state.Store { return &state.Store{DB: db, Kind: "repo"} }

func cognitionEnabled(cfg map[string]any) bool {
	return cfgBool(cfg, "cognition.enabled", true)
}

type cognitionNote struct {
	Handler   string `json:"handler"`
	Type      string `json:"type"`
	Trigger   string `json:"trigger"`
	Call      string `json:"call,omitempty"`
	Package   string `json:"package,omitempty"`
	Version   string `json:"version,omitempty"`
	Signature string `json:"signature,omitempty"`
	Criterion string `json:"criterion,omitempty"`
	Slice     string `json:"slice,omitempty"`
	Task      string `json:"task,omitempty"`
	Plan      string `json:"plan,omitempty"`
	Of        int64  `json:"of,omitempty"`
	Outcome   string `json:"outcome,omitempty"`
}

type cognitionRow struct {
	ID int64
	TS int64
	cognitionNote
}

func cognitionLog(ctx context.Context, db *sql.DB, env Envelope, n cognitionNote) {
	_ = liveEmit(ctx, db, env, "cognition", n)
}

func cognitionSession(env Envelope) string {
	if env.Session == "" {
		return "default"
	}
	return env.Session
}

func cognitionRows(ctx context.Context, db *sql.DB, env Envelope) []cognitionRow {
	if db == nil {
		return nil
	}
	rows, err := db.QueryContext(ctx, "SELECT id, ts, data_json FROM events WHERE kind = 'cognition' AND session = ? ORDER BY id DESC LIMIT ?", cognitionSession(env), cognitionScan)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []cognitionRow
	for rows.Next() {
		var r cognitionRow
		var raw string
		if rows.Scan(&r.ID, &r.TS, &raw) == nil && json.Unmarshal([]byte(raw), &r.cognitionNote) == nil {
			out = append(out, r)
		}
	}
	return out
}

func cognitionOpen(rows []cognitionRow, typ string) []cognitionRow {
	closed := map[int64]bool{}
	for _, r := range rows {
		if r.Type == "followup" {
			closed[r.Of] = true
		}
	}
	var out []cognitionRow
	for _, r := range rows {
		if r.Type == typ && !closed[r.ID] {
			out = append(out, r)
		}
	}
	return out
}

func cognitionLogged(ctx context.Context, db *sql.DB, env Envelope, since int64, trigger, slice, plan string) bool {
	if db == nil {
		return false
	}
	want, err := json.Marshal(cognitionNote{Handler: "edit_guard", Type: "check", Trigger: trigger, Slice: slice, Plan: plan})
	if err != nil {
		return false
	}
	var one int
	return db.QueryRowContext(ctx, "SELECT 1 FROM events WHERE kind = 'cognition' AND session = ? AND ts >= ? AND data_json = ? LIMIT 1", cognitionSession(env), since, string(want)).Scan(&one) == nil
}

func turnStart(ctx context.Context, db *sql.DB, env Envelope) int64 {
	var ts sql.NullInt64
	if db == nil || db.QueryRowContext(ctx, "SELECT ts FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1", cognitionSession(env)).Scan(&ts) != nil {
		return 0
	}
	return ts.Int64
}

func planHeavy(cfg map[string]any) func(string) bool {
	return func(cmd string) bool { return ladder.IsExpensive(cfg, cmd) }
}

func planProofs(ctx context.Context, db *sql.DB, doc planstate.Doc) planstate.Proofs {
	out := planstate.Proofs{}
	for id, row := range evidence.LatestEntries(ctx, db, evidence.EntrySlice, doc.Plan, evidence.PhaseVerify) {
		out[id] = planstate.Proof{Result: row.Result, CommandSHA: row.CommandSHA, InputsSHA: row.InputsSHA, Stale: row.Stale}
	}
	return out
}

func planStored(ctx context.Context, db *sql.DB, cfg map[string]any) (planstate.Doc, []planstate.SliceState, bool) {
	doc, ok := planstate.LoadDoc(hgGuardValue(ctx, db, planstate.KeySlices))
	if !ok {
		return planstate.Doc{}, nil, false
	}
	return doc, planstate.Derive(doc, planProofs(ctx, db, doc), planHeavy(cfg), nil), true
}

func planChecked(ctx context.Context, db *sql.DB, proj string, cfg map[string]any) (planstate.Doc, []planstate.SliceState, bool) {
	doc, ok := planstate.LoadDoc(hgGuardValue(ctx, db, planstate.KeySlices))
	if !ok || proj == "" {
		return planstate.Doc{}, nil, false
	}
	return doc, planstate.Derive(doc, planProofs(ctx, db, doc), planHeavy(cfg), planstate.Inputs(proj, doc)), true
}

func planUnprove(ctx context.Context, db *sql.DB, rels []string) error {
	doc, ok := planstate.LoadDoc(hgGuardValue(ctx, db, planstate.KeySlices))
	if !ok {
		return nil
	}
	hit := planstate.Affected(doc, rels)
	if len(hit) == 0 {
		return nil
	}
	lst := lifecycle.Wrap(ctx, storeOf(db), "post_tool")
	return evidence.MarkStale(lst, evidence.EntrySlice, doc.Plan, hit)
}

func planOrderItems(ctx context.Context, db *sql.DB, env Envelope, proj string, cfg map[string]any, touched []string) []StopResult {
	if !cognitionEnabled(cfg) {
		return nil
	}
	doc, states, ok := planChecked(ctx, db, proj, cfg)
	if !ok {
		return nil
	}
	byID := planstate.ByID(states)
	var parts, slices []string
	seen := map[string]bool{}
	for _, rel := range touched {
		owners, blocked := planstate.WaitingOnly(doc, states, rel)
		if !blocked {
			continue
		}
		var waits []string
		for _, id := range owners {
			waits = append(waits, byID[id].Missing...)
			if !seen[id] {
				seen[id] = true
				slices = append(slices, id)
			}
		}
		parts = append(parts, fmt.Sprintf("`%s` (slice %s, which waits for %s)", rel, strings.Join(owners, ", "), strings.Join(uniqueStrings(waits), ", ")))
	}
	if len(parts) == 0 {
		return nil
	}
	cognitionLog(ctx, db, env, cognitionNote{Handler: "stop_verify", Type: "check", Trigger: "waiting_slice_changed", Slice: strings.Join(slices, ","), Plan: planMark(doc)})
	return []StopResult{stopItem("Changed out of plan order: "+strings.Join(parts, "; ")+". Verify each prerequisite first (lg-verify --slice <id>), or revert the change.", "integrity", true)}
}

type openCriterion = evidence.OpenCriterion

func unprovenCriteria(ctx context.Context, db *sql.DB, task *lifecycle.Task, tree string) []openCriterion {
	return evidence.UnprovenCriteria(ctx, db, task, tree)
}

func unprovenCommandCount(open []openCriterion) int {
	n := 0
	for _, c := range open {
		if !c.Manual {
			n++
		}
	}
	return n
}

func criteriaText(open []openCriterion) string {
	parts := make([]string, len(open))
	for i, c := range open {
		text := []rune(c.Text)
		if len(text) > 80 {
			text = append(text[:80], '…')
		}
		parts[i] = fmt.Sprintf("%s \"%s\" (%s)", c.ID, string(text), c.Result)
	}
	return strings.Join(parts, "; ")
}

func criteriaIDs(open []openCriterion) string {
	ids := make([]string, len(open))
	for i, c := range open {
		ids[i] = c.ID
	}
	return strings.Join(ids, ",")
}

func groundCachePath(proj string) string {
	dir, err := ladder.LegionDir(proj, "cache")
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "ground-index.json")
}

func groundCached(proj string) (cognition.Index, bool) {
	var ix cognition.Index
	path := groundCachePath(proj)
	if path == "" {
		return ix, false
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &ix) != nil {
		return cognition.Index{}, false
	}
	return ix, true
}

func groundIndex(proj string) (now cognition.Index, before cognition.Index, had bool) {
	key := cognition.IndexKey(proj)
	before, had = groundCached(proj)
	if had && before.Key == key {
		return before, before, true
	}
	if key == "" {
		return cognition.Index{}, before, had
	}
	now = cognition.BuildIndex(proj, cognition.EnvFromOS())
	if path := groundCachePath(proj); path != "" {
		if raw, err := json.Marshal(now); err == nil {
			_ = os.WriteFile(path, raw, 0o600)
		}
	}
	return now, before, had
}

func groundSeen(rows []cognitionRow, since int64, match func(cognitionNote) bool) bool {
	for _, r := range rows {
		if r.Type == "retrieve" && r.TS >= since && match(r.cognitionNote) {
			return true
		}
	}
	return false
}

func groundCurrent(proj string, dep cognition.Dep) cognition.Dep {
	if dep.Ecosystem == "npm" {
		return cognition.Refresh(proj, dep)
	}
	if dep.Source != "" {
		if _, err := os.Stat(dep.Source); err == nil {
			return dep
		}
	}
	fresh := cognition.BuildIndex(proj, cognition.EnvFromOS())
	if path := groundCachePath(proj); path != "" {
		if raw, err := json.Marshal(fresh); err == nil {
			_ = os.WriteFile(path, raw, 0o600)
		}
	}
	for _, d := range fresh.Deps {
		if d.Ecosystem == dep.Ecosystem && d.Name == dep.Name {
			return d
		}
	}
	return dep
}

func groundEmit(ctx context.Context, db *sql.DB, env Envelope, trigger, call string, dep cognition.Dep, symbol, signature string) string {
	cognitionLog(ctx, db, env, cognitionNote{Handler: "ground", Type: "retrieve", Trigger: trigger, Call: call, Package: dep.Name, Version: dep.Version, Signature: signature})
	return cognition.Line(dep, symbol)
}

func groundPreventive(ctx context.Context, db *sql.DB, env Envelope, trigger string, deps []cognition.Dep) string {
	if len(deps) == 0 {
		return ""
	}
	rows := cognitionRows(ctx, db, env)
	seen := func(dep cognition.Dep) bool {
		return groundSeen(rows, 0, func(n cognitionNote) bool {
			return n.Trigger != "api_failure" && n.Package == dep.Name && n.Version == dep.Version
		})
	}
	for _, dep := range deps {
		if seen(dep) {
			continue
		}
		if dep = groundCurrent(env.ProjectRoot, dep); seen(dep) {
			continue
		}
		call := ""
		if env.Tool != nil {
			call = env.Tool.ToolUseID
		}
		return groundEmit(ctx, db, env, trigger, call, dep, "", "")
	}
	return ""
}

func groundPrompt(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) string {
	if env.Prompt == nil || env.ProjectRoot == "" || !cognitionEnabled(cfg) || !livePromptTyped(*env.Prompt) || !cognition.HasCue(*env.Prompt) {
		return ""
	}
	ix, _, _ := groundIndex(env.ProjectRoot)
	return groundPreventive(ctx, db, env, "prompt", ix.Named(*env.Prompt))
}

func groundChanged(now, before cognition.Index) []cognition.Dep {
	old := map[string]string{}
	for _, d := range before.Deps {
		old[d.Ecosystem+"\x00"+d.Name] = d.Version
	}
	var out []cognition.Dep
	for _, d := range now.Deps {
		if v, ok := old[d.Ecosystem+"\x00"+d.Name]; !ok || v != d.Version {
			out = append(out, d)
		}
	}
	return out
}

func linesNaming(text, name string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" && strings.Contains(line, name) {
			out = append(out, line)
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func groundPayloadChanged(ctx context.Context, env Envelope, proj string, now cognition.Index) []cognition.Dep {
	var out []cognition.Dep
	seen := map[string]bool{}
	for _, edit := range hgEditsOf(env, proj) {
		rel, err := filepath.Rel(proj, edit.abs)
		if err != nil || edit.new == "" || !cognition.IsManifest(rel) {
			continue
		}
		old := edit.old
		if edit.op == "write" {
			old = livePromptGit(ctx, proj, "show", "HEAD:"+filepath.ToSlash(rel))
		}
		for _, d := range now.Deps {
			key := d.Ecosystem + "\x00" + d.Name
			named := linesNaming(edit.new, d.Name)
			if seen[key] || named == "" || named == linesNaming(old, d.Name) {
				continue
			}
			seen[key] = true
			out = append(out, d)
		}
	}
	return out
}

func groundWarm(env Envelope, cfg map[string]any) {
	if env.Tool == nil || env.ProjectRoot == "" || !cognitionEnabled(cfg) {
		return
	}
	switch strings.ToLower(env.Tool.Kind) {
	case "edit", "write", "patch":
	default:
		return
	}
	rels, err := NormalizedEditPaths(env, env.ProjectRoot)
	if err != nil {
		return
	}
	for _, rel := range rels {
		if cognition.IsManifest(rel) {
			groundIndex(env.ProjectRoot)
			return
		}
	}
}

func groundEdit(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) string {
	if env.Tool == nil || env.ProjectRoot == "" || !cognitionEnabled(cfg) {
		return ""
	}
	switch strings.ToLower(env.Tool.Kind) {
	case "edit", "write", "patch":
	default:
		return ""
	}
	proj := env.ProjectRoot
	rels, err := NormalizedEditPaths(env, proj)
	if err != nil || len(rels) == 0 {
		return ""
	}
	manifest := false
	for _, rel := range rels {
		manifest = manifest || cognition.IsManifest(rel)
	}
	now, before, had := groundIndex(proj)
	if manifest {
		if !had {
			return groundPreventive(ctx, db, env, "manifest", groundPayloadChanged(ctx, env, proj, now))
		}
		return groundPreventive(ctx, db, env, "manifest", groundChanged(now, before))
	}
	var deps []cognition.Dep
	for _, edit := range hgEditsOf(env, proj) {
		rel, rerr := filepath.Rel(proj, edit.abs)
		if rerr != nil || edit.new == "" {
			continue
		}
		already := map[string]bool{}
		for _, d := range now.Imported(filepath.ToSlash(rel), edit.old) {
			already[d.Name] = true
		}
		for _, d := range now.Imported(filepath.ToSlash(rel), edit.new) {
			if !already[d.Name] {
				deps = append(deps, d)
			}
		}
	}
	return groundPreventive(ctx, db, env, "import", deps)
}

func callFailed(c liveLoopCall) bool {
	return (c.isError != nil && *c.isError) || (c.exitCode != nil && *c.exitCode != 0)
}

func groundFailure(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) string {
	if env.ProjectRoot == "" || !cognitionEnabled(cfg) {
		return ""
	}
	var failed []liveLoopCall
	for _, c := range liveLoopCalls(env) {
		if callFailed(c) && c.kind == "shell" && !c.interrupted {
			failed = append(failed, c)
		}
	}
	if len(failed) == 0 || db == nil {
		return ""
	}
	ix, _, _ := groundIndex(env.ProjectRoot)
	if len(ix.Deps) == 0 {
		return ""
	}
	rows := cognitionRows(ctx, db, env)
	since := turnStart(ctx, db, env)
	for _, c := range failed {
		if _, refusal := RefusalSignature(c.output); refusal {
			continue
		}
		if class := classifyLoopFailure(ctx, db, cognitionSession(env), env.ProjectRoot, c); class == loopFailureExpected || class == loopFailurePending {
			continue
		}
		dep, symbol, ok := ix.Failure(c.output)
		if !ok {
			continue
		}
		signature := liveLoopHash(dep.Name + "|" + symbol)
		if groundSeen(rows, since, func(n cognitionNote) bool {
			return n.Trigger == "api_failure" && n.Package == dep.Name && n.Signature == signature
		}) {
			continue
		}
		return groundEmit(ctx, db, env, "api_failure", c.id, groundCurrent(env.ProjectRoot, dep), symbol, signature)
	}
	return ""
}

var docTools = []string{"context7", "groundwork", "webfetch", "websearch", "web_fetch", "web_search", "search_web", "docs"}

func callLooksUp(c liveLoopCall, dep cognition.Dep) bool {
	name := strings.ToLower(c.name)
	for _, tool := range docTools {
		if strings.Contains(name, tool) {
			return true
		}
	}
	return dep.Source != "" && inputNamesPath(c.input, dep.Source)
}

// inputNamesPath reports whether a tool input names a path under root. The
// input is JSON, where a Windows path has its backslashes doubled, so the
// strings are decoded before they are compared.
func inputNamesPath(input, root string) bool {
	slash := func(s string) string { return strings.ReplaceAll(s, `\`, "/") }
	root = slash(root)
	var walk func(v any) bool
	walk = func(v any) bool {
		switch x := v.(type) {
		case string:
			return strings.Contains(slash(x), root)
		case []any:
			for _, item := range x {
				if walk(item) {
					return true
				}
			}
		case map[string]any:
			for _, item := range x {
				if walk(item) {
					return true
				}
			}
		}
		return false
	}
	var decoded any
	if json.Unmarshal([]byte(input), &decoded) != nil {
		return strings.Contains(slash(input), root)
	}
	return walk(decoded)
}

func callEditsWith(c liveLoopCall, dep cognition.Dep) bool {
	if c.kind != "edit" && c.kind != "write" && c.kind != "patch" {
		return false
	}
	return strings.Contains(c.input, dep.Name) || (dep.Alias != "" && strings.Contains(c.input, dep.Alias))
}

func followRetrieve(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) {
	if env.ProjectRoot == "" || !cognitionEnabled(cfg) {
		return
	}
	calls := liveLoopCalls(env)
	if len(calls) == 0 {
		return
	}
	open := cognitionOpen(cognitionRows(ctx, db, env), "retrieve")
	if len(open) == 0 {
		return
	}
	ix, _, _ := groundIndex(env.ProjectRoot)
	for _, item := range open {
		dep := cognition.Dep{Name: item.Package}
		for _, d := range ix.Deps {
			if d.Name == item.Package {
				dep = d
			}
		}
		later := calls
		if item.Call != "" {
			for i, c := range calls {
				if c.id == item.Call {
					later = calls[i+1:]
					break
				}
			}
		}
		for _, c := range later {
			outcome := ""
			switch {
			case callLooksUp(c, dep):
				outcome = "lookup"
			case callEditsWith(c, dep):
				outcome = "edit-without-lookup"
			}
			if outcome != "" {
				cognitionLog(ctx, db, env, cognitionNote{Handler: "ground", Type: "followup", Trigger: item.Trigger, Package: item.Package, Of: item.ID, Outcome: outcome})
				break
			}
		}
	}
}

func followAtStop(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) {
	if db == nil || !cognitionEnabled(cfg) {
		return
	}
	rows := cognitionRows(ctx, db, env)
	for _, item := range cognitionOpen(rows, "correct") {
		var n int
		outcome := "not-repeated"
		if item.Signature != "" {
			if db.QueryRowContext(ctx, "SELECT count(*) FROM loop_calls WHERE session = ? AND ts > ? AND err_sig LIKE ?", cognitionSession(env), item.TS, item.Signature+"%").Scan(&n) == nil && n > 0 {
				outcome = "repeated"
			}
		} else {
			for _, later := range rows {
				if later.ID > item.ID && later.Type == "correct" && later.Handler == item.Handler && later.Trigger == item.Trigger {
					outcome = "repeated"
				}
			}
		}
		cognitionLog(ctx, db, env, cognitionNote{Handler: item.Handler, Type: "followup", Trigger: item.Trigger, Signature: item.Signature, Of: item.ID, Outcome: outcome})
	}
	checks := cognitionOpen(rows, "check")
	if len(checks) == 0 || env.ProjectRoot == "" {
		return
	}
	since := turnStart(ctx, db, env)
	lst := lifecycle.Wrap(ctx, storeOf(db), "stop_verify")
	tree := ""
	doc, list, planned := planChecked(ctx, db, env.ProjectRoot, cfg)
	states := planstate.ByID(list)
	for _, item := range checks {
		if item.TS >= since || (item.Criterion == "" && item.Slice == "") {
			continue
		}
		outcome := followProven
		if item.Criterion != "" {
			if tree == "" {
				tree = hgLadderEnvFor(cfg).WorktreeTree(env.ProjectRoot, ladder.IgnoreList(cfg))
			}
			outcome = worseFollow(outcome, criteriaFollow(ctx, db, lst, item, tree))
		}
		if item.Slice != "" {
			outcome = worseFollow(outcome, slicesFollow(doc, states, planned, item))
		}
		cognitionLog(ctx, db, env, cognitionNote{Handler: item.Handler, Type: "followup", Trigger: item.Trigger, Criterion: item.Criterion, Slice: item.Slice, Task: item.Task, Plan: item.Plan, Of: item.ID, Outcome: outcome})
	}
}

const (
	followProven   = "proven"
	followUnproven = "unproven"
	followGone     = "gone"
)

func planMark(doc planstate.Doc) string {
	if len(doc.SHA256) > 12 {
		return doc.SHA256[:12]
	}
	return doc.SHA256
}

func worseFollow(a, b string) string {
	rank := map[string]int{followProven: 0, followUnproven: 1, followGone: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

func criteriaFollow(ctx context.Context, db *sql.DB, lst *lifecycle.Store, item cognitionRow, tree string) string {
	if item.Task == "" || tree == "" {
		return followGone
	}
	task, err := lst.GetTask(item.Task)
	if err != nil || task == nil {
		return followGone
	}
	known := map[string]bool{}
	for _, c := range task.Criteria {
		known[lifecycle.CritString(c, "id")] = true
	}
	open := map[string]bool{}
	for _, c := range unprovenCriteria(ctx, db, task, tree) {
		open[c.ID] = true
	}
	outcome := followProven
	for _, id := range strings.Split(item.Criterion, ",") {
		switch {
		case id == "":
		case !known[id]:
			outcome = worseFollow(outcome, followGone)
		case open[id]:
			outcome = worseFollow(outcome, followUnproven)
		}
	}
	return outcome
}

func slicesFollow(doc planstate.Doc, states map[string]planstate.SliceState, planned bool, item cognitionRow) string {
	if !planned || item.Plan == "" || item.Plan != planMark(doc) {
		return followGone
	}
	outcome := followProven
	for _, id := range strings.Split(item.Slice, ",") {
		st, ok := states[id]
		switch {
		case id == "":
		case !ok:
			outcome = worseFollow(outcome, followGone)
		case st.State != planstate.Proven:
			outcome = worseFollow(outcome, followUnproven)
		}
	}
	return outcome
}

func openSignatures(ctx context.Context, db *sql.DB, env Envelope) []string {
	if db == nil {
		return nil
	}
	rows, err := db.QueryContext(ctx, "SELECT COALESCE(err_sig,''), COALESCE(descr,'') FROM loop_calls WHERE session = ? ORDER BY seq DESC LIMIT ?", cognitionSession(env), liveLoopKeep)
	if err != nil {
		return nil
	}
	defer rows.Close()
	seen := map[string]bool{}
	passedLater := map[string]bool{}
	var out []string
	for rows.Next() {
		var sig, descr string
		if rows.Scan(&sig, &descr) != nil {
			continue
		}
		body := liveLoopDescBody(descr)
		if sig == "" || strings.HasSuffix(sig, "~resolved") {
			if strings.HasSuffix(descr, liveLoopPassMark) || sig != "" {
				passedLater[body] = true
			}
			continue
		}
		base, _, _ := ParseErrSig(sig)
		if base == "" || seen[base] || passedLater[body] || strings.HasPrefix(base, "refusal-") || len(out) == cognitionCarryMax {
			continue
		}
		seen[base] = true
		out = append(out, base+" ("+body+")")
	}
	return out
}

func cognitionCarry(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) []string {
	if !cognitionEnabled(cfg) || db == nil || env.ProjectRoot == "" {
		return nil
	}
	var lines []string
	note := cognitionNote{Handler: "compact", Type: "check", Trigger: "carry_over"}
	if task, err := lifecycle.Wrap(ctx, storeOf(db), "stop_verify").ActiveTask(); err == nil && task != nil {
		tree := hgLadderEnvFor(cfg).WorktreeTree(env.ProjectRoot, ladder.IgnoreList(cfg))
		if open := unprovenCriteria(ctx, db, task, tree); len(open) > 0 {
			lines = append(lines, "unproven criteria: "+criteriaText(open))
			note.Criterion, note.Task = criteriaIDs(open), task.ID
		}
	}
	if doc, states, ok := planChecked(ctx, db, env.ProjectRoot, cfg); ok {
		lines = append(lines, fmt.Sprintf("plan `%s` slices: %s", doc.Plan, planstate.Summary(states)))
		if note.Slice = strings.Join(planstate.IDs(states, planstate.Waiting), ","); note.Slice != "" {
			note.Plan = planMark(doc)
		}
	}
	defer func() {
		if len(lines) > 0 {
			cognitionLog(ctx, db, env, note)
		}
	}()
	open := cognitionOpen(cognitionRows(ctx, db, env), "retrieve")
	if len(open) > 0 {
		ix, _, _ := groundIndex(env.ProjectRoot)
		n := 0
		for i := len(open) - 1; i >= 0 && n < cognitionCarryMax; i-- {
			for _, d := range ix.Deps {
				if d.Name == open[i].Package {
					lines = append(lines, "no lookup followed: "+cognition.Line(d, ""))
					n++
					break
				}
			}
		}
	}
	if sigs := openSignatures(ctx, db, env); len(sigs) > 0 {
		lines = append(lines, "failure signatures still open: "+strings.Join(sigs, "; "))
	}
	return lines
}

func subagentPlanLine(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) string {
	if !cognitionEnabled(cfg) {
		return ""
	}
	doc, states, ok := planStored(ctx, db, cfg)
	if !ok {
		return ""
	}
	return fmt.Sprintf("Active plan `%s`: %s. Edit only files of a ready slice; a waiting slice's files are refused until its prerequisite passes lg-verify --slice <id>.", doc.Plan, planstate.Summary(states))
}
