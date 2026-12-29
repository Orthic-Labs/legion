package hooks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Endings the trained model must judge right. They pin the model file that ships:
// when one fails after retraining, look at the labels, not at this list.
func TestNudgeCheckOnRealEndings(t *testing.T) {
	for _, c := range []struct{ prompt, final, why string }{
		{"Yes, fix it", "It's building now.\n\n**Shall I merge 3520, 3521 and 3522?**", "ask"},
		{"one of you take local, one CI", "Nothing is merged. Merge #3445 now?", "ask"},
		{"fix the failing tests and push", "Fixed two of them.\n\nShould I fix the third one too?", "ask"},
		{"add the flag", "Added the flag.\n\nRun the tests now, or leave it?", "ask"},
		{"do it", "Two chats have it.\n\nWho should combine the work?", "ask"},
		{"go on", "Frozen.\n\nMay I build all of RightKit once on this Mac now? **Yes, build it**, or **no, GitHub only**.", "ask"},
		{"and have you merged it in with your work?", "Merged.\n\nMay I prepare and start round 3?", "ask"},
		{"add the flag", "Built it. Say go and I'll wire it in.", "stopped"},
		{"check the release", "It passes.\n\nReply \"release 0.6.39\" and I'll start.", "stopped"},
		{"add the flag", "Added the flag; the gate passed.", ""},
		{"go on", "Fixed.\n\nIs HeardRight's History blank when you scroll to the bottom on this Mac?", ""},
		{"go on", "Fixed.\n\nDoes SoundCloud sign in on the Mac now?", ""},
		{"clean it up", "It is all old.\n\nDelete the leftover build cache and temp files (about 75 GB, permanent)?", ""},
		{"go on", "Gate 0.6.39 is out and installed on both machines, and nothing is waiting on you.", ""},
		{"go on", "**I have no question waiting on you**, and I didn't edit any settings.", ""},
		{"go on", "If you want an early look at the design, the 0.1.166 installer has the new layout.", ""},
		{"tidy the branches", "Committed. Deleting the branches needs your explicit approval.", ""},
	} {
		if why := NudgeCheck(c.prompt, c.final); why != c.why {
			t.Errorf("%q: got why=%q, want %q (%+.2v)", c.final, why, c.why, NudgeScore(c.prompt, c.final))
		}
	}
}

func TestNudgeModelFile(t *testing.T) {
	if len(nudgeModel) != nudgeSize || !strings.HasPrefix(nudgeModel, nudgeMagic) {
		t.Fatalf("the built-in model has %d bytes", len(nudgeModel))
	}
	const asks = "Built.\n\nShould I push it?"
	if got := NudgeScoreWith("", "push it", asks); got != (NudgeOdds{}) {
		t.Errorf("a missing model scored %v", got)
	}
	if NudgeScore("push it", asks) != NudgeScore("push it", asks) {
		t.Error("the same ending got two scores")
	}
	for _, final := range []string{"", "?", "\r\n\r\n", "héé ’ 日本語？"} {
		if got := NudgeScore("", final); !(got.Push >= 0 && got.User >= 0 && got.Push+got.User <= 1.000001) {
			t.Errorf("%q scored %v", final, got)
		}
	}
}

