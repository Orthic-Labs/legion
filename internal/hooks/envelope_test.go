package hooks

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func hostileCwdEnv(t *testing.T) {
	t.Helper()
	t.Setenv("CLAUDE_PROJECT_DIR", `C:\hostile\claude`)
	t.Setenv("LEGION_PROJECT_DIR", `C:\hostile\legion`)
}

func TestParseArgs(t *testing.T) {
	host, hook, err := ParseArgs([]string{"claude", "pre_tool", "extra"})
	if err != nil || host != "claude" || hook != "pre_tool" {
		t.Fatalf("got %q %q %v", host, hook, err)
	}
	host, hook, err = ParseArgs([]string{"mystery", "post_web"})
	if err != nil || host != "mystery" || hook != "post_web" {
		t.Fatalf("unknown host must pass: %q %q %v", host, hook, err)
	}
	for _, args := range [][]string{nil, {"claude"}, {"claude", "bogus"}, {"claude", "PreToolUse"}} {
		if _, _, err := ParseArgs(args); !errors.Is(err, ErrUsage) {
			t.Fatalf("%v: want ErrUsage, got %v", args, err)
		}
	}
}

func TestCanonicalEvent(t *testing.T) {
	cases := [][2]string{
		{"post_web", "post_tool"},
		{"post_batch", "post_tool_batch"},
		{"pre_invocation", "prompt"},
		{"stop", "stop"},
		{"model_switch", "model_switch"},
		{"bogus", "bogus"},
	}
	for _, c := range cases {
		if got := CanonicalEvent(c[0]); got != c[1] {
			t.Errorf("%s: got %s want %s", c[0], got, c[1])
		}
	}
}

func TestToolKind(t *testing.T) {
	cases := [][2]string{
		{"", "none"},
		{"Bash", "shell"},
		{"PowerShell", "shell"},
		{"shell_command", "shell"},
		{"run_command", "shell"},
		{"apply_patch", "patch"},
		{"MultiEdit", "edit"},
		{"NotebookEdit", "edit"},
		{"Write", "write"},
		{"write_file", "write"},
		{"WebFetch", "web"},
		{"mcp__srv__tool", "mcp"},
		{"mcp_x", "mcp"},
		{"call_mcp_tool", "mcp"},
		{"Skill", "other"},
		{"somethingelse", "other"},
	}
	for _, c := range cases {
		if got := ToolKind(c[0]); got != c[1] {
			t.Errorf("%q: got %s want %s", c[0], got, c[1])
		}
	}
}

func mustDecode(t *testing.T, host, hook, input string) Envelope {
	t.Helper()
	env, err := DecodeEnvelope(host, hook, []byte(input))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	return env
}

func TestDecodeClaudePreToolShell(t *testing.T) {
	env := mustDecode(t, "claude", "pre_tool", `{"session_id":"2f3c9e58","cwd":"C:\\Users\\a\\repo","hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"git push origin main"}}`)
	if !env.KnownHost || env.Event != "pre_tool" || env.Input != InputObject {
		t.Fatalf("identity: %+v", env)
	}
	if env.Session != "2f3c9e58" || env.Cwd != "C:/Users/a/repo" || env.StopReentry {
		t.Fatalf("fields: %+v", env)
	}
	tool := env.Tool
	if tool == nil || tool.Kind != "shell" || tool.Name != "Bash" || tool.Command == nil || *tool.Command != "git push origin main" {
		t.Fatalf("tool: %+v", tool)
	}
	if tool.Output != nil || tool.ExitCode != nil || tool.OutputObj != nil {
		t.Fatalf("pre_tool must carry no output: %+v", tool)
	}
}

