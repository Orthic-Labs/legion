package hooks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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
		why, left := NudgeCheck(c.prompt, c.final, c.acted, c.edited, c.edited)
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
		if why, left := NudgeCheck(c.prompt, c.final, true, true, true, "release it"); why != "" || left != "needs-yes" {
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
	if why, left := stop("push it now", "Bash"); why != "ask" || left != "" {
		t.Errorf("a question while work is still running: why=%q left=%q", why, left)
	}
	final = "Done. I haven't run the tests."
	if why, left := stop("fix the name", "Edit"); why != "" || left != "pending" {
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
		if why, left := NudgeCheck("add the flag", c.final, true, c.edited, c.code); why != c.why || left != c.left {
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

// Endings of real chats, 25 to 27 December, that the nudge let through, and the
// ones it interrupted for nothing.
func TestNudgeCheckOnRealEndings(t *testing.T) {
	const order = "build, publish and install it"
	for _, c := range []struct{ prompt, final, why, left string }{
		{"Yes, fix it", "It's building now.\n\n**Shall I merge 3520, 3521 and 3522?**", "ask", ""},
		{"one of you take local, one CI", "Nothing is merged. Merge #3445 now?", "ask", ""},
		{"let it process", "Both pass.\n\nShould HeardRight's 40 past failures be moved into the new skill next?", "ask", ""},
		{"do it", "The pass is old.\n\nRenew the test pass on this PC?", "ask", ""},
		{"do it", "It is ready.\n\nOK to reinstall the signing helper on your Mac?", "ask", ""},
		{"do it", "Found it.\n\nLet the gate's end-to-end tests use their own compile queue, against its current rule?", "ask", ""},
		{"do it", "Two chats have it.\n\nWho should combine the work?", "ask", ""},
		{"do it", "You can answer \"Yes, upload it\" or \"Not yet\". Upload HeardRight Mac 0.1.281 to R2 now?", "ask", ""},
		{"go on", "Frozen.\n\nMay I build all of RightKit once on this Mac now? **Yes, build it**, or **no, GitHub only**.", "ask", ""},
		{"go on", "Both pass.\n\n**What should I do with the two fixes?**\n1. **Push and test:** start one run.\n2. **Keep it local:** no push.", "ask", ""},
		{"and have you merged it in with your work?", "Merged.\n\nMay I prepare and start round 3?", "ask", ""},
		{"go on", "The first run was blocked, so you need to know this.\n\nShould a desktop release need only the desktop parts to pass?", "ask", ""},
		{"go on", "Fixed.\n\nIs HeardRight's History blank when you scroll to the bottom on this Mac?", "", ""},
		{"go on", "Fixed.\n\nDoes SoundCloud sign in on the Mac now?", "", ""},
		{"go on", "Ready.\n\nHave you stored the R2 token on the Mac again?", "", ""},
		{"clean it up", "It is all old.\n\nDelete the leftover build cache and temp files (about 75 GB, permanent)?", "", "needs-yes"},
		{"go on", "Gate 0.6.39 is out and installed on both machines, and nothing is waiting on you.", "", ""},
		{"go on", "**I have no question waiting on you**, and I didn't edit any settings.", "", ""},
		{"go on", "If you want an early look at the design, the 0.1.166 installer has the new layout.", "", ""},
		{"go on", "Floof's report will appear in its own chat, so tell me when it's there.", "", ""},
		{"go on", "Why did it fail? The fixture was stale, and it is fixed.", "", ""},
	} {
		if why, left := NudgeCheck(c.prompt, c.final, true, false, false, order); why != c.why || left != c.left {
			t.Errorf("%q: got why=%q left=%q, want why=%q left=%q", c.final, why, left, c.why, c.left)
		}
	}
}

// One message of the user can wake a chat for hours. Each new question that new
// work led to is nudged; the same question, or one with no work behind it, is not.
func TestNudgeAgainOnlyForANewQuestionAfterNewWork(t *testing.T) {
	ctx, db, cfg := context.Background(), installDB(t), DefaultHookConfig()
	final := ""
	env := Envelope{Host: HostClaude, Event: "stop", Session: "s4", FinalMessage: &final, StopPending: true}
	if _, err := db.Exec("INSERT INTO turns(session,turn,fp,prompt,turn_calls,reopened,ts) VALUES('s4',1,'','release it',0,1,0)"); err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct {
		final, decision string
		work            bool
	}{
		{"Merge #3445 now?", "deny", true},
		{"Merge #3446 now?", "allow", false},
		{"Nothing is merged. Merge #3445 now?", "allow", true},
		{"Merge #3446 now?", "deny", true},
	} {
		final = c.final
		if c.work {
			for _, q := range []string{"UPDATE turns SET turn_calls=turn_calls+1 WHERE session='s4'",
				"INSERT INTO loop_calls(session,seq,tool,input_hash,result_hash,descr,ts) SELECT 's4',COUNT(*)+1,'Bash','a','b','x',0 FROM loop_calls WHERE session='s4'"} {
				if _, err := db.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
		}
		var results []StopResult
		if nudge, ok := liveStopNudge(ctx, db, env, cfg); ok {
			results = append(results, nudge)
		}
		if got, err := arbitrateConfiguredStop(ctx, db, env, results); err != nil || got.Decision != c.decision {
			t.Errorf("stop %d %q: %+v %v, want %s", i+1, c.final, got, err, c.decision)
		}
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
		tool  = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{}}]}}`
		reply = `{"type":"assistant","message":{"content":[{"type":"text","text":"Built.\n\nPublish it now?"}]}}`
		fed   = `{"type":"user","message":{"content":"Stop hook feedback:\nlegion nudge: before you end the turn"}}`
	)
	final := "Built.\n\nPublish it now?"
	env := Envelope{Host: HostClaude, Event: "stop", Session: "s5", FinalMessage: &final, TranscriptPath: path}
	for _, c := range []struct {
		name, why, left string
		lines           []string
	}{
		{"asked", "ask", "", []string{user, tool, reply}},
		{"asked again", "", "already-nudged", []string{user, tool, reply, fed, tool, reply}},
		{"after the user's next message", "ask", "", []string{user, tool, reply, fed, user, tool, reply}},
		{"no work", "", "no-work", []string{user, reply}},
		{"nothing typed", "", "no-record", []string{tool, reply}},
	} {
		write(c.lines...)
		if why, left := liveNudgeWhy(context.Background(), nil, env, DefaultHookConfig()); why != c.why || left != c.left {
			t.Errorf("%s: got why=%q left=%q", c.name, why, left)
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
