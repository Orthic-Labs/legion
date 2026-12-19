package lgtask

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/evidence"
	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

// lg-task, ported from bin/lg-task.

const taskProg = "lg-task"

var (
	taskPurposes   = []string{"compile", "package", "install", "app-behaviour", "cache"}
	taskSeverities = []string{"blocker", "major", "minor", "note"}
	blockable      = []string{"active", "implemented", "verifying", "awaiting-run", "failed"}
	predictRe      = regexp.MustCompile(`^(ac[0-9]+)=(pass|fail)$`)
	acIDRe         = regexp.MustCompile(`^ac[0-9]+$`)
	citeRe         = regexp.MustCompile(`^(.+):([0-9]+)$`)
)

const taskUsage = "usage: legion task [-h] {new,supervise,supervision,show,list,confirm,amend,close,off,finding,block,intent,after-failure} ...\n"

var taskCommands = []string{"new", "supervise", "supervision", "show", "list", "confirm", "amend", "close", "off", "finding", "block", "intent", "after-failure"}

func taskSpecs() map[string]cmdSpec {
	return map[string]cmdSpec{
		"new": {Pos: []posSpec{{Dest: "title"}}, Opts: []optSpec{
			{Dest: "supervised", Flags: []string{"--supervised"}, Kind: kindFlag},
			{Dest: "accept", Flags: []string{"--accept"}, Kind: kindAppend},
			{Dest: "scope", Flags: []string{"--scope"}, Kind: kindAppend},
			{Dest: "replace", Flags: []string{"--replace"}, Kind: kindFlag},
		}},
		"supervise":   {Pos: []posSpec{{Dest: "plan"}}},
		"supervision": {Opts: []optSpec{{Dest: "pause", Flags: []string{"--pause"}, Kind: kindFlag}}},
		"show":        {Opts: []optSpec{{Dest: "json", Flags: []string{"--json"}, Kind: kindFlag}}},
		"list":        {},
		"confirm":     {Pos: []posSpec{{Dest: "ids", Many: true}}},
		"amend": {Opts: []optSpec{
			{Dest: "accept", Flags: []string{"--accept"}, Kind: kindAppend},
			{Dest: "drop", Flags: []string{"--drop"}, Kind: kindAppend},
			{Dest: "scope", Flags: []string{"--scope"}, Kind: kindAppend},
		}},
		"close": {Opts: []optSpec{{Dest: "force", Flags: []string{"--force"}, Kind: kindFlag}}},
		"off":   {},
		"block": {Pos: []posSpec{{Dest: "blocker"}}},
		"intent": {Opts: []optSpec{
			{Dest: "purpose", Flags: []string{"--for"}, Kind: kindValue, Required: true, Choices: taskPurposes},
			{Dest: "kind", Flags: []string{"--kind"}, Kind: kindValue, Required: true},
			{Dest: "predict", Flags: []string{"--predict"}, Kind: kindAppend},
			{Dest: "repo", Flags: []string{"--repo"}, Kind: kindValue},
			{Dest: "sha", Flags: []string{"--sha"}, Kind: kindValue},
		}},
		"after-failure": {Opts: []optSpec{
			{Dest: "run", Flags: []string{"--run"}, Kind: kindValue, Required: true, Type: "int"},
			{Dest: "issue", Flags: []string{"--issue"}, Kind: kindValue, Required: true},
			{Dest: "cause", Flags: []string{"--cause"}, Kind: kindValue, Required: true},
			{Dest: "static", Flags: []string{"--static"}, Kind: kindValue},
			{Dest: "no_static", Flags: []string{"--no-static"}, Kind: kindValue},
			{Dest: "receipt", Flags: []string{"--receipt"}, Kind: kindAppend},
			{Dest: "fix", Flags: []string{"--fix"}, Kind: kindValue},
			{Dest: "cancelled", Flags: []string{"--cancelled"}, Kind: kindFlag},
		}},
	}
}

