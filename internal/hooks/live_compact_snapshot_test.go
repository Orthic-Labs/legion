package hooks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func compactEnv(t *testing.T, host string) Envelope {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return Envelope{Host: host, ProjectRoot: hgTestRepo(t), Session: "s1", Trigger: "manual"}
}

func TestPreCompactWritesAResumableSnapshot(t *testing.T) {
	env := compactEnv(t, HostClaude)
	db := hgGuardDB(t)
	got, err := livePreCompactCfg(context.Background(), db, env, DefaultHookConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got.Context, compactInstructions) || !strings.Contains(got.Context, "A resumable snapshot was saved to .legion/handoff/") {
		t.Fatalf("context = %q", got.Context)
	}
	rel, _ := latestHandoff(env.ProjectRoot, env.Session, "")
	raw, err := os.ReadFile(filepath.Join(env.ProjectRoot, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# Handoff: auto-compact", "## Facts (auto)", "- branch: `", "- lifecycle: none", "- evidence: unverified",
		"## Snapshot (written automatically before context compaction; no model involved)",
		"- trigger: manual", "- guards: freeze=off careful=off active plan=none", "## Next action",
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("handoff lacks %q:\n%s", want, raw)
		}
	}
	var kind string
	if err := db.QueryRow("SELECT kind FROM events WHERE kind = 'auto_handoff'").Scan(&kind); err != nil {
		t.Fatalf("auto_handoff event: %v", err)
	}
}

func TestPreCompactOtherHostsAndOptOut(t *testing.T) {
	env := compactEnv(t, HostCodex)
	got, err := livePreCompactCfg(context.Background(), nil, env, DefaultHookConfig())
	if err != nil || got.Context != "" {
		t.Fatalf("only claude receives the instructions: %q, %v", got.Context, err)
	}
	if rel, _ := latestHandoff(env.ProjectRoot, env.Session, ""); rel == "" {
		t.Fatal("the snapshot is written for every host")
	}
	env = compactEnv(t, HostClaude)
	off := DefaultHookConfig()
	off["compact"] = map[string]any{"auto_handoff": false}
	got, _ = livePreCompactCfg(context.Background(), nil, env, off)
	if rel, _ := latestHandoff(env.ProjectRoot, env.Session, ""); got.Context != compactInstructions || rel != "" {
		t.Fatalf("compact.auto_handoff=false: %q", got.Context)
	}
	if res, _ := livePreCompactCfg(context.Background(), nil, Envelope{Host: HostClaude, ProjectRoot: t.TempDir()}, DefaultHookConfig()); res.Context != "" {
		t.Fatalf("outside a git repository nothing is added: %q", res.Context)
	}
}

func TestPostCompactSummarisesState(t *testing.T) {
	env := compactEnv(t, HostClaude)
	got, err := livePostCompactCfg(context.Background(), nil, env, DefaultHookConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got.Context, "legion: context was compacted. Lifecycle: none; unverified.") {
		t.Fatalf("context = %q", got.Context)
	}
	dir := filepath.Join(env.ProjectRoot, ".legion", "handoff")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tag := compactScopeTag(env.Session, "")
	oldName, newName := "2026-01-01-0000-auto-compact-"+tag+".md", "2026-01-01-0001-auto-compact-"+tag+".md"
	for name, age := range map[string]time.Duration{oldName: time.Hour, newName: 0} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(-age)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	got, _ = livePostCompactCfg(context.Background(), nil, env, DefaultHookConfig())
	if !strings.Contains(got.Context, "latest handoff: .legion/handoff/"+newName+" (read it first if the summary is thin)") {
		t.Fatalf("newest handoff by mtime: %q", got.Context)
	}
}

func TestCompactRecentEventsKeepsDeadEndsAndPushbacks(t *testing.T) {
	db := hgGuardDB(t)
	add := func(kind string, data map[string]any) {
		b, _ := json.Marshal(data)
		if _, err := db.Exec("INSERT INTO events (ts, kind, session, data_json) VALUES (?, ?, 's1', ?)", time.Now().Unix(), kind, string(b)); err != nil {
			t.Fatal(err)
		}
	}
	add("loop", map[string]any{"nudge": 2, "reason": "same call"})
	add("gate", map[string]any{"decision": "deny", "cmd": "rm -rf x"})
	add("gate", map[string]any{"decision": "allow", "cmd": "ls"})
	add("stop_unverified", map[string]any{"reasons": []string{"a", "b"}})
	add("run_halt_deny", map[string]any{"code": "dedupe"})
	add("edit", map[string]any{"decision": "deny", "paths": []string{"x.go", "y.go"}})
	add("edit", map[string]any{"decision": "ok", "paths": []string{"z.go"}})
	add("squeeze", map[string]any{"saved": 3})
	got := compactRecentEvents(context.Background(), db, 6, 15, "s1")
	want := []string{
		"loop-guard trip #2: same call",
		"command deny: rm -rf x",
		"stop-gate pushed back: a, b",
		"run refused: dedupe",
		"edit deny: x.go, y.go",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("events = %q, want %q", got, want)
	}
	if limited := compactRecentEvents(context.Background(), db, 6, 2, "s1"); len(limited) != 2 || limited[1] != want[4] {
		t.Fatalf("limit keeps the newest: %q", limited)
	}
	if compactRecentEvents(context.Background(), nil, 6, 15, "s1") != nil {
		t.Fatal("no store, no events")
	}
}
