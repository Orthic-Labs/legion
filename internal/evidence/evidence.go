package evidence

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

// Plan is what a verification of a task would need: its commands, depth,
// applicable rungs and required rungs.
type Plan struct {
	Legacy         bool
	Entries        []ladder.Entry
	Facts          ladder.Facts
	Depth          int
	Diag           map[string]any
	App            map[string]bool
	Required       []string
	VerifiedIssuer bool
}

func rowReader(st *lifecycle.Store) ladder.RowReader {
	if st == nil {
		return nil
	}
	return st
}

// BuildPlan ports evidence.plan.
func BuildPlan(env ladder.Env, proj string, cfg map[string]any, task *lifecycle.Task, context, tree string, only []string) Plan {
	legacy := !ladder.LadderConfigured(env, proj)
	var criteria []lifecycle.Criterion
	taskDepth := 0
	if task != nil {
		criteria, taskDepth = task.Criteria, task.Depth
	}
	entries := ladder.LocalCommands(cfg, proj, criteria)
	if legacy {
		var kept []ladder.Entry
		for _, e := range entries {
			if e.Rung == 0 && !e.Criterion {
				kept = append(kept, e)
			}
		}
		entries = kept
	}
	facts := ladder.DiffFacts(env, proj, cfg, tree, "")
	depth := max(ladder.DepthOf(env, cfg, facts, taskDepth), ladder.UnpushedDepth(env, cfg, proj))
	var diag map[string]any
	if depth >= 1 || contains(only, "R1") {
		diag = env.Diagnostics(facts.Paths, tree, proj)
	}
	app := ladder.Applicability(cfg, entries, diag)
	return Plan{
		Legacy: legacy, Entries: entries, Facts: facts, Depth: depth, Diag: diag, App: app,
		Required:       ladder.RequiredRungs(depth, cfg, context, app, legacy),
		VerifiedIssuer: ladder.NeedVerified(depth, context),
	}
}

// Evaluation is the result of evaluating a task.
type Evaluation struct {
	Record          Record
	Required        []string
	ContextRequired []string
	ContextOK       bool
	ContextFailed   bool
	Depth           int
	Context         string
	Target          string
	Why             string
	Details         map[string]ladder.Detail
	Legacy          bool
	Facts           ladder.Facts
	App             map[string]bool
	Entries         []ladder.Entry
	OracleMissing   bool
	Partial         bool
}

func inOrdered(names []string, a, b []string) []string {
	var out []string
	for _, n := range names {
		if contains(a, n) || contains(b, n) {
			out = append(out, n)
		}
	}
	return out
}

