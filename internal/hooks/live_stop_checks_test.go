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