var findingSpecs = map[string]cmdSpec{
	"add": {Pos: []posSpec{{Dest: "text"}}, Opts: []optSpec{
		{Dest: "source", Flags: []string{"--source"}, Kind: kindValue, Required: true, Choices: []string{"oracle", "sage", "council"}},
		{Dest: "path", Flags: []string{"--path"}, Kind: kindValue, Required: true},
		{Dest: "line", Flags: []string{"--line"}, Kind: kindValue, Required: true, Type: "int"},
		{Dest: "severity", Flags: []string{"--severity"}, Kind: kindValue, Required: true, Choices: taskSeverities},
	}},
	"withdraw": {Pos: []posSpec{{Dest: "id"}}, Opts: []optSpec{
		{Dest: "cite", Flags: []string{"--cite"}, Kind: kindValue, Required: true},
	}},
}

type taskCmd struct {
	env  *Env
	st   *lifecycle.Store
	proj string
	cfg  map[string]any
}

// RunTask runs lg-task and returns its exit status.
func RunTask(env *Env, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(env.Stderr, taskUsage)
		return 2
	}
	name := args[0]
	if name == "-h" || name == "--help" {
		fmt.Fprint(env.Stdout, taskUsage)
		return 0
	}
	specs := taskSpecs()
	spec, known := specs[name]
	if name == "finding" {
		known = true
	}
	if !known {
		env.errf(taskProg, "argument cmd: invalid choice: '%s' (choose from %s)", name, quoteList(taskCommands))
		return 2
	}
	rest := args[1:]
	var parsed *parsedArgs
	var fcmd string
	if name == "finding" {
		if len(rest) == 0 {
			parsed = newParsed()
		} else {
			fcmd = rest[0]
			fspec, ok := findingSpecs[fcmd]
			if !ok {
				env.errf(taskProg, "argument fcmd: invalid choice: '%s' (choose from 'add', 'withdraw')", fcmd)
				return 2
			}
			var err error
			if parsed, err = parseArgs(rest[1:], fspec); err != nil {
				env.errf(taskProg, "%s", err)
				return 2
			}
		}
	} else {
		var err error
		if parsed, err = parseArgs(rest, spec); err != nil {
			env.errf(taskProg, "%s", err)
			return 2
		}
	}
	proj := env.Project()
	cfg, _ := env.LoadConfig(proj)
	st, err := env.openRepo(proj, "lg-task")
	if err != nil {
		env.errf(taskProg, "%s", err)
		return 1
	}
	defer st.Close()
	t := &taskCmd{env: env, st: st, proj: proj, cfg: cfg}
	switch name {
	case "show":
		return t.show(parsed)
	case "list":
		return t.list()
	case "supervise", "supervision":
		st.WaitingJob = env.waitingJob(proj, st)
		code, serr := st.SupervisionCommand(proj, parsed.Str("plan"), name == "supervise", parsed.Flag("pause"), env.Stdout, env.Stderr)
		if serr != nil {
			env.errf(taskProg, "%s", serr)
			return 1
		}
		return code
	case "new":
		return t.guard(t.newTask(parsed))
	case "confirm":
		return t.guard(t.confirm(parsed))
	case "amend":
		return t.guard(t.amend(parsed))
	case "close":
		return t.guard(t.closeTask(parsed))
	case "off":
		return t.guard(t.off())
	case "finding":
		return t.guard(t.finding(fcmd, parsed))
	case "block":
		return t.guard(t.block(parsed))
	case "intent":
		return t.guard(t.intent(parsed))
	case "after-failure":
		return t.guard(t.afterFailure(parsed))
	}
	return 2
}

type taskResult struct {
	code int
	err  error
}

func done(code int) taskResult    { return taskResult{code: code} }
func failWith(e error) taskResult { return taskResult{code: 1, err: e} }

// guard prints a Refused or store error as "lg-task: ..." and exits 1.
func (t *taskCmd) guard(r taskResult) int {
	if r.err != nil {
		t.env.errf(taskProg, "%s", r.err)
		return 1
	}
	return r.code
}

func (t *taskCmd) err(format string, args ...any) { t.env.errf(taskProg, format, args...) }