func TestDecodeMalformedInputYieldsBareEvent(t *testing.T) {
	hostileCwdEnv(t)
	cases := []struct {
		name  string
		input string
		state InputState
	}{
		{"empty", "", InputEmpty},
		{"whitespace", " \n\t", InputEmpty},
		{"syntax", "{not json", InputMalformed},
		{"truncated", `{"tool_name":"Bash"`, InputMalformed},
		{"bom", "\ufeff{}", InputMalformed},
		{"bad utf8", "{\"prompt\":\"\xff\"}", InputMalformed},
		{"array", `[1,2]`, InputNotObject},
		{"null", `null`, InputNotObject},
		{"string", `"x"`, InputNotObject},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := mustDecode(t, "claude", "pre_tool", tc.input)
			if env.Input != tc.state {
				t.Fatalf("state %v want %v", env.Input, tc.state)
			}
			if env.Event != "pre_tool" || env.Session != "default" || env.Cwd != "" || env.StopReentry {
				t.Fatalf("bare event: %+v", env)
			}
			if env.Tool == nil || env.Tool.Kind != "none" || env.Tool.Name != "" || env.Tool.Command != nil {
				t.Fatalf("pre_tool always carries a tool: %+v", env.Tool)
			}
			prompt := mustDecode(t, "claude", "prompt", tc.input)
			if prompt.Tool != nil || prompt.Prompt == nil || *prompt.Prompt != "" {
				t.Fatalf("prompt: %+v", prompt)
			}
			stop := mustDecode(t, "claude", "stop", tc.input)
			if stop.FinalMessage != nil {
				t.Fatalf("stop without message must be nil: %+v", stop.FinalMessage)
			}
		})
	}
}

func TestDecodeUnknownHookIsUsageError(t *testing.T) {
	if _, err := DecodeEnvelope("claude", "bogus", []byte(`{}`)); !errors.Is(err, ErrUsage) {
		t.Fatalf("got %v", err)
	}
}

func TestDecodeUnknownHostUsesGenericShape(t *testing.T) {
	env := mustDecode(t, "mystery", "prompt", `{"prompt":"hi","session_id":"s1","cwd":"/r"}`)
	if env.KnownHost || env.Host != "mystery" {
		t.Fatalf("host: %+v", env)
	}
	if env.Prompt == nil || *env.Prompt != "hi" || env.Session != "s1" || env.Cwd != "/r" {
		t.Fatalf("fields: %+v", env)
	}
}

func TestDecodeStop(t *testing.T) {
	env := mustDecode(t, "codex", "stop", `{"stop_hook_active":true,"last_assistant_message":"done"}`)
	if !env.StopReentry || env.FinalMessage == nil || *env.FinalMessage != "done" {
		t.Fatalf("%+v", env)
	}
	empty := mustDecode(t, "codex", "stop", `{"last_assistant_message":""}`)
	if empty.FinalMessage == nil || *empty.FinalMessage != "" || empty.StopReentry {
		t.Fatalf("%+v", empty)
	}
	absent := mustDecode(t, "codex", "stop", `{"stop_hook_active":false}`)
	if absent.FinalMessage != nil || absent.StopReentry {
		t.Fatalf("%+v", absent)
	}
}

func TestDecodePostToolResponses(t *testing.T) {
	env := mustDecode(t, "claude", "post_web", `{"tool_name":"Bash","tool_input":{"command":"ls"},"tool_response":{"stdout":"a","stderr":"b","exitCode":2}}`)
	if env.Event != "post_tool" || env.Hook != "post_web" {
		t.Fatalf("alias: %+v", env)
	}
	if env.Tool.Output == nil || *env.Tool.Output != "a\nb" || env.Tool.ExitCode == nil || *env.Tool.ExitCode != 2 || env.Tool.OutputObj == nil {
		t.Fatalf("%+v", env.Tool)
	}

	write := mustDecode(t, "claude", "post_tool", `{"tool_name":"Write","tool_input":{"file_path":"x"},"tool_response":{"filePath":"é","success":true,"n":[1,{"k":null}]}}`)
	if write.Tool.Kind != "write" || *write.Tool.Output != `{"filePath": "\u00e9", "success": true, "n": [1, {"k": null}]}` {
		t.Fatalf("%+v %q", write.Tool, *write.Tool.Output)
	}

	text := mustDecode(t, "claude", "post_tool", `{"tool_name":"Skill","tool_response":"plain"}`)
	if *text.Tool.Output != "plain" || text.Tool.ExitCode != nil || text.Tool.Command != nil {
		t.Fatalf("%+v", text.Tool)
	}

	nullResp := mustDecode(t, "claude", "post_tool", `{"tool_name":"Skill","tool_response":null}`)
	if nullResp.Tool.Output == nil || *nullResp.Tool.Output != "" || nullResp.Tool.OutputObj != nil {
		t.Fatalf("%+v", nullResp.Tool)
	}

	codes := mustDecode(t, "claude", "post_tool", `{"tool_name":"Bash","tool_response":{"exit_code":true,"exitCode":"7","returncode":3}}`)
	if codes.Tool.ExitCode == nil || *codes.Tool.ExitCode != 3 {
		t.Fatalf("%+v", codes.Tool.ExitCode)
	}
}

