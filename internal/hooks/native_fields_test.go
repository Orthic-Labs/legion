package hooks

import (
	"encoding/json"
	"reflect"
	"testing"
)

func nativeFieldsOf(t *testing.T, payload string) (Envelope, map[string]json.RawMessage) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		t.Fatal(err)
	}
	env := Envelope{Native: m}
	decodeNativeFields(&env, m)
	return env, m
}

func TestDecodeNativeFieldsScalars(t *testing.T) {
	env, _ := nativeFieldsOf(t, `{"prompt":"hi","final_message":"","trigger":"auto","source":"resume","transcript_path":"/t.jsonl","extra":{"to_model":"x"}}`)
	if env.Prompt == nil || *env.Prompt != "hi" {
		t.Fatalf("prompt %v", env.Prompt)
	}
	if env.FinalMessage == nil || *env.FinalMessage != "" {
		t.Fatalf("final message %v", env.FinalMessage)
	}
	if env.Trigger != "auto" || env.Source != "resume" || env.TranscriptPath != "/t.jsonl" {
		t.Fatalf("scalars %+v", env)
	}
	if string(env.Extra["to_model"]) != `"x"` {
		t.Fatalf("extra %v", env.Extra)
	}
}

func TestDecodeNativeFieldsCalls(t *testing.T) {
	env, _ := nativeFieldsOf(t, `{"calls":[{"name":"Bash","kind":"shell","input":{"command":"ls"},"output":"ok","exit_code":2,"is_error":true},7,{"name":"x","input":null,"is_error":false}]}`)
	if len(env.Calls) != 2 {
		t.Fatalf("calls %+v", env.Calls)
	}
	c := env.Calls[0]
	if c.Name != "Bash" || c.Kind != "shell" || c.Output != "ok" || string(c.Input) != `{"command":"ls"}` {
		t.Fatalf("call %+v", c)
	}
	if c.ExitCode == nil || *c.ExitCode != 2 || c.IsError == nil || !*c.IsError {
		t.Fatalf("call flags %+v", c)
	}
	d := env.Calls[1]
	if d.Input != nil || d.ExitCode != nil || d.IsError == nil || *d.IsError {
		t.Fatalf("second call %+v", d)
	}
}

func TestDecodeNativeFieldsIgnoresWrongTypes(t *testing.T) {
	env, _ := nativeFieldsOf(t, `{"prompt":3,"final_message":null,"calls":{},"trigger":1,"source":[],"transcript_path":false,"extra":"s","edits":[{"path":"a"}]}`)
	if env.Prompt != nil || env.FinalMessage != nil || env.Calls != nil || env.Extra != nil {
		t.Fatalf("unexpected %+v", env)
	}
	if env.Trigger != "" || env.Source != "" || env.TranscriptPath != "" {
		t.Fatalf("unexpected scalars %+v", env)
	}
}

func TestDecodeNativeFieldsAbsentAndNativeUntouched(t *testing.T) {
	payload := `{"tool":{"name":"x"},"event":"stop","session":"s","cwd":"/c","stop_reentry":true,"edits":[{"path":"a"}],"proj":"/p","extra":{"k":1}}`
	var before map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &before); err != nil {
		t.Fatal(err)
	}
	env, m := nativeFieldsOf(t, payload)
	if env.Prompt != nil || env.FinalMessage != nil || env.Calls != nil || env.Trigger != "" || env.Source != "" || env.TranscriptPath != "" {
		t.Fatalf("absent fields set %+v", env)
	}
	if env.Session != "" || env.Cwd != "" || env.Tool != nil || env.Event != "" || env.StopReentry {
		t.Fatalf("excluded fields touched %+v", env)
	}
	if !reflect.DeepEqual(m, before) || !reflect.DeepEqual(env.Native, before) {
		t.Fatal("native payload modified")
	}
}
