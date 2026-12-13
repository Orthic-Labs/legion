package hooks

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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

// liveShellGate ports bash_gate's admission boundary. It is intentionally
// pure apart from reading durable Class A evidence for direct Go tests.
func liveShellGate(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	if env.Tool == nil || strings.ToLower(env.Tool.Kind) != "shell" || env.Tool.Command == nil {
		return HookResult{}, nil
	}
	command := strings.TrimSpace(*env.Tool.Command)
	if command == "" {
		return HookResult{}, nil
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
		return HookResult{}, nil
	}
	class, err := ClassifyOperation(env, env.ProjectRoot, policy)
	if err != nil {
		return HookResult{Decision: "deny", Reason: "[legion rule] operation evidence is missing; sensitive operation refused until evidence is available.", Code: "operation_classification"}, nil
	}
	if class == OpDestructive {
		return bashGateApproval(command), nil
	}
	if class != OpBuild {
		return HookResult{}, nil
	}
	// Plain go test is permitted only after matching durable Class A evidence.
	if bashGatePlainGoTest(command) {
		if liveClassAGreen(ctx, db, env) {
			return HookResult{}, nil
		}
	}
	return HookResult{Decision: "deny", Reason: "[legion rule] required admission evidence is missing; operation refused.", Code: "build_admission"}, nil
}

func bashGatePlainGoTest(command string) bool {
	entries := commandCandidates(command)
	if len(entries) != 1 || !regexp.MustCompile(`(?i)^go\s+test(?:\s+.*)?$`).MatchString(strings.TrimSpace(entries[0])) {
		return false
	}
	return !regexp.MustCompile(`(?i)(?:^|\s)--?(?:c|o|C|exec|toolexec|overlay)(?:\s|=|$)`).MatchString(entries[0])
}

// Read the gate's receipt for the actual worktree. Hook payloads and earlier
// task events cannot attest to the current checkout.
func liveClassAGreen(ctx context.Context, _ *sql.DB, env Envelope) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	if !filepath.IsAbs(env.ProjectRoot) {
		return false
	}
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = env.ProjectRoot
		raw, err := cmd.Output()
		return strings.TrimSpace(string(raw)), err
	}
	dirty, err := git("status", "--porcelain=v1", "--untracked-files=all")
	if err != nil || dirty != "" {
		return false
	}
	identity, err := readLiveRunIdentity(ctx, env.ProjectRoot)
	if err != nil || len(identity.commit) != 40 || len(identity.tree) != 40 {
		return false
	}
	common, err := git("rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || !filepath.IsAbs(common) {
		return false
	}
	common, err = filepath.EvalSymlinks(common)
	if err != nil {
		return false
	}
	common = strings.TrimRight(filepath.ToSlash(common), "/")
	if len(common) > 1 && common[1] == ':' {
		common = strings.ToLower(common[:1]) + common[1:]
	}
	digest := sha256.Sum256([]byte(common))
	key := hex.EncodeToString(digest[:8])
	home := os.Getenv("GATE_HOME")
	if home == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		home = filepath.Join(user, ".simple-gate")
	}
	if !filepath.IsAbs(home) {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(home, "verdicts", key, identity.commit+".json"))
	if err != nil {
		return false
	}
	return matchesLiveVerdict(raw, identity.commit, identity.tree, key)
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
