package hooks

import "testing"

func TestCodeRightPayloadThroughDecodeEnvelope(t *testing.T) {
	hostileCwdEnv(t)
	payload := `{"v":1,"event":"post_batch","session":"s-1","cwd":"C:\\repo","stop_reentry":true,` +
		`"prompt":"hi","final_message":"done","trigger":"auto","source":"resume","transcript_path":"C:\\t.jsonl",` +
		`"extra":{"k":1},"tool":{"name":"Bash","kind":"shell","input":{"command":"ls"},"command":"ls",` +
		`"output":"out","output_obj":{"stdout":"out"},"exit_code":0},` +
		`"calls":[{"name":"Read","kind":"other","output":"x","exit_code":2,"is_error":true}]}`
	env := mustDecode(t, "coderight", "stop", payload)
	if env.Host != "coderight" || !env.KnownHost || env.Hook != "stop" || env.Event != "post_tool_batch" {
		t.Fatalf("identity %+v", env)
	}
	if env.Session != "s-1" || env.Cwd != `C:\repo` || !env.StopReentry {
		t.Fatalf("session, cwd or stop_reentry %+v", env)
	}
	tool := env.Tool
	if tool == nil || tool.Name != "Bash" || tool.Kind != "shell" || tool.Command == nil || *tool.Command != "ls" {
		t.Fatalf("tool %+v", tool)
	}
	if tool.Output == nil || *tool.Output != "out" || string(tool.OutputObj) != `{"stdout":"out"}` {
		t.Fatalf("tool output %+v", tool)
	}
	if tool.ExitCode == nil || *tool.ExitCode != 0 || string(tool.Input["command"]) != `"ls"` {
		t.Fatalf("tool exit code or input %+v", tool)
	}
	if env.Prompt == nil || *env.Prompt != "hi" || env.FinalMessage == nil || *env.FinalMessage != "done" {
		t.Fatalf("prompt or final message %+v", env)
	}
	if env.Trigger != "auto" || env.Source != "resume" || env.TranscriptPath != `C:\t.jsonl` {
		t.Fatalf("trigger, source or transcript %+v", env)
	}
	if string(env.Extra["k"]) != `1` {
		t.Fatalf("extra %+v", env.Extra)
	}
	if len(env.Calls) != 1 || env.Calls[0].Name != "Read" || env.Calls[0].ExitCode == nil || *env.Calls[0].ExitCode != 2 || env.Calls[0].IsError == nil || !*env.Calls[0].IsError {
		t.Fatalf("calls %+v", env.Calls)
	}
	for _, k := range []string{"tool", "calls", "extra", "cwd", "trigger"} {
		if _, ok := env.Native[k]; !ok {
			t.Fatalf("native lost %q", k)
		}
	}
	if string(env.Native["cwd"]) != `"C:\\repo"` {
		t.Fatalf("native cwd %s", env.Native["cwd"])
	}
}

func TestCodeRightCwdStaysPayloadOnlyWithTool(t *testing.T) {
	hostileCwdEnv(t)
	bare := mustDecode(t, "coderight", "pre_tool", `{"tool":{"name":"Edit","kind":"edit","input":{"file_path":"a.go"}}}`)
	if bare.Event != "pre_tool" || bare.Cwd != "" || bare.Native == nil {
		t.Fatalf("hostile env reached cwd or event: %+v", bare)
	}
	if bare.Tool == nil || bare.Tool.Kind != "edit" || string(bare.Tool.Input["file_path"]) != `"a.go"` {
		t.Fatalf("tool lost under hostile env %+v", bare.Tool)
	}
}