func (t *taskCmd) owner(action string, args map[string]any, before, after *string) bool {
	allowed, how := t.st.OwnerAuthorize(t.proj, t.cfg, t.env.terminal(), action, args, before, after)
	if allowed {
		return true
	}
	t.err("%s is the owner's: %s", lifecycle.OwnerActions[action], how)
	t.st.S.AppendEvent(t.env.ctx(), "owner_action_refused", map[string]any{"action": action, "reason": how, "args": args}, "", "", "")
	return false
}

func stateText(s string) string { return orNone(s) }

func (t *taskCmd) showText(task *lifecycle.Task) string {
	cur, _ := t.st.StateOf(task.ID)
	implicit := ""
	if task.Implicit {
		implicit = "  (implicit)"
	}
	out := []string{
		fmt.Sprintf("%s  %s", task.ID, task.Title),
		fmt.Sprintf("  state: %s%s  depth: L%d", stateText(cur), implicit, task.Depth),
	}
	for _, c := range task.Criteria {
		kind := "manual"
		if cmd := lifecycle.CritString(c, "cmd"); cmd != "" {
			kind = "check: " + cmd
		} else if lifecycle.CritConfirmed(c) {
			kind = "manual, confirmed"
		}
		out = append(out, fmt.Sprintf("  %s  %s  [%s]", lifecycle.CritString(c, "id"), lifecycle.CritString(c, "text"), kind))
	}
	if len(task.Scope) > 0 {
		out = append(out, "  scope: "+strings.Join(task.Scope, ", "))
	}
	for _, w := range taskWarnings(task) {
		out = append(out, "  "+w)
	}
	return strings.Join(out, "\n")
}

func (t *taskCmd) view(task *lifecycle.Task) map[string]any {
	cur, _ := t.st.StateOf(task.ID)
	var life any
	if cur != "" {
		life = cur
	}
	criteria := make([]any, len(task.Criteria))
	for i, c := range task.Criteria {
		criteria[i] = c
	}
	scope := make([]any, len(task.Scope))
	for i, s := range task.Scope {
		scope[i] = s
	}
	v := map[string]any{
		"id": task.ID, "title": task.Title, "state": life, "active": task.Active, "implicit": task.Implicit,
		"status": task.Status, "depth": task.Depth, "criteria": criteria, "scope": scope,
		"criteria_digest": task.CriteriaDigest,
	}
	if warnings := taskWarnings(task); len(warnings) > 0 {
		list := make([]any, len(warnings))
		for i, w := range warnings {
			list[i] = w
		}
		v["warnings"] = list
	}
	return v
}

func (t *taskCmd) show(a *parsedArgs) int {
	task, err := t.st.ActiveTask()
	if err != nil {
		t.err("%s", err)
		return 1
	}
	if task == nil {
		t.err("no active task")
		return 3
	}
	if a.Flag("json") {
		fmt.Fprintln(t.env.Stdout, sortedJSON(t.view(task)))
	} else {
		fmt.Fprintln(t.env.Stdout, t.showText(task))
	}
	return 0
}

func (t *taskCmd) list() int {
	tasks, err := t.st.ListTasks()
	if err != nil {
		t.err("%s", err)
		return 1
	}
	for _, task := range tasks {
		cur, _ := t.st.StateOf(task.ID)
		mark, closed := " ", ""
		if task.Active {
			mark = "*"
		}
		if task.Status == "closed" {
			closed = "  (closed)"
		}
		fmt.Fprintf(t.env.Stdout, "%s%s  %-18s %s%s\n", mark, task.ID, stateText(cur), task.Title, closed)
	}
	return 0
}

