package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	HostClaude    = "claude"
	HostCodex     = "codex"
	HostAgy       = "agy"
	HostMuse      = "muse"
	HostCodeRight = "coderight"
	HostGrok      = "grok"
)

var knownHosts = []string{HostClaude, HostCodex, HostAgy, HostMuse, HostCodeRight, HostGrok}

var hookNames = []string{
	"session_start", "prompt", "pre_invocation", "pre_tool", "post_tool", "post_web", "post_tool_batch", "post_batch", "stop",
	"pre_compact", "post_compact", "subagent_start", "model_switch",
}

var eventAliases = map[string]string{
	"post_web":       "post_tool",
	"post_batch":     "post_tool_batch",
	"pre_invocation": "prompt",
}

var (
	shellTools = map[string]bool{"bash": true, "shell": true, "run_command": true, "exec_command": true, "local_shell": true, "run_shell_command": true, "powershell": true, "shell_command": true, "run_terminal_command": true}
	editTools  = map[string]bool{"edit": true, "multiedit": true, "edit_file": true, "notebookedit": true, "replace": true, "str_replace": true, "search_replace": true}
	writeTools = map[string]bool{"write": true, "write_file": true, "create_file": true}
	webTools   = map[string]bool{"webfetch": true, "websearch": true, "web_fetch": true, "web_search": true, "search_web": true}
)

var ErrUsage = errors.New("usage: run.py <harness> <event>")

type InputState int

const (
	InputEmpty InputState = iota
	InputObject
	InputMalformed
	InputNotObject
)

type Tool struct {
	Name      string
	Kind      string
	Input     map[string]json.RawMessage
	Command   *string
	Output    *string
	OutputObj json.RawMessage
	ExitCode  *int

	ToolUseID   string
	Failure     bool
	IsError     *bool
	Interrupted bool
}

type Call struct {
	Name     string
	Kind     string
	Input    json.RawMessage
	Output   string
	ExitCode *int
	IsError  *bool

	ToolUseID   string
	Interrupted bool
}

type Envelope struct {
	Host           string
	KnownHost      bool
	Hook           string
	Event          string
	Input          InputState
	Session        string
	Agent          string // The subagent a hook fired in; empty in the main thread.
	Cwd            string
	ProjectRoot    string // Resolved by the host, never taken from the input payload.
	StopReentry    bool
	StopPending    bool // Background work is still running.
	StopScheduled  bool // A scheduled prompt is still to come.
	Tool           *Tool
	Calls          []Call
	Prompt         *string
	FinalMessage   *string
	Trigger        string
	Source         string
	TranscriptPath string
	ArtifactDir    string
	InvocationNum  *int
	Extra          map[string]json.RawMessage
	Native         map[string]json.RawMessage
}

func KnownHost(name string) bool {
	for _, h := range knownHosts {
		if h == name {
			return true
		}
	}
	return false
}

func IsHookName(name string) bool {
	for _, h := range hookNames {
		if h == name {
			return true
		}
	}
	return false
}

func CanonicalEvent(name string) string {
	if canonical, ok := eventAliases[name]; ok {
		return canonical
	}
	return name
}

func ParseArgs(args []string) (host, hook string, err error) {
	if len(args) < 2 || !IsHookName(args[1]) {
		return "", "", ErrUsage
	}
	return args[0], args[1], nil
}

func ToolKind(name string) string {
	n := strings.ToLower(name)
	switch {
	case n == "":
		return "none"
	case shellTools[n]:
		return "shell"
	case n == "apply_patch":
		return "patch"
	case editTools[n]:
		return "edit"
	case writeTools[n]:
		return "write"
	case webTools[n]:
		return "web"
	case strings.HasPrefix(n, "mcp__"), strings.HasPrefix(n, "mcp_"), n == "call_mcp_tool":
		return "mcp"
	}
	return "other"
}

func DecodeEnvelope(host, hook string, input []byte) (Envelope, error) {
	if !IsHookName(hook) {
		return Envelope{}, ErrUsage
	}
	m, state := decodeObject(input)
	env := Envelope{
		Host:      host,
		KnownHost: KnownHost(host),
		Hook:      hook,
		Event:     CanonicalEvent(hook),
		Input:     state,
	}
	switch host {
	case HostCodeRight:
		if state == InputEmpty && codeRightByEnv() {
			decodeCodeRightEnv(&env)
		} else {
			decodeNative(&env, m)
		}
	case HostAgy:
		decodeAgy(&env, m)
	case HostGrok:
		decodeGeneric(&env, snakeKeys(m))
	default:
		decodeGeneric(&env, m)
	}
	return env, nil
}

