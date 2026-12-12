package hooks

import (
	"reflect"
	"testing"
)

func TestPlanPreToolKindAndOptionalFiltering(t *testing.T) {
	got := PlanFor("pre_tool", "edit", "edit_guard,progress")
	if got.Key != "pre_tool_edit" || got.TimeoutSeconds != 5 {
		t.Fatalf("plan metadata: %+v", got)
	}
	if !reflect.DeepEqual(got.Handlers, []string{"edit_guard"}) {
		t.Fatalf("handlers: %v", got.Handlers)
	}
	got = PlanFor("post_tool", "", "progress")
	want := []string{"run_halt", "skill_records", "designer", "loop_guard", "squeeze", "injection_screen"}
	if !reflect.DeepEqual(got.Handlers, want) {
		t.Fatalf("handlers: %v", got.Handlers)
	}
}

func TestPlanStopKeepsMandatoryAndMarksArbiter(t *testing.T) {
	got := PlanFor("stop", "", "stop_verify,named_skill,progress,designer")
	want := []string{"stop_verify"}
	if !reflect.DeepEqual(got.Handlers, want) || !got.StopArbiter || got.TimeoutSeconds != 20 {
		t.Fatalf("stop plan: %+v", got)
	}
}

func TestPlanSpecialEvents(t *testing.T) {
	got := PlanFor("pre_invocation", "", "pre_invocation")
	if !reflect.DeepEqual(got.Handlers, []string{"pre_invocation"}) || got.TimeoutSeconds != 8 {
		t.Fatalf("pre-invocation plan: %+v", got)
	}
	if got := PlanFor("post_web", "", ""); got.TimeoutSeconds != 6 {
		t.Fatalf("post-web timeout: %+v", got)
	}
}

func TestAliasHandlersAndConditionalPrompt(t *testing.T) {
	web := PlanFor("post_web", "", "")
	if web.TimeoutSeconds != 6 || !reflect.DeepEqual(web.Handlers, PlanFor("post_tool", "", "").Handlers) {
		t.Fatalf("web: %+v", web)
	}
	batch := PlanFor("post_batch", "", "loop_guard")
	if batch.TimeoutSeconds != 5 || !reflect.DeepEqual(batch.Handlers, []string{"loop_guard"}) {
		t.Fatalf("batch: %+v", batch)
	}
	pre := PlanFor("pre_invocation", "", "orders")
	if !reflect.DeepEqual(pre.OnNewPrompt, PlanFor("prompt", "", "orders").Handlers) {
		t.Fatalf("conditional prompt: %+v", pre)
	}
}

func TestPlanEnvelopeHostSplit(t *testing.T) {
	for _, tc := range []struct {
		host, hook string
		loop       bool
	}{
		{HostClaude, "post_tool", false}, {HostClaude, "post_web", false}, {HostClaude, "post_batch", true}, {HostCodex, "post_tool", true},
	} {
		got := PlanEnvelope(Envelope{Hook: tc.hook, Host: tc.host, Event: CanonicalEvent(tc.hook)}, "")
		has := false
		for _, handler := range got.Handlers {
			if handler == "loop_guard" {
				has = true
			}
		}
		if has != tc.loop {
			t.Fatalf("%+v: %+v", tc, got)
		}
	}
}
