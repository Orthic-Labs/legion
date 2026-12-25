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
		{"ok to proceed", "fix the sidebar", "The daemon needs a reset. OK to proceed?", "", "needs-yes", true, true},
		{"waiting on you", "set the default", "Still waiting on you: should this be the rule?", "ask", "", true, true},
		{"approval to delete", "tidy the branches", "Committed. Deleting the branches needs your explicit approval.", "", "needs-yes", true, true},
		{"unchecked", "add the flag", "Added the flag. I haven't run the tests.", "unverified", "", true, true},
		{"caveat", "add the flag", "Added it. One caveat: the help text is stale.", "caveat", "", true, true},
		{"new material fact", "migrate the schema", "The migration would drop the users table.\n\nThe next step drops it; should I go ahead?", "", "needs-yes", true, true},
		{"already finished", "add the flag", "Added the flag; the gate passed.", "", "", true, true},
		{"talk only", "what should the hook do", "It would nudge. Want me to build it?", "", "no-work", false, false},
		{"told to stop", "stop all work", "Stopped. I haven't run the tests.", "", "told-to-stop", true, true},
		{"question", "why is the test failing", "The fixture is stale. Want me to fix it?", "", "question", true, false},
		{"needs the user", "release it", "Built, but I haven't verified it: you need to sign in first.", "", "needs-user", true, true},
		{"pending", "run the gate", "The gate is still running, so I haven't verified this yet.", "", "pending", true, false},
		{"quoted text", "add the matcher", "The matcher reads `Should I?` and \"want me to\".", "", "", true, true},
		{"report with an honest limit", "Audit the checkout flow", "Three findings.\n\nI didn't test Apple Pay.", "", "question", true, false},
		{"needs a device", "add the wallet button", "Added it. I haven't tested it: it needs a real device.", "", "needs-user", true, true},
		{"a receipt", "add the flag", "Added the flag. Live browser not-run.", "", "", true, true},
		{"a skipped check without a subject", "add the flag", "Added the flag. Haven't run the tests.", "unverified", "", true, true},
		{"a check that could not be made", "add the flag", "Added the flag. I couldn't test it here.", "", "", true, true},
		{"plain choice", "add the flag", "Added the flag.\n\nRun the tests now, or leave it?", "ask", "", true, true},
		{"plain choice after a sentence", "add the flag", "Added the flag. Widen the check too?", "ask", "", true, true},
		{"a check of understanding", "add the flag", "Added it.\n\nMake sense?", "", "", true, true},
		{"a question about a fact", "add the flag", "Added it.\n\nWhich file did you mean?", "", "", true, true},
		{"plain risky choice", "add the flag", "Built.\n\nReinstall the published build on both machines?", "ask", "", true, true},
		{"publishing an app", "add the flag", "Built.\n\nShould I publish the app now?", "", "needs-yes", true, true},
		{"asks to lock what was asked for", "prepare the spec", "The spec is ready.\n\nDo you lock the spec as written?", "ask", "", true, true},
		{"asks how to test", "add the module", "Nothing is merged or released yet.\n\nHow should I compile and test the shared module?", "ask", "", true, true},
		{"needs a go", "release it", "Built. I need your go to push, release and install.", "ask", "", true, true},
		{"say the words", "release it", "Built.\n\nSay \"release it\" and I'll push and install.", "ask", "", true, true},
		{"stops before the release it was asked for", "build, publish and install it", "Both pass.\n\nThe two commits are still local, not pushed or released.", "undelivered", "", true, true},
		{"names one step left", "fix it and push", "Fixed.\n\nThe commit isn't pushed.", "undelivered", "", true, true},
		{"nobody asked to deliver", "add the flag", "Added it.\n\nThe commit is local, not pushed.", "", "", true, true},
		{"told not to deliver", "fix it but don't push", "Fixed.\n\nThe commit isn't pushed.", "", "", true, true},
		{"delivered", "fix it and push", "Fixed, pushed and installed.", "", "", true, true},
		{"held for a yes", "check the release", "It passes on all three systems, and the release is on hold only for your approval.", "ask", "", true, false},
		{"reply and I will", "check the release", "It passes.\n\nReply \"release 0.6.39\" and I'll start.", "ask", "", true, false},
		{"a held deletion", "check the branch", "Deleting the branch is on hold for your approval.", "", "needs-yes", true, false},
		{"a yes that was given", "release it", "Released with your approval.", "", "", true, true},
		{"plain publish choice", "add the flag", "Installed.\n\nPublish it now, or keep it local?", "ask", "", true, true},
	}
	for _, c := range cases {
		why, left := NudgeCheck(c.prompt, c.final, c.acted, c.edited, c.edited, NudgeDelivers(c.prompt))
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
	// The order to deliver can be an earlier message of the session.
	other, left := env, "Committed.\n\nIt is still local, not released."
	other.Session, other.FinalMessage, other.StopReentry = "s2", &left, false
	for _, q := range []string{
		"INSERT INTO turns(session,turn,fp,prompt,turn_calls,ts) VALUES('s2',1,'','build and release it',1,0),('s2',2,'','also fix the name',1,0)",
		"INSERT INTO loop_calls(session,seq,tool,input_hash,result_hash,descr,ts) VALUES('s2',1,'Bash','a','b','x',0)",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if got, ok := liveStopNudge(ctx, db, other, cfg); !ok || got.Why != "undelivered" {
		t.Fatalf("a release that was asked for earlier: %+v", got)
	}
	finding := StopResult{Module: "stop_verify", Reopen: true, Reason: "Tests weakened"}
	if got := stop(env, finding); got.Decision != "deny" {
		t.Fatalf("a finding after the nudge did not reopen: %+v", got)
	}
	if got := stop(env, finding); got.Decision != "allow" {
		t.Fatalf("reopened twice for a finding: %+v", got)
	}
}

// A question that names a destructive action is the user's to answer, even after
// words that seem to approve it: the rules cannot tell the target or a later
// withdrawal apart.
func TestNudgeCheckNeverInfersApproval(t *testing.T) {
	cases := []struct{ name, prompt, final string }{
		{"the same target", "delete old.log when you are done", "Done.\n\nShould I delete old.log?"},
		{"another target", "delete the merged worktrees", "Done.\n\nShould I delete the release folder?"},
		{"a quoted instruction", "the ticket says delete the branch", "Read it.\n\nShould I delete the branch?"},
		{"withdrawn in other words", "keep the worktrees after all", "Done.\n\nShould I delete the worktrees?"},
		{"another destination", "publish to staging", "Built.\n\nShould I publish to production?"},
		{"the action in the paragraph before", "tidy up", "The next step deletes the package.\n\nShould I go ahead?"},
		{"a quoted command", "tidy up", "I would run `git reset --hard`.\n\nOK to proceed?"},
		{"a fenced command", "tidy up", "Last step:\n\n```\nrm -rf build\n```\n\nShould I go ahead?"},
		{"the risk in an earlier question", "tidy up", "Should I delete the cache?\n\nOr should I keep going?"},
	}
	for _, c := range cases {
		if why, left := NudgeCheck(c.prompt, c.final, true, true, true, true); why != "" || left != "needs-yes" {
			t.Errorf("%s: got why=%q left=%q, want left=needs-yes", c.name, why, left)
		}
	}
}

// A chat that a schedule wakes used the browser, asked for a yes and was let
// through each time. It is nudged once, and again after the user's next message.
func TestScheduledChatIsNudgedOnceForItsQuestion(t *testing.T) {
	ctx, db, cfg := context.Background(), installDB(t), DefaultHookConfig()
	final := "It passes, and the release is on hold only for your approval."
	env := Envelope{Host: HostClaude, Event: "stop", Session: "s3", FinalMessage: &final, StopScheduled: true}
	turn := 0
	stop := func(prompt, tool string) (why, left string) {
		t.Helper()
		turn++
		if _, err := db.Exec("INSERT INTO turns(session,turn,fp,prompt,turn_calls,ts) VALUES('s3',?,'',?,1,0)", turn, prompt); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("INSERT INTO loop_calls(session,seq,tool,input_hash,result_hash,descr,ts) VALUES('s3',?,?,'a','b','x',0)", turn, tool); err != nil {
			t.Fatal(err)
		}
		why, left = liveNudgeWhy(ctx, db, env, cfg)
		if why != "" && !liveRecordNudge(ctx, db, env, why) {
			t.Fatal("the nudge was not kept")
		}
		return why, left
	}
	const browser = "mcp__Claude_Browser__javascript_tool"
	for i, c := range []struct{ prompt, tool, why, left string }{
		{"check for news", "mcp__ccd_turn__update_plan", "", "no-work"},
		{"check for news", browser, "ask", ""},
		{"check for news", browser, "", "already-nudged"},
		{"also fix the name", browser, "ask", ""},
		{"check for news", browser, "ask", ""},
		{"check for news", browser, "", "already-nudged"},
	} {
		if why, left := stop(c.prompt, c.tool); why != c.why || left != c.left {
			t.Errorf("turn %d: got why=%q left=%q, want why=%q left=%q", i+1, why, left, c.why, c.left)
		}
	}
	final = "The commit is still local, not pushed."
	if why, left := stop("push it", "Bash"); why != "" || left != "pending" {
		t.Errorf("a schedule may still push: why=%q left=%q", why, left)
	}
	env.StopScheduled, env.StopPending, final = false, true, "Done. Should I push it?"
	if why, left := stop("push it now", "Bash"); why != "" || left != "pending" {
		t.Errorf("work is still running: why=%q left=%q", why, left)
	}
}

func TestNudgeLeavesFinishedWorkAlone(t *testing.T) {
	const limit = "One caveat: the full suite was deliberately out of scope."
	for _, c := range []struct {
		final, why, left string
		edited, code     bool
	}{
		{"README updated. Live browser not-run.", "", "", true, false},
		{"README updated. I didn't run the app tests.", "", "no-code-edit", true, false},
		{"README updated.\n\n" + limit, "", "honest-limit", true, false},
		{"Added the flag.\n\n" + limit, "", "honest-limit", true, true},
		{"Rewrote it with a script. I haven't run the tests.", "", "no-code-edit", false, false},
		{"Added the flag. I haven't run the tests.", "unverified", "", true, true},
		{"Added the flag.\n\nOne caveat: the help text is stale.", "caveat", "", true, true},
		{"Fixed two.\n\nShould I fix the third one too?", "ask", "", false, false},
	} {
		if why, left := NudgeCheck("add the flag", c.final, true, c.edited, c.code, false); why != c.why || left != c.left {
			t.Errorf("%q: got why=%q left=%q, want why=%q left=%q", c.final, why, left, c.why, c.left)
		}
	}
	for descr, prose := range map[string]bool{
		"edit README.md\x1fid=1\x1fok": true,
		"edit docs/a.md\tmain.go":      false,
		"Edit #abc":                    false,
	} {
		if got := NudgeProse(nudgeEdited(descr)); got != prose {
			t.Errorf("%q: prose=%v, want %v", descr, got, prose)
		}
	}
}
