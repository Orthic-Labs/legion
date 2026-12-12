package hooks

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestRunStopPlansModulesAndArbitratesInOrder(t *testing.T) {
	var called []string
	result, err := RunStop(context.Background(), Envelope{Hook: "stop", Event: "stop"}, "named_skill", func(_ context.Context, name string, _ Envelope) ([]StopResult, error) {
		called = append(called, name)
		return []StopResult{{Module: "wrong", Reopen: name == "stop_verify", Reason: name, Kind: "verification"}}, nil
	}, func(_ context.Context, _ Envelope, got []StopResult) (HookResult, error) {
		if len(got) != 3 || got[0].Module != "stop_verify" || got[1].Module != "progress" || got[2].Module != "designer" {
			t.Fatalf("results = %#v", got)
		}
		return HookResult{Decision: "deny", Reason: got[0].Reason}, nil
	})
	if err != nil || result.Decision != "deny" || !reflect.DeepEqual(called, []string{"stop_verify", "progress", "designer"}) {
		t.Fatalf("result=%#v err=%v called=%#v", result, err, called)
	}
}

func TestRunStopCollectsModuleFailureAndStillCallsArbiter(t *testing.T) {
	called := false
	result, err := RunStop(context.Background(), Envelope{Hook: "stop", Event: "stop"}, "", func(_ context.Context, name string, _ Envelope) ([]StopResult, error) {
		if name == "stop_verify" {
			return nil, errors.New("broken")
		}
		return nil, nil
	}, func(_ context.Context, _ Envelope, _ []StopResult) (HookResult, error) {
		called = true
		return HookResult{Decision: "allow"}, nil
	})
	if err == nil || !called || result.Decision != "allow" {
		t.Fatalf("result=%#v err=%v called=%v", result, err, called)
	}
}

func TestStopArbiterErrorDropsPartialDecision(t *testing.T) {
	got, err := RunStop(context.Background(), Envelope{Hook: "stop", Event: "stop"}, "", func(context.Context, string, Envelope) ([]StopResult, error) { return nil, nil }, func(context.Context, Envelope, []StopResult) (HookResult, error) {
		return HookResult{Decision: "deny"}, errors.New("incomplete")
	})
	if err == nil || got.Decision != "allow" {
		t.Fatalf("got %#v, error %v", got, err)
	}
}

func TestStopDoesNotWaitForBlockedCallbackAfterCancellation(t *testing.T) {
	for _, stage := range []string{"handler", "arbiter"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			release := make(chan struct{})
			defer close(release)
			done := make(chan error, 1)
			go func() {
				got, err := RunStop(ctx, Envelope{Hook: "stop", Event: "stop"}, "", func(context.Context, string, Envelope) ([]StopResult, error) {
					if stage == "handler" {
						cancel()
						<-release
					}
					return nil, nil
				}, func(context.Context, Envelope, []StopResult) (HookResult, error) {
					if stage == "arbiter" {
						cancel()
						<-release
					}
					return HookResult{Decision: "deny"}, nil
				})
				if got.Decision != "allow" {
					err = errors.New("late decision escaped")
				}
				done <- err
			}()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("expected cancellation, got %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("callback held stop open after cancellation")
			}
		})
	}
}
