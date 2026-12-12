package hooks

import "testing"

func TestMergeResultsPortsHarnessSemantics(t *testing.T) {
	replaced := map[string]string{"stdout": "last"}
	got := MergeResults([]HookResult{
		{Decision: "deny", Reason: "first", Context: "ctx", UserMessage: "same", ReplaceOutput: map[string]string{"stdout": "first"}, Code: "D1"},
		{Decision: "halt", Reason: "stop", Context: "ctx", UserMessage: "same", ReplaceOutput: replaced, Code: "H1"},
		{Decision: "deny", Reason: "late", Code: "D2"},
	})
	if got.Decision != "halt" || got.Reason != "stop" || got.Code != "H1" {
		t.Fatalf("priority winner = %#v", got)
	}
	if got.Context != "ctx\nctx" || got.UserMessage != "same\nsame" {
		t.Fatalf("duplicate messages not preserved = %#v", got)
	}
	if got.ReplaceOutput == nil || got.ReplaceOutput.(map[string]string)["stdout"] != "last" {
		t.Fatalf("replacement = %#v", got.ReplaceOutput)
	}
}

func TestMergeResultsUnknownDecisionAndTie(t *testing.T) {
	got := MergeResults([]HookResult{{Decision: "bogus", Reason: "ignored"}, {Decision: "ask", Reason: "first"}, {Decision: "ask", Reason: "second"}})
	if got.Decision != "ask" || got.Reason != "first" {
		t.Fatalf("unknown or tie handling = %#v", got)
	}
}

func TestMergePreservesEarlierCodeWhenWinnerOmitsIt(t *testing.T) {
	got := MergeResults([]HookResult{{Decision: "deny", Code: "D1"}, {Decision: "halt", Reason: "stop"}})
	if got.Decision != "halt" || got.Code != "D1" {
		t.Fatalf("lost prior code: %+v", got)
	}
}
