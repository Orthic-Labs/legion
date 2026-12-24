package hooks

import (
	"context"
	"testing"
)

func TestNudgeCheck(t *testing.T) {
	cases := []struct {
		name, prompt, final, why, left string
		acted, edited                  bool
	}{
		{"already authorized", "fix the failing tests and push", "Fixed two of them.\n\nShould I fix the third one too?", "ask", "", true, true},
		{"soft stop", "clean up the branch", "Done.\n\nLet me know if you'd like me to run the tests.", "ask", "", true, true},
		{"say go", "add the flag", "Built it. Say go and I'll wire it in.", "ask", "", true, true},
		{"want them", "fix the tests", "All pass. Nothing pushed yet. Want them pushed?", "ask", "", true, true},
		{"ok to proceed", "fix the sidebar", "The daemon needs a reset. OK to proceed?", "ask", "", true, true},
		{"waiting on you", "set the default", "Still waiting on you: should this be the rule?", "ask", "", true, true},
		{"approval to delete", "tidy the branches", "Committed. Deleting the branches needs your explicit approval.", "", "needs-yes", true, true},
		{"unchecked", "add the flag", "Added the flag. I haven't run the tests.", "unverified", "", true, true},
		{"caveat", "add the flag", "Added it. One caveat: the help text is stale.", "caveat", "", true, true},
		{"new material fact", "migrate the schema", "The migration would drop the users table.\n\nThe next step drops it; should I go ahead?", "", "needs-yes", true, true},
		{"already finished", "add the flag", "Added the flag; the gate passed.", "", "", true, true},
		{"talk only", "what should the hook do", "It would nudge. Want me to build it?", "", "no-work", false, false},
		{"told to stop", "stop all work", "Stopped. I haven't run the tests.", "", "told-to-stop", true, true},
		{"question", "why is the test failing", "The fixture is stale. Want me to fix it?", "", "question", true, false},
		{"needs the user", "release it", "Built, not verified: you need to sign in first.", "", "needs-user", true, true},
		{"pending", "run the gate", "The gate is still running, so this is not verified yet.", "", "pending", true, false},
		{"quoted text", "add the matcher", "The matcher reads `Should I?` and \"want me to\".", "", "", true, true},
		{"report with an honest limit", "Audit the checkout flow", "Three findings.\n\nApple Pay wasn't tested.", "", "question", true, false},
		{"needs a device", "add the wallet button", "Added it. It is untested: it needs a real device.", "", "needs-user", true, true},
	}
	for _, c := range cases {
		why, left := NudgeCheck([]string{c.prompt}, c.final, c.acted, c.edited)
		if why != c.why || left != c.left {
			t.Errorf("%s: got why=%q left=%q, want why=%q left=%q", c.name, why, left, c.why, c.left)
		}
	}
}

func TestStopNudgeOncePerMessageAndIntegrityStillReopens(t *testing.T) {
	ctx := context.Background()
	db := installDB(t)
	if _, err := db.Exec("UPDATE turns SET turn_calls=1, prompt='add the flag' WHERE session='s1'"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO loop_calls(session,seq,tool,input_hash,result_hash,descr,ts) VALUES('s1',1,'Edit','a','b','x',0)"); err != nil {
		t.Fatal(err)
	}
	final := "Added it. I haven't run the tests."
	env := Envelope{Host: HostClaude, Event: "stop", Session: "s1", FinalMessage: &final}
	cfg := DefaultHookConfig()
	stop := func(e Envelope, more ...StopResult) HookResult {
		t.Helper()
		results := more
		if nudge, ok := liveStopNudge(ctx, db, e, cfg); ok {
			results = append(results, nudge)
		}
		got, err := arbitrateConfiguredStop(ctx, db, e, results)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	pending := env
	pending.StopPending = true
	if got := stop(pending); got.Decision != "allow" {
		t.Fatalf("nudged with work pending: %+v", got)
	}
	if got := stop(env); got.Decision != "deny" || got.Reason != nudgeText {
		t.Fatalf("first stop: %+v", got)
	}
	env.StopReentry = true
	if got := stop(env); got.Decision != "allow" {
		t.Fatalf("second stop was nudged again: %+v", got)
	}
	finding := StopResult{Module: "stop_verify", Reopen: true, Reason: "Tests weakened"}
	if got := stop(env, finding); got.Decision != "deny" {
		t.Fatalf("a finding after the nudge did not reopen: %+v", got)
	}
	if got := stop(env, finding); got.Decision != "allow" {
		t.Fatalf("reopened twice for a finding: %+v", got)
	}
}

// An action the user's own words already ask for is not a new decision.
func TestNudgeCheckReadsWhatTheUserApproved(t *testing.T) {
	const worktrees = "Merged.\n\nShould I delete the merged worktrees?"
	cases := []struct {
		name    string
		prompts []string // newest first
		final   string
		why     string
	}{
		{"asked for in the latest message", []string{"Merge into main, then delete the merged worktrees."}, worktrees, "ask"},
		{"asked for turns ago", []string{"carry on", "merge it and remove the worktrees"}, worktrees, "ask"},
		{"withdrawn later", []string{"don't delete anything yet", "delete the worktrees"}, worktrees, ""},
		{"asked to be asked", []string{"merge, and ask me before deleting"}, worktrees, ""},
		{"never asked for", []string{"merge the branch"}, worktrees, ""},
		{"only wondered about", []string{"carry on", "should we delete old worktrees?"}, worktrees, ""},
		{"a filename in the question", []string{"delete old.log when you are done"}, "Done.\n\nShould I delete old.log?", "ask"},
		{"a filename in a wondering", []string{"carry on", "should we delete old.log?"}, "Done.\n\nShould I delete old.log?", ""},
		{"a version in the question", []string{"publish v1.0.22"}, "Built.\n\nShould I publish v1.0.22?", "ask"},
		{"money is never read as approved", []string{"buy the domain"}, "Should I buy it?", ""},
		{"credentials are never read as approved", []string{"rotate the api key"}, "Should I rotate the api key?", ""},
	}
	for _, c := range cases {
		if why, left := NudgeCheck(c.prompts, c.final, true, true); why != c.why {
			t.Errorf("%s: got why=%q left=%q, want why=%q", c.name, why, left, c.why)
		}
	}
}
