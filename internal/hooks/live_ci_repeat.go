package hooks

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Repeat-failure stop for hosted CI.
//
// After two matching hosted failures on one task, a further CI retry or
// dispatch is refused until matching local evidence or changed evidence
// exists. A failure is keyed by (target, signature) across commits: the target
// is the workflow and job, the signature is a digest of the failing check name
// plus the first error line with numbers, hashes and paths normalised.
//
// Everything is decided from the events table. Nothing here calls GitHub or any
// CI service, and nothing here removes or satisfies the approval requirement:
// the refusal is checked before the intent record is looked at, and it never
// consumes one. A start still needs the intent record whatever this returns.
//
// Event kinds (events.data_json, events.task_id is the active task, NULL when
// there is none):
//
//	ci_failure              one hosted failure: target, signature, check, run, tree, commit
//	ci_local_green          a passing local gate or check: target, tree
//	ci_host_only_explained  changed evidence: target, signature, explanation, and
//	                        optionally new_signature
const (
	ciRepeatFailureKind  = "ci_failure"
	ciRepeatLocalKind    = "ci_local_green"
	ciRepeatHostOnlyKind = "ci_host_only_explained"

	// ciRepeatLimit is the number of matching failures that stops retries.
	ciRepeatLimit = 2
)

// ciRepeatData is the data_json of the three event kinds.
type ciRepeatData struct {
	Target       string `json:"target"`
	Workflow     string `json:"workflow,omitempty"`
	Signature    string `json:"signature,omitempty"`
	NewSignature string `json:"new_signature,omitempty"`
	Check        string `json:"check,omitempty"`
	Run          string `json:"run,omitempty"`
	Tree         string `json:"tree,omitempty"`
	Commit       string `json:"commit,omitempty"`
	Explanation  string `json:"explanation,omitempty"`
}

var (
	ciRepeatANSI   = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	ciRepeatStamp  = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?Z?`)
	ciRepeatPath   = regexp.MustCompile(`(?:[A-Za-z]:)?[\\/]?(?:[\w.@~+-]+[\\/])+[\w.@~+-]*`)
	ciRepeatFile   = regexp.MustCompile(`\b[\w.-]+\.(?:go|rs|py|js|jsx|ts|tsx|json|ya?ml|toml|sh|md|c|h|cc|cpp|cs|java|rb)\b`)
	ciRepeatHash   = regexp.MustCompile(`\b[0-9a-fA-F]{7,64}\b`)
	ciRepeatNumber = regexp.MustCompile(`\d+`)
	ciRepeatSpace  = regexp.MustCompile(`\s+`)
	ciRepeatErrRE  = regexp.MustCompile(`(?i)\b(?:error|errors|fail|failed|failure|panic|fatal|exception|assertion)\b`)

	ciRepeatRerunRE    = regexp.MustCompile(`\bgh\s+run\s+rerun\s+(\d+)`)
	ciRepeatWorkflowRE = regexp.MustCompile(`\bgh\s+workflow\s+run\s+([^\s;&|]+)`)

	ciRepeatLGCIRE   = regexp.MustCompile(`^(?:\S*[\\/])?(?:lg-ci(?:\.exe)?|legion(?:\.exe)?\s+ci)(?:\s|$)`)
	ciRepeatRunLine  = regexp.MustCompile(`(?m)^(?:lg-ci|legion ci): run (\S+): \d+ failed job/step\(s\)\s*$`)
	ciRepeatJobHead  = regexp.MustCompile(`(?m)^## j\d+ \[[^\]]*\] (.+)$`)
	ciRepeatLogField = regexp.MustCompile(`^(?:log|failing): `)
)

// ciRepeatNormalise removes what differs between two runs of the same failure:
// colour codes, timestamps, paths, file names, hashes and numbers, then
// collapses whitespace and lower-cases.
func ciRepeatNormalise(s string) string {
	s = ciRepeatANSI.ReplaceAllString(s, "")
	s = ciRepeatStamp.ReplaceAllString(s, "<ts>")
	s = ciRepeatPath.ReplaceAllString(s, "<path>")
	s = ciRepeatFile.ReplaceAllString(s, "<path>")
	s = ciRepeatHash.ReplaceAllString(s, "<hash>")
	s = ciRepeatNumber.ReplaceAllString(s, "<n>")
	s = ciRepeatSpace.ReplaceAllString(strings.TrimSpace(s), " ")
	return strings.ToLower(s)
}

