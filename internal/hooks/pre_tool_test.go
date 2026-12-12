package hooks

import (
	"context"
	"errors"
	"reflect"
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
	if result.Decision != "deny" || result.Code != "hook_failure" || result.Reason != "[legion] a mandatory hook module failed; build operations are refused until it is repaired (lg-doctor lists the error)." {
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
