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
	if err != nil || got.Decision != "allow" || got.UserMessage != "Outside the active plan: extra.go." {
		t.Fatalf("the reopen stays bounded to one per turn: got=%+v err=%v", got, err)
	}
}

func TestArbitrateLiveStopLetsANoteThroughWithoutReopening(t *testing.T) {
	message := "The build failed: undefined name parse in a.go."
	results := []StopResult{
		{Reason: "Cleanup: debug print in a.go.", Kind: "cleanup"},
		{Reason: "Recorded: the turn changed UI files; no rendered capture of them is recorded.", Kind: "designer"},
	}
	got, err := arbitrateLiveStop(context.Background(), nil, Envelope{FinalMessage: &message}, results)
	if err != nil || got.Decision != "allow" {
		t.Fatalf("a turn that reports a failure ends; notes do not reopen it: got=%+v err=%v", got, err)
	}
	if got.UserMessage != "Cleanup: debug print in a.go. Recorded: the turn changed UI files; no rendered capture of them is recorded." {
		t.Fatalf("notes = %q", got.UserMessage)
	}
}

func TestStopChecksWithoutAStoreFindNothing(t *testing.T) {
	got, err := liveStopChecksCfg(context.Background(), nil, nil, Envelope{}, DefaultHookConfig())
	if err != nil || len(got) != 0 {
		t.Fatalf("a missing store is not a reason to reopen a turn: got=%+v err=%v", got, err)
	}
}