// ciRepeatFirstError is the first line of a log that names an error, or the
// first non-empty line when none does.
func ciRepeatFirstError(log string) string {
	first := ""
	for _, raw := range strings.Split(log, "\n") {
		line := strings.TrimSpace(ciRepeatANSI.ReplaceAllString(raw, ""))
		if line == "" {
			continue
		}
		if first == "" {
			first = line
		}
		if ciRepeatErrRE.MatchString(line) {
			return line
		}
	}
	return first
}

// ciRepeatSignature is the digest of the failing check name and the normalised
// first error line. The check name keeps its digits: a matrix job for another
// version is another check.
func ciRepeatSignature(check, log string) string {
	line := []rune(ciRepeatNormalise(ciRepeatFirstError(log)))
	if len(line) > 300 {
		line = line[:300]
	}
	name := strings.ToLower(ciRepeatSpace.ReplaceAllString(strings.TrimSpace(check), " "))
	sum := sha256.Sum256([]byte(name + "\x00" + string(line)))
	return hex.EncodeToString(sum[:])[:16]
}

// ciRepeatRecord writes one ci_failure, ci_local_green or ci_host_only_explained
// event for the task ("" records it without a task).
func ciRepeatRecord(ctx context.Context, db *sql.DB, kind, taskID, session, host string, d ciRepeatData) error {
	if ctx == nil {
		ctx = context.Background()
	}
	switch kind {
	case ciRepeatFailureKind:
		if d.Target == "" || d.Signature == "" {
			return errors.New("a CI failure record needs a target and a signature")
		}
	case ciRepeatLocalKind:
		if d.Target == "" || d.Tree == "" {
			return errors.New("local evidence needs a target and the tree it passed on")
		}
	case ciRepeatHostOnlyKind:
		if d.Target == "" || d.Signature == "" || strings.TrimSpace(d.Explanation) == "" {
			return errors.New("changed evidence needs a target, a signature and a written explanation")
		}
	default:
		return fmt.Errorf("unknown CI event kind %q", kind)
	}
	payload, err := json.Marshal(d)
	if err != nil {
		return err
	}
	var task any
	if taskID != "" {
		task = taskID
	}
	_, err = db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, ?, ?, ?, ?, ?)", time.Now().Unix(), kind, session, host, task, string(payload))
	return err
}

type ciRepeatEvent struct {
	id   int64
	kind string
	d    ciRepeatData
}

type ciRepeatGroup struct {
	target    string
	workflow  string
	signature string
	runs      []string
	seen      map[string]bool
	lastID    int64
	lastTree  string
}

// ciRepeatHints reads which run or workflow a CI command names.
func ciRepeatHints(command string) (run, workflow string) {
	if m := ciRepeatRerunRE.FindStringSubmatch(command); m != nil {
		run = m[1]
	}
	if m := ciRepeatWorkflowRE.FindStringSubmatch(command); m != nil {
		workflow = m[1]
	}
	return run, workflow
}

// ciRepeatWorkflowName reduces a workflow file or name to a comparable word.
func ciRepeatWorkflowName(s string) string {
	s = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "\\", "/")))
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	return strings.TrimSuffix(strings.TrimSuffix(s, ".yml"), ".yaml")
}

// ciRepeatFilter narrows the failure groups to the ones the command retries. A
// command that names a run or a workflow no record matches cannot be mapped to
// a target, so every group stays in play: the stop is never narrowed by a
// guess.
func ciRepeatFilter(groups map[string]*ciRepeatGroup, order []string, runHint, workflowHint string) []string {
	var hit []string
	if runHint != "" {
		for _, key := range order {
			if groups[key].seen[runHint] {
				hit = append(hit, key)
			}
		}
	} else if workflowHint != "" {
		want := ciRepeatWorkflowName(workflowHint)
		for _, key := range order {
			if name := ciRepeatWorkflowName(groups[key].workflow); name != "" && name == want {
				hit = append(hit, key)
			}
		}
	}
	if len(hit) > 0 {
		return hit
	}
	return order
}