// EvaluateTask ports evidence.evaluate_task. st must have writer lg-verify
// only when the caller later records the result; evaluation itself only reads.
func EvaluateTask(env ladder.Env, proj string, cfg map[string]any, st *lifecycle.Store, task *lifecycle.Task, context string, only []string) Evaluation {
	tree := env.WorktreeTree(proj, ladder.IgnoreList(cfg))
	p := BuildPlan(env, proj, cfg, task, "completion", tree, only)
	var ctxRequired []string
	if context == "completion" {
		ctxRequired = append([]string{}, p.Required...)
	} else {
		ctxRequired = ladder.RequiredRungs(p.Depth, cfg, context, p.App, p.Legacy)
	}
	var want []string
	for _, n := range ladder.Rungs {
		if len(only) > 0 {
			if contains(only, n) {
				want = append(want, n)
			}
		} else if contains(p.Required, n) || contains(ctxRequired, n) {
			want = append(want, n)
		}
	}
	skip := "not-required"
	switch {
	case len(only) > 0:
		skip = "not-evaluated"
	case p.Legacy:
		skip = "unavailable"
	}
	rungs, details := ladder.Evaluate(env, proj, cfg, tree, want, skip, p.Entries, p.Diag, rowReader(st))
	required := []string{}
	for _, n := range p.Required {
		if len(only) == 0 || contains(only, n) {
			required = append(required, n)
		}
	}
	shown := inOrdered(ladder.Rungs, required, ctxRequired)
	top := ladder.HighestRung(rungs)
	issuer, verified := ladder.RecordIssuer(rungs)
	cur := CurrentValues(env, proj, cfg, task, tree)
	taskID := ""
	if task != nil {
		taskID = task.ID
	}
	rec := Record{
		TaskID: taskID, Revision: cur.Revision, Tree: tree, CriteriaDigest: cur.CriteriaDigest,
		PolicyDigest: cur.PolicyDigest, EnvDigest: cur.EnvDigest, Rungs: rungs, TS: time.Now().Unix(),
		FreshnessS: Freshness(cfg), Issuer: issuer, IssuerVerified: verified, HighestRung: top,
		Status: ladder.StatusText(top, ladder.MissingRungs(shown, rungs)),
	}
	target, why := ladder.Outcome(required, rungs)
	oracleMissing := false
	if target == "verified" && len(only) == 0 && p.Depth >= 3 && st != nil && !OracleValidated(st, tree) {
		target, why, oracleMissing = "active", "oracle-validation-missing", true
	}
	ctxVerified := ladder.NeedVerified(p.Depth, context)
	ctxFailed := false
	for _, n := range ctxRequired {
		ctxFailed = ctxFailed || rungs[n].Result == "fail"
	}
	return Evaluation{
		Record: rec, Required: required, ContextRequired: ctxRequired, ContextOK: Satisfies(rec, ctxRequired, ctxVerified),
		ContextFailed: ctxFailed, Depth: p.Depth, Context: context, Target: target, Why: why, Details: details,
		Legacy: p.Legacy, Facts: p.Facts, App: p.App, Entries: p.Entries, OracleMissing: oracleMissing,
		Partial: len(only) > 0,
	}
}

// ApplyOutcome moves the task along the lifecycle toward target and returns
// the state it reached and a note when it could not.
func ApplyOutcome(st *lifecycle.Store, task *lifecycle.Task, target, why string, evidenceID *int64) (string, string, error) {
	tid := task.ID
	cur, err := st.StateOf(tid)
	if err != nil {
		return "", "", err
	}
	note := ""
	opts := lifecycle.TransitionOpts{EvidenceID: evidenceID}
	err = st.Tx(func() error {
		switch cur {
		case "blocked", "halted", "complete", "failed":
			note = "state " + cur + " is left by its own transition"
			return nil
		}
		if cur == "pending-acceptance" && target == "verified" {
			fresh, err := st.GetTask(tid)
			if err != nil {
				return err
			}
			if len(lifecycle.ManualOpen(fresh)) == 0 {
				if _, err := st.Transition(tid, "complete", "manual criteria confirmed", opts); err != nil {
					return err
				}
				cur = "complete"
			}
			return nil
		}
		if cur != target {
			hops, ok := lifecycle.Route(cur, target)
			if !ok {
				note = "no route from " + cur + " to " + target
				return nil
			}
			for _, hop := range hops {
				if _, err := st.Transition(tid, hop, why, opts); err != nil {
					return err
				}
			}
			cur = target
		}
		if cur == "verified" {
			fresh, err := st.GetTask(tid)
			if err != nil {
				return err
			}
			next, reason := "complete", "verified, no manual criteria"
			if len(lifecycle.ManualOpen(fresh)) > 0 {
				next, reason = "pending-acceptance", "manual criteria open"
			}
			if _, err := st.Transition(tid, next, reason, opts); err != nil {
				return err
			}
			cur = next
		}
		return nil
	})
	return cur, note, err
}

// Status is the answer of `lg-verify --status`.
type Status struct {
	Task       string
	Lifecycle  string
	Depth      int
	Required   []string
	Context    string
	Legacy     bool
	Evidence   *Record
	Invalid    []string
	Satisfied  bool
	Failed     bool
	Revision   string
	Rungs      ladder.RungSet
	Status     string
	Exit       int
	HaveRungs  bool
	HaveRev    bool
	HaveTask   bool
	HaveLife   bool
	HaveRecord bool
}