func decodeObject(input []byte) (map[string]json.RawMessage, InputState) {
	empty := map[string]json.RawMessage{}
	if !utf8.Valid(input) {
		return empty, InputMalformed
	}
	if len(bytes.TrimSpace(input)) == 0 {
		return empty, InputEmpty
	}
	if !json.Valid(input) {
		return empty, InputMalformed
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(input, &m); err != nil || m == nil {
		return empty, InputNotObject
	}
	return m, InputObject
}

// snakeKeys renames the camelCase keys Grok Build sends (sessionId, toolName) to
// the names the other harnesses use.
func snakeKeys(m map[string]json.RawMessage) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(m))
	for key, value := range m {
		var name strings.Builder
		for _, r := range key {
			if r >= 'A' && r <= 'Z' {
				name.WriteByte('_')
				r += 'a' - 'A'
			}
			name.WriteRune(r)
		}
		out[name.String()] = value
	}
	return out
}

func decodeNative(env *Envelope, m map[string]json.RawMessage) {
	env.Native = m
	env.Tool = nativeTool(m["tool"])
	decodeNativeFields(env, m)
	if name := orString(m, "event"); name != "" {
		env.Event = CanonicalEvent(name)
	}
	env.Session = "default"
	if v, ok := m["session"]; ok {
		env.Session, _ = asString(v)
	}
	if v, ok := m["cwd"]; ok {
		env.Cwd, _ = asString(v)
	}
	env.StopReentry = truthy(m["stop_reentry"])
}

func decodeAgy(env *Envelope, m map[string]json.RawMessage) {
	env.Cwd = agyCwd(m)
	env.Session = sanitizeSession(orString(m, "conversationId"))
	tc, _ := asObject(m["toolCall"])
	name := orString(tc, "name")
	input := toolInput(tc["args"])
	kind := ToolKind(name)
	if _, hasCall := m["toolCall"]; kind != "none" || hasCall {
		tool := &Tool{Name: name, Kind: kind, Input: input}
		if kind == "shell" {
			if c := orString(input, "CommandLine", "command"); c != "" {
				tool.Command = &c
			}
		}
		if out := orString(m, "error"); out != "" {
			tool.Output = &out
		}
		env.Tool = tool
	}
	if env.Event == "prompt" {
		prompt := orString(m, "lastUserInput")
		env.Prompt = &prompt
	}
	env.StopReentry = truthy(m["continuationActive"])
	env.TranscriptPath = orString(m, "transcriptPath")
	if ad := slash(orString(m, "artifactDirectoryPath")); ad != "" {
		env.ArtifactDir = ad
	}
	if raw := bytes.TrimSpace(m["invocationNum"]); len(raw) > 0 && raw[0] != '"' && raw[0] != 'n' && raw[0] != 't' && raw[0] != 'f' {
		if n, err := strconv.Atoi(string(raw)); err == nil && n >= 0 {
			env.InvocationNum = &n
		}
	}
}

func decodeGeneric(env *Envelope, m map[string]json.RawMessage) {
	env.Cwd = slash(orString(m, "cwd"))
	// Muse supplies its session through the environment when the payload has none.
	sessionID := orString(m, "session_id")
	if sessionID == "" {
		sessionID = os.Getenv("MUSE_SESSION_ID")
	}
	env.Session = sanitizeSession(sessionID)
	if agent := orString(m, "agent_id"); agent != "" {
		env.Agent = sanitizeSession(agent)
	}
	event := env.Event
	if _, ok := m["tool_name"]; ok || event == "pre_tool" || event == "post_tool" {
		name := orString(m, "tool_name")
		input := toolInput(m["tool_input"])
		kind := ToolKind(name)
		tool := &Tool{Name: name, Kind: kind, Input: input, ToolUseID: orString(m, "tool_use_id")}
		if kind == "shell" {
			command := shellCommand(input)
			tool.Command = &command
		}
		if event == "post_tool" && (orString(m, "hook_event_name") == "PostToolUseFailure" || orString(m, "hook_event_name") == "post_tool_use_failure") {
			text := orString(m, "error")
			isError := true
			tool.Failure = true
			tool.IsError = &isError
			tool.Interrupted = string(bytes.TrimSpace(m["is_interrupt"])) == "true"
			tool.Output = &text
			tool.ExitCode = exitCodeFromText(text)
		} else if resp, ok := m["tool_response"]; ok {
			out := responseText(resp)
			tool.Output = &out
			if !isNull(resp) {
				tool.OutputObj = resp
			}
			tool.ExitCode = exitCodeOf(resp)
		}
		env.Tool = tool
	}
	if event == "prompt" {
		prompt := orString(m, "prompt")
		env.Prompt = &prompt
	}
	if event == "stop" {
		if _, ok := m["last_assistant_message"]; ok {
			msg := orString(m, "last_assistant_message")
			env.FinalMessage = &msg
		}
	}
	if event == "post_tool_batch" {
		env.Calls = decodeCalls(m["tool_calls"])
	}
	env.StopReentry = truthy(m["stop_hook_active"])
	if event == "stop" {
		env.StopPending, env.StopScheduled = stopPending(m)
	}
	if t := orString(m, "trigger"); t == "manual" || t == "auto" {
		env.Trigger = t
	}
	if s := orString(m, "source"); event == "session_start" && (s == "startup" || s == "resume" || s == "clear" || s == "compact") {
		env.Source = s
	}
	env.TranscriptPath = orString(m, "transcript_path")
	if event == "model_switch" {
		env.Extra = map[string]json.RawMessage{}
		for _, k := range []string{"estimated_cache_write_usd", "prompt_cache_warm", "context_tokens", "to_model", "source"} {
			if v, ok := m[k]; ok {
				env.Extra[k] = v
			}
		}
	}
}

