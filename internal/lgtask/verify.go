package lgtask

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/evidence"
	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

// lg-verify, ported from bin/lg-verify.

const verifyProg = "lg-verify"

const verifyUsage = "usage: lg-verify [-h] [--rung {0,1,2,3}] [--status] [--list] [--affected]\n" +
	"                 [--for {push,commit}] [--json]\n" +
	"       lg-verify --slice ID [--confirm] [--json]\n" +
	"       lg-verify --baseline [--expect-fail CRITERION]... [--json]\n" +
	"\n" +
	"  --slice ID       verify one slice of the active plan; refused until its prerequisites have a current pass\n" +
	"  --confirm        with --slice: the owner passes a manual slice (terminal only)\n" +
	"  --baseline       record each criterion's starting result once; recorded, never enforced\n" +
	"  --expect-fail C  with --baseline: declare that criterion C is expected to fail (repeatable)\n"

var verifySpec = cmdSpec{Opts: []optSpec{
	{Dest: "rung", Flags: []string{"--rung"}, Kind: kindValue, Type: "int", Choices: []string{"0", "1", "2", "3"}},
	{Dest: "status", Flags: []string{"--status"}, Kind: kindFlag},
	{Dest: "list", Flags: []string{"--list"}, Kind: kindFlag},
	{Dest: "affected", Flags: []string{"--affected"}, Kind: kindFlag},
	{Dest: "context", Flags: []string{"--for"}, Kind: kindValue, Choices: []string{"push", "commit"}},
	{Dest: "json", Flags: []string{"--json"}, Kind: kindFlag},
	{Dest: "slice", Flags: []string{"--slice"}, Kind: kindValue},
	{Dest: "confirm", Flags: []string{"--confirm"}, Kind: kindFlag},
	{Dest: "baseline", Flags: []string{"--baseline"}, Kind: kindFlag},
	{Dest: "expect_fail", Flags: []string{"--expect-fail"}, Kind: kindAppend},
}}

func extraOptions(a *parsedArgs, allowed ...string) bool {
	for _, o := range verifySpec.Opts {
		if a.Has(o.Dest) && !slices.Contains(allowed, o.Dest) {
			return true
		}
	}
	return false
}

func fmtRung(name string, r ladder.Rung) string {
	bits := []string{fmt.Sprintf("%s %-8s", name, r.Result)}
	switch {
	case r.Result == "pass":
		verified := ""
		if r.IssuerVerified {
			verified = " (verified)"
		}
		bits = append(bits, fmt.Sprintf("%s%s via %s", r.Issuer, verified, r.Source))
	case r.Reason != nil && *r.Reason != "":
		bits = append(bits, *r.Reason)
	}
	if r.ReceiptPath != nil && *r.ReceiptPath != "" {
		bits = append(bits, "receipt "+*r.ReceiptPath)
	}
	if r.JobID != nil && *r.JobID != "" {
		bits = append(bits, "job "+*r.JobID)
	}
	return "  " + strings.Join(bits, "  ")
}

func (e *Env) printDetails(details map[string]ladder.Detail) {
	for _, name := range ladder.Rungs {
		det := details[name]
		for _, cmd := range det.Commands {
			verdict, logNote := "pass", ""
			if cmd.Code != 0 {
				verdict = "FAIL"
				if cmd.Log != "" {
					logNote = "  log: " + cmd.Log
				}
			}
			e.out("    %s %s %.1fs%s\n", verdict, cmd.Name, cmd.Secs, logNote)
		}
		for _, b := range det.Blocked {
			e.out("    not started %s (%s)\n", b[0], b[1])
		}
		if len(det.FailedScans) > 0 {
			e.out("    failed scans: %s\n", strings.Join(det.FailedScans, ", "))
		}
		if len(det.Dirty) > 0 {
			dirty := det.Dirty
			if len(dirty) > 6 {
				dirty = dirty[:6]
			}
			e.out("    changed outside verify.ignore: %s\n", strings.Join(dirty, ", "))
		}
		if det.Why != "" {
			e.out("    %s\n", det.Why)
		}
		for _, fo := range det.FailedOutput {
			e.out("--- %s (squeezed; full log above) ---\n%s\n", fo[0], fo[1])
		}
	}
}