// Map renders the status as the dict lg-verify prints with --json.
func (s Status) Map() map[string]any {
	var task, life, rev, rungs, rec any
	if s.HaveTask {
		task = s.Task
	}
	if s.HaveLife {
		life = s.Lifecycle
	}
	if s.HaveRev {
		rev = s.Revision
	}
	if s.HaveRungs {
		rungs = s.Rungs.Map()
	}
	if s.HaveRecord && s.Evidence != nil {
		rec = s.Evidence.Map()
	}
	required, invalid := s.Required, s.Invalid
	if required == nil {
		required = []string{}
	}
	if invalid == nil {
		invalid = []string{}
	}
	return map[string]any{
		"task": task, "lifecycle": life, "depth": s.Depth, "required": required, "context": s.Context,
		"legacy": s.Legacy, "evidence": rec, "invalid": invalid, "satisfied": s.Satisfied, "failed": s.Failed,
		"revision": rev, "rungs": rungs, "status": s.Status, "exit": s.Exit,
	}
}

// ReadStatus ports evidence.status: it reads the latest evidence of the
// active task (or of the current tree) and judges it against the plan.
func ReadStatus(env ladder.Env, proj string, cfg map[string]any, st *lifecycle.Store, context string) (Status, error) {
	tree := env.WorktreeTree(proj, ladder.IgnoreList(cfg))
	task, err := st.ActiveTask()
	if err != nil {
		return Status{}, err
	}
	var rec, other *Record
	if task != nil {
		if rec, err = Latest(st, task.ID, ""); err != nil {
			return Status{}, err
		}
	}
	if tree != "" {
		if other, err = Latest(st, "", tree); err != nil {
			return Status{}, err
		}
	}
	p := BuildPlan(env, proj, cfg, task, context, tree, nil)
	out := Status{Depth: p.Depth, Required: p.Required, Context: context, Legacy: p.Legacy}
	if task != nil {
		out.Task, out.HaveTask = task.ID, true
		life, err := st.StateOf(task.ID)
		if err != nil {
			return Status{}, err
		}
		if life != "" {
			out.Lifecycle, out.HaveLife = life, true
		}
	}
	var chosen *Record
	var reasons []string
	for _, cand := range []*Record{rec, other} {
		if cand == nil {
			continue
		}
		owner, err := st.GetTask(cand.TaskID)
		if err != nil {
			return Status{}, err
		}
		why := InvalidReasons(*cand, CurrentValues(env, proj, cfg, owner, tree), 0)
		if chosen == nil {
			chosen, reasons = cand, why
		}
		if len(why) == 0 && Satisfies(*cand, p.Required, p.VerifiedIssuer) {
			chosen, reasons = cand, why
			break
		}
	}
	ok := chosen != nil && len(reasons) == 0 && Satisfies(*chosen, p.Required, p.VerifiedIssuer)
	failed := false
	if chosen != nil && len(reasons) == 0 {
		for _, n := range p.Required {
			failed = failed || chosen.Rungs[n].Result == "fail"
		}
	}
	if ok && context == "push" && ladder.GString(cfg, "push.qualification", "local") == "ci" &&
		(p.Depth >= 2 || ladder.GString(cfg, "push.policy", "by_depth") == "r3") {
		if !ladder.TreeIdentity(env, proj, cfg) {
			ok, reasons = false, append(reasons, "tree-identity")
		}
	}
	if ok && context == "completion" && p.Depth >= 3 && !OracleValidated(st, tree) {
		ok, reasons = false, append(reasons, "oracle-validation-missing")
	}
	out.Evidence, out.HaveRecord = chosen, chosen != nil
	out.Invalid, out.Satisfied, out.Failed = reasons, ok, failed
	if chosen != nil && len(reasons) == 0 {
		out.Revision, out.HaveRev = chosen.Revision, true
		out.Rungs, out.HaveRungs = chosen.Rungs, true
		out.Status = chosen.Status
	} else {
		out.Status = ladder.StatusText(-1, p.Required)
	}
	switch {
	case len(p.Required) == 0:
		anyApp := false
		for _, v := range p.App {
			anyApp = anyApp || v
		}
		if context == "completion" && !p.App["R0"] && !anyApp {
			out.Exit = 3
		}
	case ok:
		out.Exit = 0
	case failed:
		out.Exit = 1
	default:
		out.Exit = 4
	}
	if task != nil {
		if serr := st.RequireSupervision(task.ID); serr != nil {
			if !lifecycle.IsRefused(serr) {
				return Status{}, serr
			}
			out.Satisfied, out.Exit, out.Status = false, 4, serr.Error()
			out.Invalid = append(append([]string(nil), reasons...), "supervision")
			out.HaveRev, out.HaveRungs = false, false
		}
	}
	return out, nil
}

