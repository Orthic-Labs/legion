package ladder

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

// RowReader is the read side of a state store (satisfied by *lifecycle.Store).
type RowReader interface {
	Rows(query string, args ...any) ([]state.Row, error)
}

var legacyVerdictPath = regexp.MustCompile(`^(.*)/verdicts/([^/]+)/([0-9a-f]{40})\.json$`)

func nowUnix() int64 { return time.Now().Unix() }

func mapString(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// ReadVerdict finds and validates the Class A verdict file for a commit.
// why is "no-verdict" or "bad-verdict" when data is nil.
func ReadVerdict(proj string, cfg map[string]any, commit, tree string) (data map[string]any, why, full string) {
	pat := GString(cfg, "ladder.R0.verdict_file", "")
	if pat == "" {
		return nil, "no-verdict", ""
	}
	idents := []string{commit}
	for _, n := range []int{12, 7} {
		short := commit
		if len(short) > n {
			short = short[:n]
		}
		dup := false
		for _, have := range idents {
			dup = dup || have == short
		}
		if !dup {
			idents = append(idents, short)
		}
	}
	var candidates []string
	for _, ident := range idents {
		path := strings.ReplaceAll(strings.ReplaceAll(pat, "{commit}", ident), "{tree}", tree)
		candidate := path
		if !filepath.IsAbs(path) {
			candidate = filepath.Join(proj, path)
		}
		if m := legacyVerdictPath.FindStringSubmatch(filepath.ToSlash(candidate)); m != nil && m[3] == commit {
			candidates = append(candidates, filepath.FromSlash(m[1]+"/results/"+m[2]+"/"+commit+"/preflight.json"))
		}
		candidates = append(candidates, candidate)
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			full = candidate
			break
		}
	}
	if full == "" {
		return nil, "no-verdict", ""
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return nil, "bad-verdict", full
	}
	parsed, err := state.DecodeJSON(string(raw))
	obj, ok := parsed.(map[string]any)
	if err != nil || !ok {
		return nil, "bad-verdict", full
	}
	if schema, has := obj["schema"]; has && schema != nil && schema != VerdictSchema && schema != PreflightSchema {
		return nil, "bad-verdict", full
	}
	if scans, has := obj["scans"]; has {
		if _, isList := scans.([]any); !isList {
			return nil, "bad-verdict", full
		}
	}
	if checks, has := obj["checks"]; has {
		if _, isList := checks.([]any); !isList {
			return nil, "bad-verdict", full
		}
	}
	if _, has := obj["status"]; !has {
		return nil, "bad-verdict", full
	}
	if _, has := obj["commit"]; !has {
		return nil, "bad-verdict", full
	}
	return obj, "", full
}

// EvalR0Verdict reads R0 from the Class A verdict of HEAD.
func EvalR0Verdict(env Env, proj string, cfg map[string]any) (Rung, Detail) {
	ignore := IgnoreList(cfg)
	var dirty []string
	for _, p := range env.DirtyPaths(proj) {
		if !Ignored(p, ignore) {
			dirty = append(dirty, p)
		}
	}
	if len(dirty) > 0 {
		if len(dirty) > 10 {
			dirty = dirty[:10]
		}
		return rungObj("not-run", "dirty-tree", "verdict", "self", false), Detail{Dirty: dirty}
	}
	head := env.HeadSHA(proj)
	data, why, full := ReadVerdict(proj, cfg, head, env.HeadTree(proj))
	if data == nil {
		return rungObj("not-run", why, "verdict", "self", false), Detail{}
	}
	var stamp *int64
	if info, err := os.Stat(full); err == nil {
		stamp = intp(info.ModTime().Unix())
	}
	if commit, _ := data["commit"].(string); commit != head {
		return rungObj("not-run", "unbound", "verdict", "self", false), Detail{VerdictCommit: commit}
	}
	if mapString(data, "schema") == PreflightSchema && mapString(data, "tree") != env.HeadTree(proj) {
		return rungObj("not-run", "unbound", "verdict", "self", false), Detail{VerdictCommit: head}
	}
	var bad []string
	scans, _ := data["scans"].([]any)
	checks, _ := data["checks"].([]any)
	scans = append(scans[:len(scans):len(scans)], checks...)
	for _, s := range scans {
		scan, _ := s.(map[string]any)
		if mapString(scan, "status") != "pass" {
			bad = append(bad, mapString(scan, "id"))
		}
	}
	r := rungObj("pass", "", "verdict", "gate", true)
	r.StartedAt, r.EndedAt = stamp, stamp
	if mapString(data, "status") == "pass" && len(bad) == 0 {
		return r, Detail{}
	}
	r.Result, r.Reason = "fail", strp("class-a-failed")
	var failed []string
	for _, b := range bad {
		if b != "" {
			failed = append(failed, b)
		}
	}
	return r, Detail{FailedScans: failed}
}

