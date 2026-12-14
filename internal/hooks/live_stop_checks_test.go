package hooks

import (
	"context"
	"testing"
)

func TestArbitrateLiveStopPreservesHonestCompletionClaim(t *testing.T) {
	message := "tests were not run"
	got, err := arbitrateLiveStop(context.Background(), nil, Envelope{FinalMessage: &message}, []StopResult{{Reopen: true, Reason: "unverified", Kind: "verification"}})
	if err != nil || got.Decision != "allow" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

func TestArbitrateLiveStopHonestReportExcusesOnlyVerification(t *testing.T) {
	message := "Changed the parser. Tests not run: the container is down."
	results := []StopResult{
		{Reopen: true, Reason: "Verification: tree abc1234 is unverified.", Kind: "verification"},
		{Reopen: true, Reason: "Tests weakened: test_m.py:3.", Kind: "integrity"},
		{Reopen: true, Reason: "Outside the active plan: extra.go.", Kind: "drift"},
		{Reopen: true, Reason: "You named skill legion:tdd."},
	}
	got, err := arbitrateLiveStop(context.Background(), nil, Envelope{FinalMessage: &message}, results)
	if err != nil || got.Decision != "deny" {
		t.Fatalf("an honest note must not hide the other reasons: got=%+v err=%v", got, err)
	}
	if got.Reason != "Tests weakened: test_m.py:3. Outside the active plan: extra.go. You named skill legion:tdd." {
		t.Fatalf("reason = %q", got.Reason)
	}
	got, err = arbitrateLiveStop(context.Background(), nil, Envelope{FinalMessage: &message, StopReentry: true}, results)
	if err != nil || got.Decision != "allow" {
		t.Fatalf("the reopen stays bounded to one per turn: got=%+v err=%v", got, err)
	}
}

func TestArbitrateLiveStopDeniesUnverifiedResult(t *testing.T) {
	got, err := arbitrateLiveStop(context.Background(), nil, Envelope{}, []StopResult{{Reopen: true, Reason: "missing evidence", Kind: "verification"}})
	if err != nil || got.Decision != "deny" || got.Reason != "missing evidence" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

func TestLiveStopChecksRequiresDurableStore(t *testing.T) {
	got, err := liveStopChecks(context.Background(), nil, Envelope{})
	if err != nil || len(got) != 1 || !got[0].Reopen {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}
