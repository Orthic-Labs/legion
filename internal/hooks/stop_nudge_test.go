package hooks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNudgeAskIsTheQuestionAReplyEndsOn(t *testing.T) {
	for final, want := range map[string]string{
		"It's building now.\n\n**Shall I merge 3520, 3521 and 3522?**":                     "shall i merge 3520, 3521 and 3522",
		"Built.\n\nMay I install it?\n\n- **Install, then test**\n- **Don't install yet**": "may i install it",
		"Frozen.\n\nMay I build it now? **Yes, build it**, or **no, GitHub only**.":        "may i build it now",
		"It is all old.\r\n\r\nDelete the leftover build cache (about 75 GB, permanent)?":  "delete the leftover build cache (about 75 gb, permanent)",
		"Both pass. Should I release 1.0.36 on both machines?":                             "should i release 1.0.36 on both machines",
		"Added the flag; the gate passed.":                                                 "",
		"Want the long version? It is below.\n\nThe first part.\n\nThe second part.":       "",
		"The page is at https://example.com/list?page=2 now.":                              "",
		"": "",
	} {
		if got := nudgeAsk(final); got != want {
			t.Errorf("%q: got %q, want %q", final, got, want)
		}
	}
}

// The nudge grants nothing: destructive, outward-facing and costly steps stay
// with the user.
func TestNudgeTextGrantsNothing(t *testing.T) {
	for _, text := range []string{nudgeText, nudgeAgain} {
		for _, want := range []string{"legion nudge:", "changes no approval rule", "do nothing destructive, outward-facing or costly", "do not widen the scope"} {
			if !strings.Contains(text, want) {
				t.Errorf("the nudge no longer says %q", want)
			}
		}
	}
}

// On 30 December the nudge told agents to answer `Done.` without repeating their
// report, and the user saw only that word. On 31 December it told them to give
// the full answer again, and an agent copied 350 words to change two sections.
func TestNudgeTextKeepsTheAnswer(t *testing.T) {
	for _, text := range []string{nudgeText, nudgeAgain} {
		if !strings.Contains(text, "what is new since your previous reply") || strings.Contains(text, "do not repeat your report") || strings.Contains(text, "start your reply with") {
			t.Errorf("the nudge costs the user the answer: %q", text)
		}
		if !strings.Contains(text, "Do not copy your previous reply") || strings.Contains(text, "full answer again") {
			t.Errorf("the nudge makes the agent copy its reply: %q", text)
		}
	}
	if !strings.Contains(nudgeText, "what you checked and what it showed") || !strings.Contains(nudgeText, "never send a bare `Done.`") {
		t.Errorf("the nudge no longer asks what the check showed: %q", nudgeText)
	}
}

