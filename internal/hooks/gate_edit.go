package hooks

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Orthic-Labs/legion/internal/planstate"
)

// This file ports core/hooks/edit_guard.py with the edit computation of
// core/lib/harness.py (_raw_edits, parse_apply_patch, _finish_edits) and the
// regular expressions of core/lib/checks.py that the guard reads.

var (
	hgAssertRx = hgRx(`\b(assert\w*|expect\s*\(|assertEquals|assertThat|assert_eq!|assert_ne!|assert!|require\.\w+|should\.|\.should\b|t\.(Error|Fatal)f?\(|verify\(|check\.\w+\()`)
	hgSkipRx   = hgRx(`(\.skip\(|\bxit\(|\bxdescribe\(|\bxtest\(|\bfit\(|\bfdescribe\(|\.only\(|@pytest\.mark\.(skip|xfail)|@unittest\.skip|pytest\.skip\(|#\[ignore\]|t\.Skip\(|@Disabled\b|@Ignore\b|\bskip\s*:\s*true|\.todo\()`)
	hgSuppress = hgRx(`(eslint-disable|@ts-ignore|@ts-expect-error|@ts-nocheck|#\s*type:\s*ignore|#\s*noqa|#\s*pylint:\s*disable|#\s*pyright:\s*ignore|//\s*nolint|#\[allow\(|@SuppressWarnings|#\s*rubocop:disable|//\s*NOSONAR|istanbul ignore|pragma:\s*no cover)`)
	hgGatePath = hgRx(`(^|/)\.github/workflows/|(^|/)\.gitlab-ci\.ya?ml$|(^|/)\.circleci/|(^|/)azure-pipelines\.ya?ml$|` +
		`(^|/)Jenkinsfile$|(^|/)\.buildkite/|(^|/)\.pre-commit-config\.ya?ml$|(^|/)\.husky/|(^|/)lefthook\.ya?ml$|` +
		`(^|/)(\.eslintrc[^/]*|eslint\.config\.[cm]?[jt]s|\.flake8|ruff\.toml|\.ruff\.toml|mypy\.ini|\.mypy\.ini|` +
		`pyrightconfig\.json|tsconfig[^/]*\.json|\.golangci\.[^/]+|clippy\.toml|\.clippy\.toml|` +
		`(jest|vitest|playwright|cypress)\.config\.[^/]+|pytest\.ini|tox\.ini|\.coveragerc|codecov\.ya?ml|` +
		`\.rubocop\.ya?ml|phpstan\.neon|\.stylelintrc[^/]*|deny\.toml)$`)
	hgTautologies = []*regexp.Regexp{
		hgRx(`^\s*assert\s+(True|1|not\s+False)\s*(,.*)?(#.*)?$`),
		hgRx(`\bself\.assertTrue\(\s*(True|1)\s*\)`),
		hgRx(`\bexpect\(\s*true\s*\)\.(toBe\(\s*true\s*\)|toBeTruthy\(\))`),
		hgRx(`\bassert!\(\s*true\s*\)`),
		hgRx(`\bassertTrue\(\s*true\s*\)`),
		hgRx(`(?i)\b(pass|return)\s*#\s*(todo|fixme|placeholder)`),
	}
	hgSameAssert = hgRx(`assert\s+(?P<a>[\w.'"]+)\s*(?:==|is)\s*(?P<b>[\w.'"]+)\s*(#.*)?$|assert(?:Equal|Equals|_eq!?|That)\(\s*(?P<c>[\w.'"]+)\s*,\s*(?P<d>[\w.'"]+)\s*\)|expect\(\s*(?P<e>[\w.'"]+)\s*\)\.(?:toBe|toEqual|toStrictEqual)\(\s*(?P<f>[\w.'"]+)\s*\)`)
)

// hgIsTautology is checks.is_tautology.
func hgIsTautology(line string) bool {
	for _, rx := range hgTautologies {
		if rx.MatchString(line) {
			return true
		}
	}
	m := hgSameAssert.FindStringSubmatch(line)
	if m == nil {
		return false
	}
	group := func(name string) string { return m[hgSameAssert.SubexpIndex(name)] }
	for _, pair := range [][2]string{{"a", "b"}, {"c", "d"}, {"e", "f"}} {
		if x := group(pair[0]); x != "" && x == group(pair[1]) {
			return true
		}
	}
	return false
}

