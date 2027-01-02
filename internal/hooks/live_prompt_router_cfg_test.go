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
	if line := ask("Add unit tests for the invoice rounding logic."); strings.Contains(line, "skill=legion:debug") || strings.Contains(line, "Load legion:debug") {
		t.Fatalf("unrelated recorded failure selected Debug: %q", line)
	}
	if line := ask("Diagnose why the declared QA journey failed."); !strings.Contains(line, "Load legion:debug") {
		t.Fatalf("genuine current diagnosis lost its method: %q", line)
	}
}

func TestLivePromptRouterV5MethodRequirementIsNotALoadReceipt(t *testing.T) {
	db := hgGuardDB(t)
	cfg := DefaultHookConfig()
	cases := []struct{ prompt, skill string }{
		{"Design the architecture for a new onboarding flow.", "architect"},
		{"Turn this approved plan into work orders.", "workorder"},
		{"Implement this approved work order.", "workorder"},
		{"Deliver this approved work order.", "delivery"},
		{"Deliver this draft work order.", ""},
		{"Deliver this frozen work order; do not start.", ""},
		{"Review this PR for code quality and correctness.", "review"},
		{"Run the customer onboarding journey and visually check the UI.", "qa"},
		{"Audit the codebase for regression coverage.", "audit"},
		{"Diagnose why the declared QA journey failed.", "debug"},
		{"Write a release announcement.", "writing"},
		{"Design a desktop settings screen.", "designer"},
		{"Partition the agreed requirements into independently testable tickets.", ""},
		{"Give the latest patch an independent code review.", ""},
		{"Exercise our integrated signup sequence in the native app.", ""},
		{"Survey the whole repository for gaps in coverage; report only, never fix.", ""},
		{"Revise the short customer announcement to make it clear.", ""},
		{"Mock up a compact tablet settings screen.", ""},
		{"Polish the customer's dashboard announcement.", ""},
		{"Exercise the native app's unit tests.", ""},
		{"Locate missing regression coverage; don't fix it.", ""},
		{"Review the architecture proposal, not the code diff.", ""},
		{"The earlier build failed, but do not debug or rerun it.", ""},
		{"Review this PR; do not review the diff yet.", ""},
		{"Run the customer onboarding journey; do not test it yet.", ""},
		{"Prepare independent work orders for these issues; do not implement them.", "workorder"},
		{"Diagnose why the build failed; do not rerun it.", "debug"},
		{"Apply this approved work order.", "workorder"},
		{"Exercise the installed desktop app.", "qa"},
		{"Check the customer onboarding flow from sign-in to home screen.", "qa"},
		{"Investigate why the build failed.", "debug"},
		{"Apply this draft work order", ""},
		{"Exercise the desktop UI design", ""},
		{"Check the customer onboarding design", ""},
		{"Investigate how the build works", ""},
		{"Don't run QA; just review the code.", ""},
		{"Explain the QA skill.", ""},
		{"hello", ""},
	}
	for _, tc := range cases {
		t.Run(tc.prompt, func(t *testing.T) {
			got, err := livePromptRouterCfg(context.Background(), db, Envelope{Host: HostClaude, Session: tc.prompt, Prompt: &tc.prompt}, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if tc.skill == "" {
				if strings.Contains(got.Context, "Load legion:") {
					t.Fatalf("unrequested method load: %q", got.Context)
				}
				return
			}
			full := "legion:" + tc.skill
			if !strings.Contains(got.Context, "skill="+full) || !strings.Contains(got.Context, "Load "+full+" through the host's skill mechanism") {
				t.Fatalf("missing exact selected method requirement: %q", got.Context)
			}
			if got.Decision != "" || got.ReplaceOutput != nil {
				t.Fatalf("method requirement became an authorization or effect: %+v", got)
			}
			var hint string
			if err := db.QueryRow("SELECT data_json FROM events WHERE kind = 'route' AND session = ? ORDER BY id DESC LIMIT 1", tc.prompt).Scan(&hint); err != nil || !strings.Contains(hint, `"skill":"`+full+`"`) {
				t.Fatalf("missing route receipt: %q / %v", hint, err)
			}
		})
	}
	var calls int
	if err := db.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'skill_call'").Scan(&calls); err != nil || calls != 0 {
		t.Fatalf("routing fabricated skill-load evidence: %d / %v", calls, err)
	}
}
