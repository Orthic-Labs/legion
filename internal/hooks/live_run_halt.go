package hooks

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

type hgSubmitPattern struct{ match, kind string }

var hgSubmitBuiltin = []hgSubmitPattern{
	{`\bgate\s+build\b[^\n]*?--to[ =]package\b`, "gate:package"},
	{`\bgate\s+build\b`, "gate:build"},
	{`\bgate\s+ci\b`, "gate:ci"},
	{`\bgate\s+remote\b`, "gate:remote"},
	{`\brustright\s+cargo\s+([\w-]+)`, "cargo:${1}"},
	{`\brustright\s+adapter\s+([\w-]+)`, "adapter:${1}"},
	{`\brun-batch\.sh\s+([\w-]+)`, "batch:${1}"},
	{`\bgh\s+(?:workflow\s+run|run\s+rerun)\b`, "ci"},
}

var hgSubmitGroupRef = regexp.MustCompile(`\\(\d)`)

// hgSubmission ports checks.submission_kind: the kind and place of the first
// command that is a real submission (the gate past Class A, rustright, a
// batch script, a CI run, or a configured run_halt.submit pattern). A raw
// build or test command is not a submission and returns "" and -1.
func hgSubmission(command string, cfg map[string]any, entries []ShellEntry) (string, int) {
	text := strings.TrimSpace(command)
	if r0 := strings.TrimSpace(cfgString(cfg, "ladder.R0.cmd")); r0 != "" && text == r0 {
		return "", -1
	}
	patterns := append([]hgSubmitPattern{}, hgSubmitBuiltin...)
	for _, item := range cfgList(cfg, "run_halt.submit") {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		match, okMatch := row["match"].(string)
		kind, okKind := row["kind"].(string)
		if okMatch && okKind {
			patterns = append(patterns, hgSubmitPattern{match, hgSubmitGroupRef.ReplaceAllStringFunc(strings.ReplaceAll(kind, "$", "$$"), func(m string) string { return "${" + m[1:] + "}" })})
		}
	}
	for i, e := range entries {
		if hgClassARx.MatchString(e.Text) {
			continue
		}
		for _, p := range patterns {
			rx, err := regexp.Compile(p.match)
			if err != nil {
				continue
			}
			loc := rx.FindStringSubmatchIndex(e.Text)
			if loc == nil || loc[0] != 0 {
				continue
			}
			return string(rx.ExpandString(nil, p.kind, e.Text, loc)), i
		}
	}
	return "", -1
}

// liveRunHalt runs liveRunHaltCfg with the default configuration.
func liveRunHalt(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	return liveRunHaltCfg(ctx, db, env, DefaultHookConfig())
}

