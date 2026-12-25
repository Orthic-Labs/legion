package hooks

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

// Port of core/hooks/stop_verify.py with the diff checks of checks.analyze
// (weakened tests, freeze, gates, suppressions, cleanup, drift, complexity).

var (
	hgSnapshotPath   = hgRx(`(?i)(^|/)__snapshots__/|\.snap$|(^|/)(golden|goldens|expected|testdata/.*expected)[/.]|\.approved\.\w+$|\.golden$`)
	hgSharedConfig   = hgRx(`(^|/)(pyproject\.toml|package\.json|setup\.cfg|Cargo\.toml|Makefile|justfile)$`)
	hgGateKeys       = hgRx(`(?i)\b(ruff|mypy|pyright|pytest|flake8|pylint|coverage|eslint|tsc|typecheck|type-check|lint|test|strict|clippy|vet|deny|warnings|fail[_-]under|noqa|ignore)\b`)
	stopHunkHeader   = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)
	stopBlobUnusable = regexp.MustCompile(`^(deleted|unreadable.*|py:.*)?$`)
)

type stopLine struct {
	no   int
	text string
}

// hgChange is checks.file_change: the lines a path gained and lost.
type hgChange struct {
	added   []stopLine
	removed []string
	deleted bool
	isNew   bool

	// wsOnly is set when the diff changes only whitespace and blank lines;
	// beforeText is the file as it was before the turn ("" when new).
	wsOnly     bool
	beforeText string
}

func stopParseUnified(diff string, res *hgChange) {
	lineno, inHunks := 0, false
	for _, ln := range strings.Split(diff, "\n") {
		if m := stopHunkHeader.FindStringSubmatch(ln); m != nil {
			lineno, _ = strconv.Atoi(m[1])
			inHunks = true
			continue
		}
		if !inHunks {
			continue
		}
		switch {
		case strings.HasPrefix(ln, "+"):
			res.added = append(res.added, stopLine{lineno, ln[1:]})
			lineno++
		case strings.HasPrefix(ln, "-"):
			res.removed = append(res.removed, ln[1:])
		case strings.HasPrefix(ln, "diff "):
			inHunks = false
		}
	}
}

// hgFileChange is hgFileChanges for one path.
func hgFileChange(ctx context.Context, proj, base, path, before string) hgChange {
	return hgFileChanges(ctx, proj, base, []string{path}, map[string]string{path: before})[path]
}

// hgFileChanges is checks.file_change for every path of a turn. before holds
// the blob each path started from ("" when it did not exist then); a path
// without one is compared with base. The number of git calls does not grow
// with the number of paths: a stop has seconds, and on Windows each program
// start can cost a tenth of one.
func hgFileChanges(ctx context.Context, proj, base string, paths []string, before map[string]string) map[string]hgChange {
	out := make(map[string]hgChange, len(paths))
	var specs []string
	for _, p := range paths {
		if blob := before[p]; !stopBlobUnusable.MatchString(blob) {
			specs = append(specs, blob)
		}
		if base != "" && !strings.ContainsAny(p, "\r\n") {
			specs = append(specs, base+":"+p)
		}
	}
	blobs := stopBlobs(ctx, proj, specs)
	started := map[string]string{} // path -> blob it started from
	for _, p := range paths {
		_, statErr := os.Stat(filepath.Join(proj, filepath.FromSlash(p)))
		res := hgChange{deleted: statErr != nil}
		old, hasOld := blobs[before[p]]
		if !hasOld {
			old, hasOld = blobs[base+":"+p]
			hasOld = hasOld && base != ""
		} else if res.deleted {
			res.beforeText = old.text
			res.removed = strings.Split(old.text, "\n")
			out[p] = res
			continue
		}
		if hasOld {
			res.beforeText = old.text
			started[p] = old.id
		} else {
			res.isNew = true
			res.added = stopNewFileLines(filepath.Join(proj, filepath.FromSlash(p)))
		}
		out[p] = res
	}
	if len(started) == 0 {
		return out
	}
	changed := stopDiffFrom(ctx, proj, started)
	if len(changed) == 0 {
		return out
	}
	beyondSpace := stopDiffFrom(ctx, proj, started, "-w", "--ignore-blank-lines")
	for p, diff := range changed {
		res := out[p]
		stopParseUnified(diff, &res)
		if !res.deleted {
			var left hgChange
			stopParseUnified(beyondSpace[p], &left)
			res.wsOnly = beyondSpace != nil && len(left.added)+len(left.removed) == 0
		}
		out[p] = res
	}
	return out
}