func (t *taskCmd) writeProjection(task *lifecycle.Task) {
	folder := filepath.Join(t.proj, ladder.StateDir, "tasks")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return
	}
	criteria := make([]any, 0, len(task.Criteria))
	for _, c := range task.Criteria {
		var cmd any
		if s := lifecycle.CritString(c, "cmd"); s != "" {
			cmd = s
		}
		criteria = append(criteria, map[string]any{"id": c["id"], "text": c["text"], "cmd": cmd})
	}
	body := map[string]any{
		"id": task.ID, "title": task.Title, "criteria": criteria, "scope": task.Scope,
		"criteria_digest": task.CriteriaDigest, "created_at": task.CreatedAt,
	}
	text := state.PyJSON(body, state.JSONStyle{SortKeys: true, Indent: 2}) + "\n"
	_ = os.WriteFile(filepath.Join(folder, task.ID+".json"), []byte(text), 0o644)
}

func slashAll(items []string) []string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = ladder.Slash(s)
	}
	return out
}

func (t *taskCmd) newTask(a *parsedArgs) taskResult {
	title := a.Str("title")
	replace := a.Flag("replace")
	cur, err := t.st.ActiveTask()
	if err != nil {
		return failWith(err)
	}
	if cur != nil && !cur.Implicit {
		if !replace {
			t.err("task %s is active; closing it, or replacing it as the owner, comes first", cur.ID)
			return done(1)
		}
		if !t.owner("task.replace", map[string]any{"title": title, "replaces": cur.ID}, &cur.CriteriaDigest, nil) {
			return done(6)
		}
	} else if replace && cur != nil {
		if !t.owner("task.replace", map[string]any{"title": title, "replaces": cur.ID}, &cur.CriteriaDigest, nil) {
			return done(6)
		}
	}
	var criteria []lifecycle.Criterion
	for i, spec := range a.List("accept") {
		criteria = append(criteria, lifecycle.ParseCriterion(spec, i+1))
	}
	if a.Flag("supervised") && len(criteria) == 0 {
		t.err("supervision requires an --accept criterion for each job")
		return done(2)
	}
	for _, c := range criteria {
		if lifecycle.CritString(c, "text") == "" {
			t.err("a criterion needs text")
			return done(2)
		}
	}
	tid := taskID(t.env.now())
	var task *lifecycle.Task
	err = t.st.Tx(func() error {
		if cur != nil {
			if err := t.st.CloseTask(cur.ID, "replaced"); err != nil {
				return err
			}
		}
		created, err := t.st.CreateTask(lifecycle.CreateParams{
			ID: tid, Title: strings.TrimSpace(title), Criteria: criteria, Scope: slashAll(a.List("scope")),
			Supervised: a.Flag("supervised"),
		})
		task = created
		return err
	})
	if err != nil {
		return failWith(err)
	}
	t.writeProjection(task)
	t.recordTaskBaseline(tid)
	t.env.out("task %s created\n", tid)
	for _, c := range criteria {
		kind := "manual"
		if cmd := lifecycle.CritString(c, "cmd"); cmd != "" {
			kind = "check: " + cmd
		}
		t.env.out("  %s  %s  [%s]\n", lifecycle.CritString(c, "id"), lifecycle.CritString(c, "text"), kind)
	}
	for _, w := range taskKindWarnings(strings.TrimSpace(title), criteria) {
		t.env.out("  %s\n", w)
	}
	return done(0)
}

func sortedCopy(items []string) []string {
	out := append([]string{}, items...)
	sort.Strings(out)
	return out
}

