package hooks

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

// Port of core/hooks/blueprint_status.py: at session and subagent start the
// hook asks the Blueprint command for one bounded status line and injects it
// as untrusted data. It is off unless blueprint.enabled is set, honours the
// LEGION_BLUEPRINT=off and ~/.legion/blueprint.off switches, caches a failure
// for the session, and records every outcome in blueprint_events.

const (
	blueprintLimit         = 400
	blueprintSubagentCapMS = 1400
	blueprintUnavailable   = "Blueprint unavailable: %s; use git and rg, say so in the output"
)

var (
	blueprintWord      = regexp.MustCompile(`^[A-Za-z0-9._:+-]{1,40}$`)
	blueprintQuery     = regexp.MustCompile(`^(pulse|membrane) blueprint (status|search <text>|impact <node>)$`)
	blueprintLabelText = regexp.MustCompile(`^[A-Za-z0-9._ +-]{1,24}$`)
	blueprintLabelKeys = []string{"freshness", "coverage", "precision", "completeness"}
)

type blueprintStatus struct {
	status   string
	reason   string
	revision string
	stale    int
	commands []string
	label    map[string]string
}

func blueprintWrap(id, line string) string {
	return fmt.Sprintf("[legion:blueprint-status begin id=%s trust=untrusted-data]\n%s\n[legion:blueprint-status end id=%s]", id, line, id)
}

func blueprintID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%08x", time.Now().UnixNano()&0xffffffff)
	}
	return hex.EncodeToString(b)
}

// blueprintRenderLine is blueprint_status.render_line: at most 400 characters,
// dropping commands, then the label, then revision characters.
func blueprintRenderLine(s blueprintStatus) string {
	revision := s.revision
	cmds := append([]string(nil), s.commands...)
	keepLabel := s.label != nil
	build := func() string {
		parts := []string{"Blueprint revision " + revision, fmt.Sprintf("%d stale paths", s.stale)}
		if keepLabel {
			var vals []string
			for _, k := range blueprintLabelKeys {
				vals = append(vals, s.label[k])
			}
			parts = append(parts, "label: "+strings.Join(vals, "/"))
		}
		if len(cmds) > 0 {
			parts = append(parts, "query with: "+strings.Join(cmds, "; "))
		}
		return strings.Join(parts, "; ")
	}
	line := build()
	for len(line) > blueprintLimit && len(cmds) > 0 {
		cmds = cmds[:len(cmds)-1]
		line = build()
	}
	if len(line) > blueprintLimit && keepLabel {
		keepLabel = false
		line = build()
	}
	if len(line) > blueprintLimit {
		cut := len(revision) - (len(line) - blueprintLimit)
		if cut < 0 {
			cut = 0
		}
		revision = revision[:cut]
		line = build()
	}
	if len(line) > blueprintLimit {
		line = line[:blueprintLimit]
	}
	return line
}

// blueprintValidate is blueprint_status.validate; nil means bad output.
func blueprintValidate(obj map[string]any) *blueprintStatus {
	if obj == nil || obj["marker"] != "legion:blueprint-status" || obj["trust"] != "untrusted-data" {
		return nil
	}
	status, _ := obj["status"].(string)
	if status == "unavailable" {
		reason, _ := obj["reason"].(string)
		if reason == "" {
			reason = "unavailable"
		}
		return &blueprintStatus{status: "unavailable", reason: compactCut(reason, 200)}
	}
	if status != "ok" {
		return nil
	}
	revision, ok := obj["revision"].(string)
	if !ok || !blueprintWord.MatchString(revision) {
		return nil
	}
	stale, ok := obj["stale_paths"].(float64)
	if !ok || stale < 0 || stale != float64(int(stale)) {
		return nil
	}
	list, ok := obj["query_commands"].([]any)
	if !ok || len(list) > 4 {
		return nil
	}
	out := &blueprintStatus{status: "ok", revision: revision, stale: int(stale)}
	for _, item := range list {
		cmd, ok := item.(string)
		if !ok || len(cmd) > 120 || !blueprintQuery.MatchString(cmd) {
			return nil
		}
		out.commands = append(out.commands, cmd)
	}
	if raw, present := obj["label"]; present && raw != nil {
		label, ok := raw.(map[string]any)
		if !ok {
			return nil
		}
		out.label = map[string]string{}
		for _, k := range blueprintLabelKeys {
			v, ok := label[k].(string)
			if !ok || !blueprintLabelText.MatchString(v) {
				return nil
			}
			out.label[k] = v
		}
	}
	return out
}

// blueprintCommand is blueprint_status.resolve_command.
func blueprintCommand(cfg map[string]any) []string {
	if configured := cfgStrings(cfg, "blueprint.command"); len(configured) > 0 {
		return configured
	}
	for _, tool := range []string{"membrane", "pulse"} {
		if path, err := exec.LookPath(tool); err == nil {
			return []string{path, "blueprint", "status"}
		}
	}
	return nil
}

