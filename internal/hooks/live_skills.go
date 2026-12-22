package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	liveDebuggerNudge = "Legion: a command failed. Load legion:debug with the Skill tool and find the root cause before the next attempt."
	liveCommitNudge   = "Legion: this is a git commit. Use legion:commit (load it with the Skill tool) for the review, verify and commit workflow."
)

var liveCheckCommands = map[string]bool{"xcodebuild": true, "gradle": true, "gradlew": true, "gate": true, "run-batch.sh": true}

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
			// Once in a turn: the next failure of the same turn has the hint.
			if liveNudged(ctx, db, env, "debug_nudged", turnStart(ctx, db, env)) {
				return HookResult{}, nil
			}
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
	if liveNudged(ctx, db, env, "commit_nudged", 0) {
		return HookResult{}
	}
	return HookResult{Context: liveCommitNudge}
}

// liveNudged reports whether the session had this hint since the given time,
// and records it when it did not. A hint that cannot be recorded is not shown.
func liveNudged(ctx context.Context, db *sql.DB, env Envelope, kind string, since int64) bool {
	var one int
	if db.QueryRowContext(ctx, "SELECT 1 FROM events WHERE kind = ? AND session = ? AND ts >= ? LIMIT 1", kind, liveSession(env), since).Scan(&one) == nil {
		return true
	}
	return liveEvent(ctx, db, kind, env, map[string]any{"session": liveSession(env)}) != nil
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
	for _, w := range words[1:] {
		if w == "--help" || w == "-h" {
			return false
		}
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

// liveSkillRoot is one skills directory and the plugin that owns it. The owner is
// the namespace of every skill found there, so a skill is only ever known by its
// qualified id (plugin:skill).
type liveSkillRoot struct {
	plugin string
	dir    string
}

// liveCatalogSkills lists the qualified ids (plugin:skill) of the installed plugin
// skills, sorted and without repeats. A plugin's namespace comes from the plugin that
// supplies the skill and is never replaced by another plugin's name.
func liveCatalogSkills() []string {
	roots := []liveSkillRoot{}
	if r := os.Getenv("LEGION_PLUGIN_ROOT"); r != "" {
		roots = append(roots, liveSkillRoot{livePluginName(r, "legion"), filepath.Join(r, "skills")})
	}
	if r := os.Getenv("CLAUDE_PLUGIN_ROOT"); r != "" {
		roots = append(roots, liveSkillRoot{livePluginName(r, "legion"), filepath.Join(r, "skills")})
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
				pluginDir := filepath.Join(cache, market.Name(), plugin.Name())
				versions, _ := os.ReadDir(pluginDir)
				latest := -1
				for i, version := range versions {
					if strings.HasPrefix(version.Name(), ".") {
						continue
					}
					if info, err := os.Stat(filepath.Join(pluginDir, version.Name())); err != nil || !info.IsDir() {
						continue
					}
					if latest < 0 || liveVersionNewer(version, versions[latest]) {
						latest = i
					}
				}
				if latest < 0 {
					continue
				}
				roots = append(roots, liveSkillRoot{plugin.Name(), filepath.Join(pluginDir, versions[latest].Name(), "skills")})
			}
		}
	}
	seen := map[string]bool{}
	out := []string{}
	for _, root := range roots {
		plugin := strings.ToLower(strings.TrimSpace(root.plugin))
		if plugin == "" {
			continue
		}
		ents, _ := os.ReadDir(root.dir)
		for _, e := range ents {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				if _, err := os.Stat(filepath.Join(root.dir, e.Name(), "SKILL.md")); err == nil {
					id := plugin + ":" + strings.ToLower(e.Name())
					if !seen[id] {
						seen[id] = true
						out = append(out, id)
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// livePluginName reads the plugin's own name from its manifest, else uses fallback.
func livePluginName(root, fallback string) string {
	if b, err := os.ReadFile(filepath.Join(root, ".claude-plugin", "plugin.json")); err == nil {
		var manifest struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(b, &manifest) == nil && strings.TrimSpace(manifest.Name) != "" {
			return strings.ToLower(strings.TrimSpace(manifest.Name))
		}
	}
	return fallback
}

// liveVersionParts reads a directory name such as 1.10.2 or v1.2.0-rc.1 into its
// numeric core and its prerelease text. ok is false when the name is not a version.
func liveVersionParts(name string) (core []int, pre string, ok bool) {
	v := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "v")
	if i := strings.Index(v, "+"); i >= 0 {
		v = v[:i]
	}
	if i := strings.Index(v, "-"); i >= 0 {
		pre = v[i+1:]
		v = v[:i]
	}
	if v == "" {
		return nil, "", false
	}
	for _, part := range strings.Split(v, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, "", false
		}
		core = append(core, n)
	}
	return core, pre, true
}

// liveComparePrerelease orders dotted prerelease identifiers: numbers by value, and
// numbers before text, so rc.9 sorts before rc.10.
func liveComparePrerelease(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		an, aerr := strconv.Atoi(as[i])
		bn, berr := strconv.Atoi(bs[i])
		switch {
		case aerr == nil && berr == nil:
			if an != bn {
				if an > bn {
					return 1
				}
				return -1
			}
		case aerr == nil:
			return -1
		case berr == nil:
			return 1
		case as[i] != bs[i]:
			if as[i] > bs[i] {
				return 1
			}
			return -1
		}
	}
	if len(as) != len(bs) {
		if len(as) > len(bs) {
			return 1
		}
		return -1
	}
	return 0
}

// liveVersionNewer reports whether version directory a is newer than b. Versions are
// compared number by number, so 0.10.0 is newer than 0.9.0. A name that is not a
// version (a commit id, say) ranks below any version and falls back to its mtime.
func liveVersionNewer(a, b os.DirEntry) bool {
	ac, apre, aok := liveVersionParts(a.Name())
	bc, bpre, bok := liveVersionParts(b.Name())
	if aok != bok {
		return aok
	}
	if !aok {
		ai, aerr := a.Info()
		bi, berr := b.Info()
		if aerr == nil && berr == nil && !ai.ModTime().Equal(bi.ModTime()) {
			return ai.ModTime().After(bi.ModTime())
		}
		return a.Name() > b.Name()
	}
	for i := 0; i < len(ac) || i < len(bc); i++ {
		an, bn := 0, 0
		if i < len(ac) {
			an = ac[i]
		}
		if i < len(bc) {
			bn = bc[i]
		}
		if an != bn {
			return an > bn
		}
	}
	if apre == bpre {
		return false
	}
	if apre == "" || bpre == "" {
		return apre == ""
	}
	return liveComparePrerelease(apre, bpre) > 0
}