func (e *Env) verifyList(proj string, cfg map[string]any, task *lifecycle.Task) int {
	legacy := !ladder.LadderConfigured(e.ladderEnv(), proj)
	note := ""
	if legacy {
		note = " (no ladder key set: R0 only)"
	}
	e.out("mode: %s%s\n", ladder.GString(cfg, "ladder.mode", "local"), note)
	var criteria []map[string]any
	if task != nil {
		criteria = task.Criteria
	}
	entries := ladder.LocalCommands(cfg, proj, criteria)
	for i, name := range ladder.Rungs {
		src := ladder.SourceOf(cfg, name)
		doc := ""
		if v, ok := ladder.G(cfg, "ladder."+name+".cmd", nil).(string); ok && v != "" {
			doc = "  cmd: " + v
		}
		e.out("%s  source: %s%s\n", name, src, doc)
		for _, en := range entries {
			if en.Rung == i {
				compiles := ""
				if en.Compiles {
					compiles = "  (compiles)"
				}
				e.out("    %s: %s%s\n", en.Name, en.Cmd, compiles)
			}
		}
	}
	if ci, ok := ladder.G(cfg, "ladder.R3.ci_cmd", nil).(string); ok && ci != "" {
		e.out("R3 ci  cmd: %s\n", ci)
	}
	for _, c := range lifecycle.ManualOpen(task) {
		e.out("manual %s: %s (needs the owner's confirmation)\n", lifecycle.CritString(c, "id"), lifecycle.CritString(c, "text"))
	}
	return 0
}

func (e *Env) verifyStatus(proj string, cfg map[string]any, st *lifecycle.Store, ctx string, asJSON bool) int {
	res, err := evidence.ReadStatus(e.ladderEnv(), proj, cfg, st, ctx)
	if err != nil {
		e.errf(verifyProg, "%s", err)
		return 1
	}
	var lines []critLine
	if task, _ := st.ActiveTask(); task != nil {
		lines = e.criterionLines(st, task, e.ladderEnv().WorktreeTree(proj, ladder.IgnoreList(cfg)))
	}
	if asJSON {
		m := res.Map()
		m["criteria"] = critLinesJSON(lines)
		e.outln(sortedJSON(m))
		return res.Exit
	}
	defer e.printCriterionLines(lines)
	suffix := ""
	if !res.Satisfied && len(res.Required) > 0 {
		suffix = fmt.Sprintf(" (%s requires %s)", ctx, strings.Join(res.Required, " "))
	}
	e.out("lg-verify: %s%s\n", res.Status, suffix)
	task, life := "none", "none"
	if res.HaveTask {
		task = res.Task
	}
	if res.HaveLife {
		life = res.Lifecycle
	}
	e.out("  task: %s  depth: L%d  lifecycle: %s\n", task, res.Depth, life)
	if res.Evidence == nil {
		e.outln("  no evidence recorded")
	} else {
		rec := res.Evidence
		age := time.Now().Unix() - rec.TS
		validity := "valid"
		if len(res.Invalid) > 0 {
			validity = "stale (" + strings.Join(res.Invalid, ", ") + ")"
		}
		id := int64(0)
		if rec.ID != nil {
			id = *rec.ID
		}
		e.out("  evidence %d from %ds ago: %s\n", id, age, validity)
		for _, name := range ladder.Rungs {
			e.outln(fmtRung(name, rec.Rungs[name]))
		}
	}
	if len(res.Required) == 0 && ctx == "commit" {
		e.outln("  no rung is required for a commit here; the commit hook runs the secret scan and the staged-scope check")
	}
	return res.Exit
}