// missingCommand reports whether the Windows command interpreter could not find
// the command. A POSIX shell says so with exit 127; cmd.exe exits 1 or 9009 and
// says so only in its message, and the ladder must not record that as the
// command's own failure.
func missingCommand(goos string, code int, stderr string) bool {
	if goos != "windows" {
		return false
	}
	return code == 9009 || (code == 1 && strings.Contains(stderr, "is not recognized as an internal or external command"))
}

func runShell(cmdline, proj string, timeout time.Duration, extraEnv []string) (code int, output string, stdout string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := state.ShellCommand(ctx, proj, cmdline)
	cmd.Env = append(os.Environ(), extraEnv...)
	cmd.WaitDelay = 5 * time.Second
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	runErr := cmd.Run()
	stdoutText := strings.ToValidUTF8(out.String(), "�")
	stderrText := strings.ToValidUTF8(errb.String(), "�")
	if ctx.Err() == context.DeadlineExceeded {
		return 124, fmt.Sprintf("TIMEOUT after %ds\n%s", int(timeout/time.Second), stdoutText), stdoutText, nil
	}
	combined := stdoutText
	if stderrText != "" {
		combined += "\n" + stderrText
	}
	if runErr != nil {
		type exitCoder interface{ ExitCode() int }
		if ee, ok := runErr.(exitCoder); ok {
			if missingCommand(runtime.GOOS, ee.ExitCode(), stderrText) {
				return 127, combined, stdoutText, nil
			}
			return ee.ExitCode(), combined, stdoutText, nil
		}
		return -1, combined, stdoutText, runErr
	}
	return 0, combined, stdoutText, nil
}

func timeoutOf(cfg map[string]any) time.Duration {
	secs := GInt(cfg, "verify.timeout_s", 900)
	if secs <= 0 {
		secs = 900
	}
	return time.Duration(secs) * time.Second
}

