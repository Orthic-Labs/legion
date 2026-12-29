package hooks

import (
	"context"
	"testing"
)

func TestArbitrateLiveStopReopensOnceForARecordedFinding(t *testing.T) {
	results := []StopResult{
		{Reopen: true, Reason: "Tests weakened: test_m.py:3.", Kind: "integrity"},
		{Reason: "Outside the active plan: extra.go.", Kind: "drift"},
	}
	got, err := arbitrateLiveStop(context.Background(), nil, Envelope{}, results)
	if err != nil || got.Decision != "deny" || got.Reason != "Tests weakened: test_m.py:3." {
		t.Fatalf("a recorded finding reopens the turn with its own reason: got=%+v err=%v", got, err)
	}
	got, err = arbitrateLiveStop(context.Background(), nil, Envelope{StopReentry: true}, results)
	if err != nil || got.Decision != "allow" || got.UserMessage != "" {
		t.Fatalf("the reopen stays bounded to one per turn: got=%+v err=%v", got, err)
	}
}

func TestArbitrateLiveStopLetsANoteThroughWithoutReopening(t *testing.T) {
	db := installDB(t)
	message := "The build failed: undefined name parse in a.go."
	results := []StopResult{
		{Reason: "Cleanup: debug print in a.go.", Kind: "cleanup"},
		{Reason: "Recorded: the turn changed UI files; no rendered capture of them is recorded.", Kind: "designer"},
		{Reason: "Supervision is pending, so this work is not complete.", Kind: "supervision"},
	}
	got, err := arbitrateLiveStop(context.Background(), db, Envelope{Session: "s1", FinalMessage: &message}, results)
	if err != nil || got.Decision != "allow" {
		t.Fatalf("a turn that reports a failure ends; notes do not reopen it: got=%+v err=%v", got, err)
	}
	if got.UserMessage != "Supervision is pending, so this work is not complete." {
		t.Fatalf("only supervision is for the person: %q", got.UserMessage)
	}
	var data string
	if err := db.QueryRow(`SELECT data_json FROM events WHERE kind = 'stop_note'`).Scan(&data); err != nil {
		t.Fatal(err)
	}
	if want := `{"notes":["Cleanup: debug print in a.go.","Recorded: the turn changed UI files; no rendered capture of them is recorded."]}`; data != want {
		t.Fatalf("recorded notes = %s, want %s", data, want)
	}
}

func TestStopChecksWithoutAStoreFindNothing(t *testing.T) {
	got, err := liveStopChecksCfg(context.Background(), nil, nil, Envelope{}, DefaultHookConfig())
	if err != nil || len(got) != 0 {
		t.Fatalf("a missing store is not a reason to reopen a turn: got=%+v err=%v", got, err)
	}
}