// RelevantEdit reports whether an edit to paths could change a result.
func RelevantEdit(env ladder.Env, proj string, cfg map[string]any, paths []string, tree string) bool {
	ignore := ladder.IgnoreList(cfg)
	if tree == "" {
		tree = env.WorktreeTree(proj, ignore)
	}
	for _, path := range paths {
		p := ladder.Slash(path)
		if strings.HasPrefix(p, ladder.StateDir+"/") || ladder.Ignored(p, ignore) {
			continue
		}
		aff := env.Affected([]string{p}, tree, proj)
		if status, _ := aff["status"].(string); status == "ok" {
			inputs, _ := state.AsStrings(aff["inputs"])
			if contains(inputs, p) {
				return true
			}
		} else {
			return true
		}
	}
	return false
}

// ReopenFrom are the states an edit reopens.
var ReopenFrom = []string{"implemented", "verifying", "awaiting-run", "verified", "pending-acceptance", "blocked", "failed"}

// InvalidateOnEdit reopens the active task after a relevant edit and returns
// the state it left ("" when nothing changed). The store's writer must be
// post_tool.
func InvalidateOnEdit(env ladder.Env, st *lifecycle.Store, proj string, cfg map[string]any, paths []string) (string, error) {
	task, err := st.ActiveTask()
	if err != nil || task == nil {
		return "", err
	}
	cur, err := st.StateOf(task.ID)
	if err != nil || !contains(ReopenFrom, cur) {
		return "", err
	}
	if !RelevantEdit(env, proj, cfg, paths, "") {
		return "", nil
	}
	if _, err := st.Transition(task.ID, "active", "relevant edit", lifecycle.TransitionOpts{}); err != nil {
		return "", err
	}
	return cur, nil
}