func hgCountTautologies(text string) int {
	n := 0
	for _, ln := range strings.Split(text, "\n") {
		if hgIsTautology(ln) {
			n++
		}
	}
	return n
}

// hgEdit is one item of the normalized event's "edits" list.
type hgEdit struct {
	abs, op, old, new, movedTo string
	appendMode                 bool
}

func hgSlash(p string) string { return strings.ReplaceAll(p, "\\", "/") }

func hgIsAbsSlash(p string) bool {
	return strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") || hgDriveStart.MatchString(p)
}

// hgAbsPath is harness._abs.
func hgAbsPath(p, proj string) string {
	if p == "" {
		return ""
	}
	p = hgSlash(p)
	if hgIsAbsSlash(p) {
		return p
	}
	if proj == "" {
		return p
	}
	return filepath.ToSlash(filepath.Clean(filepath.Join(proj, filepath.FromSlash(p))))
}

// hgReadText is harness._read: at most 400000 bytes, "" on any error.
func hgReadText(p string) string {
	info, err := os.Stat(p)
	if err != nil || info.Size() > 400000 {
		return ""
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.ToValidUTF8(string(raw), "�")
}

var hgPatchHeader = hgRx(`^\*\*\* (Add|Update|Delete) File: (.+)$`)
var hgPatchMove = hgRx(`^\*\*\* Move to: (.+)$`)

// hgParsePatch is harness.parse_apply_patch.
func hgParsePatch(text, proj string) []hgEdit {
	type cur struct {
		edit     hgEdit
		old, new []string
	}
	var out []*cur
	var current *cur
	for _, line := range strings.Split(text, "\n") {
		if m := hgPatchHeader.FindStringSubmatch(line); m != nil {
			current = &cur{edit: hgEdit{abs: hgAbsPath(strings.TrimSpace(m[2]), proj), op: strings.ToLower(m[1])}}
			out = append(out, current)
			continue
		}
		if m := hgPatchMove.FindStringSubmatch(line); m != nil && current != nil {
			current.edit.movedTo = hgAbsPath(strings.TrimSpace(m[1]), proj)
			continue
		}
		if current == nil || strings.HasPrefix(line, "*** ") || strings.HasPrefix(line, "@@") {
			continue
		}
		if strings.HasPrefix(line, "+") {
			current.new = append(current.new, line[1:])
		} else if strings.HasPrefix(line, "-") {
			current.old = append(current.old, line[1:])
		}
	}
	edits := make([]hgEdit, 0, len(out))
	for _, c := range out {
		c.edit.old, c.edit.new = strings.Join(c.old, "\n"), strings.Join(c.new, "\n")
		if c.edit.op == "delete" {
			c.edit.old = hgReadText(c.edit.abs)
		}
		edits = append(edits, c.edit)
	}
	return edits
}

func hgItemStrings(raw json.RawMessage) []map[string]json.RawMessage {
	items, ok := asArray(raw)
	if !ok {
		return nil
	}
	var out []map[string]json.RawMessage
	for _, item := range items {
		if obj, ok := asObject(item); ok {
			out = append(out, obj)
		} else {
			out = append(out, map[string]json.RawMessage{})
		}
	}
	return out
}

// hgEditsOf is harness._raw_edits followed by _finish_edits' absolute paths.
func hgEditsOf(env Envelope, proj string) []hgEdit {
	if env.Tool == nil {
		return nil
	}
	in := env.Tool.Input
	kind := strings.ToLower(env.Tool.Kind)
	switch kind {
	case "patch":
		return hgParsePatch(orString(in, "command", "patch", "input"), proj)
	case "write":
		p := hgAbsPath(orString(in, "file_path", "path", "Path", "TargetFile"), proj)
		return []hgEdit{{abs: p, old: hgReadText(p), new: orString(in, "content", "Content", "CodeContent"), op: "write", appendMode: truthy(in["Append"]) || truthy(in["append"])}}
	case "edit":
		p := hgAbsPath(orString(in, "file_path", "path", "Path", "notebook_path", "TargetFile"), proj)
		_, isList := asArray(in["edits"])
		if strings.ToLower(env.Tool.Name) == "multiedit" || isList {
			var olds, news []string
			for _, item := range hgItemStrings(in["edits"]) {
				olds = append(olds, orString(item, "old_string", "find"))
				news = append(news, orString(item, "new_string", "replace"))
			}
			return []hgEdit{{abs: p, old: strings.Join(olds, "\n"), new: strings.Join(news, "\n"), op: "edit"}}
		}
		return []hgEdit{{abs: p, old: orString(in, "old_string", "find", "Target", "TargetContent"), new: orString(in, "new_string", "replace", "Replacement", "ReplacementContent", "new_source"), op: "edit"}}
	}
	return nil
}

// hgWeakened is edit_guard._weakened.
func hgWeakened(e hgEdit, rel string) string {
	if !hgTestPath.MatchString(rel) {
		return ""
	}
	newText, oldText := e.new, e.old
	if e.op == "write" && e.appendMode {
		oldText = ""
	}
	nOld, nNew := len(hgAssertRx.FindAllStringIndex(oldText, -1)), len(hgAssertRx.FindAllStringIndex(newText, -1))
	if e.op == "delete" {
		if oldText == "" || nOld > 0 {
			return fmt.Sprintf("Deletes the test file `%s`.", rel)
		}
		return ""
	}
	if nNew < nOld {
		return fmt.Sprintf("This edit removes %d assertion(s) from the test `%s`; weakening a test to get a pass is not a fix.", nOld-nNew, rel)
	}
	if len(hgSkipRx.FindAllStringIndex(newText, -1)) > len(hgSkipRx.FindAllStringIndex(oldText, -1)) {
		return fmt.Sprintf("This edit adds a skip or only marker to the test `%s`.", rel)
	}
	if hgCountTautologies(newText) > hgCountTautologies(oldText) {
		return fmt.Sprintf("This edit adds an assertion that cannot fail to the test `%s`.", rel)
	}
	return ""
}

type hgTask struct {
	id, title, criteria, scope string
	depth                      int
}

func hgActiveTask(ctx context.Context, db *sql.DB) (hgTask, bool) {
	if db == nil {
		return hgTask{}, false
	}
	var t hgTask
	err := db.QueryRowContext(ctx, "SELECT id, title, criteria_json, scope_json, depth FROM tasks WHERE active = 1 LIMIT 1").Scan(&t.id, &t.title, &t.criteria, &t.scope, &t.depth)
	if err != nil {
		return hgTask{}, false
	}
	return t, true
}

func hgTaskScopeList(t hgTask) []string {
	var parsed []any
	if json.Unmarshal([]byte(t.scope), &parsed) != nil {
		return nil
	}
	var out []string
	for _, g := range parsed {
		if s, ok := g.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func hgJSONText(raw string) string {
	var v any
	if json.Unmarshal([]byte(raw), &v) != nil {
		return raw
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return raw
	}
	return strings.TrimRight(b.String(), "\n")
}

// hgTaskNames is checks.task_names_path.
func hgTaskNames(t hgTask, ok bool, rel string) bool {
	if !ok {
		return false
	}
	hay := t.title + " " + hgJSONText(t.criteria) + " " + hgJSONText(t.scope)
	base := rel
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		base = rel[i+1:]
	}
	if strings.Contains(hay, rel) || (len(base) >= 5 && strings.Contains(hay, base)) {
		return true
	}
	for _, g := range hgTaskScopeList(t) {
		if g == "*" || g == "**" {
			continue
		}
		if hgFnmatchCase(hgFold(rel), hgFold(g)) || strings.HasPrefix(rel, strings.TrimRight(strings.TrimRight(g, "*"), "/")+"/") {
			return true
		}
	}
	return false
}

// hgWorkerScope is edit_guard._worker_scope. set is false when the session is
// not a lane or worker assignment.
func hgWorkerScope(ctx context.Context, db *sql.DB, t hgTask, haveTask bool) (scope []string, set bool) {
	if raw := os.Getenv("LEGION_LANE_SCOPE"); raw != "" {
		if env := liveParseScope(raw); len(env) > 0 {
			return env, true
		}
	}
	if row := hgGuardValue(ctx, db, "lane"); row != "" {
		var parsed any
		if json.Unmarshal([]byte(row), &parsed) == nil {
			if list, ok := parsed.([]any); ok {
				out := []string{}
				for _, g := range list {
					if s, ok := g.(string); ok {
						out = append(out, s)
					}
				}
				return out, true
			}
		} else {
			return liveParseScope(row), true
		}
	}
	if os.Getenv("LEGION_WORKER") != "" && haveTask {
		if list := hgTaskScopeList(t); len(list) > 0 {
			return list, true
		}
	}
	return nil, false
}

// hgEditInScope is edit_guard._in_scope.
func hgEditInScope(rel string, scope []string) bool {
	for _, raw := range scope {
		g := hgSlash(raw)
		if (strings.HasSuffix(g, "*") || strings.HasSuffix(g, "/")) && hgUnder(rel, strings.TrimRight(strings.TrimRight(g, "*"), "/")) {
			return true
		}
		if rel == g || hgGlobMatch(rel, g) {
			return true
		}
	}
	return false
}

// hgCriticalGlobCache memoizes compiled globs. Handlers run on their own
// goroutines (and a timed-out one outlives its dispatch), so the cache is a
// sync.Map like hgFnmatchCache; a compiled regexp is immutable and safe to share.
var hgCriticalGlobCache sync.Map

// hgRouterGlob is router/classify._glob_regex.
func hgRouterGlob(pattern string) *regexp.Regexp {
	if cached, ok := hgCriticalGlobCache.Load(pattern); ok {
		if rx, ok := cached.(*regexp.Regexp); ok {
			return rx
		}
	}
	pat := hgSlash(pattern)
	var out strings.Builder
	for i := 0; i < len(pat); i++ {
		c := pat[i]
		switch {
		case c == '*' && strings.HasPrefix(pat[i:], "**/"):
			out.WriteString(`(?:.*/)?`)
			i += 2
		case c == '*' && strings.HasPrefix(pat[i:], "**"):
			out.WriteString(`.*`)
			i++
		case c == '*':
			out.WriteString(`[^/]*`)
		case c == '?':
			out.WriteString(`[^/]`)
		case c >= 0x80:
			out.WriteByte(c)
		default:
			out.WriteString(regexp.QuoteMeta(string(rune(c))))
		}
	}
	text := out.String()
	if strings.HasSuffix(text, "/.*") {
		text = text[:len(text)-3] + "(?:/.*)?"
	}
	rx := hgRx(`(?is)^` + text + `\z`)
	actual, _ := hgCriticalGlobCache.LoadOrStore(pattern, rx)
	return actual.(*regexp.Regexp)
}

// hgCriticalEdit is router/classify.depth_at_edit == "L3": the edited path
// matches a depth.critical_paths glob.
func hgCriticalEdit(rel string, cfg map[string]any) bool {
	p := strings.Trim(strings.TrimSpace(hgSlash(rel)), "`'\"()[]{}<>,;:")
	if len(p) >= 3 && p[1] == ':' && p[2] == '/' {
		p = p[2:]
	}
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	p = strings.TrimLeft(p, "/")
	if p == "" {
		return false
	}
	globs := cfgStrings(cfg, "depth.critical_paths")
	if globs == nil {
		globs = hgCriticalPaths
	}
	for _, g := range globs {
		if hgRouterGlob(g).MatchString(p) {
			return true
		}
	}
	return false
}

// scratchResolvesInside reports whether a path accepted by inScratchRoot still
// lies inside a scratch root once links and junctions on it are resolved, so
// a link planted in scratch cannot carry an edit into the repository.
func scratchResolvesInside(p string) bool {
	resolved := filepath.ToSlash(hgRealpath(filepath.FromSlash(hgSlash(p))))
	return inScratchRoot(resolved)
}

func hgEditLog(ctx context.Context, db *sql.DB, env Envelope, code, path string) {
	if db == nil {
		return
	}
	if r := []rune(path); len(r) > 200 {
		path = string(r[:200])
	}
	payload, err := json.Marshal(map[string]string{"decision": "deny", "code": code, "path": path})
	if err != nil {
		return
	}
	_, _ = db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, 'edit', ?, ?, NULL, ?)", time.Now().Unix(), env.Session, env.Host, string(payload))
}

func hgEditDeny(reason, code string) HookResult {
	return HookResult{Decision: "deny", Reason: hgGatePrefix + reason, Code: code}
}

// liveEditGuardCfg ports edit_guard.handle. Paths outside the project are
// refused unless they are inside a sanctioned scratch root (Python allowed
// every external path; the Go guard keeps its stricter rule).
func liveEditGuardCfg(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if cfg == nil {
		cfg = DefaultHookConfig()
	}
	proj := env.ProjectRoot
	// Structure and ambiguity checks stay fail-closed: a malformed edit call is
	// an error, never an allow.
	var edits []hgEdit
	if env.Host == HostCodeRight && env.Native != nil {
		if env.Tool != nil && env.Tool.Kind == "shell" {
			return HookResult{}, nil
		}
		var err error
		if edits, err = hgNativeEdits(env, proj); err != nil {
			return HookResult{}, err
		}
	} else {
		if err := hgValidateEditShape(env); err != nil {
			return HookResult{}, err
		}
		edits = hgEditsOf(env, proj)
	}
	if len(edits) == 0 {
		return HookResult{}, nil
	}
	freeze := hgGuardValue(ctx, db, "freeze")
	task, haveTask := hgActiveTask(ctx, db)
	scope, scoped := hgWorkerScope(ctx, db, task, haveTask)
	planDoc, planStates, havePlan := planStored(ctx, db, cfg)
	havePlan = havePlan && cognitionEnabled(cfg)
	planNote := ""
	var notes []string

	type item struct {
		edit hgEdit
		abs  string
	}
	var items []item
	for _, e := range edits {
		items = append(items, item{e, e.abs})
		if e.movedTo != "" {
			items = append(items, item{hgEdit{abs: e.movedTo, op: "write"}, e.movedTo})
		}
	}
	for _, it := range items {
		target := it.abs
		if target == "" {
			continue
		}
		state, rel := hgPathState(target, proj, cfg)
		var deny *HookResult
		switch state {
		case "policy", "protected":
			r := hgEditDeny(fmt.Sprintf("`%s` is protected: it holds Legion's state or policy, or secrets, or version-control internals. Ask the owner to change it.", rel), "protected")
			deny = &r
		case "frozen":
			r := hgEditDeny(hgFrozenReason(rel, proj), "frozen_path")
			deny = &r
		case "escape":
			r := hgEditDeny(fmt.Sprintf("`%s` resolves outside the repository through a link, and links are not followed for edits. Ask the owner.", target), "protected")
			deny = &r
		case "external":
			if inScratchRoot(target) && scratchResolvesInside(target) {
				continue
			}
			r := hgEditDeny(fmt.Sprintf("`%s` is outside the project root; edits are limited to the project and the scratch directories.", target), "protected")
			deny = &r
		}
		if deny == nil && freeze != "" && !hgUnder(rel, freeze) && !strings.HasPrefix(rel, ".legion/") {
			r := hgEditDeny(fmt.Sprintf("Edits are frozen to `%s/`. `%s` is outside it; ask the owner before widening scope.", strings.TrimRight(freeze, "/"), rel), "frozen")
			deny = &r
		}
		if deny == nil && scoped && !hgEditInScope(rel, scope) {
			shown := scope
			if len(shown) > 4 {
				shown = shown[:4]
			}
			r := hgEditDeny(fmt.Sprintf("`%s` is outside this assignment's scope (%s). Report it to the lead instead of editing it.", rel, strings.Join(shown, ", ")), "scope")
			deny = &r
		}
		if deny == nil {
			if why := hgWeakened(it.edit, rel); why != "" && !hgTaskNames(task, haveTask, rel) {
				r := hgEditDeny(why+" Restore it, or have the task name this change.", "test_weakened")
				deny = &r
			}
		}
		if deny != nil {
			hgEditLog(ctx, db, env, fmt.Sprint(deny.Code), target)
			return *deny, nil
		}
		if havePlan && planNote == "" && rel != "" && !strings.HasPrefix(rel, ".legion/") {
			if why := planstate.EditBlock(planDoc, planStates, rel); why != "" {
				planNote = why
				owners := strings.Join(planstate.OwnersOf(planDoc, rel), ",")
				since := turnStart(ctx, db, env)
				if !cognitionLogged(ctx, db, env, since, "waiting_slice", owners, planMark(planDoc)) {
					cognitionLog(ctx, db, env, cognitionNote{Handler: "edit_guard", Type: "check", Trigger: "waiting_slice", Slice: owners, Plan: planMark(planDoc)})
				}
			}
		}
		if len(hgSuppress.FindAllStringIndex(it.edit.new, -1)) > len(hgSuppress.FindAllStringIndex(it.edit.old, -1)) {
			notes = append(notes, fmt.Sprintf("adds a lint or type suppression to `%s`: only acceptable with a reason stated in your reply", rel))
		}
		if hgGatePath.MatchString(rel) {
			notes = append(notes, fmt.Sprintf("`%s` is CI or quality-gate configuration: say in your reply why it must change", rel))
		} else if hgLockfile.MatchString(rel) || hgMatchesAnyGlob(rel, cfgStrings(cfg, "edits.note")) {
			notes = append(notes, fmt.Sprintf("`%s` is a lockfile: regenerate it with the package manager rather than editing it by hand", rel))
		}
	}
	hgRaiseDepth(ctx, db, task, haveTask, edits, proj, cfg, &notes)
	text := ""
	if len(notes) > 0 {
		text = "legion: this edit " + strings.Join(notes, " and ") + "."
	}
	if planNote != "" {
		text = strings.TrimSpace(text + " legion plan: " + planNote)
	}
	if text != "" {
		return HookResult{Context: text}, nil
	}
	return HookResult{}, nil
}

func hgMatchesAnyGlob(rel string, patterns []string) bool {
	for _, p := range patterns {
		if hgGlobMatch(rel, p) {
			return true
		}
	}
	return false
}

// hgRaiseDepth is edit_guard._raise_depth: an edit to a critical path raises
// the active task to depth 3 and says so.
func hgRaiseDepth(ctx context.Context, db *sql.DB, t hgTask, haveTask bool, edits []hgEdit, proj string, cfg map[string]any, notes *[]string) {
	if !haveTask {
		return
	}
	top := false
	for _, e := range edits {
		rel, err := relativeEditPathFor(e.abs, proj, runtime.GOOS)
		if err != nil {
			continue
		}
		if hgCriticalEdit(rel, cfg) {
			top = true
		}
	}
	if !top || t.depth >= 3 {
		return
	}
	if db != nil {
		_, _ = db.ExecContext(ctx, "UPDATE tasks SET depth = 3 WHERE id = ?", t.id)
	}
	*notes = append(*notes, "this edit touches a critical path (L3); get a design call before going further")
}

// hgValidateEditShape keeps the earlier Go guard's fail-closed handling of an
// ambiguous or pathless edit call (conflicting path keys, empty patch).
func hgValidateEditShape(env Envelope) error {
	if env.Tool == nil {
		return nil
	}
	in := env.Tool.Input
	switch strings.ToLower(env.Tool.Kind) {
	case "patch":
		text, ok := firstString(in, "command", "patch", "input")
		if !ok {
			return fmt.Errorf("hooks: patch input is missing or not a string")
		}
		_, err := patchPaths(text)
		return err
	case "edit":
		_, err := editPath(in)
		return err
	case "write":
		_, err := writePath(in)
		return err
	}
	return nil
}

// hgNativeEdits reads the edit list a CodeRight event carries: the normalized
// event itself, so each item already has its old and new text.
func hgNativeEdits(env Envelope, proj string) ([]hgEdit, error) {
	var items []struct {
		Path    string `json:"path"`
		Abs     string `json:"abs"`
		Old     string `json:"old"`
		New     string `json:"new"`
		Op      string `json:"op"`
		MovedTo string `json:"moved_to"`
		Append  bool   `json:"append"`
	}
	if err := json.Unmarshal(env.Native["edits"], &items); err != nil || len(items) == 0 {
		return nil, fmt.Errorf("hooks: missing native edit list")
	}
	edits := make([]hgEdit, 0, len(items))
	for _, it := range items {
		target := it.Abs
		if target == "" {
			target = it.Path
		}
		e := hgEdit{abs: hgAbsPath(target, proj), op: it.Op, old: it.Old, new: it.New, appendMode: it.Append}
		if it.MovedTo != "" {
			e.movedTo = hgAbsPath(it.MovedTo, proj)
		}
		edits = append(edits, e)
	}
	return edits, nil
}
