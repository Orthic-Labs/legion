package hooks

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRunPreToolStopsAfterDenial(t *testing.T) {
	var called []string
	result, err := RunPreTool(context.Background(), Envelope{Hook: "pre_tool", Event: "pre_tool", Tool: &Tool{Kind: "shell"}}, "", OpRead,
		func(_ context.Context, name string, _ Envelope) (HookResult, error) {
			called = append(called, name)
			if name == "bash_gate" {
				return HookResult{Decision: "deny", Reason: "blocked"}, nil
			}
			return HookResult{}, nil
		})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Decision != "deny" || result.Reason != "blocked" {
		t.Fatalf("result = %#v", result)
	}
	if !reflect.DeepEqual(called, []string{"bash_gate"}) {
		t.Fatalf("called = %#v", called)
	}
}

func TestRunPreToolMandatoryFailureDeniesBeforeNextHandler(t *testing.T) {
	var called []string
	result, err := RunPreTool(context.Background(), Envelope{Hook: "pre_tool", Event: "pre_tool", Tool: &Tool{Kind: "shell"}}, "", OpBuild,
		func(_ context.Context, name string, _ Envelope) (HookResult, error) {
			called = append(called, name)
			return HookResult{}, errors.New("broken")
		})
	if result.Decision != "deny" || result.Code != "hook_failure" || result.Reason != "[legion] a mandatory hook module failed; build operations are refused until it is repaired (legion doctor lists the error)." {
		t.Fatalf("result = %#v", result)
	}
	if err == nil || len(called) != 1 || called[0] != "bash_gate" {
		t.Fatalf("err = %v, called = %#v", err, called)
	}
}

func TestRunPreToolOptionalFailureKeepsOrderAndAsk(t *testing.T) {
	var called []string
	result, err := RunPreTool(context.Background(), Envelope{Hook: "pre_tool", Event: "pre_tool", Tool: &Tool{Kind: "shell"}}, "bash_gate", OpRead,
		func(_ context.Context, name string, _ Envelope) (HookResult, error) {
			called = append(called, name)
			if name == "skill_records" {
				return HookResult{}, errors.New("optional failure")
			}
			return HookResult{Decision: "ask", Reason: "confirm"}, nil
		})
	if result.Decision != "ask" || result.Reason != "confirm" || err == nil {
		t.Fatalf("result = %#v, err = %v", result, err)
	}
	if !reflect.DeepEqual(called, []string{"bash_gate", "run_halt", "skill_records"}) {
		t.Fatalf("called = %#v", called)
	}
}

func TestRunPreToolClassifiesOptionalFailureOnce(t *testing.T) {
	var classified int
	result, err := runPreTool(context.Background(), Envelope{Hook: "pre_tool", Event: "pre_tool", Tool: &Tool{Kind: "shell"}}, "bash_gate", func() (OperationClass, error) {
		classified++
		return OpRead, nil
	}, func(_ context.Context, name string, _ Envelope) (HookResult, error) {
		if name == "skill_records" {
			return HookResult{}, errors.New("optional failure")
		}
		return HookResult{}, nil
	})
	if err == nil || classified != 1 || result.Decision != "allow" {
		t.Fatalf("result=%#v classified=%d err=%v", result, classified, err)
	}
}

func TestRunPreToolTimeoutAttributesDispatcher(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	classified := 0
	_, err := runPreTool(ctx, Envelope{Hook: "pre_tool", Event: "pre_tool"}, "", func() (OperationClass, error) {
		classified++
		return OpBuild, nil
	}, func(context.Context, string, Envelope) (HookResult, error) { return HookResult{}, nil })
	if err == nil || classified != 1 || !strings.Contains(err.Error(), "dispatcher") {
		t.Fatalf("classified=%d err=%v", classified, err)
	}
}

func TestRunPreToolHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	_, err := RunPreTool(ctx, Envelope{Hook: "pre_tool", Event: "pre_tool", Tool: &Tool{Kind: "shell"}}, "", OpRead,
		func(context.Context, string, Envelope) (HookResult, error) {
			called = true
			return HookResult{}, nil
		})
	if !errors.Is(err, context.Canceled) || called {
		t.Fatalf("err = %v, called = %v", err, called)
	}
}

func TestRunPreToolPassesDeadlineToHandler(t *testing.T) {
	var deadline time.Time
	_, _ = RunPreTool(context.Background(), Envelope{Hook: "pre_tool", Event: "pre_tool", Tool: &Tool{Kind: "edit"}}, "", OpEdit,
		func(ctx context.Context, _ string, _ Envelope) (HookResult, error) {
			deadline, _ = ctx.Deadline()
			return HookResult{}, nil
		})
	if deadline.IsZero() {
		t.Fatal("handler did not receive deadline")
	}
}

func TestCanceledProtectedOperationsFailClosed(t *testing.T) {
	for _, op := range []OperationClass{OpBuild, OpProtectedEdit, OpDestructive} {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		got, err := RunPreTool(ctx, Envelope{Hook: "pre_tool", Event: "pre_tool"}, "", op, nil)
		if !errors.Is(err, context.Canceled) || got.Decision != "deny" || got.Code != "hook_failure" || got.Reason == "" {
			t.Fatalf("%s: %#v %v", op, got, err)
		}
	}
}
func TestDispatchBudgetReservesEmitTime(t *testing.T) {
	if dispatchBudget(8) != 6800*time.Millisecond || dispatchBudget(1) != 800*time.Millisecond {
		t.Fatal("wrong dispatch deadline")
	}
}

func TestBlockedMandatoryHandlerCannotDelayCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	release := make(chan struct{})
	defer close(release)
	type outcome struct {
		result HookResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		got, err := RunPreTool(ctx, Envelope{Hook: "pre_tool", Event: "pre_tool"}, "", OpBuild, func(context.Context, string, Envelope) (HookResult, error) {
			cancel()
			<-release
			return HookResult{Decision: "allow"}, nil
		})
		done <- outcome{got, err}
	}()
	select {
	case got := <-done:
		if !errors.Is(got.err, context.Canceled) || got.result.Decision != "deny" || got.result.Reason == "" {
			t.Fatalf("unexpected outcome: %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked handler delayed fallback")
	}
}

func TestMandatoryPanicIsReportedAndDenied(t *testing.T) {
	got, err := RunPreTool(context.Background(), Envelope{Hook: "pre_tool", Event: "pre_tool"}, "", OpDestructive, func(context.Context, string, Envelope) (HookResult, error) { panic("failed") })
	if err == nil || got.Decision != "deny" || got.Reason == "" {
		t.Fatalf("got %#v %v", got, err)
	}
}