func (t *taskCmd) confirm(a *parsedArgs) taskResult {
	task, err := t.st.ActiveTask()
	if err != nil {
		return failWith(err)
	}
	if task == nil {
		t.err("no active task")
		return done(3)
	}
	ids := a.List("ids")
	byID := map[string]lifecycle.Criterion{}
	for _, c := range task.Criteria {
		byID[lifecycle.CritString(c, "id")] = c
	}
	for _, id := range ids {
		c, found := byID[id]
		if !found {
			t.err("%s is not a criterion of %s", id, task.ID)
			return done(1)
		}
		if lifecycle.CritString(c, "cmd") != "" {
			t.err("%s has a check command; only manual criteria are confirmed", id)
			return done(1)
		}
	}
	if !t.owner("task.confirm", map[string]any{"task": task.ID, "ids": sortedCopy(ids)}, &task.CriteriaDigest, nil) {
		return done(6)
	}
	for _, id := range ids {
		byID[id]["confirmed"] = true
	}
	err = t.st.Tx(func() error {
		if _, err := t.st.Update("tasks", map[string]any{"criteria_json": state.Canon(task.Criteria)}, "id = ?", task.ID); err != nil {
			return err
		}
		cur, err := t.st.StateOf(task.ID)
		if err != nil || cur != "pending-acceptance" {
			return err
		}
		fresh, err := t.st.GetTask(task.ID)
		if err != nil || len(lifecycle.ManualOpen(fresh)) > 0 {
			return err
		}
		res, err := evidence.ReadStatus(t.env.ladderEnv(), t.proj, t.cfg, t.st, "completion")
		if err != nil {
			return err
		}
		if res.Satisfied {
			var evID *int64
			if res.Evidence != nil {
				evID = res.Evidence.ID
			}
			_, err = t.st.Transition(task.ID, "complete", "manual criteria confirmed", lifecycle.TransitionOpts{EvidenceID: evID})
		}
		return err
	})
	if err != nil {
		return failWith(err)
	}
	t.env.out("confirmed %s\n", strings.Join(ids, " "))
	cur, _ := t.st.StateOf(task.ID)
	t.env.out("  state: %s\n", stateText(cur))
	return done(0)
}

func (t *taskCmd) amend(a *parsedArgs) taskResult {
	task, err := t.st.ActiveTask()
	if err != nil {
		return failWith(err)
	}
	if task == nil {
		t.err("no active task")
		return done(3)
	}
	accept, drop, scopeArgs := a.List("accept"), a.List("drop"), a.List("scope")
	if len(accept) == 0 && len(drop) == 0 && len(scopeArgs) == 0 {
		t.err("amend needs --accept, --drop or --scope")
		return done(2)
	}
	criteria := make([]lifecycle.Criterion, len(task.Criteria))
	ids := map[string]bool{}
	for i, c := range task.Criteria {
		cp := make(lifecycle.Criterion, len(c))
		for k, v := range c {
			cp[k] = v
		}
		criteria[i] = cp
		ids[lifecycle.CritString(c, "id")] = true
	}
	for _, id := range drop {
		if !ids[id] {
			t.err("%s is not a criterion of %s", id, task.ID)
			return done(1)
		}
	}
	dropSet := map[string]bool{}
	for _, d := range drop {
		dropSet[d] = true
	}
	var kept []lifecycle.Criterion
	top := 0
	for _, c := range criteria {
		id := lifecycle.CritString(c, "id")
		if acIDRe.MatchString(id) {
			if n, convErr := strconv.Atoi(id[2:]); convErr == nil && n > top {
				top = n
			}
		}
		if !dropSet[id] {
			kept = append(kept, c)
		}
	}
	for i, spec := range accept {
		kept = append(kept, lifecycle.ParseCriterion(spec, top+i+1))
	}
	scope := append([]string{}, task.Scope...)
	for _, s := range scopeArgs {
		sl := ladder.Slash(s)
		present := false
		for _, have := range task.Scope {
			present = present || have == sl
		}
		if !present {
			scope = append(scope, sl)
		}
	}
	args := map[string]any{"task": task.ID, "accept": append([]string{}, accept...), "drop": sortedCopy(drop), "scope": append([]string{}, scopeArgs...)}
	after := lifecycle.CriteriaDigest(kept)
	if !t.owner("task.amend", args, &task.CriteriaDigest, &after) {
		return done(6)
	}
	err = t.st.Tx(func() error {
		if err := t.st.SetCriteria(task.ID, kept, scope); err != nil {
			return err
		}
		cur, err := t.st.StateOf(task.ID)
		if err != nil {
			return err
		}
		if cur == "verified" || cur == "pending-acceptance" {
			_, err = t.st.Transition(task.ID, "active", "criteria amended", lifecycle.TransitionOpts{})
		}
		return err
	})
	if err != nil {
		return failWith(err)
	}
	if fresh, ferr := t.st.GetTask(task.ID); ferr == nil && fresh != nil && !fresh.Implicit {
		t.writeProjection(fresh)
	}
	t.env.out("task %s amended\n", task.ID)
	return done(0)
}

