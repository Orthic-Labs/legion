package hooks

import "testing"

func TestMandatoryAndOptionalOffPolicy(t *testing.T) {
	for _, name := range []string{"bash_gate", "edit_guard", "stop_verify", "stop_arbiter", "loop_guard", "run_halt"} {
		if !IsMandatoryModule(name) || OptionalDisabled(name, name) {
			t.Fatalf("mandatory module policy failed for %s", name)
		}
	}
	if !OptionalDisabled("progress", "router, progress, designer") {
		t.Fatal("optional module should be disabled")
	}
	if !OptionalDisabled("router", " router ,") {
		t.Fatal("optional module whitespace should be accepted")
	}
	if OptionalDisabled("progress", "progressive") {
		t.Fatal("LEGION_HOOK_OFF uses exact module names")
	}
}

func TestFailureDecision(t *testing.T) {
	for _, op := range []OperationClass{OpProtectedEdit, OpBuild, OpDestructive} {
		if FailureDecision("pre_tool", "bash_gate", op) != DecisionDeny {
			t.Errorf("%s must deny", op)
		}
	}
	if FailureDecision("stop", "stop_verify", OpClaim) != DecisionNone || !StopFailureUnverified("stop_verify") || !StopFailureUnverified("stop_arbiter") || StopFailureUnverified("progress") {
		t.Error("claim failure must be unverified")
	}
	for _, op := range []OperationClass{OpRead, OpEdit, OpClassA} {
		if FailureDecision("pre_tool", "bash_gate", op) != DecisionAllow {
			t.Errorf("%s must fail soft", op)
		}
	}
}

func TestMissingRuntimeAction(t *testing.T) {
	if MissingRuntimeAction("pre-commit", false) != RuntimeUnverified {
		t.Error("pre-commit missing runtime must be unverified")
	}
	if MissingRuntimeAction("pre-push", false) != RuntimeUnverified {
		t.Error("ordinary pre-push missing runtime must refuse")
	}
	if MissingRuntimeAction("pre-push", true) != RuntimeAllow {
		t.Error("backup-only pre-push must allow")
	}
}

func TestChildPolicy(t *testing.T) {
	if !ChildPolicy("windows").HideWindow || !ChildPolicy("WINDOWS").HideWindow {
		t.Error("Windows child process must hide its window")
	}
	if ChildPolicy("linux").HideWindow || ChildPolicy("darwin").HideWindow {
		t.Error("non-Windows child process must not claim Windows flag")
	}
}

func TestCoreAndOptionalBoundaries(t *testing.T) {
	for _, name := range []string{"session_start", "record_turn", "subagent_start", "model_switch", "pre_tool", "pre_invocation"} {
		if !IsCoreHandler(name) || OptionalDisabled(name, name) {
			t.Fatalf("disabled core %q", name)
		}
	}
	if OptionalDisabled("", ",") || OptionalDisabled("progress", " router ,") {
		t.Fatal("disabled absent module")
	}
	if FailureDecision("post_tool", "loop_guard", OpBuild) != DecisionAllow || FailureDecision("pre_tool", "skill_records", OpBuild) != DecisionAllow {
		t.Fatal("unexpected refusal")
	}
}