func decodeCalls(v json.RawMessage) []Call {
	calls := []Call{}
	items, ok := asArray(v)
	if !ok {
		return calls
	}
	for _, item := range items {
		c, ok := asObject(item)
		if !ok {
			continue
		}
		name := orString(c, "tool_name")
		resp := c["tool_response"]
		call := Call{Name: name, Kind: ToolKind(name), Output: responseText(resp), ExitCode: exitCodeOf(resp), ToolUseID: orString(c, "tool_use_id")}
		if in := c["tool_input"]; !isNull(in) {
			call.Input = in
		}
		respObj, _ := asObject(resp)
		call.IsError = errorFlag(c, respObj)
		call.Interrupted = string(bytes.TrimSpace(respObj["interrupted"])) == "true" || string(bytes.TrimSpace(c["is_interrupt"])) == "true"
		calls = append(calls, call)
	}
	return calls
}

func agyCwd(m map[string]json.RawMessage) string {
	if ws, ok := asArray(m["workspacePaths"]); ok && len(ws) > 0 && truthy(ws[0]) {
		if s, ok := asString(ws[0]); ok {
			return slash(s)
		}
		return ""
	}
	return slash(orString(m, "cwd"))
}

func slash(s string) string {
	return strings.ReplaceAll(s, `\`, "/")
}

func sanitizeSession(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) > 40 {
		s = s[:40]
	}
	if s == "" {
		return "default"
	}
	return s
}

func toolInput(v json.RawMessage) map[string]json.RawMessage {
	if obj, ok := asObject(v); ok {
		return obj
	}
	if s, ok := asString(v); ok {
		if obj, ok := asObject(json.RawMessage(s)); ok && json.Valid([]byte(s)) {
			return obj
		}
		quoted, _ := json.Marshal(s)
		return map[string]json.RawMessage{"command": quoted}
	}
	return map[string]json.RawMessage{}
}

func shellCommand(input map[string]json.RawMessage) string {
	for _, k := range []string{"command", "cmd"} {
		v := input[k]
		if !truthy(v) {
			continue
		}
		if s, ok := asString(v); ok {
			return s
		}
		if items, ok := asArray(v); ok {
			parts := make([]string, len(items))
			for i, item := range items {
				parts[i] = pyStr(item)
			}
			return strings.Join(parts, " ")
		}
		return ""
	}
	return ""
}

func responseText(v json.RawMessage) string {
	if isNull(v) {
		return ""
	}
	if s, ok := asString(v); ok {
		return s
	}
	if obj, ok := asObject(v); ok {
		var parts []string
		for _, k := range []string{"stdout", "stderr", "output", "content", "result", "error", "text"} {
			field := obj[k]
			if s, ok := asString(field); ok {
				if s != "" {
					parts = append(parts, s)
				}
			} else if items, ok := asArray(field); ok {
				for _, item := range items {
					if o, ok := asObject(item); ok {
						text, _ := asString(o["text"])
						parts = append(parts, text)
					} else {
						parts = append(parts, pyStr(item))
					}
				}
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	return pyDumps(v)
}

var exitCodeLine = regexp.MustCompile(`^Exit code (-?[0-9]+)$`)

func exitCodeFromText(text string) *int {
	first, _, _ := strings.Cut(text, "\n")
	m := exitCodeLine.FindStringSubmatch(strings.TrimRight(first, "\r "))
	if m == nil {
		return nil
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return nil
	}
	return &n
}

func exitCodeOf(v json.RawMessage) *int {
	if s, ok := asString(v); ok {
		return exitCodeFromText(s)
	}
	obj, ok := asObject(v)
	if !ok {
		return nil
	}
	for _, k := range []string{"exit_code", "exitCode", "returncode"} {
		raw := bytes.TrimSpace(obj[k])
		if len(raw) == 0 || raw[0] == '"' || raw[0] == 't' || raw[0] == 'f' || raw[0] == 'n' {
			continue
		}
		if n, err := strconv.Atoi(string(raw)); err == nil {
			return &n
		}
	}
	return nil
}

func errorFlag(call, resp map[string]json.RawMessage) *bool {
	for _, src := range []map[string]json.RawMessage{call, resp} {
		if src == nil {
			continue
		}
		for _, k := range []string{"is_error", "isError"} {
			switch string(bytes.TrimSpace(src[k])) {
			case "true":
				t := true
				return &t
			case "false":
				f := false
				return &f
			}
		}
		if string(bytes.TrimSpace(src["interrupted"])) == "true" {
			t := true
			return &t
		}
	}
	return nil
}

func isNull(v json.RawMessage) bool {
	t := bytes.TrimSpace(v)
	return len(t) == 0 || string(t) == "null"
}

func truthy(v json.RawMessage) bool {
	t := bytes.TrimSpace(v)
	if len(t) == 0 {
		return false
	}
	switch t[0] {
	case 'n', 'f':
		return false
	case 't':
		return true
	case '"':
		s, ok := asString(t)
		return ok && s != ""
	case '[':
		a, ok := asArray(t)
		return ok && len(a) > 0
	case '{':
		o, ok := asObject(t)
		return ok && len(o) > 0
	}
	f, err := strconv.ParseFloat(string(t), 64)
	return err != nil || f != 0
}

func asString(v json.RawMessage) (string, bool) {
	t := bytes.TrimSpace(v)
	if len(t) == 0 || t[0] != '"' {
		return "", false
	}
	var s string
	if err := json.Unmarshal(t, &s); err != nil {
		return "", false
	}
	return s, true
}

func asObject(v json.RawMessage) (map[string]json.RawMessage, bool) {
	t := bytes.TrimSpace(v)
	if len(t) == 0 || t[0] != '{' {
		return nil, false
	}
	var o map[string]json.RawMessage
	if err := json.Unmarshal(t, &o); err != nil {
		return nil, false
	}
	return o, true
}

func asArray(v json.RawMessage) ([]json.RawMessage, bool) {
	t := bytes.TrimSpace(v)
	if len(t) == 0 || t[0] != '[' {
		return nil, false
	}
	var a []json.RawMessage
	if err := json.Unmarshal(t, &a); err != nil {
		return nil, false
	}
	return a, true
}

func orString(m map[string]json.RawMessage, keys ...string) string {
	for _, k := range keys {
		if v := m[k]; truthy(v) {
			s, _ := asString(v)
			return s
		}
	}
	return ""
}

func pyStr(v json.RawMessage) string {
	if s, ok := asString(v); ok {
		return s
	}
	switch t := string(bytes.TrimSpace(v)); t {
	case "true":
		return "True"
	case "false":
		return "False"
	case "null", "":
		return "None"
	default:
		return t
	}
}

func pyDumps(v json.RawMessage) string {
	dec := json.NewDecoder(bytes.NewReader(v))
	dec.UseNumber()
	var b strings.Builder
	if err := dumpValue(dec, &b); err != nil {
		return string(bytes.TrimSpace(v))
	}
	return b.String()
}

func dumpValue(dec *json.Decoder, b *strings.Builder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch t := tok.(type) {
	case json.Delim:
		closing := byte(']')
		if t == '{' {
			closing = '}'
		}
		b.WriteRune(rune(t))
		for first := true; dec.More(); first = false {
			if !first {
				b.WriteString(", ")
			}
			if t == '{' {
				key, err := dec.Token()
				if err != nil {
					return err
				}
				writePyString(b, key.(string))
				b.WriteString(": ")
			}
			if err := dumpValue(dec, b); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil {
			return err
		}
		b.WriteByte(closing)
	case string:
		writePyString(b, t)
	case json.Number:
		if s := t.String(); s == "-0" {
			b.WriteString("0")
		} else {
			b.WriteString(s)
		}
	case bool:
		b.WriteString(strconv.FormatBool(t))
	case nil:
		b.WriteString("null")
	}
	return nil
}

func writePyString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r >= 0x20 && r <= 0x7e:
			b.WriteRune(r)
		case r > 0xffff:
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(b, `\u%04x\u%04x`, hi, lo)
		default:
			fmt.Fprintf(b, `\u%04x`, r)
		}
	}
	b.WriteByte('"')
}

// stopPending says whether the host reports work that will bring the session
// back by itself: a background task still running, or a scheduled prompt.
func stopPending(m map[string]json.RawMessage) (running, scheduled bool) {
	var tasks []struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(m["background_tasks"], &tasks) == nil {
		for _, task := range tasks {
			if task.Status == "" || task.Status == "running" || task.Status == "pending" {
				running = true
			}
		}
	}
	var crons []json.RawMessage
	return running, json.Unmarshal(m["session_crons"], &crons) == nil && len(crons) > 0
}