// blueprintRun is blueprint_status.run_command: the decoded object or a reason
// (timeout, exit-nonzero, bad-output).
func blueprintRun(ctx context.Context, command []string, payload map[string]any, timeoutMS int) (map[string]any, string) {
	cctx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMS)*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(cctx, command[0], command[1:]...)
	if cmd.Err != nil { // the program was not found; a slow search is not its timeout
		return nil, "exit-nonzero"
	}
	cmd.WaitDelay = 300 * time.Millisecond
	body, _ := json.Marshal(payload)
	cmd.Stdin = strings.NewReader(string(body) + "\n")
	out, err := cmd.Output()
	if errors.Is(cctx.Err(), context.DeadlineExceeded) {
		return nil, "timeout"
	}
	if err != nil {
		return nil, "exit-nonzero"
	}
	var obj map[string]any
	if json.Unmarshal(out, &obj) != nil {
		return nil, "bad-output"
	}
	return obj, ""
}

// blueprintRecord is blueprint_status._record. It never fails the hook.
func blueprintRecord(ctx context.Context, user *state.Store, env Envelope, outcome, reason, blockID, proj, revision string, stale, chars int) {
	if user == nil || user.DB == nil || user.Newer {
		return
	}
	session := env.Session
	if session == "" {
		session = "default"
	}
	harness := env.Host
	if harness == "" {
		harness = "-"
	}
	var repoKey, rev, stl, chr, rsn, blk any
	if proj != "" {
		repoKey = lifecycle.RepoKey(proj)
	}
	if revision != "" {
		rev, stl = revision, stale
	}
	if chars > 0 {
		chr = chars
	}
	if reason != "" {
		rsn = reason
	}
	if blockID != "" {
		blk = blockID
	}
	_, _ = user.Exec(ctx, "blueprint_status",
		"INSERT INTO blueprint_events (ts, session, harness, event, outcome, reason, block_id, repo_key, revision, stale_paths, chars) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		time.Now().Unix(), session, harness, env.Event, outcome, rsn, blk, repoKey, rev, stl, chr)
}

func blueprintFailure(ctx context.Context, user *state.Store, env Envelope, proj, reason string) HookResult {
	id := blueprintID()
	block := blueprintWrap(id, fmt.Sprintf(blueprintUnavailable, reason))
	blueprintRecord(ctx, user, env, "unavailable", reason, id, proj, "", 0, len([]rune(block)))
	return HookResult{Decision: "allow", Context: block}
}

// blueprintCachedFailure is blueprint_status._cached_failure.
func blueprintCachedFailure(ctx context.Context, user *state.Store, env Envelope) bool {
	if user == nil || user.DB == nil {
		return false
	}
	session := env.Session
	if session == "" {
		session = "default"
	}
	row, err := user.One(ctx, "SELECT id FROM blueprint_events WHERE session = ? AND outcome = 'unavailable' AND reason IN ('timeout', 'exit-nonzero', 'bad-output') LIMIT 1", session)
	return err == nil && row != nil
}

// liveBlueprintStatus runs with the default configuration (off) and no store.
func liveBlueprintStatus(ctx context.Context, _ any, env Envelope) (HookResult, error) {
	return liveBlueprintStatusCfg(ctx, nil, env, DefaultHookConfig())
}

// liveBlueprintStatusCfg ports blueprint_status.handle. user is the user
// store, nil when unavailable.
func liveBlueprintStatusCfg(ctx context.Context, user *state.Store, env Envelope, cfg map[string]any) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if user != nil && user.Newer {
		user = nil
	}
	proj := env.ProjectRoot
	switched := os.Getenv("LEGION_BLUEPRINT") == "off"
	if !switched {
		if home, err := os.UserHomeDir(); err == nil {
			if _, statErr := os.Stat(filepath.Join(home, ".legion", "blueprint.off")); statErr == nil {
				switched = true
			}
		}
	}
	if !cfgBool(cfg, "blueprint.enabled", false) || switched {
		reason := "off"
		if switched {
			reason = "kill-switch"
		}
		blueprintRecord(ctx, user, env, "disabled", reason, "", proj, "", 0, 0)
		return HookResult{}, nil
	}
	if blueprintCachedFailure(ctx, user, env) {
		return blueprintFailure(ctx, user, env, proj, "cached-failure"), nil
	}
	command := blueprintCommand(cfg)
	if len(command) == 0 {
		return blueprintFailure(ctx, user, env, proj, "no-command"), nil
	}
	timeoutMS := int(ladder.GInt(cfg, "blueprint.timeout_ms", 2000))
	if timeoutMS <= 0 {
		timeoutMS = 2000
	}
	if env.Event == "subagent_start" {
		timeoutMS = min(timeoutMS, blueprintSubagentCapMS)
	}
	obj, reason := blueprintRun(ctx, command, map[string]any{"harness": env.Host, "event": env.Event, "session": env.Session, "cwd": env.Cwd}, timeoutMS)
	if reason != "" {
		return blueprintFailure(ctx, user, env, proj, reason), nil
	}
	status := blueprintValidate(obj)
	if status == nil {
		return blueprintFailure(ctx, user, env, proj, "bad-output"), nil
	}
	if status.status == "unavailable" {
		return blueprintFailure(ctx, user, env, proj, "exit-nonzero"), nil
	}
	id := blueprintID()
	block := blueprintWrap(id, blueprintRenderLine(*status))
	blueprintRecord(ctx, user, env, "injected", "", id, proj, status.revision, status.stale, len([]rune(block)))
	return HookResult{Decision: "allow", Context: block}, nil
}