// RunEntries runs the commands of a rung in order and stops at the first failure.
func RunEntries(env Env, proj string, cfg map[string]any, entries []Entry, rung, tree string) (Rung, Detail) {
	if len(entries) == 0 {
		return rungObj("not-run", "unavailable", "command", "self", false), Detail{}
	}
	timeout := timeoutOf(cfg)
	var detail Detail
	started := nowUnix()
	skip := append(IgnoreList(cfg), StateDir+"/**")
	before := env.WorktreeTree(proj, skip)
	for _, e := range entries {
		if ok, why := CanStart(cfg, proj, e); !ok {
			detail.Blocked = append(detail.Blocked, [2]string{e.Name, why})
			continue
		}
		ci := os.Getenv("CI")
		if ci == "" {
			ci = "1"
		}
		t0 := time.Now()
		code, out, _, _ := runShell(e.Cmd, proj, timeout, []string{
			"CI=" + ci, "FORCE_COLOR=0", "LEGION_TREE=" + tree, "LEGION_GATE=" + e.Name,
		})
		log := env.SaveFullLog(out, proj, "verify-"+e.Name)
		secs := float64(int(time.Since(t0).Seconds()*10+0.5)) / 10
		detail.Commands = append(detail.Commands, CmdResult{Name: e.Name, Cmd: e.Cmd, Code: code, Secs: secs, Log: log})
		if code != 0 {
			detail.FailedOutput = append(detail.FailedOutput, [2]string{e.Name, env.Squeeze(out, 3500, 10, 40)})
			break
		}
	}
	ended := nowUnix()
	failed := false
	for _, c := range detail.Commands {
		failed = failed || c.Code != 0
	}
	if failed {
		r := rungObj("fail", "command-failed", "command", "legion", true)
		r.StartedAt, r.EndedAt = &started, &ended
		return r, detail
	}
	if len(detail.Blocked) > 0 {
		return rungObj("not-run", detail.Blocked[0][1], "command", "self", false), detail
	}
	if env.WorktreeTree(proj, skip) != before {
		return rungObj("not-run", "changed-during-run", "command", "self", false), detail
	}
	r := rungObj("pass", "", "command", "legion", true)
	r.StartedAt, r.EndedAt = &started, &ended
	return r, detail
}

// EvalR1 reads R1 from commands or the seam's diagnostics.
func EvalR1(env Env, proj string, cfg map[string]any, entries []Entry, diag map[string]any, tree string) (Rung, Detail) {
	if len(entries) > 0 {
		return RunEntries(env, proj, cfg, entries, "R1", tree)
	}
	if mapString(diag, "status") != "ok" {
		return rungObj("not-run", "unavailable", "seam", "self", false), Detail{Reason: mapString(diag, "reason")}
	}
	var errs []map[string]any
	items, _ := diag["items"].([]any)
	for _, it := range items {
		if m, ok := it.(map[string]any); ok && mapString(m, "severity") == "error" {
			errs = append(errs, m)
		}
	}
	if len(errs) > 0 {
		if len(errs) > 20 {
			errs = errs[:20]
		}
		return rungObj("fail", "diagnostics-errors", "seam", "legion", true), Detail{Items: errs}
	}
	return rungObj("pass", "", "seam", "legion", true), Detail{}
}

func loadReceipt(path string) map[string]any {
	data := readJSONObject(path)
	if inner, ok := data["receipt"].(map[string]any); ok {
		return inner
	}
	return data
}

func receiptPayload(rec map[string]any) map[string]any {
	prov, _ := rec["provenance"].(map[string]any)
	payload, _ := prov["payload"].(map[string]any)
	if payload == nil {
		return map[string]any{}
	}
	return payload
}

func empty(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && s == ""
}

func firstNonEmpty(values ...any) any {
	for _, v := range values {
		if truthy(v) {
			return v
		}
	}
	return nil
}

func rowValue(row state.Row, key string) any {
	if row == nil {
		return nil
	}
	return row[key]
}