func (e *Env) verifyRun(proj string, cfg map[string]any, ctx string, only []string, asJSON bool) int {
	env := e.ladderEnv()
	if env.HeadSHA(proj) == "" {
		fmt.Fprintf(e.Stderr, "lg-verify: %s is not a git repository with a commit\n", proj)
		return 3
	}
	tst, err := e.openRepo(proj, "lg-task")
	if err != nil {
		e.errf(verifyProg, "%s", err)
		return 1
	}
	defer tst.Close()
	task, err := tst.EnsureImplicitTask(env.CurrentBranch(proj), 0)
	if err != nil || task == nil {
		e.errf(verifyProg, "%v", err)
		return 1
	}
	st := lifecycle.Wrap(e.ctx(), tst.S, "lg-verify")
	st.Proj = proj
	if len(only) == 0 {
		if rerr := st.RequireSupervision(task.ID); rerr != nil {
			if !lifecycle.IsRefused(rerr) {
				e.errf(verifyProg, "%s", rerr)
				return 1
			}
			if asJSON {
				e.outln(sortedJSON(map[string]any{"task": task.ID, "satisfied": false, "exit": 4, "message": rerr.Error()}))
			} else {
				e.outln("lg-verify: " + rerr.Error())
			}
			return 4
		}
	}
	contextName := ctx
	if contextName == "" {
		contextName = "completion"
	}
	res := evidence.EvaluateTask(env, proj, cfg, st, task, contextName, only)
	rec := res.Record
	cur, _ := st.StateOf(task.ID)
	note := ""
	fresh := task
	idle := len(res.Required) == 0 && ctx == "" && len(only) == 0
	var outcomes map[string]runOutcome
	switch {
	case res.Partial && !idle:
		st.S.AppendEvent(e.ctx(), "verify_partial", map[string]any{"task": task.ID, "record": rec.Map()}, "", "", "")
	case !idle:
		outcomes = criteriaOutcomes(proj, task, res.Details, rec.Rungs)
		if res.Target == "verified" {
			e.proveCriteria(proj, cfg, task, rec.Tree, outcomes)
		}
		res.Target, res.Why = criteriaTarget(res.Target, res.Why, task, outcomes)
		current, gerr := st.GetTask(task.ID)
		if gerr != nil {
			e.errf(verifyProg, "%s", gerr)
			return 1
		}
		eid, rerr := evidence.RecordEvidence(st, &rec)
		if rerr != nil {
			e.errf(verifyProg, "%s", rerr)
			return 1
		}
		rec.ID = &eid
		cur, note, rerr = evidence.ApplyOutcome(st, current, res.Target, res.Why, &eid)
		if rerr != nil {
			e.errf(verifyProg, "%s", rerr)
			return 1
		}
		st.S.AppendEvent(e.ctx(), "verify", map[string]any{
			"task": task.ID, "status": rec.Status, "outcome": res.Target, "lifecycle": cur, "depth": res.Depth,
		}, "", "", "")
		if again, aerr := st.GetTask(task.ID); aerr == nil && again != nil {
			fresh = again
		}
		e.recordCriteria(st, fresh, rec, outcomes)
	}
	if idle {
		msg := "nothing is configured to verify here; set verify.commands or a managed ladder in .legion/config.json"
		if asJSON {
			e.outln(sortedJSON(map[string]any{
				"task": task.ID, "lifecycle": cur, "depth": res.Depth, "required": []any{}, "context": "completion",
				"evidence": nil, "satisfied": false, "exit": 3, "outcome": nil, "partial": false, "message": msg,
			}))
		} else {
			e.outln("lg-verify: " + msg)
		}
		return 3
	}
	var required []string
	var satisfied, failed bool
	switch {
	case ctx != "":
		required, satisfied, failed = res.ContextRequired, res.ContextOK, res.ContextFailed
	case len(only) > 0:
		r := rec.Rungs[only[0]]
		required, satisfied, failed = []string{only[0]}, r.Result == "pass", r.Result == "fail"
	default:
		required = res.Required
		satisfied = res.Target == "verified"
		failed = res.Target == "failed"
		for _, n := range required {
			failed = failed || rec.Rungs[n].Result == "fail"
		}
	}
	nothing := len(required) == 0 || (len(only) > 0 && rec.Rungs[only[0]].ReasonText() == "unavailable")
	code := 4
	switch {
	case satisfied:
		code = 0
	case failed:
		code = 1
	case nothing:
		code = 3
	}
	if asJSON {
		var outcome any = res.Target
		reqList := make([]any, len(required))
		for i, n := range required {
			reqList[i] = n
		}
		e.outln(sortedJSON(map[string]any{
			"task": task.ID, "lifecycle": cur, "depth": res.Depth, "required": reqList, "context": contextName,
			"evidence": rec.Map(), "satisfied": satisfied, "exit": code, "outcome": outcome, "partial": res.Partial,
			"revision": rec.Revision, "rungs": rec.Rungs.Map(),
		}))
		return code
	}
	partial := ""
	if res.Partial {
		partial = "  (partial: never moves a task to verified)"
	}
	e.out("lg-verify: %s%s\n", rec.Status, partial)
	noteText := ""
	if note != "" {
		noteText = "  (" + note + ")"
	}
	e.out("  task: %s  depth: L%d  lifecycle: %s%s\n", task.ID, res.Depth, stateText(cur), noteText)
	for _, name := range ladder.Rungs {
		e.outln(fmtRung(name, rec.Rungs[name]))
	}
	e.printDetails(res.Details)
	if res.OracleMissing {
		e.outln("  an Oracle completion validation of this tree is missing (L3)")
	}
	if ladder.IsManaged(cfg) {
		for _, c := range fresh.Criteria {
			if lifecycle.CritString(c, "cmd") != "" {
				e.out("  %s has a check command; a managed repository starts none\n", lifecycle.CritString(c, "id"))
			}
		}
	}
	for _, c := range lifecycle.ManualOpen(fresh) {
		e.out("  manual %s: %s (needs the owner's confirmation)\n", lifecycle.CritString(c, "id"), lifecycle.CritString(c, "text"))
	}
	e.printCriterionLines(e.criterionLines(st, fresh, rec.Tree))
	if bad, open := unprovenCommands(fresh, outcomes); outcomes != nil && len(bad)+len(open) > 0 {
		e.out("  not proven: %s\n", strings.Join(append(bad, open...), ", "))
	}
	switch {
	case len(only) > 0 && rec.Rungs[only[0]].ReasonText() == "unavailable":
		e.out("  %s has no command here; the owner sets verify.commands or ladder.%s in .legion/config.json\n", only[0], only[0])
	case res.Why != "" && !satisfied && !strings.HasPrefix(res.Why, "criterion "):
		e.outln("  " + res.Why)
	}
	return code
}

