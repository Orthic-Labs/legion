package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	liveDebuggerNudge = "Legion: a command failed. Load legion:debugger with the Skill tool and find the root cause before the next attempt."
	liveCommitNudge   = "Legion: this is a git commit. Use legion:commit (load it with the Skill tool) for the review, verify and commit workflow."
)

var liveCheckCommands = map[string]bool{"xcodebuild": true, "gradle": true, "gradlew": true, "gate": true, "run-batch.sh": true, "rightkit-host-gate": true}

func liveSkillRecords(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	if db == nil {
		return HookResult{}, nil
	}
	switch env.Event {
	case "prompt":
		if env.Prompt != nil && livePromptTyped(*env.Prompt) {
			liveLogSkill(env, liveSlashSkill(*env.Prompt, liveKnownSkill))
		}
	case "pre_tool":
		return liveCommitNudgeResult(ctx, db, env), nil
	case "post_tool":
		if env.Tool == nil {
			return HookResult{}, nil
		}
		if strings.EqualFold(env.Tool.Name, "Skill") {
			if env.Tool.ExitCode != nil && *env.Tool.ExitCode != 0 {
				return HookResult{}, nil
			}
			raw := liveToolSkill(env.Tool)
			if raw == "" {
				return HookResult{}, nil
			}
			_ = liveEvent(ctx, db, "skill_call", env, map[string]any{"session": liveSession(env), "skill": raw})
			if full := liveNormalizeSkill(raw); full != "" && liveKnownSkill(full) {
				liveLogSkill(env, full)
			}
			return HookResult{}, nil
		}
		if env.Tool.Kind != "shell" || env.Tool.Command == nil {
			return HookResult{}, nil
		}
		words := shellCommandWords(*env.Tool.Command)
		if liveFailedRun(env) && liveIsCheckCommand(words) {
			return HookResult{Context: liveDebuggerNudge}, nil
		}
		if (env.Tool.ExitCode == nil || *env.Tool.ExitCode == 0) && liveIsCommit(words) {
			return liveCommitNudgeResult(ctx, db, env), nil
		}
	}
	return HookResult{}, nil
}

func liveEvent(ctx context.Context, db *sql.DB, kind string, env Envelope, data map[string]any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	b, _ := json.Marshal(data)
	_, err := db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, ?, ?, ?, NULL, ?)", time.Now().Unix(), kind, liveSession(env), env.Host, string(b))
	return err
}

func liveSession(env Envelope) string {
	if env.Session != "" {
		return env.Session
	}
	return "default"
}

func liveToolSkill(t *Tool) string {
	if t == nil {
		return ""
	}
	for _, key := range []string{"skill", "name"} {
		if v, ok := asString(t.Input[key]); ok && strings.TrimSpace(v) != "" {
			return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(v, "/")))
		}
	}
	return ""
}

func liveSlashSkill(prompt string, known func(string) bool) string {
	text := strings.TrimLeft(prompt, " \t\r\n")
	word := text
	if strings.HasPrefix(text, "<command-name>") {
		if i := strings.Index(text, "</command-name>"); i >= 0 {
			word = text[len("<command-name>"):i]
		}
	} else if i := strings.IndexAny(text, " \t\r\n"); i >= 0 {
		word = text[:i]
	}
	word = strings.ToLower(strings.TrimSpace(word))
	if !strings.HasPrefix(word, "/") {
		return ""
	}
	name := strings.TrimPrefix(word, "/")
	if strings.HasPrefix(name, "legion:") {
		if len(name) > len("legion:") {
			return name
		}
		return ""
	}
	if name != "" && !strings.ContainsAny(name, ":/") && known("legion:"+name) {
		return "legion:" + name
	}
	return ""
}

func liveCommitNudgeResult(ctx context.Context, db *sql.DB, env Envelope) HookResult {
	if env.Tool == nil || env.Tool.Command == nil || !liveIsCommit(shellCommandWords(*env.Tool.Command)) {
		return HookResult{}
	}
	session := liveSession(env)
	var n int
	_ = db.QueryRowContext(ctx, "SELECT COUNT(1) FROM events WHERE kind = 'skill_call' AND session = ? AND data_json LIKE '%commit%'", session).Scan(&n)
	if n > 0 {
		return HookResult{}
	}
	var ts int64
	_ = db.QueryRowContext(ctx, "SELECT COALESCE(MAX(ts),0) FROM events WHERE kind = 'commit_nudged' AND session = ?", session).Scan(&ts)
	if time.Now().Unix()-ts <= 120 {
		return HookResult{}
	}
	if err := liveEvent(ctx, db, "commit_nudged", env, map[string]any{"session": session}); err != nil {
		return HookResult{}
	}
	return HookResult{Context: liveCommitNudge}
}

