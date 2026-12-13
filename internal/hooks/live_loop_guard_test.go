package hooks

import (
	"encoding/json"
	"testing"
)

func TestLiveLoopSignatureClassifiesRefusal(t *testing.T) {
	base, passed, family := liveLoopSignature(liveLoopCall{output: "[legion rule]\nWhy: blocked"}, "repo")
	if base == "" || passed || family != "" {
		t.Fatalf("signature = %q, passed=%v, family=%q", base, passed, family)
	}
}

func TestLiveLoopSignatureIgnoresCleanCall(t *testing.T) {
	exit := 0
	base, passed, family := liveLoopSignature(liveLoopCall{output: "ok", exitCode: &exit}, "repo")
	if base != "" || !passed || family != "" {
		t.Fatalf("signature = %q, passed=%v, family=%q", base, passed, family)
	}
}

func TestLiveLoopCallsUsesBatchAndSingleTool(t *testing.T) {
	env := Envelope{Event: "post_tool_batch", Calls: []Call{{Name: "x", Input: []byte(`{"a":1}`), Output: "out"}}}
	if got := liveLoopCalls(env); len(got) != 1 || got[0].name != "x" || got[0].input != `{"a":1}` {
		t.Fatalf("batch calls = %+v", got)
	}
	out := "single"
	env = Envelope{Event: "post_tool", Tool: &Tool{Name: "x", Input: map[string]json.RawMessage{"a": []byte(`1`)}, Output: &out}}
	if got := liveLoopCalls(env); len(got) != 1 || got[0].name != "x" || got[0].output != out {
		t.Fatalf("single call = %+v", got)
	}
}