func (t *taskCmd) closeTask(a *parsedArgs) taskResult {
	task, err := t.st.ActiveTask()
	if err != nil {
		return failWith(err)
	}
	if task == nil {
		t.err("no active task")
		return done(3)
	}
	cur, err := t.st.StateOf(task.ID)
	if err != nil {
		return failWith(err)
	}
	if a.Flag("force") {
		if !t.owner("task.close_force", map[string]any{"task": task.ID, "state": cur}, &task.CriteriaDigest, nil) {
			return done(6)
		}
		if err := t.st.CloseTask(task.ID, "forced:"+cur); err != nil {
			return failWith(err)
		}
		t.env.out("task %s closed without completion (was %s)\n", task.ID, stateText(cur))
		return done(0)
	}
	if cur != "complete" {
		t.err("task %s is %s, not complete; only a complete task is closed", task.ID, stateText(cur))
		return done(1)
	}
	if open := t.unprovenAtCompletion(task); len(open) > 0 {
		t.err("task %s is complete on record, but no pass of its own is recorded for %s on the tree that completed it; run legion verify, or close it without completion with --force", task.ID, strings.Join(open, ", "))
		return done(1)
	}
	if err := t.st.RequireSupervision(task.ID); err != nil {
		return failWith(err)
	}
	if err := t.st.CloseTask(task.ID, "complete"); err != nil {
		return failWith(err)
	}
	t.env.out("task %s closed\n", task.ID)
	return done(0)
}

func (t *taskCmd) unprovenAtCompletion(task *lifecycle.Task) []string {
	tree := ""
	if rec, err := evidence.Latest(t.st, task.ID, ""); err == nil && rec != nil {
		tree = rec.Tree
	}
	var out []string
	for _, c := range evidence.UnprovenCommands(t.env.ctx(), t.st.S.DB, task, tree) {
		out = append(out, c.ID+" ("+c.Result+")")
	}
	return out
}

func (t *taskCmd) off() taskResult {
	task, err := t.st.ActiveTask()
	if err != nil {
		return failWith(err)
	}
	if task == nil {
		t.err("no active task")
		return done(3)
	}
	if !t.owner("task.off", map[string]any{"task": task.ID}, &task.CriteriaDigest, nil) {
		return done(6)
	}
	if err := t.st.Deactivate(task.ID); err != nil {
		return failWith(err)
	}
	t.env.out("task %s deactivated\n", task.ID)
	return done(0)
}

// citeLine returns the cited line of a "path:line" reference.
func (t *taskCmd) citeLine(cite string) (string, bool) {
	m := citeRe.FindStringSubmatch(cite)
	if m == nil {
		return "", false
	}
	path := ladder.Slash(m[1])
	full := path
	if !filepath.IsAbs(path) {
		full = filepath.Join(t.proj, path)
	}
	text, err := readText(full)
	if err != nil {
		return "", false
	}
	n, err := strconv.Atoi(m[2])
	lines := splitLines(text)
	if err != nil || n < 1 || n > len(lines) {
		return "", false
	}
	return lines[n-1], true
}