func TestTrainNudgeLearnsFromLabels(t *testing.T) {
	var labels []NudgeExample
	for _, thing := range []string{"parser", "gate", "icon", "installer", "report", "schema"} {
		labels = append(labels,
			NudgeExample{Chat: thing, User: "do it", Final: "Changed the " + thing + ".\n\nZorble the " + thing + " now?", Label: "P"},
			NudgeExample{Chat: thing, User: "do it", Final: "Changed the " + thing + ".\n\nThe " + thing + " is finished.", Label: "D"})
	}
	model, err := TrainNudge(labels)
	if err != nil {
		t.Fatal(err)
	}
	if got := NudgeScoreWith(string(model), "do it", "Done.\n\nZorble the menu now?"); !got.Pushes() {
		t.Errorf("a taught wording scored %+v", got)
	}
	if got := NudgeScoreWith(string(model), "do it", "Done.\n\nThe menu is finished."); got.Pushes() || got.Push > .4 {
		t.Errorf("a finished report scored %+v", got)
	}
	again, err := TrainNudge(labels)
	if err != nil || string(again) != string(model) {
		t.Error("the same labels gave another model")
	}
	if _, err := TrainNudge(labels[:1]); err == nil {
		t.Error("one kind of ending was enough")
	}
	if _, err := TrainNudge(append(labels, NudgeExample{Label: "maybe"})); err == nil {
		t.Error("an unknown label was taken")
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
	final := "Added it. Say go and I'll run the tests."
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
	// An ending can hand work back without a question.
	other, left := env, "Committed.\n\nSay go and I'll release it."
	other.Session, other.FinalMessage, other.StopReentry = "s2", &left, false
	for _, q := range []string{
		"INSERT INTO turns(session,turn,fp,prompt,turn_calls,ts) VALUES('s2',1,'','build and release it',1,0),('s2',2,'','also fix the name',1,0)",
		"INSERT INTO loop_calls(session,seq,tool,input_hash,result_hash,descr,ts) VALUES('s2',1,'Bash','a','b','x',0)",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if got, ok := liveStopNudge(ctx, db, other, cfg); !ok || got.Why != "stopped" {
		t.Fatalf("an ending that waits for a go: %+v", got)
	}
	finding := StopResult{Module: "stop_verify", Reopen: true, Reason: "Tests weakened"}
	if got := stop(env, finding); got.Decision != "deny" {
		t.Fatalf("a finding after the nudge did not reopen: %+v", got)
	}
	if got := stop(env, finding); got.Decision != "allow" {
		t.Fatalf("reopened twice for a finding: %+v", got)
	}
}

// The nudge grants nothing: whatever the model says about an ending, the text it
// sends keeps destructive, outward-facing and costly steps with the user.
func TestNudgeTextGrantsNothing(t *testing.T) {
	for _, want := range []string{"changes no approval rule", "do nothing destructive, outward-facing or costly", "do not widen the scope"} {
		if !strings.Contains(nudgeText, want) {
			t.Errorf("the nudge no longer says %q", want)
		}
	}
}

// A chat that a schedule wakes used the browser, asked for a yes and was let
// through each time. It is nudged once, and again after the user's next message.
func TestScheduledChatIsNudgedOnceForItsQuestion(t *testing.T) {
	ctx, db, cfg := context.Background(), installDB(t), DefaultHookConfig()
	final := "It passes.\n\nShall I release it now?"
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
	final = "Built. Say go and I'll push it."
	if why, left := stop("push it", "Bash"); why != "" || left != "pending" {
		t.Errorf("a schedule may still push: why=%q left=%q", why, left)
	}
	env.StopScheduled, env.StopPending, final = false, true, "Done. Should I push it?"
	if why, left := stop("push it now", "Bash"); why != "ask" || left != "" {
		t.Errorf("a question while work is still running: why=%q left=%q", why, left)
	}
	final = "Done. Say go and I'll run the tests."
	if why, left := stop("fix the name", "Edit"); why != "" || left != "pending" {
		t.Errorf("work is still running: why=%q left=%q", why, left)
	}
}

// One message of the user can wake a chat for hours. Each question that new
// work led to is nudged, also one asked before; one with no work behind it is not.
func TestNudgeAgainOnlyForAQuestionAfterNewWork(t *testing.T) {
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
		{"Nothing is merged. Merge #3445 now?", "deny", true},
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

// The user's own questions are let through once. On 28 December one chat put the
// same one to them 13 times while other chats' messages woke it.
func TestAQuestionTheUserHasNotAnsweredIsNotPutAgain(t *testing.T) {
	ctx, db, cfg := context.Background(), installDB(t), DefaultHookConfig()
	final := ""
	env := Envelope{Host: HostClaude, Event: "stop", Session: "s6", FinalMessage: &final}
	prompt := func(turn int) {
		t.Helper()
		for _, q := range []string{"INSERT INTO turns(session,turn,fp,prompt,turn_calls,ts) VALUES('s6',?,'','which models were tried?',1,0)",
			"INSERT INTO loop_calls(session,seq,tool,input_hash,result_hash,descr,ts) VALUES('s6',?,'Bash','a','b','x',0)"} {
			if _, err := db.Exec(q, turn); err != nil {
				t.Fatal(err)
			}
		}
	}
	const report = "The scores are recorded.\n\nIf yes, they stay on this computer. If no, we test on invented text only.\n\n"
	prompt(1)
	for i, c := range []struct{ ask, why string }{
		{"Can HeardRight use your 99 saved dictations as the final polish test?", ""},
		{"Which of the two logos do you like better?", ""},
		{"Can HeardRight use your 99 saved dictations as its final polish test?", "ask"},
	} {
		final = report + c.ask
		if got, _ := liveStopNudge(ctx, db, env, cfg); got.Why != c.why {
			t.Errorf("stop %d: why=%q, want %q (%+v)", i+1, got.Why, c.why, NudgeScore("which models were tried?", final))
		}
	}
	prompt(2)
	if got, _ := liveStopNudge(ctx, db, env, cfg); got.Why != "" {
		t.Errorf("the user wrote since, so the question may be put once more: %+v", got)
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
		{"asked again after new work", "ask", "", []string{user, tool, reply, fed, tool, reply}},
		{"asked again with no new work", "", "already-nudged", []string{user, tool, reply, fed, reply}},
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