// NewIntent records the intent to run a build or test (a run_records row).
func NewIntent(st *lifecycle.Store, repoKey, kind, commit, purpose string, predictions map[string]string, taskID, session string) (int64, error) {
	var predJSON any
	if len(predictions) > 0 {
		predJSON = state.Canon(predictions)
	}
	return st.Insert("run_records", map[string]any{
		"type": "intent", "repo_key": repoKey, "kind": kind, "task_id": nullable(taskID), "commit_sha": commit,
		"purpose": purpose, "predictions_json": predJSON, "status": "open", "session": nullable(session),
		"created_at": time.Now().Unix(),
	})
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// CheckAfterFailureArgs validates the arguments of lg-task after-failure.
func CheckAfterFailureArgs(issue, cause, static, noStatic string, receipts []string, fix string) []string {
	var errs []string
	if !issueRe.MatchString(issue) {
		errs = append(errs, "issue must look like #123 or owner/repo#123")
	}
	if n := len([]rune(cause)); n < 1 || n > 2000 {
		errs = append(errs, "cause must be 1 to 2000 characters")
	}
	if (static != "") == (noStatic != "") {
		errs = append(errs, "give exactly one of --static <scan id> or --no-static <class>")
	}
	if noStatic != "" {
		if !contains(NoStatics, noStatic) {
			errs = append(errs, "--no-static is one of JOB_GAP, STOP, CACHE_MISS")
		}
		if len(receipts) == 0 {
			errs = append(errs, "--no-static needs at least one --receipt")
		}
		if fix == "" || !fixRe.MatchString(fix) {
			errs = append(errs, "--fix is a commit sha or <repo>@<sha>")
		}
	}
	return errs
}

// TargetOK reports whether repo and sha name a hosted dispatch target: an
// owner/name slug and the expected_sha of the dispatch, both given.
func TargetOK(repo, sha string) bool {
	return slugRe.MatchString(repo) && shaRe.MatchString(sha)
}

// CheckCancelArgs validates the issue and cause of closing a cancelled run.
func CheckCancelArgs(issue, cause string) []string {
	var errs []string
	if !issueRe.MatchString(issue) {
		errs = append(errs, "issue must look like #123 or owner/repo#123")
	}
	if n := len([]rune(cause)); n < 1 || n > 2000 {
		errs = append(errs, "cause must be 1 to 2000 characters")
	}
	return errs
}

// CancelRun closes a run that was submitted and then cancelled, so it stops
// counting as pending and stops blocking an identical request. A run that
// already has a result is not closed here: a failed run needs its after-failure
// record. It returns why the run was not closed, or "".
func CancelRun(st *lifecycle.Store, run state.Row, issue, cause string) string {
	switch run.Str("status") {
	case "cancelled":
		return ""
	case "submitted":
	default:
		return "run " + itoaAny(run["id"]) + " is " + run.Str("status") + ", not a submitted run; a failed run needs --static or --no-static"
	}
	reason := strings.TrimSpace(issue + ": " + cause)
	if _, err := st.Update("runs", map[string]any{"status": "cancelled", "outcome": "cancelled", "result_at": time.Now().Unix(), "reason": reason},
		"id = ? AND status = 'submitted'", run.Int("id")); err != nil {
		return err.Error()
	}
	return ""
}

// NewAfterFailure records the root-cause record of a failed run.
func NewAfterFailure(st *lifecycle.Store, run state.Row, issue, cause, static, noStatic string, receipts []string, fix, taskID, session string) (int64, error) {
	class := "no-static-check"
	if static != "" {
		class = "static"
	}
	var receiptsJSON, fixCommit any
	if noStatic != "" {
		if receipts == nil {
			receipts = []string{}
		}
		receiptsJSON, fixCommit = state.Canon(receipts), fix
	}
	return st.Insert("run_records", map[string]any{
		"type": "after_failure", "repo_key": run.Str("repo_key"), "kind": run.Str("kind"), "task_id": nullable(taskID),
		"run_id": run.Int("id"), "commit_sha": run.Str("commit_sha"), "issue": issue, "root_cause": cause,
		"class": class, "static_check_id": nullable(static), "no_static_class": nullable(noStatic),
		"receipts_json": receiptsJSON, "fix_commit": fixCommit, "status": "open", "session": nullable(session),
		"created_at": time.Now().Unix(),
	})
}

func gitOK(proj string, args ...string) bool {
	_, code, err := state.GitRun(proj, 15*time.Second, nil, nil, args...)
	return err == nil && code == 0
}

func gitText(proj string, args ...string) string {
	out, ok := state.Git(proj, 10*time.Second, args...)
	if !ok {
		return ""
	}
	return strings.TrimSpace(out)
}

// ResolveRepo finds a sibling repository by name.
func ResolveRepo(proj, name string) string {
	if filepath.IsAbs(name) {
		if info, err := os.Stat(name); err == nil && info.IsDir() {
			return name
		}
	}
	top := gitText(proj, "rev-parse", "--show-toplevel")
	if top == "" {
		top = proj
	}
	cand := filepath.Join(filepath.Dir(filepath.FromSlash(top)), name)
	if info, err := os.Stat(cand); err == nil && info.IsDir() {
		return cand
	}
	return ""
}

// RunVerifyStatus runs `lg-verify --status --json` for another repository.
// It is a variable so tests can replace it.
var RunVerifyStatus = func(other string) ([]byte, error) {
	exe := "lg-verify"
	if self, err := os.Executable(); err == nil {
		for _, name := range []string{"lg-verify", "lg-verify.exe"} {
			if _, err := os.Stat(filepath.Join(filepath.Dir(self), name)); err == nil {
				exe = filepath.Join(filepath.Dir(self), name)
				break
			}
		}
	}
	cmd := state.Command(nil, other, exe, "--status", "--json")
	cmd.Env = append(os.Environ(), "LEGION_PROJECT_DIR="+other)
	return cmd.Output()
}

// ExternalFixOK checks a "<repo>@<sha>" fix in a sibling repository.
func ExternalFixOK(proj, spec string) (bool, string) {
	at := strings.LastIndex(spec, "@")
	if at < 0 || at == 0 || at == len(spec)-1 {
		return false, "fix is not <repo>@<sha>"
	}
	name, sha := spec[:at], spec[at+1:]
	other := ResolveRepo(proj, name)
	if other == "" {
		return false, "repository " + name + " was not found"
	}
	if !gitOK(other, "cat-file", "-e", sha+"^{commit}") {
		return false, "commit " + sha + " does not exist in " + name
	}
	full := gitText(other, "rev-parse", sha+"^{commit}")
	raw, err := RunVerifyStatus(other)
	if err != nil {
		return false, "the status of " + name + " could not be read"
	}
	v, err := state.DecodeJSON(string(raw))
	data, ok := v.(map[string]any)
	if err != nil || !ok {
		return false, "the status of " + name + " could not be read"
	}
	rec, _ := data["evidence"].(map[string]any)
	invalid, _ := data["invalid"].([]any)
	if rec == nil || rec["revision"] != full || len(invalid) > 0 {
		return false, name + " has no valid evidence for " + sha
	}
	rungs, _ := rec["rungs"].(map[string]any)
	r0, _ := rungs["R0"].(map[string]any)
	if r0["result"] != "pass" {
		return false, "R0 of " + name + " is not pass for " + sha
	}
	return true, ""
}

func shortSHA(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}

func checkRecord(env ladder.Env, proj string, cfg map[string]any, st *lifecycle.Store, rec state.Row) (bool, string, error) {
	run, err := st.Row("SELECT * FROM runs WHERE id = ?", rec.Int("run_id"))
	if err != nil {
		return false, "", err
	}
	if run == nil || (run.Str("status") != "failed" && run.Str("status") != "refused") {
		return false, "run " + itoaAny(rec["run_id"]) + " is not a failed run", nil
	}
	failed := rec.Str("commit_sha")
	if rec.Str("class") == "static" {
		tree := gitText(proj, "rev-parse", failed+"^{tree}")
		data, _, _ := ladder.ReadVerdict(proj, cfg, failed, tree)
		if data == nil || data["commit"] != failed {
			return false, "no Class A verdict for the failed commit " + shortSHA(failed), nil
		}
		scans, _ := data["scans"].([]any)
		var found map[string]any
		for _, s := range scans {
			if m, ok := s.(map[string]any); ok && m["id"] == rec.Str("static_check_id") {
				found = m
				break
			}
		}
		if found == nil || found["status"] != "fail" {
			return false, "the verdict for " + shortSHA(failed) + " does not list " + rec.Str("static_check_id") + " as fail", nil
		}
		return true, "", nil
	}
	receipts, _ := func() ([]string, bool) {
		v, err := state.DecodeJSON(orDefault(rec.Str("receipts_json"), "[]"))
		if err != nil {
			return nil, false
		}
		return state.AsStrings(v)
	}()
	for _, path := range receipts {
		full := path
		if !filepath.IsAbs(path) {
			full = filepath.Join(proj, path)
		}
		if info, err := os.Stat(full); err != nil || !info.Mode().IsRegular() {
			return false, "receipt " + path + " does not exist", nil
		}
		row, err := st.Row("SELECT * FROM runs WHERE receipt_path IN (?, ?) ORDER BY id DESC LIMIT 1", path, full)
		if err != nil {
			return false, "", err
		}
		if ok, _, why := ladder.VerifyReceipt(proj, cfg, full, row); !ok {
			return false, "receipt " + path + " does not verify: " + why, nil
		}
	}
	fix := rec.Str("fix_commit")
	if strings.Contains(fix, "@") {
		ok, why := ExternalFixOK(proj, fix)
		return ok, why, nil
	}
	if fix == failed || !gitOK(proj, "cat-file", "-e", fix+"^{commit}") {
		return false, "fix commit " + fix + " does not exist", nil
	}
	if !gitOK(proj, "merge-base", "--is-ancestor", failed, fix) {
		return false, "fix commit " + fix + " does not descend from the failed commit", nil
	}
	return true, "", nil
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func itoaAny(v any) string { return state.Row{"v": v}.Str("v") }

// AcceptAfterFailure verifies an after-failure record and, when it holds,
// accepts it, records a plan_failure for static classes and releases a task
// that run_halt halted. open must return a Store with writer run_halt.
func AcceptAfterFailure(env ladder.Env, open func(writer string) (*lifecycle.Store, error), proj string, cfg map[string]any, recordID int64) (bool, string, error) {
	st, err := open("run_halt")
	if err != nil {
		return false, "", err
	}
	defer st.Close()
	rec, err := st.Row("SELECT * FROM run_records WHERE id = ? AND type = 'after_failure'", recordID)
	if err != nil {
		return false, "", err
	}
	if rec == nil {
		return false, "record " + itoaAny(recordID) + " does not exist", nil
	}
	ok, why, err := checkRecord(env, proj, cfg, st, rec)
	if err != nil {
		return false, "", err
	}
	now := time.Now().Unix()
	err = st.Tx(func() error {
		status := "accepted"
		var reject any
		if !ok {
			status, reject = "rejected", why
		}
		if _, err := st.Update("run_records", map[string]any{"status": status, "reject_reason": reject, "resolved_at": now}, "id = ?", recordID); err != nil {
			return err
		}
		if ok && rec.Str("class") == "static" {
			if _, err := st.Insert("run_records", map[string]any{
				"type": "plan_failure", "repo_key": rec.Str("repo_key"), "kind": rec.Str("kind"),
				"task_id": ptrValue(rec.StrPtr("task_id")), "run_id": rec.Int("run_id"), "commit_sha": rec.Str("commit_sha"),
				"static_check_id": rec.Str("static_check_id"), "status": "accepted", "created_at": now, "resolved_at": now,
			}); err != nil {
				return err
			}
		}
		if !ok {
			return nil
		}
		tasks, err := st.ListTasks()
		if err != nil {
			return err
		}
		for _, task := range tasks {
			if !task.Active {
				continue
			}
			cur, err := st.StateOf(task.ID)
			if err != nil || cur != "halted" {
				continue
			}
			hist, err := st.History(task.ID)
			if err != nil || len(hist) == 0 {
				continue
			}
			if hist[len(hist)-1].Str("writer") == "run_halt" {
				if _, err := st.Transition(task.ID, "active", "after-failure record accepted", lifecycle.TransitionOpts{}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return false, "", err
	}
	return ok, why, nil
}

// SortedRungNames returns R0..R3 in order (helper for printers).
func SortedRungNames() []string {
	out := append([]string(nil), ladder.Rungs...)
	sort.Strings(out)
	return out
}