func (t *taskCmd) finding(fcmd string, a *parsedArgs) taskResult {
	switch fcmd {
	case "add":
		task, err := t.st.ActiveTask()
		if err != nil {
			return failWith(err)
		}
		path, line := a.Str("path"), a.Int("line")
		text, found := t.citeLine(fmt.Sprintf("%s:%d", path, line))
		if !found {
			t.err("%s line %d does not exist; a finding is anchored to a line", path, line)
			return done(1)
		}
		var taskRef any
		if task != nil {
			taskRef = task.ID
		}
		tree := t.env.ladderEnv().WorktreeTree(t.proj, ladder.IgnoreList(t.cfg))
		fid, err := t.st.Insert("findings", map[string]any{
			"task_id": taskRef, "source": a.Str("source"), "tree": tree, "path": ladder.Slash(path), "line": line,
			"anchor_hash": state.SHA256Hex(strings.TrimSpace(text)), "severity": a.Str("severity"),
			"message": a.Str("text"), "status": "open", "created_at": time.Now().Unix(),
		})
		if err != nil {
			return failWith(err)
		}
		t.env.out("finding %d recorded (%s, %s, %s:%d)\n", fid, a.Str("source"), a.Str("severity"), ladder.Slash(path), line)
		return done(0)
	case "withdraw":
		id := a.Str("id")
		fid, convErr := strconv.ParseInt(id, 10, 64)
		if convErr != nil {
			t.err("argument id: invalid int value: '%s'", id)
			return done(2)
		}
		row, err := t.st.Row("SELECT * FROM findings WHERE id = ?", fid)
		if err != nil {
			return failWith(err)
		}
		if row == nil {
			t.err("finding %d does not exist", fid)
			return done(1)
		}
		if row.Str("status") != "open" {
			t.err("finding %d is %s", fid, row.Str("status"))
			return done(1)
		}
		cite := a.Str("cite")
		if _, found := t.citeLine(cite); !found {
			t.err("the citation must be path:line naming an existing line")
			return done(2)
		}
		if _, err := t.st.Update("findings", map[string]any{"status": "withdrawn", "withdrawn_cite": cite}, "id = ?", fid); err != nil {
			return failWith(err)
		}
		t.env.out("finding %d withdrawn, citing %s\n", fid, cite)
		return done(0)
	}
	t.err("finding takes add or withdraw")
	return done(2)
}