// RunVerify runs lg-verify and returns its exit status.
func RunVerify(env *Env, args []string) int {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			fmt.Fprint(env.Stdout, verifyUsage)
			return 0
		}
	}
	a, err := parseArgs(args, verifySpec)
	if err != nil {
		env.errf(verifyProg, "%s", err)
		return 2
	}
	if a.Flag("status") && extraOptions(a, "status", "context", "json") {
		fmt.Fprintln(env.Stderr, "lg-verify: --status takes only --for and --json")
		return 2
	}
	if a.Has("slice") && extraOptions(a, "slice", "confirm", "json") {
		fmt.Fprintln(env.Stderr, "lg-verify: --slice takes only --confirm and --json")
		return 2
	}
	if a.Flag("baseline") && extraOptions(a, "baseline", "expect_fail", "json") {
		fmt.Fprintln(env.Stderr, "lg-verify: --baseline takes only --expect-fail and --json")
		return 2
	}
	if (a.Flag("confirm") && !a.Has("slice")) || (a.Has("expect_fail") && !a.Flag("baseline")) {
		fmt.Fprintln(env.Stderr, "lg-verify: --confirm needs --slice, and --expect-fail needs --baseline")
		return 2
	}
	proj := env.Project()
	cfg, _ := env.LoadConfig(proj)
	if a.Has("slice") {
		return env.verifySlice(proj, cfg, a.Str("slice"), a.Flag("confirm"), a.Flag("json"))
	}
	if a.Flag("baseline") {
		return env.verifyBaseline(proj, cfg, a.List("expect_fail"), a.Flag("json"))
	}
	lenv := env.ladderEnv()
	if a.Flag("affected") {
		tree := lenv.WorktreeTree(proj, ladder.IgnoreList(cfg))
		env.outln(sortedJSON(lenv.Affected(lenv.ChangedPaths(proj, lenv.MergeBase(proj)), tree, proj)))
		return 0
	}
	if a.Flag("list") {
		st, err := env.openRepo(proj, "lg-verify")
		if err != nil {
			env.errf(verifyProg, "%s", err)
			return 1
		}
		defer st.Close()
		task, _ := st.ActiveTask()
		return env.verifyList(proj, cfg, task)
	}
	if a.Flag("status") {
		switch a.Str("context") {
		case "push":
			return runPushCheck(env)
		case "commit":
			return runCommitCheck(env)
		}
		st, err := env.openRepo(proj, "lg-verify")
		if err != nil {
			env.errf(verifyProg, "%s", err)
			return 1
		}
		defer st.Close()
		ctx := a.Str("context")
		if ctx == "" {
			ctx = "completion"
		}
		return env.verifyStatus(proj, cfg, st, ctx, a.Flag("json"))
	}
	var only []string
	if a.Has("rung") {
		only = []string{fmt.Sprintf("R%d", a.Int("rung"))}
	}
	return env.verifyRun(proj, cfg, a.Str("context"), only, a.Flag("json"))
}