func TestDecodeToolInputForms(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		command string
	}{
		{"plain string", `{"tool_name":"Bash","tool_input":"ls -la"}`, "ls -la"},
		{"json string", `{"tool_name":"Bash","tool_input":"{\"command\":\"pwd\"}"}`, "pwd"},
		{"list command", `{"tool_name":"shell","tool_input":{"command":["git","status"]}}`, "git status"},
		{"cmd key", `{"tool_name":"shell_command","tool_input":{"cmd":"dir"}}`, "dir"},
		{"missing input", `{"tool_name":"Bash"}`, ""},
		{"non object input", `{"tool_name":"Bash","tool_input":5}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := mustDecode(t, "codex", "pre_tool", tc.input)
			if env.Tool.Command == nil || *env.Tool.Command != tc.command {
				t.Fatalf("command %v want %q", env.Tool.Command, tc.command)
			}
		})
	}
	env := mustDecode(t, "claude", "pre_tool", `{"tool_name":"Read","tool_input":{"file_path":"a"}}`)
	if env.Tool.Kind != "other" || env.Tool.Command != nil {
		t.Fatalf("%+v", env.Tool)
	}
}

func TestDecodeSessionSanitizing(t *testing.T) {
	cases := [][2]string{
		{`{"session_id":"a b/c!.."}`, "abc"},
		{`{"session_id":"ok_1-2"}`, "ok_1-2"},
		{`{"session_id":"!!!"}`, "default"},
		{`{"session_id":""}`, "default"},
		{`{}`, "default"},
	}
	for _, c := range cases {
		if got := mustDecode(t, "claude", "prompt", c[0]).Session; got != c[1] {
			t.Errorf("%s: got %q want %q", c[0], got, c[1])
		}
	}
	long := mustDecode(t, "claude", "prompt", `{"session_id":"0123456789012345678901234567890123456789012345"}`)
	if len(long.Session) != 40 {
		t.Fatalf("len %d", len(long.Session))
	}
}

func TestDecodeSessionStartCompactAndModelSwitch(t *testing.T) {
	start := mustDecode(t, "claude", "session_start", `{"source":"resume","transcript_path":"t.jsonl"}`)
	if start.Source != "resume" || start.TranscriptPath != "t.jsonl" {
		t.Fatalf("%+v", start)
	}
	other := mustDecode(t, "claude", "prompt", `{"source":"resume"}`)
	if other.Source != "" {
		t.Fatalf("source only on session_start: %+v", other)
	}
	bad := mustDecode(t, "claude", "session_start", `{"source":"weird"}`)
	if bad.Source != "" {
		t.Fatalf("%+v", bad)
	}
	compact := mustDecode(t, "claude", "pre_compact", `{"trigger":"auto"}`)
	if compact.Trigger != "auto" {
		t.Fatalf("%+v", compact)
	}
	if mustDecode(t, "claude", "pre_compact", `{"trigger":"x"}`).Trigger != "" {
		t.Fatal("unknown trigger must be dropped")
	}
	sw := mustDecode(t, "claude", "model_switch", `{"to_model":"m","context_tokens":10,"unrelated":1,"source":"s"}`)
	if len(sw.Extra) != 3 || string(sw.Extra["to_model"]) != `"m"` || string(sw.Extra["context_tokens"]) != `10` || string(sw.Extra["source"]) != `"s"` {
		t.Fatalf("%+v", sw.Extra)
	}
	if plain := mustDecode(t, "claude", "stop", `{"to_model":"m"}`); plain.Extra != nil {
		t.Fatalf("extra only on model_switch: %+v", plain.Extra)
	}
}

func TestDecodePostToolBatch(t *testing.T) {
	env := mustDecode(t, "claude", "post_batch", `{"tool_calls":[
		{"tool_name":"Bash","tool_input":{"command":"x"},"tool_response":{"stdout":"o","exit_code":1,"is_error":true}},
		"junk",
		{"tool_name":"mcp__a__b","tool_response":{"interrupted":true}},
		{"tool_name":"Read","isError":false}
	]}`)
	if env.Event != "post_tool_batch" || len(env.Calls) != 3 {
		t.Fatalf("%+v", env)
	}
	first := env.Calls[0]
	if first.Kind != "shell" || first.Output != "o" || first.ExitCode == nil || *first.ExitCode != 1 || first.IsError == nil || !*first.IsError || string(first.Input) != `{"command":"x"}` {
		t.Fatalf("%+v", first)
	}
	second := env.Calls[1]
	if second.Kind != "mcp" || second.IsError == nil || !*second.IsError || second.Input != nil {
		t.Fatalf("%+v", second)
	}
	third := env.Calls[2]
	if third.IsError == nil || *third.IsError {
		t.Fatalf("%+v", third)
	}
	empty := mustDecode(t, "claude", "post_tool_batch", `{"tool_calls":"nope"}`)
	if empty.Calls == nil || len(empty.Calls) != 0 {
		t.Fatalf("batch always carries a calls list: %#v", empty.Calls)
	}
	if mustDecode(t, "claude", "post_tool", `{"tool_calls":[]}`).Calls != nil {
		t.Fatal("calls only on post_tool_batch")
	}
}

func TestDecodeAgy(t *testing.T) {
	env := mustDecode(t, "agy", "pre_invocation", `{"conversationId":"c-1!","workspacePaths":["C:\\w"],"cwd":"/ignored","lastUserInput":"go","continuationActive":true,"transcriptPath":"t.json"}`)
	if env.Event != "prompt" || env.Hook != "pre_invocation" || env.Session != "c-1" || env.Cwd != "C:/w" {
		t.Fatalf("%+v", env)
	}
	if env.Prompt == nil || *env.Prompt != "go" || !env.StopReentry || env.TranscriptPath != "t.json" || env.Tool != nil {
		t.Fatalf("%+v", env)
	}

	tool := mustDecode(t, "agy", "pre_tool", `{"conversationId":"c","cwd":"/p","toolCall":{"name":"run_command","args":{"CommandLine":"dir"}}}`)
	if tool.Cwd != "/p" || tool.Tool == nil || tool.Tool.Kind != "shell" || tool.Tool.Command == nil || *tool.Tool.Command != "dir" || tool.Tool.Output != nil {
		t.Fatalf("%+v %+v", tool, tool.Tool)
	}

	failed := mustDecode(t, "agy", "post_tool", `{"conversationId":"c","toolCall":{"name":"edit_file","args":"{\"TargetFile\":\"a\"}"},"error":"boom"}`)
	if failed.Tool.Kind != "edit" || failed.Tool.Output == nil || *failed.Tool.Output != "boom" || failed.Tool.Command != nil {
		t.Fatalf("%+v", failed.Tool)
	}

	bare := mustDecode(t, "agy", "post_tool", `{}`)
	if bare.Tool != nil || bare.Session != "default" {
		t.Fatalf("%+v", bare)
	}
	withEmptyCall := mustDecode(t, "agy", "post_tool", `{"toolCall":{}}`)
	if withEmptyCall.Tool == nil || withEmptyCall.Tool.Kind != "none" {
		t.Fatalf("%+v", withEmptyCall.Tool)
	}
	stop := mustDecode(t, "agy", "stop", `{"conversationId":"c"}`)
	if stop.FinalMessage != nil {
		t.Fatalf("agy stop has no final message: %+v", stop)
	}
}

func TestDecodeCodeRightIsIdentity(t *testing.T) {
	env := mustDecode(t, "coderight", "stop", `{"event":"post_web","session":"x y","cwd":"C:\\r","stop_reentry":true,"extra":1}`)
	if env.Event != "post_tool" || env.Session != "x y" || env.Cwd != `C:\r` || !env.StopReentry || !env.KnownHost {
		t.Fatalf("%+v", env)
	}
	if string(env.Native["extra"]) != `1` {
		t.Fatalf("%+v", env.Native)
	}
	hostileCwdEnv(t)
	defaults := mustDecode(t, "coderight", "post_batch", `{}`)
	if defaults.Event != "post_tool_batch" || defaults.Session != "default" || defaults.Cwd != "" || defaults.StopReentry || defaults.Tool != nil {
		t.Fatalf("%+v", defaults)
	}
	if empty := mustDecode(t, "coderight", "stop", `{"cwd":""}`); empty.Cwd != "" {
		t.Fatalf("present cwd is kept as sent: %q", empty.Cwd)
	}
}

func TestDecodeCwdIsPayloadOnly(t *testing.T) {
	hostileCwdEnv(t)
	for _, host := range []string{"claude", "codex", "mystery", "coderight", "agy"} {
		for _, input := range []string{``, `{}`, `{"cwd":""}`, `{"cwd":null}`, `{"workspacePaths":[]}`} {
			if got := mustDecode(t, host, "prompt", input).Cwd; got != "" {
				t.Fatalf("%s %q: cwd must stay empty, got %q", host, input, got)
			}
		}
	}
	if got := mustDecode(t, "agy", "prompt", `{"workspacePaths":[""],"cwd":"/p"}`).Cwd; got != "/p" {
		t.Fatalf("agy empty workspace falls to cwd: %q", got)
	}
	if got := mustDecode(t, "claude", "prompt", `{"cwd":"/r"}`).Cwd; got != "/r" {
		t.Fatalf("payload cwd wins: %q", got)
	}
}

func TestDecodeStopFinalMessageNullAndFalsy(t *testing.T) {
	for _, v := range []string{`null`, `false`, `0`, `""`, `[]`, `{}`} {
		env := mustDecode(t, "claude", "stop", `{"last_assistant_message":`+v+`}`)
		if env.FinalMessage == nil || *env.FinalMessage != "" {
			t.Errorf("%s: want empty message, got %v", v, env.FinalMessage)
		}
	}
	if env := mustDecode(t, "claude", "stop", `{}`); env.FinalMessage != nil {
		t.Fatalf("absent key must stay nil: %v", env.FinalMessage)
	}
	if env := mustDecode(t, "claude", "prompt", `{"last_assistant_message":"x"}`); env.FinalMessage != nil {
		t.Fatalf("final message only on stop: %v", env.FinalMessage)
	}
}

func TestDecodeStopReentryTruthiness(t *testing.T) {
	cases := []struct {
		value string
		want  bool
	}{
		{`true`, true}, {`1`, true}, {`-1`, true}, {`2.5`, true}, {`1e400`, true},
		{`"false"`, true}, {`"0"`, true}, {`[0]`, true}, {`{"a":0}`, true},
		{`false`, false}, {`null`, false}, {`0`, false}, {`-0`, false}, {`0.0`, false},
		{`""`, false}, {`[]`, false}, {`{}`, false},
	}
	for _, tc := range cases {
		if got := mustDecode(t, "claude", "stop", `{"stop_hook_active":`+tc.value+`}`).StopReentry; got != tc.want {
			t.Errorf("stop_hook_active %s: got %v want %v", tc.value, got, tc.want)
		}
		if got := mustDecode(t, "agy", "stop", `{"continuationActive":`+tc.value+`}`).StopReentry; got != tc.want {
			t.Errorf("continuationActive %s: got %v want %v", tc.value, got, tc.want)
		}
		if got := mustDecode(t, "coderight", "stop", `{"stop_reentry":`+tc.value+`}`).StopReentry; got != tc.want {
			t.Errorf("stop_reentry %s: got %v want %v", tc.value, got, tc.want)
		}
	}
	if mustDecode(t, "claude", "stop", `{}`).StopReentry {
		t.Fatal("absent flag must be false")
	}
}

func TestDecodeToolOutputText(t *testing.T) {
	cases := []struct {
		name, response, want string
	}{
		{"key order", `{"stderr":"b","stdout":"a"}`, "a\nb"},
		{"empty strings fall to dump", `{"stdout":""}`, `{"stdout": ""}`},
		{"list items", `{"content":[{"text":"a"},{"k":1},"s",3,true,null]}`, "a\n\ns\n3\nTrue\nNone"},
		{"empty list falls to dump", `{"content":[]}`, `{"content": []}`},
		{"empty array", `[]`, `[]`},
		{"scalar", `0`, `0`},
		{"negative zero int", `{"n":-0}`, `{"n": 0}`},
		{"non ascii", `{"k":"é\u007f"}`, `{"k": "\u00e9\u007f"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := mustDecode(t, "claude", "post_tool", `{"tool_name":"Skill","tool_response":`+tc.response+`}`)
			if env.Tool.Output == nil || *env.Tool.Output != tc.want {
				t.Fatalf("got %v want %q", env.Tool.Output, tc.want)
			}
			if env.Tool.OutputObj == nil {
				t.Fatal("non-null response keeps its raw object")
			}
		})
	}
	if env := mustDecode(t, "claude", "post_tool", `{"tool_name":"Skill"}`); env.Tool.Output != nil || env.Tool.OutputObj != nil {
		t.Fatalf("absent response: %+v", env.Tool)
	}
}