func (t *taskCmd) block(a *parsedArgs) taskResult {
	task, err := t.st.ActiveTask()
	if err != nil {
		return failWith(err)
	}
	if task == nil {
		t.err("no active task")
		return done(3)
	}
	cur, err := t.st.StateOf(task.ID)
	if err != nil {
		return failWith(err)
	}
	if !contains(blockable, cur) {
		t.err("task %s is %s; block applies to %s", task.ID, stateText(cur), strings.Join(blockable, ", "))
		return done(1)
	}
	blocker := strings.TrimSpace(a.Str("blocker"))
	if blocker == "" {
		t.err("name the blocker")
		return done(2)
	}
	reason := "blocked"
	if tree := t.env.ladderEnv().WorktreeTree(t.proj, ladder.IgnoreList(t.cfg)); tree != "" {
		reason = lifecycle.BlockedAtTree + tree
	}
	if _, err := t.st.Transition(task.ID, "blocked", reason, lifecycle.TransitionOpts{Blocker: blocker}); err != nil {
		t.err("%s", err)
		return done(1)
	}
	t.env.out("task %s is blocked: %s\n", task.ID, blocker)
	return done(0)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (t *taskCmd) intent(a *parsedArgs) taskResult {
	task, err := t.st.ActiveTask()
	if err != nil {
		return failWith(err)
	}
	predictions := map[string]string{}
	for _, item := range a.List("predict") {
		m := predictRe.FindStringSubmatch(item)
		if m == nil {
			t.err("--predict is acN=pass or acN=fail")
			return done(2)
		}
		predictions[m[1]] = m[2]
	}
	if len(predictions) > 0 {
		known := map[string]bool{}
		if task != nil {
			for _, c := range task.Criteria {
				known[lifecycle.CritString(c, "id")] = true
			}
		}
		keys := make([]string, 0, len(predictions))
		for k := range predictions {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, cid := range keys {
			if !known[cid] {
				t.err("%s is not a criterion of the active task", cid)
				return done(1)
			}
		}
	}
	head := t.env.ladderEnv().HeadSHA(t.proj)
	repoKey := lifecycle.RepoKey(t.proj)
	if repo, sha := strings.TrimSpace(a.Str("repo")), strings.TrimSpace(a.Str("sha")); repo != "" || sha != "" {
		if !evidence.TargetOK(repo, sha) {
			t.err("--repo is owner/name and --sha is the expected_sha of the dispatch; give both")
			return done(2)
		}
		repoKey, head = state.SlugKey(repo), strings.ToLower(sha)
	}
	if head == "" {
		t.err("not a git repository with a commit")
		return done(1)
	}
	taskRef := ""
	if task != nil {
		taskRef = task.ID
	}
	rid, err := evidence.NewIntent(t.st, repoKey, a.Str("kind"), head, a.Str("purpose"), predictions, taskRef, t.env.session())
	if err != nil {
		return failWith(err)
	}
	t.env.out("intent %d recorded: %s %s at %s\n", rid, a.Str("purpose"), a.Str("kind"), head[:minInt(7, len(head))])
	return done(0)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (t *taskCmd) afterFailure(a *parsedArgs) taskResult {
	if a.Flag("cancelled") {
		return t.closeCancelled(a)
	}
	errs := evidence.CheckAfterFailureArgs(a.Str("issue"), a.Str("cause"), a.Str("static"), a.Str("no_static"), a.List("receipt"), a.Str("fix"))
	if len(errs) > 0 {
		for _, e := range errs {
			t.err("%s", e)
		}
		return done(2)
	}
	runID := a.Int("run")
	run, err := t.st.Row("SELECT * FROM runs WHERE id = ?", runID)
	if err != nil {
		return failWith(err)
	}
	if run == nil {
		t.err("run %d does not exist", runID)
		return done(1)
	}
	task, err := t.st.ActiveTask()
	if err != nil {
		return failWith(err)
	}
	taskRef := ""
	if task != nil {
		taskRef = task.ID
	}
	rid, err := evidence.NewAfterFailure(t.st, run, a.Str("issue"), a.Str("cause"), a.Str("static"), a.Str("no_static"),
		a.List("receipt"), a.Str("fix"), taskRef, t.env.session())
	if err != nil {
		return failWith(err)
	}
	t.st.Close()
	open := func(writer string) (*lifecycle.Store, error) { return t.env.openRepo(t.proj, writer) }
	accepted, why, err := evidence.AcceptAfterFailure(t.env.ladderEnv(), open, t.proj, t.cfg, rid)
	if err != nil {
		return failWith(err)
	}
	if accepted {
		rst, err := open("run_halt")
		if err != nil {
			return failWith(err)
		}
		defer rst.Close()
		cur, err := rst.ActiveTask()
		if err != nil {
			return failWith(err)
		}
		if cur != nil {
			if life, _ := rst.StateOf(cur.ID); life == "halted" {
				if _, err := rst.Transition(cur.ID, "active", "after-failure record accepted", lifecycle.TransitionOpts{}); err != nil {
					return failWith(err)
				}
			}
		}
		t.env.out("after-failure record %d accepted\n", rid)
		return done(0)
	}
	t.err("after-failure record %d was not accepted: %s", rid, why)
	return done(7)
}

func (t *taskCmd) closeCancelled(a *parsedArgs) taskResult {
	for _, name := range []string{"static", "no_static", "fix"} {
		if a.Str(name) != "" {
			t.err("--cancelled closes a cancelled run and takes only --run, --issue and --cause")
			return done(2)
		}
	}
	if len(a.List("receipt")) > 0 {
		t.err("--cancelled closes a cancelled run and takes only --run, --issue and --cause")
		return done(2)
	}
	if errs := evidence.CheckCancelArgs(a.Str("issue"), a.Str("cause")); len(errs) > 0 {
		for _, e := range errs {
			t.err("%s", e)
		}
		return done(2)
	}
	runID := a.Int("run")
	run, err := t.st.Row("SELECT * FROM runs WHERE id = ?", runID)
	if err != nil {
		return failWith(err)
	}
	if run == nil {
		t.err("run %d does not exist", runID)
		return done(1)
	}
	t.st.Close()
	rst, err := t.env.openRepo(t.proj, "run_halt")
	if err != nil {
		return failWith(err)
	}
	defer rst.Close()
	if why := evidence.CancelRun(rst, run, a.Str("issue"), a.Str("cause")); why != "" {
		t.err("run %d was not closed: %s", runID, why)
		return done(7)
	}
	t.env.out("run %d closed as cancelled\n", runID)
	return done(0)
}