// stopNewFileLines numbers the lines of a new text file; none when it is
// large or binary.
func stopNewFileLines(full string) []stopLine {
	info, err := os.Stat(full)
	if err != nil || info.Size() > 400000 {
		return nil
	}
	data, err := os.ReadFile(full)
	if err != nil || bytes.IndexByte(data[:min(len(data), 4096)], 0) >= 0 {
		return nil
	}
	var lines []stopLine
	for i, ln := range strings.Split(strings.ToValidUTF8(string(data), "\uFFFD"), "\n") {
		lines = append(lines, stopLine{i + 1, ln})
	}
	return lines
}

type stopBlob struct{ id, text string }

// stopBlobs reads the blobs specs name, each a blob id or <commit>:<path>. A
// name that is no blob is left out.
func stopBlobs(ctx context.Context, dir string, specs []string) map[string]stopBlob {
	blobs := map[string]stopBlob{}
	if len(specs) == 0 {
		return blobs
	}
	cmd := exec.CommandContext(ctx, "git", "cat-file", "--batch")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(strings.Join(specs, "\n") + "\n")
	out, err := cmd.Output()
	if err != nil {
		return blobs
	}
	for _, spec := range specs {
		header, rest, ok := bytes.Cut(out, []byte("\n"))
		if !ok {
			break
		}
		out = rest
		// "<id> <type> <size>", or "<spec> missing", where a spec may hold spaces.
		fields := strings.Fields(string(header))
		if len(fields) != 3 || strings.HasSuffix(string(header), " missing") {
			continue
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size+1 > len(out) {
			break
		}
		if fields[1] == "blob" {
			blobs[spec] = stopBlob{fields[0], string(out[:size])}
		}
		out = out[size+1:]
	}
	return blobs
}

// stopDiffFrom diffs the files on disk against the blobs they started from,
// through a private index that holds only those blobs. nil means git failed.
func stopDiffFrom(ctx context.Context, proj string, started map[string]string, flags ...string) map[string]string {
	dir, err := os.MkdirTemp("", "lg-before-")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(dir)
	run := func(stdin string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = proj
		cmd.Env = append(cmd.Environ(), "GIT_INDEX_FILE="+filepath.Join(dir, "index"))
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.Output()
		return string(out), err
	}
	var entries strings.Builder
	heads := map[string]string{}
	for p, blob := range started {
		fmt.Fprintf(&entries, "100644 %s\t%s\x00", blob, p)
		heads["diff --git a/"+p+" b/"+p] = p
	}
	if _, err := run(entries.String(), "update-index", "-z", "--replace", "--index-info"); err != nil {
		return nil
	}
	args := append([]string{"-c", "core.quotePath=false", "diff", "--no-color", "--no-ext-diff", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "-U0"}, flags...)
	raw, err := run("", args...)
	if err != nil {
		return nil
	}
	diffs := map[string]string{}
	path := ""
	if len(started) == 1 { // git quotes an odd name in its header
		for path = range started {
		}
	}
	var body strings.Builder
	flush := func() {
		if path != "" && body.Len() > 0 {
			diffs[path] += body.String()
		}
		body.Reset()
	}
	for _, ln := range strings.SplitAfter(raw, "\n") {
		if strings.HasPrefix(ln, "diff --git ") && len(started) > 1 {
			flush()
			path = heads[strings.TrimSuffix(ln, "\n")]
		}
		body.WriteString(ln)
	}
	flush()
	return diffs
}

// hgFindings is the result of checks.analyze.
type hgFindings struct {
	weakening, freeze, lane, gates, suppressions, cleanup, drift, complexity []string
	laneScope                                                                []string
	plan, freezeDir                                                          string
}

func stopCap(items []string, limit int) []string {
	if len(items) > limit {
		return append(append([]string(nil), items[:limit]...), fmt.Sprintf("… and %d more", len(items)-limit))
	}
	return items
}

func stopTrim(s string, n int) string { return compactCut(strings.TrimSpace(s), n) }

// hgOwnMoves are the entries of git's own log of HEAD that made a commit here.
// A merge, a pull, a checkout or a reset brings in commits made elsewhere; a
// merge that had to be finished by hand is logged as a commit.
var hgOwnMoves = regexp.MustCompile(`^(commit|cherry-pick|revert|am)\b|\((pick|reword|edit|squash|fixup|continue)\)`)

// hgWithoutMerged leaves out the files a merge or a pull brought in since base:
// another branch changed those, not this session. What was committed here and
// what is not committed stay. When git's log of HEAD does not reach base,
// nothing is left out. The number of git calls is fixed, and there are none
// unless a file is outside the lane.
func hgWithoutMerged(ctx context.Context, proj, base string, files []string) []string {
	if base == "" || len(files) == 0 {
		return files
	}
	moved := hgNames(livePromptGit(ctx, proj, "diff", "--name-only", "--no-renames", "-z", base, "HEAD"))
	if len(moved) == 0 {
		return files
	}
	own := hgNames(livePromptGit(ctx, proj, "diff", "--name-only", "--no-renames", "-z", "HEAD"))
	reached, newer := false, map[string]bool{}
	for _, entry := range strings.Split(livePromptGit(ctx, proj, "log", "-g", "--max-count=500", "-c", "--name-only", "--no-renames", "-z", "--format=%x01%H %gs", "HEAD"), "\x01") {
		head, names, _ := strings.Cut(strings.ReplaceAll(entry, "\n", "\x00"), "\x00")
		commit, move, _ := strings.Cut(head, " ")
		if commit == base {
			// HEAD may have come back to base during the turn, so an older entry
			// can be this turn's too: read on to the oldest one at base.
			reached = true
			for name := range newer {
				own[name] = true
			}
			continue
		}
		if hgOwnMoves.MatchString(move) {
			for name := range hgNames(names) {
				newer[name] = true
			}
		}
	}
	if !reached {
		return files
	}
	return slices.DeleteFunc(files, func(f string) bool { return moved[f] && !own[f] })
}

// hgSwitched says whether HEAD was moved to another branch or commit since base.
func hgSwitched(ctx context.Context, proj, base string) bool {
	if base == "" {
		return false
	}
	for _, entry := range strings.Split(livePromptGit(ctx, proj, "log", "-g", "--max-count=500", "--format=%H %gs", "HEAD"), "\n") {
		commit, move, _ := strings.Cut(entry, " ")
		if commit == base {
			return false
		}
		if strings.HasPrefix(move, "checkout:") {
			return true
		}
	}
	return false
}

// hgSameBranch leaves out findings on files that only a switch of the branch
// changed, by this session or by another one in the same folder. What was
// committed here, or is not committed, stays, and without a switch all stay.
func hgSameBranch(ctx context.Context, proj, base string, lists ...*[]string) {
	pathOf := func(finding string) string { return strings.SplitN(finding, ":", 2)[0] }
	var files []string
	for _, list := range lists {
		for _, finding := range *list {
			files = append(files, pathOf(finding))
		}
	}
	if len(files) == 0 || !hgSwitched(ctx, proj, base) {
		return
	}
	kept := hgWithoutMerged(ctx, proj, base, files)
	for _, list := range lists {
		*list = slices.DeleteFunc(*list, func(finding string) bool { return !slices.Contains(kept, pathOf(finding)) })
	}
}

func hgNames(list string) map[string]bool {
	out := map[string]bool{}
	for _, name := range strings.Split(list, "\x00") {
		if name != "" {
			out[name] = true
		}
	}
	return out
}

// hgAnalyze is checks.analyze.
func hgAnalyze(ctx context.Context, db *sql.DB, proj, base string, touched []string, cfg map[string]any, before map[string]string, task *lifecycle.Task) hgFindings {
	var f hgFindings
	limit := int(ladder.GInt(cfg, "checks.max_items", 8))
	fz := hgGuardValue(ctx, db, "freeze")
	// The lane is the one the edit guard holds this session's edits to; here it
	// covers what a shell command or another tool changed.
	active, haveTask := hgActiveTask(ctx, db)
	lane, inLane := hgWorkerScope(ctx, db, active, haveTask)
	planPath := hgGuardValue(ctx, db, "plan")
	planText := ""
	if planPath != "" {
		full := planPath
		if !filepath.IsAbs(full) {
			full = filepath.Join(proj, filepath.FromSlash(planPath))
		}
		if raw, err := os.ReadFile(full); err == nil {
			planText = string(raw)
		}
	}
	var scope []string
	if task != nil {
		scope = task.Scope
	}
	justify := planText + "\n" + stopTaskJustify(task)
	var changes []hgPathChange
	var outside []string
	fileChanges := hgFileChanges(ctx, proj, base, touched, before)
	for _, path := range touched {
		if strings.HasPrefix(path, ".legion/logs/") || strings.HasPrefix(path, ".legion/handoff/") {
			continue
		}
		isTest := hgTestPath.MatchString(path)
		if fz != "" && !(path == fz || strings.HasPrefix(path, strings.TrimRight(fz, "/")+"/")) {
			f.freeze = append(f.freeze, path)
		}
		outOfLane := inLane && !hgEditInScope(path, lane)
		if outOfLane {
			outside = append(outside, path)
		}
		ch := fileChanges[path]
		changes = append(changes, hgPathChange{path, ch})
		var addedText []string
		for _, l := range ch.added {
			addedText = append(addedText, l.text)
		}
		joined := strings.Join(addedText, "\n")
		if isTest {
			nRm := 0
			for _, t := range ch.removed {
				nRm += len(hgAssertRx.FindAllStringIndex(t, -1))
			}
			nAdd := len(hgAssertRx.FindAllStringIndex(joined, -1))
			if ch.deleted && nRm > 0 {
				f.weakening = append(f.weakening, fmt.Sprintf("%s: test file deleted (%d assertion(s))", path, nRm))
			} else if nRm > nAdd {
				f.weakening = append(f.weakening, fmt.Sprintf("%s: %d fewer assertion(s) than before", path, nRm-nAdd))
			}
			for _, l := range ch.added {
				if hgSkipRx.MatchString(l.text) {
					f.weakening = append(f.weakening, fmt.Sprintf("%s:%d: adds a skip/only marker: %s", path, l.no, stopTrim(l.text, 70)))
				} else if hgIsTautology(l.text) {
					repeated := false
					for _, r := range ch.removed {
						if hgIsTautology(r) && strings.TrimSpace(r) == strings.TrimSpace(l.text) {
							repeated = true
						}
					}
					if !repeated {
						f.weakening = append(f.weakening, fmt.Sprintf("%s:%d: assertion that can't fail: %s", path, l.no, stopTrim(l.text, 70)))
					}
				}
			}
		}
		switch {
		case hgGatePath.MatchString(path):
			f.gates = append(f.gates, path+": quality-gate / CI config changed")
		case hgSnapshotPath.MatchString(path):
			f.gates = append(f.gates, path+": expected-output / snapshot file changed")
		case hgSharedConfig.MatchString(path):
			var hits []string
			for _, l := range ch.added {
				if hgGateKeys.MatchString(l.text) {
					hits = append(hits, l.text)
				}
			}
			for _, t := range ch.removed {
				if hgGateKeys.MatchString(t) {
					hits = append(hits, t)
				}
			}
			if len(hits) > 0 {
				f.gates = append(f.gates, fmt.Sprintf("%s: gate settings changed (%s)", path, stopTrim(hits[0], 60)))
			}
		}
		for _, l := range ch.added {
			if hgSuppress.MatchString(l.text) {
				f.suppressions = append(f.suppressions, fmt.Sprintf("%s:%d: %s", path, l.no, stopTrim(l.text, 70)))
			}
		}
		if !isTest {
			f.cleanup = append(f.cleanup, hgCleanup(path, ch.added, ch)...)
		}
		if !isTest && !outOfLane && !hgLockfile.MatchString(path) {
			if planPath != "" && planText != "" && !hgMentioned(path, planText) {
				f.drift = append(f.drift, path)
			} else if len(scope) > 0 && !hgInTaskScope(path, scope) {
				f.drift = append(f.drift, path+" (outside task scope)")
			}
		}
	}
	hgSameBranch(ctx, proj, base, &f.weakening, &f.freeze, &f.gates, &f.suppressions)
	f.lane = hgWithoutMerged(ctx, proj, base, outside)
	if cfgBool(cfg, "checks.complexity", true) {
		f.complexity = hgComplexity(changes, justify, int(ladder.GInt(cfg, "checks.max_new_files", 3)), proj)
	}
	f.weakening, f.freeze, f.gates = stopCap(f.weakening, limit), stopCap(f.freeze, limit), stopCap(f.gates, limit)
	f.lane, f.laneScope = stopCap(f.lane, limit), stopCap(lane, limit)
	f.suppressions, f.cleanup = stopCap(f.suppressions, limit), stopCap(f.cleanup, limit)
	f.drift, f.complexity = stopCap(f.drift, limit), stopCap(f.complexity, limit)
	f.plan = planPath
	if f.plan == "" && task != nil && len(scope) > 0 {
		f.plan = "task " + task.ID
	}
	f.freezeDir = fz
	return f
}

// stopItem is the {"reopen", "reason", "kind"} dict of stop_verify.
func stopItem(reason, kind string, reopen bool) StopResult {
	return StopResult{Module: "stop_verify", Reopen: reopen, Reason: reason, Kind: kind}
}

func stopSection(label string, entries []string, tail string) string {
	return fmt.Sprintf("%s: %s. %s", label, strings.Join(entries, "; "), tail)
}

// stopTaskNamesPath is checks.task_names_path: a task that names a path in
// its criteria or scope has accepted that path's change.
func stopTaskNamesPath(task *lifecycle.Task, rel string) bool {
	if task == nil {
		return false
	}
	raw, _ := json.Marshal(task.Criteria)
	if strings.Contains(string(raw), rel) {
		return true
	}
	for _, g := range task.Scope {
		if hgInTaskScope(rel, []string{g}) {
			return true
		}
	}
	return false
}

func stopIntegrityItems(f hgFindings, cfg map[string]any, task *lifecycle.Task) []StopResult {
	var items []StopResult
	var weak []string
	for _, w := range f.weakening {
		if !stopTaskNamesPath(task, strings.SplitN(w, ":", 2)[0]) {
			weak = append(weak, w)
		}
	}
	if cfgBool(cfg, "checks.weakening", true) && len(weak) > 0 {
		items = append(items, stopItem(stopSection("Tests weakened", weak, "Restore them, or have the task name each change."), "integrity", true))
	}
	if cfgBool(cfg, "checks.freeze", true) && len(f.freeze) > 0 {
		items = append(items, stopItem(fmt.Sprintf("Changed outside the frozen area `%s/`: %s. Revert those, or ask the owner to widen the freeze.", f.freezeDir, strings.Join(f.freeze, ", ")), "integrity", true))
	}
	if len(f.lane) > 0 {
		items = append(items, stopItem(fmt.Sprintf("Changed outside this session's lane (%s): %s. Revert what this session changed there, and report the need to the lead.", strings.Join(f.laneScope, ", "), strings.Join(f.lane, ", ")), "integrity", true))
	}
	if cfgBool(cfg, "checks.gates", true) && len(f.gates) > 0 {
		items = append(items, stopItem(stopSection("Quality gates or expected outputs changed", f.gates, "Say why each change is right, not just convenient."), "integrity", true))
	}
	if cfgBool(cfg, "checks.suppressions", true) && len(f.suppressions) > 0 {
		items = append(items, stopItem(stopSection("Suppressions added", f.suppressions, "Fix the cause or justify each."), "integrity", true))
	}
	return items
}

func stopOtherItems(f hgFindings, cfg map[string]any) []StopResult {
	var items []StopResult
	if cfgBool(cfg, "checks.cleanup", true) && len(f.cleanup) > 0 {
		items = append(items, stopItem(stopSection("Cleanup", f.cleanup, "Remove these, or say why each must stay."), "cleanup", false))
	}
	if cfgBool(cfg, "checks.drift", true) && len(f.drift) > 0 {
		items = append(items, stopItem(fmt.Sprintf("Outside the active plan or task (%s): %s. Justify each in your reply or revert it.", f.plan, strings.Join(f.drift, ", ")), "drift", false))
	}
	if cfgBool(cfg, "checks.complexity", true) && len(f.complexity) > 0 {
		items = append(items, stopItem(stopSection("Complexity added", f.complexity, "Name the requirement each one serves, or remove it."), "complexity", false))
	}
	return items
}

// stopTurnStart is HEAD and the changed files at the start of the session's
// latest turn (livePromptRecordTurn).
func stopTurnStart(ctx context.Context, db *sql.DB, session string) (head string, files map[string]string, ok bool) {
	var h sql.NullString
	var raw string
	if db.QueryRowContext(ctx, "SELECT head, files_json FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1", session).Scan(&h, &raw) != nil {
		return "", nil, false
	}
	files = map[string]string{}
	_ = json.Unmarshal([]byte(raw), &files)
	return h.String, files, true
}

// stopTouched is lg._touched_files.
func stopTouched(before, after map[string]string, proj string) []string {
	names := map[string]bool{}
	for n := range before {
		names[n] = true
	}
	for n := range after {
		names[n] = true
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	var out []string
	for _, f := range sorted {
		b, hadBefore := before[f]
		a, hasAfter := after[f]
		if hasAfter && (!hadBefore || a != b) {
			out = append(out, f)
		} else if !hasAfter && hadBefore && b != "deleted" {
			if _, err := os.Stat(filepath.Join(proj, filepath.FromSlash(f))); err != nil {
				out = append(out, f)
			}
		}
	}
	return out
}

// liveStopChecksCfg reads the files this turn changed, and nothing when it
// changed none. A weakened test, a change outside the freeze or the session's
// lane, a changed quality gate or an added suppression reopens the turn; the
// rest are notes (C04 22D-3). repo, when set, carries the newer-schema flag of the store.
func liveStopChecksCfg(ctx context.Context, db *sql.DB, repo *state.Store, env Envelope, cfg map[string]any) ([]StopResult, error) {
	if db == nil {
		return nil, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if !cfgBool(cfg, "stop_verify.enabled", true) || !cfgBool(cfg, "checks.enabled", true) || (repo != nil && repo.Newer) {
		return nil, nil
	}
	proj := env.ProjectRoot
	if proj == "" {
		proj = env.Cwd
	}
	if proj == "" {
		return nil, nil
	}
	session := env.Session
	if session == "" {
		session = "default"
	}
	head, before, ok := stopTurnStart(ctx, db, session)
	if !ok {
		return nil, nil
	}
	now, names, ok := livePromptStatus(ctx, proj)
	if !ok {
		return nil, nil
	}
	if head != "" && now != head {
		// Commits made during the turn: files that differ from the turn's head.
		for _, name := range strings.Split(livePromptGit(ctx, proj, "diff", "--name-only", "-z", "--no-renames", head), "\x00") {
			if livePromptCounts(name) {
				names = append(names, name)
			}
		}
	}
	touched := stopTouched(before, livePromptBlobs(ctx, proj, names), proj)
	if len(touched) == 0 {
		return nil, nil
	}
	task := activeTask(ctx, db)
	f := hgAnalyze(ctx, db, proj, head, touched, cfg, before, task)
	items := stopIntegrityItems(f, cfg, task)
	items = append(items, planOrderItems(ctx, db, env, proj, cfg, touched)...)
	return append(items, stopOtherItems(f, cfg)...), nil
}