func TestClaudeFailureEventsNormalizeLikeTheProbe(t *testing.T) {
	raw, err := os.ReadFile("testdata/claude_2_1_346_failure_probe.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	failure := mustDecode(t, "claude", "post_tool", string(fixture["failure"]))
	tool := failure.Tool
	if failure.Event != "post_tool" || tool == nil || !tool.Failure || tool.ToolUseID != "toolu_01ProYjSTz3pr5TiCMxNvjZX" || tool.Interrupted {
		t.Fatalf("failure tool: %+v", tool)
	}
	if tool.IsError == nil || !*tool.IsError || tool.ExitCode == nil || *tool.ExitCode != 3 || tool.Output == nil || *tool.Output != "Exit code 3\nprobe-out\nprobe-err" || tool.OutputObj != nil {
		t.Fatalf("failure fields: %+v", tool)
	}
	success := mustDecode(t, "claude", "post_tool", string(fixture["success"]))
	if success.Tool.Failure || success.Tool.IsError != nil || success.Tool.ToolUseID != "toolu_01USxJTYxUXPMfavirxmu9my" {
		t.Fatalf("a passing call is not a failure: %+v", success.Tool)
	}
	for name, body := range map[string]string{
		"interrupted":  `{"hook_event_name":"PostToolUseFailure","tool_name":"Bash","tool_input":{"command":"sleep 9"},"error":"Exit code 130\n","is_interrupt":true}`,
		"no exit line": `{"hook_event_name":"PostToolUseFailure","tool_name":"Bash","tool_input":{"command":"x"},"error":"Command timed out","is_interrupt":false}`,
	} {
		env := mustDecode(t, "claude", "post_tool", body)
		if (name == "interrupted") != env.Tool.Interrupted {
			t.Fatalf("%s: interrupted %v", name, env.Tool.Interrupted)
		}
		if (name == "interrupted") != (env.Tool.ExitCode != nil) {
			t.Fatalf("%s: a missing exit code stays unknown, got %v", name, env.Tool.ExitCode)
		}
	}
	batch := mustDecode(t, "claude", "post_tool_batch", string(fixture["batch"]))
	if len(batch.Calls) != 2 || batch.Calls[0].ExitCode == nil || *batch.Calls[0].ExitCode != 3 || batch.Calls[0].ToolUseID != "toolu_01ProYjSTz3pr5TiCMxNvjZX" {
		t.Fatalf("batch failure: %+v", batch.Calls)
	}
	if batch.Calls[1].ExitCode != nil || batch.Calls[1].ToolUseID != "toolu_01USxJTYxUXPMfavirxmu9my" || batch.Calls[1].Output != "ok-probe" {
		t.Fatalf("a string response without an exit line has no exit code: %+v", batch.Calls[1])
	}
}