// VerifyReceipt runs receipt.verify_cmd on a receipt and returns its payload.
func VerifyReceipt(proj string, cfg map[string]any, path string, row state.Row) (ok bool, payload map[string]any, why string) {
	argv, isList := state.AsStrings(G(cfg, "receipt.verify_cmd", nil))
	if !isList || len(argv) == 0 {
		return false, nil, "no verify_cmd"
	}
	rec := loadReceipt(path)
	prov := receiptPayload(rec)
	pins, _ := G(cfg, "receipt.pins", nil).(map[string]any)
	values := []struct {
		key string
		val any
	}{
		{"receipt", path},
		{"public_key", pins["public_key"]},
		{"key_id", pins["key_id"]},
		{"host", pins["host"]},
		{"broker_digest", pins["broker_digest"]},
		{"nonce", firstNonEmpty(rowValue(row, "nonce"), prov["nonce"])},
		{"request_digest", firstNonEmpty(rowValue(row, "request_digest"), prov["requestDigest"])},
		{"job_id", firstNonEmpty(rowValue(row, "job_id"), prov["jobId"])},
	}
	out := make([]string, 0, len(argv))
	for _, token := range argv {
		for _, kv := range values {
			if strings.Contains(token, "{"+kv.key+"}") {
				if empty(kv.val) {
					return false, nil, "missing " + kv.key
				}
				token = strings.ReplaceAll(token, "{"+kv.key+"}", fmt.Sprint(kv.val))
			}
		}
		out = append(out, token)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := state.Command(ctx, proj, out[0], out[1:]...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		type exitCoder interface{ ExitCode() int }
		if ee, isExit := err.(exitCoder); isExit && ctx.Err() == nil {
			return false, nil, fmt.Sprintf("verify_cmd exit %d", ee.ExitCode())
		}
		return false, nil, "verify_cmd could not run: " + err.Error()
	}
	parsed, ok2 := jsonObject(strings.ToValidUTF8(stdout.String(), "�"))
	if !ok2 {
		return false, nil, "verify_cmd output is not JSON"
	}
	pl, isMap := parsed["payload"].(map[string]any)
	if okv, _ := parsed["ok"].(bool); !okv || !isMap {
		return false, nil, "verify_cmd did not confirm"
	}
	return true, pl, ""
}

func nested(m map[string]any, keys ...string) (any, bool) {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = mm[k]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// PayloadOK reports whether a verified broker payload describes a clean success.
func PayloadOK(p map[string]any) bool {
	status, ok1 := nested(p, "result", "status")
	exit, ok2 := nested(p, "result", "exitCode")
	desc, ok3 := nested(p, "descendants", "status")
	boundary, ok4 := nested(p, "inputBoundary", "status")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return false
	}
	code, isNum := state.AsFloat(exit)
	b, _ := boundary.(string)
	return status == "SUCCEEDED" && isNum && code == 0 && desc == "tree-contained" && (b == "intact" || b == "unrequested")
}

// PayloadTree is the tree a broker payload is bound to, or "".
func PayloadTree(p map[string]any) string {
	gate, _ := p["gate"].(map[string]any)
	if gate != nil && truthy(gate["tree"]) {
		return fmt.Sprint(gate["tree"])
	}
	return ""
}

type candidate struct {
	path string
	row  state.Row
}

func normcase(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	if os.PathSeparator == '\\' {
		return strings.ToLower(abs)
	}
	return abs
}

// globFiles expands a glob with ** support, like glob.glob(recursive=True).
func globFiles(pattern string) []string {
	norm := Slash(pattern)
	rx := globRegexp(norm)
	if rx == nil {
		return nil
	}
	root := norm
	if i := strings.IndexAny(norm, "*?["); i >= 0 {
		root = norm[:i]
		if j := strings.LastIndexByte(root, '/'); j >= 0 {
			root = root[:j+1]
		} else {
			root = ""
		}
	} else {
		if _, err := os.Stat(pattern); err == nil {
			return []string{pattern}
		}
		return nil
	}
	walkRoot := root
	if walkRoot == "" {
		walkRoot = "."
	}
	var out []string
	_ = filepath.WalkDir(filepath.FromSlash(walkRoot), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel := Slash(path)
		if root == "" {
			rel = strings.TrimPrefix(rel, "./")
		}
		if rx.MatchString(rel) {
			out = append(out, filepath.FromSlash(rel))
		}
		return nil
	})
	return out
}

