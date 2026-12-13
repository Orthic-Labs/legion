package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"strings"
)

// bashGateBuilds is deliberately limited to commands whose admission is owned
// by Legion. Ordinary shell commands remain ordinary reads.
var bashGateBuilds = regexp.MustCompile(`(?i)^(?:go(?:\.exe)?\s+(?:--?C(?:=|\s+)\S+\s+)?(?:build|test|install)\b|cargo\s+(?:build|test|check|clippy)|(?:npm|pnpm|yarn|bun)\s+(?:build|test|run\s+(?:lint|typecheck))|python(?:3)?\s+-m\s+(?:pytest|unittest)|(?:mvn|gradle|bazel|buck|dotnet|swift)\s+(?:build|test)|docker\s+build|make(?:\s|$))`)
var bashGateClassA = regexp.MustCompile(`(?i)^(?:go\s+vet(?:\s|$)|rightkit-host-gate\b.*--to[ =]check\b|gate\s+run\b.*--to[ =]check\b)`)
var bashGateCatastrophic = regexp.MustCompile(`(?i)(?:\brm\s+(?:-[^\s]*r[^\s]*\s+)?/(?:\s|$)|\b(?:mkfs|fdisk)\b|\bdd\b.*\bof=/dev/|chmod\s+-R\s+777\s+/|Remove-Item\b.*-Recurse\b.*(?:[A-Za-z]:[\\/]*|[\\/]\s*$))`)
var bashGateForcePush = regexp.MustCompile(`(?i)\bgit\s+push\b.*(?:--force(?:-with-lease)?|\s-f(?:\s|$))`)
var bashGateBranchDelete = regexp.MustCompile(`(?i)\bgit\s+branch\s+-D\b`)
var bashGateStateChange = regexp.MustCompile(`(?i)\b(?:git\s+(?:reset\s+--hard|clean\b|rebase\b)|rm\s+-[^\s]*r\b|Remove-Item\b.*-Recurse|\b(?:rd|rmdir|del)\s+/s)`)

// liveShellGate ports bash_gate with the default configuration. The
// dispatcher binds liveShellGateCfg with the layered configuration.
func liveShellGate(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	return liveShellGateCfg(ctx, db, env, DefaultHookConfig())
}

// liveShellGateCfg runs bash_gate's rules (gate_rules.go) in their original
// order, then Legion's build admission: a raw build or test command is refused
// unless it is Class A, or a plain "go test" with matching durable Class A
// evidence.
func liveShellGateCfg(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if env.Tool == nil || strings.ToLower(env.Tool.Kind) != "shell" || env.Tool.Command == nil {
		return HookResult{}, nil
	}
	command := strings.TrimSpace(*env.Tool.Command)
	if command == "" {
		return HookResult{}, nil
	}
	if cfg == nil {
		cfg = DefaultHookConfig()
	}
	if !cfgBool(cfg, "gate.enabled", true) {
		return HookResult{}, nil
	}
	text := strings.ReplaceAll(command, "\r", "")
	parsed := ParseShellEntries(text)
	if result, handled := hgRunGateRules(ctx, db, env, cfg, parsed, text); handled {
		return result, nil
	}
	entries := commandCandidates(stripHookHeredocs(command))
	if bashGateCatastrophic.MatchString(command) {
		return HookResult{Decision: "deny", Reason: "[legion rule] catastrophic command refused.", Code: "destructive"}, nil
	}
	policy := ClassificationPolicy{Build: func(candidate string) bool { return bashGateBuilds.MatchString(strings.TrimSpace(candidate)) }}
	hasClassA := false
	for _, entry := range entries {
		if bashGateClassA.MatchString(strings.TrimSpace(entry)) {
			hasClassA = true
			continue
		}
	}
	if hasClassA && len(entries) == 1 {
		return hgNoteResult(text), nil
	}
	class, err := ClassifyOperation(env, env.ProjectRoot, policy)
	if err != nil {
		return HookResult{Decision: "deny", Reason: "[legion rule] operation evidence is missing; sensitive operation refused until evidence is available.", Code: "operation_classification"}, nil
	}
	if class == OpDestructive {
		// The precise rules above found nothing to ask about. A push still
		// needs the owner until the ladder push policy is ported.
		for _, e := range parsed {
			if g := hgGitPartsOf(e); g.ok && g.sub == "push" {
				return bashGateApproval(command), nil
			}
		}
		return hgNoteResult(text), nil
	}
	if class != OpBuild {
		if hgConfiguredBuild(cfg, parsed) {
			hgGateLog(ctx, db, env, "deny", "build_admission")
			return hgGateOut("deny", hgBuildRefusal, "build_admission", ""), nil
		}
		return hgNoteResult(text), nil
	}
	// Plain go test is permitted only after matching durable Class A evidence.
	if bashGatePlainGoTest(command) {
		if hgGoQAVerified(ctx, env.ProjectRoot, cfg) {
			return hgNoteResult(text), nil
		}
	}
	return HookResult{Decision: "deny", Reason: "[legion rule] required admission evidence is missing; operation refused.", Code: "build_admission"}, nil
}