func liveFailedRun(env Envelope) bool {
	if env.Tool == nil {
		return false
	}
	if env.Tool.ExitCode != nil && *env.Tool.ExitCode != 0 {
		return true
	}
	if env.Tool.Output == nil || !strings.Contains(*env.Tool.Output, "rustright-result ") {
		return false
	}
	for _, line := range strings.Split(*env.Tool.Output, "\n") {
		if !strings.HasPrefix(line, "rustright-result ") {
			continue
		}
		var result struct {
			Code   any  `json:"code"`
			Signal any  `json:"signal"`
			Exit   *int `json:"exit"`
		}
		if json.Unmarshal([]byte(strings.TrimPrefix(line, "rustright-result ")), &result) == nil && (result.Code != nil || result.Signal != nil || result.Exit != nil && *result.Exit != 0) {
			return true
		}
	}
	return false
}
func liveIsCommit(words []string) bool {
	if len(words) < 2 || strings.ToLower(words[0]) != "git" {
		return false
	}
	for i := 1; i < len(words); i++ {
		if strings.HasPrefix(words[i], "-") {
			continue
		}
		return strings.ToLower(words[i]) == "commit"
	}
	return false
}
func liveIsCheckCommand(words []string) bool {
	if len(words) == 0 {
		return false
	}
	p := strings.ToLower(filepath.Base(words[0]))
	if p == "cargo" {
		for _, w := range words[1:] {
			if !strings.HasPrefix(w, "-") {
				return map[string]bool{"build": true, "test": true, "check": true, "clippy": true, "nextest": true, "bench": true}[strings.ToLower(w)]
			}
		}
		return false
	}
	if p == "swift" {
		for _, w := range words[1:] {
			if !strings.HasPrefix(w, "-") {
				return w == "build" || w == "test"
			}
		}
		return false
	}
	if liveCheckCommands[p] {
		return true
	}
	if p == "pnpm" || p == "npm" || p == "yarn" || p == "bun" {
		for _, w := range words[1:] {
			if !strings.HasPrefix(w, "-") {
				return strings.HasPrefix(strings.ToLower(w), "test") || strings.HasPrefix(strings.ToLower(w), "build")
			}
		}
	}
	return false
}
func shellCommandWords(command string) []string {
	return strings.Fields(strings.NewReplacer(";", " ", "&&", " ", "||", " ", "\n", " ").Replace(command))
}

func liveLogSkill(env Envelope, skill string) {
	if skill == "" {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(home, ".legion", "telemetry")
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "skill-starts.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(map[string]any{"ts": time.Now().Unix(), "skill": skill, "host": env.Host, "cwd": env.Cwd, "session": liveSession(env)})
	_, _ = f.Write(append(b, '\n'))
}

func liveNormalizeSkill(s string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "/"))
}
func liveKnownSkill(name string) bool {
	for _, n := range liveCatalogSkills() {
		if n == name {
			return true
		}
	}
	return false
}
func liveCatalogSkills() []string {
	roots := []string{}
	if r := os.Getenv("LEGION_PLUGIN_ROOT"); r != "" {
		roots = append(roots, filepath.Join(r, "skills"))
	}
	if r := os.Getenv("CLAUDE_PLUGIN_ROOT"); r != "" {
		roots = append(roots, filepath.Join(r, "skills"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		cache := filepath.Join(home, ".claude", "plugins", "cache")
		markets, _ := os.ReadDir(cache)
		for _, market := range markets {
			if !market.IsDir() {
				continue
			}
			plugins, _ := os.ReadDir(filepath.Join(cache, market.Name()))
			for _, plugin := range plugins {
				if !plugin.IsDir() || (plugin.Name() != "legion" && plugin.Name() != "pulse" && plugin.Name() != "egm") {
					continue
				}
				versions, _ := os.ReadDir(filepath.Join(cache, market.Name(), plugin.Name()))
				if len(versions) == 0 {
					continue
				}
				latest := versions[0]
				for _, version := range versions[1:] {
					if version.Name() > latest.Name() {
						latest = version
					}
				}
				roots = append(roots, filepath.Join(cache, market.Name(), plugin.Name(), latest.Name(), "skills"))
			}
		}
	}
	out := []string{}
	for _, root := range roots {
		ents, _ := os.ReadDir(root)
		for _, e := range ents {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				if _, err := os.Stat(filepath.Join(root, e.Name(), "SKILL.md")); err == nil {
					out = append(out, "legion:"+strings.ToLower(e.Name()))
				}
			}
		}
	}
	sort.Strings(out)
	return out
}