// ciRepeatUnlocked reports whether evidence recorded after the group's latest
// failure lifts the stop:
//   - matching local evidence: a ci_local_green for the target on the current tree;
//   - changed evidence: a ci_host_only_explained for the target and signature with
//     a written explanation, and either a tree that differs from the one the
//     group last failed on or a different signature.
func ciRepeatUnlocked(g *ciRepeatGroup, unlocks []ciRepeatEvent, tree string) bool {
	for _, u := range unlocks {
		if u.id <= g.lastID || u.d.Target != g.target {
			continue
		}
		switch u.kind {
		case ciRepeatLocalKind:
			if tree != "" && u.d.Tree == tree {
				return true
			}
		case ciRepeatHostOnlyKind:
			if u.d.Signature != g.signature || strings.TrimSpace(u.d.Explanation) == "" {
				continue
			}
			changedTree := tree != "" && g.lastTree != "" && tree != g.lastTree
			changedSignature := u.d.NewSignature != "" && u.d.NewSignature != g.signature
			if changedTree || changedSignature {
				return true
			}
		}
	}
	return false
}

// ciRepeatReason returns the refusal text for a CI retry or dispatch, or ""
// when it may go on. It only reads recorded events. tree is the current tree.
func ciRepeatReason(ctx context.Context, db *sql.DB, taskID, tree, command string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	rows, err := db.QueryContext(ctx, "SELECT id, kind, data_json FROM events WHERE kind IN (?, ?, ?) AND COALESCE(task_id, '') = ? ORDER BY id", ciRepeatFailureKind, ciRepeatLocalKind, ciRepeatHostOnlyKind, taskID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	groups := map[string]*ciRepeatGroup{}
	var order []string
	var unlocks []ciRepeatEvent
	for rows.Next() {
		var id int64
		var kind, raw string
		if err := rows.Scan(&id, &kind, &raw); err != nil {
			return "", err
		}
		var d ciRepeatData
		if json.Unmarshal([]byte(raw), &d) != nil || d.Target == "" {
			continue
		}
		if kind != ciRepeatFailureKind {
			unlocks = append(unlocks, ciRepeatEvent{id: id, kind: kind, d: d})
			continue
		}
		if d.Signature == "" {
			continue
		}
		key := d.Target + "\x00" + d.Signature
		g := groups[key]
		if g == nil {
			g = &ciRepeatGroup{target: d.Target, signature: d.Signature, seen: map[string]bool{}}
			groups[key] = g
			order = append(order, key)
		}
		// One failed run counts once however many times it was recorded.
		run := d.Run
		if run == "" {
			run = fmt.Sprintf("event-%d", id)
		}
		if !g.seen[run] {
			g.seen[run] = true
			g.runs = append(g.runs, run)
		}
		if d.Workflow != "" {
			g.workflow = d.Workflow
		}
		g.lastID = id
		g.lastTree = d.Tree
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	runHint, workflowHint := ciRepeatHints(command)
	var blocked []string
	for _, key := range ciRepeatFilter(groups, order, runHint, workflowHint) {
		g := groups[key]
		if len(g.runs) < ciRepeatLimit || ciRepeatUnlocked(g, unlocks, tree) {
			continue
		}
		blocked = append(blocked, key)
	}
	if len(blocked) == 0 {
		return "", nil
	}
	sort.Strings(blocked)
	g := groups[blocked[0]]
	more := ""
	if len(blocked) > 1 {
		more = fmt.Sprintf(" (%d more target/signature pairs are stopped too)", len(blocked)-1)
	}
	return fmt.Sprintf("CI is stopped for this task: target %q failed %d times on the host with the same signature %s (runs %s)%s, and no evidence has been recorded since the last one. "+
		"It unlocks with either (1) matching local evidence: a passing local gate or check for target %q on the current tree, recorded as a %s event after that failure; "+
		"or (2) changed evidence: a %s event for this target and signature with a written explanation of why only the host fails, together with a changed tree or a different signature. "+
		"Starting CI still needs its intent record and Adrian's approval; this stop does not replace them.",
		g.target, len(g.runs), g.signature, strings.Join(g.runs, ", "), more, g.target, ciRepeatLocalKind, ciRepeatHostOnlyKind), nil
}

// ciRepeatTaskID is the active task's id, or "" when none is active.
func ciRepeatTaskID(ctx context.Context, db *sql.DB) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, "SELECT id FROM tasks WHERE active = 1 LIMIT 1").Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

type ciRepeatParsed struct{ run, check, target, signature string }

// ciRepeatParseOutput reads the failed jobs out of legion ci's output: its
// "legion ci: run ID: N failed job/step(s)" line (lg-ci: in an earlier release)
// and one "## jN [..] job / step" block per failed job.
func ciRepeatParseOutput(text string) []ciRepeatParsed {
	runMatch := ciRepeatRunLine.FindStringSubmatch(text)
	if runMatch == nil {
		return nil
	}
	heads := ciRepeatJobHead.FindAllStringSubmatchIndex(text, -1)
	var out []ciRepeatParsed
	for i, h := range heads {
		check := strings.TrimSpace(text[h[2]:h[3]])
		end := len(text)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		var body []string
		for _, line := range strings.Split(text[h[1]:end], "\n") {
			if !ciRepeatLogField.MatchString(strings.TrimSpace(line)) {
				body = append(body, line)
			}
		}
		target := check
		if cut := strings.Index(check, " / "); cut > 0 {
			target = strings.TrimSpace(check[:cut])
		}
		out = append(out, ciRepeatParsed{run: runMatch[1], check: check, target: target, signature: ciRepeatSignature(check, strings.Join(body, "\n"))})
	}
	return out
}

// ciRepeatToolText is the text a shell tool printed, as liveRunResult reads it.
func ciRepeatToolText(env Envelope) string {
	text := ""
	if env.Tool.Output != nil {
		text = *env.Tool.Output
	}
	if env.Tool.OutputObj != nil {
		var obj map[string]any
		if json.Unmarshal(env.Tool.OutputObj, &obj) == nil {
			if s, ok := obj["stdout"].(string); ok {
				text += "\n" + s
			}
			if s, ok := obj["stderr"].(string); ok {
				text += "\n" + s
			}
		}
	}
	return text
}

// liveCIRecordFailures records a ci_failure event for each failed job that an
// legion ci (lg-ci before 1.0.10) run printed. Any other command records nothing.
func liveCIRecordFailures(ctx context.Context, db *sql.DB, env Envelope) error {
	if db == nil || env.Tool == nil || env.Tool.Kind != "shell" || env.Tool.Command == nil {
		return nil
	}
	command := strings.ReplaceAll(*env.Tool.Command, "\r", "")
	isLGCI := false
	for _, e := range ParseShellEntries(command) {
		if ciRepeatLGCIRE.MatchString(strings.TrimSpace(e.Text)) {
			isLGCI = true
			break
		}
	}
	if !isLGCI {
		return nil
	}
	failures := ciRepeatParseOutput(ciRepeatToolText(env))
	if len(failures) == 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	// An unreadable repository identity still records the failure, with no tree.
	identity, err := readLiveRunIdentity(ctx, env.ProjectRoot)
	if err != nil {
		identity = liveRunIdentity{}
	}
	taskID, err := ciRepeatTaskID(ctx, db)
	if err != nil {
		return err
	}
	for _, f := range failures {
		d := ciRepeatData{Target: f.target, Signature: f.signature, Check: f.check, Run: f.run, Tree: identity.tree, Commit: identity.commit}
		if err := ciRepeatRecord(ctx, db, ciRepeatFailureKind, taskID, env.Session, env.Host, d); err != nil {
			return err
		}
	}
	return nil
}