func receiptCandidates(proj string, cfg map[string]any, tree string, st RowReader) []candidate {
	var out []candidate
	seen := map[string]bool{}
	if st != nil {
		rows, _ := st.Rows("SELECT * FROM runs WHERE tree = ? AND receipt_path IS NOT NULL ORDER BY id DESC", tree)
		for _, row := range rows {
			path := row.Str("receipt_path")
			full := path
			if !filepath.IsAbs(path) {
				full = filepath.Join(proj, path)
			}
			seen[normcase(full)] = true
			out = append(out, candidate{full, row})
		}
	}
	if pattern := GString(cfg, "receipt.glob", ""); pattern != "" {
		full := pattern
		if !filepath.IsAbs(pattern) {
			full = filepath.Join(proj, pattern)
		}
		names := globFiles(full)
		sort.Sort(sort.Reverse(sort.StringSlice(names)))
		if len(names) > 40 {
			names = names[:40]
		}
		for _, name := range names {
			key := normcase(name)
			if seen[key] {
				continue
			}
			raw, err := os.ReadFile(name)
			if err != nil || !strings.Contains(strings.ToValidUTF8(string(raw), "�"), tree) {
				continue
			}
			seen[key] = true
			out = append(out, candidate{name, nil})
		}
	}
	return out
}

func kindFilter(cfg map[string]any, rung string) func(string) bool {
	if rung == "R3" {
		if kind := RunKind(GString(cfg, "ladder.R3.cmd", "")); kind != "" {
			return func(k string) bool { return k == kind }
		}
		return func(k string) bool { return strings.HasPrefix(k, "gate:") }
	}
	return func(string) bool { return true }
}

type receiptRef struct {
	rel   string
	job   *string
	rowID int64
	why   string
}

// EvalReceipts reads a rung from verified broker receipts bound to tree.
func EvalReceipts(env Env, proj string, cfg map[string]any, rung, tree string, st RowReader) (Rung, Detail) {
	accept := kindFilter(cfg, rung)
	var bestFail, bestUnbound, bestUnverified *receiptRef
	for _, cand := range receiptCandidates(proj, cfg, tree, st) {
		row := cand.row
		if row != nil && !accept(row.Str("kind")) {
			continue
		}
		ok, payload, why := VerifyReceipt(proj, cfg, cand.path, row)
		rel, err := env.NormPath(cand.path, proj)
		if err != nil {
			rel = Slash(cand.path)
		}
		var job *string
		if row != nil && !row.Null("job_id") && row.Str("job_id") != "" {
			job = strp(row.Str("job_id"))
		} else if id, has := receiptPayload(loadReceipt(cand.path))["jobId"]; has && id != nil {
			job = strp(fmt.Sprint(id))
		}
		if !ok {
			if bestUnverified == nil {
				bestUnverified = &receiptRef{rel: rel, job: job, why: why}
			}
			continue
		}
		bound := false
		if bt := PayloadTree(payload); bt != "" {
			bound = bt == tree
		} else {
			bound = row != nil && row.Str("tree") == tree
		}
		if !bound {
			if bestUnbound == nil {
				bestUnbound = &receiptRef{rel: rel, job: job}
			}
			continue
		}
		if PayloadOK(payload) {
			r := rungObj("pass", "", "receipt", "broker", true)
			r.ReceiptPath, r.JobID = strp(rel), job
			return r, Detail{}
		}
		if bestFail == nil {
			bestFail = &receiptRef{rel: rel, job: job, rowID: row.Int("id")}
		}
	}
	if bestFail != nil {
		newer := 0
		if st != nil {
			rows, _ := st.Rows("SELECT id FROM runs WHERE tree = ? AND status = 'submitted' AND id > ?", tree, bestFail.rowID)
			newer = len(rows)
		}
		if newer == 0 {
			r := rungObj("fail", "run-failed", "receipt", "broker", true)
			r.ReceiptPath, r.JobID = strp(bestFail.rel), bestFail.job
			return r, Detail{}
		}
	}
	if bestUnbound != nil {
		r := rungObj("not-run", "unbound", "receipt", "broker", true)
		r.ReceiptPath, r.JobID = strp(bestUnbound.rel), bestUnbound.job
		return r, Detail{}
	}
	if bestUnverified != nil {
		r := rungObj("not-run", "receipt-unverified", "receipt", "self", false)
		r.ReceiptPath, r.JobID = strp(bestUnverified.rel), bestUnverified.job
		return r, Detail{Why: bestUnverified.why}
	}
	submitted := false
	if st != nil {
		rows, _ := st.Rows("SELECT kind FROM runs WHERE tree = ? AND status = 'submitted'", tree)
		for _, row := range rows {
			if accept(row.Str("kind")) {
				submitted = true
			}
		}
	}
	if submitted {
		return rungObj("pending", "no-receipt", "receipt", "self", false), Detail{}
	}
	return rungObj("not-run", "no-receipt", "receipt", "self", false), Detail{}
}

