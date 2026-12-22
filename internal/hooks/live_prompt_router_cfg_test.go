package hooks

import (
	"context"
	"strings"
	"testing"
	"time"
)

func routeOf(t *testing.T, prompt string, cfg map[string]any) string {
	t.Helper()
	got, err := livePromptRouterCfg(context.Background(), nil, Envelope{Prompt: &prompt}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return got.Context
}

func TestPromptRouterSilentAndGatedCases(t *testing.T) {
	cfg := DefaultHookConfig()
	for name, prompt := range map[string]string{
		"chatter is silent":        "hello",
		"empty":                    "   ",
		"system reminder is typed": "<system-reminder>fix the code in src/app.go</system-reminder>",
	} {
		if got := routeOf(t, prompt, cfg); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
	off := DefaultHookConfig()
	off["router"] = map[string]any{"enabled": false}
	if got := routeOf(t, "fix the code in src/app.go", off); got != "" {
		t.Errorf("router.enabled=false still routes: %q", got)
	}
	got := routeOf(t, "fix the code in src/app.go", cfg)
	if got != "legion route: role=alchemist; intent=do; risk=L1; domain=engineering" {
		t.Errorf("route line = %q", got)
	}
}

func TestPromptRouterRecordsRouteAndReadsFailureFacts(t *testing.T) {
	db := hgGuardDB(t)
	prompt := "fix the code in src/app.go"
	env := Envelope{Host: HostClaude, Session: "s1", Prompt: &prompt}
	if _, err := livePromptRouterCfg(context.Background(), db, env, DefaultHookConfig()); err != nil {
		t.Fatal(err)
	}
	var kind, data string
	if err := db.QueryRow("SELECT kind, data_json FROM events ORDER BY id DESC LIMIT 1").Scan(&kind, &data); err != nil {
		t.Fatal(err)
	}
	if kind != "route" || !strings.Contains(data, `"role":"alchemist"`) || !strings.Contains(data, `"session":"s1"`) {
		t.Fatalf("route event = %s %s", kind, data)
	}

	// A recent failure on the branch is a router fact; an old one is not.
	envWithRoot := Envelope{Host: HostClaude, Session: "s1", Prompt: &prompt, ProjectRoot: hgTestRepo(t)}
	branch := strings.TrimSpace(hgLadderEnvFor(DefaultHookConfig()).CurrentBranch(envWithRoot.ProjectRoot))
	if _, err := db.Exec("INSERT INTO failures (task_key, sig, n, first_ts, last_ts) VALUES (?, 'x', 1, ?, ?)", "branch:"+branch, time.Now().Unix()-7200, time.Now().Unix()-7200); err != nil {
		t.Fatal(err)
	}
	if facts := liveRouteFacts(context.Background(), db, envWithRoot, DefaultHookConfig()); facts.Failure {
		t.Fatal("a failure older than an hour is not a fact")
	}
	if _, err := db.Exec("UPDATE failures SET last_ts = ?", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if facts := liveRouteFacts(context.Background(), db, envWithRoot, DefaultHookConfig()); !facts.Failure {
		t.Fatal("a failure within the hour must be a router fact")
	}
}

// A hint the session already has is not shown again; a different one is.
func TestPromptRouterShowsARepeatedRouteOnce(t *testing.T) {
	db := hgGuardDB(t)
	ask := func(session, prompt string) string {
		t.Helper()
		got, err := livePromptRouterCfg(context.Background(), db, Envelope{Host: HostClaude, Session: session, Prompt: &prompt}, DefaultHookConfig())
		if err != nil {
			t.Fatal(err)
		}
		return got.Context
	}
	if ask("s1", "fix the code in src/app.go") == "" {
		t.Fatal("the first hint is shown")
	}
	if got := ask("s1", "fix the code in src/other.go"); got != "" {
		t.Fatalf("the same hint again: %q", got)
	}
	if ask("s2", "fix the code in src/app.go") == "" {
		t.Fatal("another session has not had the hint")
	}
	if ask("s1", "review the code in internal/auth/login.go for security problems") == "" {
		t.Fatal("a different hint is shown")
	}
}

func TestPromptRouterRoutesAMessageFromAnotherChatByItsBody(t *testing.T) {
	cfg := DefaultHookConfig()
	for name, prompt := range map[string]string{
		"pulse":          "[Pulse Chat from Claude chat \"rk\" on BOGUS-DELL; id 7]\nfix the code in src/app.go",
		"cross session":  "<cross-session-message from=\"rk\">fix the code in src/app.go</cross-session-message>",
		"another claude": "Another Claude session sent a message:\nfix the code in src/app.go",
	} {
		if got := routeOf(t, prompt, cfg); got != "legion route: role=alchemist; intent=do; risk=L1; domain=engineering" {
			t.Errorf("%s: route line = %q", name, got)
		}
	}
	for name, prompt := range map[string]string{
		"a wake line with no body": "[Pulse Chat from Claude chat \"rk\" on BOGUS-DELL; id 7]",
		"an empty element":         "<cross-session-message from=\"rk\"></cross-session-message>",
		"a task notification":      "<task-notification>fix the code in src/app.go</task-notification>",
	} {
		if got := routeOf(t, prompt, cfg); got != "" {
			t.Errorf("%s is not routed: %q", name, got)
		}
	}
}