// On 28 December one chat put the same question to the user 13 times while other
// chats' messages woke it.
func TestStopNudgeAsksWhetherTheAgentIsDone(t *testing.T) {
	ctx, db, cfg := context.Background(), installDB(t), DefaultHookConfig()
	final := ""
	env := Envelope{Host: HostClaude, Event: "stop", Session: "s1", FinalMessage: &final}
	finding := StopResult{Module: "stop_verify", Reopen: true, Reason: "Tests weakened"}
	stop := func(text string, second bool, more ...StopResult) HookResult {
		t.Helper()
		final, env.StopReentry = text, second
		if nudge, ok := liveStopNudge(ctx, db, env, cfg); ok {
			more = append(more, nudge)
		}
		got, err := arbitrateConfiguredStop(ctx, db, env, more)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	const ask = "Can HeardRight use your 99 saved dictations as the final polish test?"
	for i, c := range []struct {
		final, reason string
		second        bool
	}{
		{"Recorded. " + ask, nudgeText, false},
		{"It is private speech, so it is yours. " + ask, "", true},
		{"Nothing new.", "", false},
		{"Merged.\n\nWhich of the two logos do you like better?", nudgeText, false},
		{"Merged.\n\nCan HeardRight use your 99 saved dictations as its final polish test?", nudgeAgain, false},
		// The hook does not read the answer: a reply after a nudge is let through whatever it says.
		{"No, I stopped early. I should have run the tests.", "", true},
		{"**Not done:** the Mac is left.", "", true},
		{"No change; waiting on RightKit's publications.", "", true},
		{"Not done.", "", true},
		{"No failures; both pass.", "", false},
		{"Done.", "", true},
		{"Waiting: the build runs until 14:00.", "", true},
	} {
		if got := stop(c.final, c.second); got.Reason != c.reason || (got.Decision == "deny") != (c.reason != "") {
			t.Errorf("stop %d %q: %+v", i+1, c.final, got)
		}
	}
	if got := stop("Done.", true, finding); got.Decision != "deny" || got.Reason != finding.Reason {
		t.Errorf("a finding after a nudge did not reopen: %+v", got)
	}
	if got := stop("Done.", true, finding); got.Decision != "allow" {
		t.Errorf("reopened twice for a finding: %+v", got)
	}
	seedInstallTurn(t, db, "s1", 2)
	for _, c := range []struct {
		calls  int
		reason string
	}{{nudgeLong - 1, ""}, {nudgeLong, nudgeText}, {nudgeLong + 1, ""}, {2 * nudgeLong, nudgeText}} {
		if _, err := db.Exec("UPDATE turns SET turn_calls=? WHERE session='s1' AND turn=2", c.calls); err != nil {
			t.Fatal(err)
		}
		if got := stop("Built and installed.", false); got.Reason != c.reason {
			t.Errorf("a report after %d calls: %+v", c.calls, got)
		}
	}
	if got := stop("Merged.\n\n"+ask, false); got.Reason != nudgeText {
		t.Errorf("the user wrote since: %+v", got)
	}
	cfg = map[string]any{"stop_nudge": map[string]any{"enabled": false}}
	if got := stop(ask, false); got.Decision != "allow" {
		t.Errorf("nudged while turned off: %+v", got)
	}
}

func TestCodexCompletionReminderIsContextOnly(t *testing.T) {
	ctx, db, cfg := context.Background(), installDB(t), DefaultHookConfig()
	root := t.TempDir()
	for i, tc := range []struct {
		host   string
		before int
		on     bool
		want   string
	}{
		{HostCodex, nudgeLong - 2, true, ""},
		{HostCodex, nudgeLong - 1, true, "Before replying, check the full request, prior approvals and evidence. Finish authorized work and report any remaining blocker. No new permissions."},
		{HostCodex, nudgeLong, true, ""},
		{HostCodex, 2*nudgeLong - 1, true, ""},
		{HostClaude, nudgeLong - 1, true, ""},
		{HostCodex, nudgeLong - 1, false, ""},
	} {
		if _, err := db.Exec("UPDATE turns SET turn_calls=? WHERE session='s1'", tc.before); err != nil {
			t.Fatal(err)
		}
		cfg["stop_nudge"] = map[string]any{"enabled": tc.on}
		env := loopEdit(root, string(rune('a'+i))+".go")
		env.Host = tc.host
		got, err := liveLoopGuardCfg(ctx, db, env, cfg)
		if err != nil || got.Context != tc.want || got.Decision != "" || got.Reason != "" {
			t.Fatalf("case %d: %+v %v", i, got, err)
		}
	}
}

func TestCodexStopKeepsCompletedAnswerVisible(t *testing.T) {
	ctx, db, cfg := context.Background(), installDB(t), DefaultHookConfig()
	seedInstallTurn(t, db, "codex-report", 1)
	if _, err := db.Exec("UPDATE turns SET turn_calls=? WHERE session='codex-report'", 2*nudgeLong); err != nil {
		t.Fatal(err)
	}
	final := ""
	env := Envelope{Host: HostCodex, Event: "stop", Session: "codex-report", FinalMessage: &final}
	for _, report := range []string{"Signed and verified.", "What changed? The tests pass.", "Why?\n\nThe build passed."} {
		final = report
		if got, ok := liveStopNudge(ctx, db, env, cfg); ok {
			t.Fatalf("reopened completed answer: %+v", got)
		}
	}
	finding := StopResult{Module: "stop_verify", Reopen: true, Reason: "Tests weakened"}
	if got, err := arbitrateConfiguredStop(ctx, db, env, []StopResult{finding}); err != nil || got.Reason != finding.Reason {
		t.Fatalf("integrity finding lost: %+v %v", got, err)
	}
	final = "**Which target should I use?**"
	for _, want := range []string{"Check prior approval", "Already asked"} {
		got, ok := liveStopNudge(ctx, db, env, cfg)
		if !ok || !strings.Contains(got.Reason, want) || len(got.Reason) > 160 || !strings.Contains(got.Reason, "No new permissions") {
			t.Fatalf("wrong Codex question feedback: %+v", got)
		}
		liveRecordNudge(ctx, db, env, got.Why)
	}
	env.StopReentry = true
	if _, ok := liveStopNudge(ctx, db, env, cfg); ok {
		t.Fatal("reopened Codex continuation")
	}
}

func TestNudgeWithoutAStoreReadsTheTranscript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	write := func(lines ...string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const (
		user  = `{"type":"user","message":{"content":"release it"}}`
		reply = `{"type":"assistant","message":{"content":[{"type":"text","text":"Built.\n\nPublish it now?"}]}}`
		fed   = `{"type":"user","message":{"content":"Stop hook feedback:\nlegion nudge: are you done?"}}`
		woken = `{"type":"user","message":{"content":"<task-notification>done</task-notification>"}}`
	)
	final := "Still built.\n\nPublish it now?"
	env := Envelope{Host: HostClaude, Event: "stop", Session: "s5", FinalMessage: &final, TranscriptPath: path}
	for _, c := range []struct {
		why   string
		lines []string
	}{
		{"ask", []string{user, reply}},
		{"again", []string{user, reply, fed, reply, woken, reply}},
		{"ask", []string{user, reply, fed, reply, user, reply}},
		{"", []string{reply}},
	} {
		write(c.lines...)
		if got, _ := liveStopNudge(context.Background(), nil, env, DefaultHookConfig()); got.Why != c.why {
			t.Errorf("%q: got why=%q, want %q", c.lines, got.Why, c.why)
		}
	}

	const calls = `{"source":"MODEL","type":"PLANNER_RESPONSE","content":"Checking.","tool_calls":[{"name":"run_command"}]}`
	write(calls, `{"source":"MODEL","type":"PLANNER_RESPONSE","content":"Built. Publish it now?"}`, `{"source":"SYSTEM","type":"SYSTEM_MESSAGE","content":"x"}`)
	if got := agyFinalMessage(path); got == nil || *got != "Built. Publish it now?" {
		t.Errorf("Antigravity's last reply: %v", got)
	}
	if write(calls); agyFinalMessage(path) != nil {
		t.Error("a turn that ends on a tool call has no final message")
	}
}
