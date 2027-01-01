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

// Exercise the actual live hook with a recorded branch failure (as in the
// Prana run), not just a classifier fixture. The same hint repeats silently;
// a subsequent real diagnosis switches back to Debug.
func TestLivePromptRouterQualificationWithRecentFailure(t *testing.T) {
	db := hgGuardDB(t)
	env := Envelope{Host: HostClaude, Session: "qa", ProjectRoot: hgTestRepo(t)}
	cfg := DefaultHookConfig()
	branch := strings.TrimSpace(hgLadderEnvFor(cfg).CurrentBranch(env.ProjectRoot))
	if _, err := db.Exec("INSERT INTO failures (task_key, sig, n, first_ts, last_ts) VALUES (?, 'qa-old', 1, ?, ?)", "branch:"+branch, time.Now().Unix(), time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	ask := func(prompt string) string {
		t.Helper()
		env.Prompt = &prompt
		got, err := livePromptRouterCfg(context.Background(), db, env, cfg)
		if err != nil {
			t.Fatal(err)
		}
		return got.Context
	}
	for i, prompt := range []string{"No, you will test and close the 238.", "/legion:qa"} {
		line := ask(prompt)
		if i == 0 && line == "" {
			t.Fatal("first QA route hint must be shown")
		}
		// The second prompt can intentionally deduplicate the identical hint.
		if line != "" && (!strings.Contains(line, "failure; skill=legion:qa") || strings.Contains(line, "skill=legion:debug")) {
			t.Fatalf("qualification route: %q", line)
		}
		var hint string
		if err := db.QueryRow("SELECT data_json FROM events WHERE kind = 'route' ORDER BY id DESC LIMIT 1").Scan(&hint); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(hint, `"skill":"legion:qa"`) {
			t.Fatalf("qualification hint missing recorded QA method: %s", hint)
		}
	}
	if line := ask("Diagnose why the declared QA journey failed."); !strings.Contains(line, "skill=legion:debug") {
		t.Fatalf("genuine diagnosis did not get Debug: %q", line)
	}
	if line := ask("Diagnose why the declared QA journey failed."); line != "" {
		t.Fatalf("repeated diagnostic hint is not silent: %q", line)
	}
	if line := ask("No, you will test and close the 238."); !strings.Contains(line, "skill=legion:qa") {
		t.Fatalf("switching back to QA was hidden: %q", line)
	}
}