// EvalCI reads R3 from the configured CI status command.
func EvalCI(env Env, proj string, cfg map[string]any, tree string) (Rung, Detail) {
	pending := rungObj("pending", "no-receipt", "ci", "self", false)
	cmdline := GString(cfg, "ladder.R3.ci_cmd", "")
	code, _, stdout, err := runShell(cmdline, proj, timeoutOf(cfg), nil)
	if err != nil || code != 0 {
		return pending, Detail{}
	}
	var data map[string]any
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if obj, ok := jsonObject(strings.TrimSpace(lines[i])); ok {
			data = obj
			break
		}
		if _, err := state.DecodeJSON(strings.TrimSpace(lines[i])); err == nil {
			break
		}
	}
	if data == nil {
		return pending, Detail{}
	}
	if okv, _ := data["ok"].(bool); !okv {
		return pending, Detail{}
	}
	if verified, _ := data["verified"].(bool); !verified {
		return pending, Detail{}
	}
	runID := ""
	if truthy(data["run"]) {
		runID = fmt.Sprint(data["run"])
	}
	got := "None"
	if data["tree"] != nil {
		got = fmt.Sprint(data["tree"])
	}
	r := rungObj("pass", "", "ci", "ci", true)
	r.JobID = strp(runID)
	if got != tree && got != env.HeadTree(proj) {
		r.Result, r.Reason = "not-run", strp("unbound")
	}
	return r, Detail{}
}

// TreeIdentity reports whether the verdict of HEAD names HEAD's own tree.
func TreeIdentity(env Env, proj string, cfg map[string]any) bool {
	head := env.HeadSHA(proj)
	headTree := env.HeadTree(proj)
	data, _, _ := ReadVerdict(proj, cfg, head, headTree)
	if data == nil || mapString(data, "commit") != head || !truthy(data["tree"]) {
		return false
	}
	return fmt.Sprint(data["tree"]) == headTree
}

// Evaluate runs or reads every wanted rung, stopping after the first failure.
func Evaluate(env Env, proj string, cfg map[string]any, tree string, want []string, skipReason string, entries []Entry, diag map[string]any, st RowReader) (RungSet, map[string]Detail) {
	rungs := RungSet{}
	details := map[string]Detail{}
	stopped := false
	for i, name := range Rungs {
		src := SourceOf(cfg, name)
		if !contains(want, name) {
			rungs[name] = rungObj("not-run", skipReason, src, "self", false)
			continue
		}
		if stopped {
			rungs[name] = rungObj("not-run", "earlier-rung-failed", src, "self", false)
			continue
		}
		var mine []Entry
		for _, e := range entries {
			if e.Rung == i {
				mine = append(mine, e)
			}
		}
		var res Rung
		var det Detail
		switch {
		case name == "R0":
			if src == "verdict" {
				res, det = EvalR0Verdict(env, proj, cfg)
			} else {
				res, det = RunEntries(env, proj, cfg, mine, name, tree)
			}
		case name == "R1":
			res, det = EvalR1(env, proj, cfg, mine, diag, tree)
		case src == "ci":
			res, det = EvalCI(env, proj, cfg, tree)
		case src == "receipt":
			res, det = EvalReceipts(env, proj, cfg, name, tree, st)
		default:
			res, det = RunEntries(env, proj, cfg, mine, name, tree)
		}
		rungs[name] = res
		details[name] = det
		if res.Result == "fail" {
			stopped = true
		}
	}
	return rungs, details
}
