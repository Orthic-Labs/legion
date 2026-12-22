package hooks

import (
	"encoding/json"
	"os"
	"strconv"
)

// CodeRight's hook runner gives a command hook no input: the event is in the
// CODERIGHT_HOOK_* variables, and the answer has the names below. A caller that
// sends the normalized event on stdin sets none of these variables.
const codeRightEnvPrefix = "CODERIGHT_HOOK_"

// EventInEnvironment reports whether the event for host is in variables. Then
// its input is not read: CodeRight writes nothing and may leave the pipe open.
func EventInEnvironment(host string) bool { return host == HostCodeRight && codeRightByEnv() }

func codeRightByEnv() bool { return os.Getenv(codeRightEnvPrefix+"EVENT") != "" }

func decodeCodeRightEnv(env *Envelope) {
	get := func(name string) string { return os.Getenv(codeRightEnvPrefix + name) }
	env.Input = InputObject
	env.Session = sanitizeSession(get("SESSION"))
	if cwd, err := os.Getwd(); err == nil {
		env.Cwd = slash(cwd)
	}
	if prompt := get("PROMPT"); env.Event == "prompt" {
		env.Prompt = &prompt
	}
	if blocks, _ := strconv.Atoi(get("CONSECUTIVE_BLOCKS")); blocks > 0 {
		env.StopReentry = true
	}
	if env.Event != "pre_tool" && env.Event != "post_tool" {
		return
	}
	name := get("TOOL")
	tool := &Tool{Name: name, Kind: ToolKind(name), Input: toolInput(json.RawMessage(get("ARGS_JSON")))}
	if tool.Kind == "shell" {
		command := shellCommand(tool.Input)
		tool.Command = &command
	}
	if env.Event == "post_tool" {
		output, isError := get("RESULT"), get("IS_ERROR") == "true" || get("IS_ERROR") == "1"
		tool.Output, tool.IsError, tool.Failure = &output, &isError, isError
	}
	env.Tool = tool
}

// renderCodeRightEnv leaves an allowed call without a decision: an "allow" would
// answer CodeRight's own approval question, which Legion does not mean to do.
func renderCodeRightEnv(d HookResult) (string, error) {
	out := map[string]any{}
	switch d.Decision {
	case "deny", "ask":
		out["decision"], out["reason"] = d.Decision, d.Reason
	case "halt":
		out["continue"], out["stopReason"] = false, firstNonEmpty(d.Reason, "halted")
	}
	if d.Context != "" {
		out["additionalContext"] = d.Context
	}
	if text, ok := d.ReplaceOutput.(string); ok {
		out["updatedOutput"] = text
	}
	if len(out) == 0 {
		return "", nil
	}
	return dumpHook(out)
}
