package hooks

import "strings"

// These sets and fallbacks mirror core/hooks/run.py and C04.  Policy is pure:
// callers still decide when a module failed or a runtime is unavailable.
var mandatoryModules = map[string]struct{}{
	"bash_gate": {}, "edit_guard": {}, "stop_verify": {},
	"stop_arbiter": {}, "loop_guard": {},
}

var coreHandlers = map[string]struct{}{
	"session_start": {}, "record_turn": {}, "subagent_start": {}, "model_switch": {}, "pre_tool": {}, "pre_invocation": {},
}

// OperationClass is the dispatcher classification used by fallback policy.
type OperationClass string

const (
	OpRead          OperationClass = "read"
	OpEdit          OperationClass = "edit"
	OpProtectedEdit OperationClass = "protected_edit"
	OpClaim         OperationClass = "claim"
)

// Decision is the safe result when a hook cannot complete.
type Decision string

const (
	DecisionAllow Decision = "allow"
	DecisionDeny  Decision = "deny"
	DecisionNone  Decision = ""
)

func IsMandatoryModule(name string) bool {
	_, ok := mandatoryModules[name]
	return ok
}

func IsCoreHandler(name string) bool {
	_, ok := coreHandlers[name]
	return ok
}

// OptionalDisabled reports LEGION_HOOK_OFF membership. Mandatory modules and
// core handlers are never disabled by that variable.
func OptionalDisabled(name, value string) bool {
	if name == "" || IsMandatoryModule(name) || IsCoreHandler(name) {
		return false
	}
	for _, item := range strings.Split(value, ",") {
		if strings.TrimSpace(item) == name {
			return true
		}
	}
	return false
}

// StopFailureUnverified records evidence separately from host output.
// A failed stop check never emits a synthetic approval or refusal.
func StopFailureUnverified(module string) bool {
	return module == "stop_verify" || module == "stop_arbiter"
}

// FailureDecision is the fallback when a mandatory module fails: an edit of a
// protected file is refused, and a claim stays unverified. A shell command is
// never refused because a hook failed; its permission is the harness's (22D-1).
func FailureDecision(event, module string, op OperationClass) Decision {
	if module != "dispatcher" && !IsMandatoryModule(module) {
		return DecisionAllow
	}
	if event == "stop" && op == OpClaim {
		return DecisionNone
	}
	if event != "pre_tool" {
		return DecisionAllow
	}
	if op == OpProtectedEdit {
		return DecisionDeny
	}
	return DecisionAllow
}

// RuntimeAction is the missing-runtime behavior of installed git hooks.
type RuntimeAction string

const (
	RuntimeAllow      RuntimeAction = "allow"
	RuntimeUnverified RuntimeAction = "unverified"
	RuntimeRefuse     RuntimeAction = "refuse"
	RuntimeUnknown    RuntimeAction = "unknown"
)

// MissingRuntimeAction is what a git hook does when Legion's program is
// missing: the commit or push goes and is logged as unverified (C04 19D-3). A
// backup-only push is never checked.
func MissingRuntimeAction(hook string, backupOnly bool) RuntimeAction {
	switch hook {
	case "pre-commit":
		return RuntimeUnverified
	case "pre-push":
		if backupOnly {
			return RuntimeAllow
		}
		return RuntimeUnverified
	default:
		return RuntimeUnknown
	}
}

// WindowsChildPolicy describes subprocess behavior evidenced by the Python
// host: child windows are hidden on Windows, with no extra flag elsewhere.
type WindowsChildPolicy struct {
	HideWindow bool
}

func ChildPolicy(goos string) WindowsChildPolicy {
	return WindowsChildPolicy{HideWindow: strings.EqualFold(goos, "windows")}
}