const hgBuildRefusal = "A raw build or test command is refused here: it bypasses the build broker, so its result cannot be recorded. Builds go through the repository's broker, not through this shell."

func hgNoteResult(text string) HookResult {
	if note := hgNoteContext(text); note != "" {
		return HookResult{Context: note}
	}
	return HookResult{}
}

// hgConfiguredBuild reports a budget.expensive match that is not Class A.
func hgConfiguredBuild(cfg map[string]any, entries []ShellEntry) bool {
	r0 := strings.TrimSpace(cfgString(cfg, "ladder.R0.cmd"))
	var rest []ShellEntry
	for _, e := range entries {
		if hgClassARx.MatchString(e.Text) || (r0 != "" && strings.TrimSpace(e.Text) == r0) {
			continue
		}
		rest = append(rest, e)
	}
	for _, p := range cfgStrings(cfg, "budget.expensive") {
		rx, err := regexp.Compile(p)
		if err != nil {
			continue
		}
		for _, e := range rest {
			if loc := rx.FindStringIndex(e.Text); loc != nil && loc[0] == 0 {
				return true
			}
		}
	}
	return false
}

func bashGatePlainGoTest(command string) bool {
	entries := commandCandidates(command)
	if len(entries) != 1 || !regexp.MustCompile(`(?i)^go\s+test(?:\s+.*)?$`).MatchString(strings.TrimSpace(entries[0])) {
		return false
	}
	return !regexp.MustCompile(`(?i)(?:^|\s)--?(?:c|o|C|exec|toolexec|overlay)(?:\s|=|$)`).MatchString(entries[0])
}

// liveClassAGreen reads the gate's receipt for the actual worktree. Hook
// payloads and earlier task events cannot attest to the current checkout.
func liveClassAGreen(ctx context.Context, _ *sql.DB, env Envelope) bool {
	return hgGoQAVerified(ctx, env.ProjectRoot, DefaultHookConfig())
}

func matchesLiveVerdict(raw []byte, commit, tree, key string) bool {
	var verdict struct {
		Schema, Producer, Commit, Tree, RepoKey, Workspace, Status string
		ScanCount                                                  int
		Scans                                                      []struct{ ID, Status string }
	}
	if json.Unmarshal(raw, &verdict) != nil || verdict.Schema != "rightkit.class-a-verdict/1" ||
		verdict.Producer != "simple-gate" || verdict.Commit != commit || verdict.Tree != tree ||
		verdict.RepoKey != key || verdict.Workspace != "." || verdict.Status != "pass" ||
		len(verdict.Scans) == 0 || verdict.ScanCount != len(verdict.Scans) {
		return false
	}
	seen := map[string]bool{}
	for _, scan := range verdict.Scans {
		if scan.ID == "" || seen[scan.ID] || scan.Status != "pass" {
			return false
		}
		seen[scan.ID] = true
	}
	return seen["go-vet"]
}

func bashGateApproval(command string) HookResult {
	code := "gate_rule"
	if bashGateForcePush.MatchString(command) {
		code = "rewrites_pushed"
	} else if bashGateBranchDelete.MatchString(command) {
		code = "deletes_unpushed_branch"
	} else if bashGateStateChange.MatchString(command) {
		code = "destroys_uncommitted"
	}
	return HookResult{Decision: "ask", Reason: "[legion rule] this state-changing command needs approval.", Code: code}
}
