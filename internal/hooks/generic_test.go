package hooks

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestRunGenericStopsAfterDecision(t *testing.T) {
	var called []string
	got, err := RunGeneric(context.Background(), Envelope{Hook: "post_tool", Event: "post_tool"}, "", func(_ context.Context, name string, _ Envelope) (HookResult, bool, error) {
		called = append(called, name)
		if name == "skill_records" {
			return HookResult{Decision: "halt", Reason: "stop"}, false, nil
		}
		return HookResult{}, false, nil
	})
	if err != nil || got.Decision != "halt" || !reflect.DeepEqual(called, []string{"skill_records"}) {
		t.Fatalf("got = %#v, err = %v, called = %v", got, err, called)
	}
}

func TestRunGenericPreInvocationContinuation(t *testing.T) {
	var called []string
	prompt := "continue"
	_, err := RunGeneric(context.Background(), Envelope{Hook: "pre_invocation", Event: "prompt", Prompt: &prompt}, "", func(_ context.Context, name string, _ Envelope) (HookResult, bool, error) {
		called = append(called, name)
		return HookResult{}, name == "pre_invocation", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := append([]string{"pre_invocation"}, PlanFor("prompt", "", "").Handlers...)
	if !reflect.DeepEqual(called, want) {
		t.Fatalf("called = %v, want %v", called, want)
	}
}

func TestRunGenericFailureIsFailSoft(t *testing.T) {
	_, err := RunGeneric(context.Background(), Envelope{Hook: "post_tool", Event: "post_tool"}, "", func(context.Context, string, Envelope) (HookResult, bool, error) {
		return HookResult{}, false, errors.New("broken")
	})
	if err == nil {
		t.Fatal("expected joined callback error")
	}
}

func TestRepeatedPromptDoesNotReplay(t *testing.T) {
	text := "repeat"
	_, err := RunGeneric(context.Background(), Envelope{Hook: "pre_invocation", Event: "prompt", Prompt: &text}, "", func(_ context.Context, name string, _ Envelope) (HookResult, bool, error) {
		if name != "pre_invocation" {
			t.Fatalf("replayed %s", name)
		}
		return HookResult{}, false, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