// liveRunHaltCfg records or refuses a real run request against the caller-owned
// repository database. It never claims verification: a missing DB, malformed
// state, or absent intent is an explicit denial.
func liveRunHaltCfg(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (HookResult, error) {
	if env.Event == "post_tool" {
		if err := liveCIRecordFailures(ctx, db, env); err != nil {
			return HookResult{}, err
		}
		return liveRunResult(ctx, db, env)
	}
	if env.Tool == nil || env.Tool.Kind != "shell" || env.Tool.Command == nil {
		return HookResult{}, nil
	}
	if cfg == nil {
		cfg = DefaultHookConfig()
	}
	command := strings.TrimSpace(*env.Tool.Command)
	if command == "" {
		return HookResult{}, nil
	}
	entries := ParseShellEntries(strings.ReplaceAll(command, "\r", ""))
	kind, at := hgSubmission(command, cfg, entries)
	if kind == "" {
		return HookResult{}, nil
	}
	deny := func(reason string) (HookResult, error) {
		if db == nil {
			return HookResult{Decision: "deny", Reason: "[legion rule] The run record could not be opened, so this submission cannot be recorded. Try again.", Code: "run_halt"}, nil
		}
		if err := liveRunHaltEvent(ctx, db, env, reason); err != nil {
			return HookResult{Decision: "deny", Reason: "[legion rule] The run record failed, so this submission cannot be recorded. Try again.", Code: "run_halt"}, err
		}
		return HookResult{Decision: "deny", Reason: "[legion rule] " + reason, Code: "run_halt"}, nil
	}
	if db == nil {
		return deny("The run record could not be opened, so this submission cannot be recorded. Try again.")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	project := liveRunProject(ctx, env, entries, at)
	identity, err := readLiveRunIdentity(ctx, project)
	target, targeted := liveCITarget(kind, entries)
	if targeted {
		err = nil
	}
	if err != nil {
		return deny("The repository identity could not be read. Try again.")
	}
	projectTree := identity.tree
	runDB, closeRun := liveRunStore(ctx, db, env, project, identity)
	defer closeRun()
	if targeted {
		identity = liveRunIdentity{repoKey: target.repoKey, commit: target.sha}
	}
	if kind == "ci" {
		// Two matching hosted failures stop further CI retries until evidence
		// exists. This only adds a refusal: the intent record below is still
		// required and is not consumed by it.
		taskID, err := ciRepeatTaskID(ctx, db)
		if err != nil {
			return deny("The active task could not be read. Try again.")
		}
		stop, err := ciRepeatReason(ctx, db, taskID, projectTree, command)
		if err != nil {
			return deny("The CI failure record could not be read. Try again.")
		}
		if stop != "" {
			return deny(stop)
		}
	}
	if runDB == nil {
		return deny("The run record of the repository this command runs in could not be opened. Try again.")
	}
	db = runDB
	var failedID int64
	var outcome sql.NullString
	err = db.QueryRowContext(ctx, "SELECT id, outcome FROM runs WHERE repo_key = ? AND kind = ? AND status IN ('succeeded','failed','refused') ORDER BY id DESC LIMIT 1", identity.repoKey, kind).Scan(&failedID, &outcome)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return deny("The run record could not be read. Try again.")
	}
	if err == nil && outcome.Valid && (outcome.String == "code-failure" || outcome.String == "infrastructure" || outcome.String == "refused") {
		var accepted int
		checkErr := db.QueryRowContext(ctx, "SELECT 1 FROM run_records WHERE type = 'after_failure' AND status IN ('accepted','consumed') AND repo_key = ? AND kind = ? AND run_id = ? LIMIT 1", identity.repoKey, kind, failedID).Scan(&accepted)
		if errors.Is(checkErr, sql.ErrNoRows) {
			return deny(fmt.Sprintf("The last %s run failed (run %d) and no accepted after-failure record exists for it.", kind, failedID))
		}
		if checkErr != nil {
			return deny("The after-failure record could not be read. Try again.")
		}
	}
	var intentID int64
	err = db.QueryRowContext(ctx, "SELECT id FROM run_records WHERE type = 'intent' AND status = 'open' AND repo_key = ? AND kind = ? AND commit_sha = ? AND purpose IS NOT NULL ORDER BY id LIMIT 1", identity.repoKey, kind, identity.commit).Scan(&intentID)
	if errors.Is(err, sql.ErrNoRows) {
		return deny(fmt.Sprintf("A %s request needs an intent record for this commit with a purpose. Record it with legion task intent; the request then consumes it.", kind))
	}
	if err != nil {
		return deny("The intent record could not be read. Try again.")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return deny("The run intent could not be opened. Try again.")
	}
	defer tx.Rollback()
	commandDigest := sha256.Sum256([]byte(command + "\x00" + identity.commit))
	requestDigest := hex.EncodeToString(commandDigest[:])
	dedupeKey := requestDigest
	var runTree any = identity.tree
	if targeted {
		dedupeKey, runTree = target.dedupeKey, nil
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO runs (repo_key, kind, dedupe_key, commit_sha, tree, status, request_digest, source, session, submitted_at) VALUES (?, ?, ?, ?, ?, 'submitted', ?, 'submission', ?, ?)", identity.repoKey, kind, dedupeKey, identity.commit, runTree, requestDigest, env.Session, time.Now().Unix()); err != nil {
		_ = tx.Rollback()
		return deny("The run record could not be written. Try again.")
	}
	updated, err := tx.ExecContext(ctx, "UPDATE run_records SET status = 'consumed', resolved_at = ? WHERE id = ? AND status = 'open'", time.Now().Unix(), intentID)
	if err != nil {
		_ = tx.Rollback()
		return deny("The run intent could not be consumed. Try again.")
	}
	rows, err := updated.RowsAffected()
	if err != nil || rows != 1 {
		_ = tx.Rollback()
		return deny("The run intent changed before it could be consumed. Try again.")
	}
	if err = tx.Commit(); err != nil {
		return deny("The run record could not be committed. Try again.")
	}
	return HookResult{}, nil
}

type liveRunIdentity struct{ repoKey, commit, tree string }

// hgGateFolder is the folder a gate command names, or "". Like the gate, it takes
// the first argument that is neither an option nor an option's value.
func hgGateFolder(e ShellEntry) string {
	if strings.TrimSuffix(e.Exe, ".exe") != "gate" || len(e.Argv) < 2 {
		return ""
	}
	for i := 1; i < len(e.Argv); i++ {
		switch a := e.Argv[i]; a {
		case "--commit", "--workspace", "--to", "--timeout":
			i++
		default:
			if !strings.HasPrefix(a, "--") {
				return a
			}
		}
	}
	return ""
}

// liveRunProject is the checkout the run request at entries[at] acts on: the one
// holding the directory that command runs in after the cds before it, or the
// folder it gives the gate. So a request for a linked worktree is judged on that
// worktree's commit, not the session's own. With at < 0, only leading cds count.
func liveRunProject(ctx context.Context, env Envelope, entries []ShellEntry, at int) string {
	cwd := env.Cwd
	if cwd == "" {
		cwd = env.ProjectRoot
	}
	for i, e := range entries {
		if e.Exe == "cd" && len(e.Argv) == 1 {
			cwd = hgJoinDir(cwd, e.Argv[0])
		} else if at < 0 {
			break
		} else if i == at {
			cwd = hgJoinDir(cwd, hgGateFolder(e))
			break
		}
	}
	if cwd == "" || env.ProjectRoot == "" || hgSameDir(cwd, env.ProjectRoot) {
		return env.ProjectRoot
	}
	if t := hgCheckoutOf(ctx, cwd); t.proj != "" {
		return t.proj
	}
	return env.ProjectRoot
}

// liveRunStore is the store that holds the run records of the checkout a
// request acts on: the session's own, or, for a checkout of another repository,
// that repository's, where `legion task intent` run there writes. Nil means that
// store could not be opened. The caller calls the returned function when done.
func liveRunStore(ctx context.Context, db *sql.DB, env Envelope, project string, identity liveRunIdentity) (*sql.DB, func()) {
	if hgTargetOpener == nil || project == env.ProjectRoot {
		return db, func() {}
	}
	if own, err := readLiveRunIdentity(ctx, env.ProjectRoot); err == nil && own.repoKey == identity.repoKey {
		return db, func() {}
	}
	other, _, closeFn := hgTargetOpener(ctx, project)
	return other, closeFn
}

func readLiveRunIdentity(ctx context.Context, project string) (liveRunIdentity, error) {
	if project == "" {
		return liveRunIdentity{}, errors.New("missing project")
	}
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = project
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	commit, err := git("rev-parse", "HEAD")
	if err != nil || commit == "" {
		return liveRunIdentity{}, errors.New("missing commit")
	}
	tree, err := git("rev-parse", "HEAD^{tree}")
	if err != nil {
		return liveRunIdentity{}, err
	}
	// Git resolves links in this path, so a checkout opened through one has the
	// key its worktrees and `legion task intent` use.
	repoKey, err := state.RepoKey(state.HostPlatform(), state.GitCommonDir(project))
	if err != nil {
		return liveRunIdentity{}, err
	}
	return liveRunIdentity{repoKey: repoKey, commit: commit, tree: tree}, nil
}

func liveRunResult(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	if env.Tool == nil || env.Tool.Kind != "shell" || env.Tool.Command == nil || db == nil {
		return HookResult{}, nil
	}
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
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "rustright-result ") {
			continue
		}
		var obj map[string]json.RawMessage
		if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "rustright-result "))), &obj) != nil {
			continue
		}
		entries := ParseShellEntries(strings.ReplaceAll(*env.Tool.Command, "\r", ""))
		_, at := hgSubmission(*env.Tool.Command, DefaultHookConfig(), entries)
		project := liveRunProject(ctx, env, entries, at)
		identity, err := readLiveRunIdentity(ctx, project)
		if err != nil {
			return HookResult{}, err
		}
		var requestID string
		if raw, ok := obj["requestId"]; !ok || json.Unmarshal(raw, &requestID) != nil || requestID == "" {
			return HookResult{}, nil
		}
		runDB, closeRun := liveRunStore(ctx, db, env, project, identity)
		defer closeRun()
		if runDB == nil {
			return HookResult{}, errors.New("hooks: the run record of the command's repository could not be opened")
		}
		db = runDB
		command := strings.TrimSpace(*env.Tool.Command)
		digest := sha256.Sum256([]byte(command + "\x00" + identity.commit))
		requestDigest := hex.EncodeToString(digest[:])
		rows, err := db.QueryContext(ctx, "SELECT id, job_id FROM runs WHERE repo_key = ? AND session = ? AND commit_sha = ? AND tree = ? AND request_digest = ? AND status = 'submitted' AND (job_id = ? OR job_id IS NULL)", identity.repoKey, env.Session, identity.commit, identity.tree, requestDigest, requestID)
		if err != nil {
			return HookResult{}, err
		}
		var id int64
		var jobID sql.NullString
		matches := 0
		for rows.Next() {
			matches++
			if matches == 1 {
				if err := rows.Scan(&id, &jobID); err != nil {
					rows.Close()
					return HookResult{}, err
				}
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return HookResult{}, err
		}
		rows.Close()
		if matches != 1 {
			return HookResult{}, nil
		}
		status, outcome := "succeeded", "pass"
		exit, validExit := liveRunExit(obj["exit"])
		_, refused := obj["code"]
		if !validExit && !refused {
			return HookResult{}, nil
		}
		if refused {
			status, outcome = "refused", "refused"
			if !validExit {
				exit = 125
			}
		} else if exit != 0 {
			status, outcome = "failed", "code-failure"
		}
		_, err = db.ExecContext(ctx, "UPDATE runs SET status = ?, outcome = ?, exit_code = ?, job_id = COALESCE(job_id, ?), source = 'result-line', result_at = ? WHERE id = ? AND status = 'submitted'", status, outcome, exit, requestID, time.Now().Unix(), id)
		return HookResult{}, err
	}
	return HookResult{}, nil
}

func liveRunExit(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 || raw[0] == '"' || string(raw) == "null" {
		return 0, false
	}
	var number json.Number
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&number); err != nil {
		return 0, false
	}
	value, err := strconv.ParseInt(string(number), 10, 64)
	return value, err == nil
}

func liveRunHaltEvent(ctx context.Context, db *sql.DB, env Envelope, reason string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	_, err := db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, 'run_halt_deny', ?, ?, NULL, ?)", time.Now().Unix(), env.Session, env.Host, fmt.Sprintf(`{"reason":%q}`, reason))
	return err
}
