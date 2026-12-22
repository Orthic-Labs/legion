package hooks

import "time"

// HookPlan is the pure dispatch plan for one canonical hook event.
// It describes work for a caller; it does not execute handlers.
type HookPlan struct {
	Key            string
	Handlers       []string
	TimeoutSeconds int
	StopArbiter    bool
	OnNewPrompt    []string
}

var hookOrder = map[string][]string{
	"session_start":   {"session_start", "orders", "blueprint_status"},
	"prompt":          {"record_turn", "orders", "skill_records", "router"},
	"pre_tool_shell":  {"bash_gate", "skill_records"},
	"pre_tool_edit":   {"edit_guard"},
	"post_tool":       {"skill_records", "progress", "designer", "loop_guard", "squeeze", "injection_screen"},
	"post_tool_batch": {"loop_guard"},
	"stop":            {"stop_verify", "progress", "designer"},
	"pre_compact":     {"precompact"},
	"post_compact":    {"postcompact"},
	"subagent_start":  {"subagent_start", "blueprint_status"},
	"model_switch":    {"model_switch"},
	"pre_invocation":  {"pre_invocation"},
}

var hookTimeouts = map[string]int{
	"session_start": 10, "prompt": 8, "pre_tool_shell": 8, "pre_tool_edit": 5,
	"post_tool": 10, "post_web": 6, "post_tool_batch": 5, "stop": 20,
	"pre_compact": 15, "post_compact": 10, "subagent_start": 3,
	"model_switch": 5, "pre_invocation": 8,
}

// HookKey applies run.py's pre-tool split. Other events retain their name.
func HookKey(event, toolKind string) string {
	if event == "pre_tool" {
		if toolKind == "edit" || toolKind == "write" || toolKind == "patch" {
			return "pre_tool_edit"
		}
		return "pre_tool_shell"
	}
	return event
}

// PlanFor returns ordered enabled handlers and timeout for event. disabled is
// the comma-separated LEGION_HOOK_OFF value; mandatory/core handlers remain.
func PlanFor(event, toolKind, disabled string) HookPlan {
	return PlanEnvelope(Envelope{Hook: event, Event: CanonicalEvent(event), Tool: &Tool{Kind: toolKind}}, disabled)
}

// PlanEnvelope uses normalized host data but retains raw hook identity for
// pre-invocation dispatch and web timeouts.
func PlanEnvelope(env Envelope, disabled string) HookPlan {
	event := env.Hook
	canonical := env.Event
	if canonical == "" {
		canonical = CanonicalEvent(event)
	}
	toolKind := ""
	if env.Tool != nil {
		toolKind = env.Tool.Kind
	}
	key := HookKey(canonical, toolKind)
	if event == "pre_invocation" {
		key = event
	}
	plan := HookPlan{Key: key, TimeoutSeconds: hookTimeouts[key]}
	if event == "post_web" {
		plan.TimeoutSeconds = hookTimeouts[event]
	}
	if event == "pre_invocation" {
		plan.OnNewPrompt = PlanFor("prompt", "", disabled).Handlers
	}
	for _, name := range hookOrder[key] {
		if name == "loop_guard" && key == "post_tool" && env.Host == HostClaude {
			continue
		}
		if !OptionalDisabled(name, disabled) {
			plan.Handlers = append(plan.Handlers, name)
		}
	}
	if key == "stop" {
		plan.StopArbiter = true
	}
	return plan
}

// HostLimit is how long the whole hook program may run, at most most: a second
// less than the host waits, so its answer arrives before the host stops it. A
// tool call that was not read yet may be an edit, which has the shorter limit.
func HostLimit(host, hook string, raw []byte, most time.Duration) time.Duration {
	env, err := DecodeEnvelope(host, hook, raw)
	if err != nil {
		return most
	}
	seconds := PlanEnvelope(env, "").TimeoutSeconds
	if env.Event == "pre_tool" && (env.Tool == nil || env.Tool.Kind == "none") {
		seconds = hookTimeouts["pre_tool_edit"]
	}
	if seconds == 0 {
		return most
	}
	return min(most, time.Duration(max(1, seconds-1))*time.Second)
}
