package audit

import "testing"

func TestDecodeReviewStreamReconcilesCumulativeUsage(t *testing.T) {
	raw := []byte(`{"type":"system","subtype":"init","session_id":"s"}
{"type":"result","session_id":"s","usage":{"input_tokens":2,"cache_read_input_tokens":3,"cache_creation_input_tokens":4,"output_tokens":5,"output_tokens_details":{"thinking_tokens":1}},"structured_output":{"ok":true}}`)
	o, err := DecodeReviewStream(raw, map[string]any{"type": "object", "properties": map[string]any{"ok": map[string]any{"type": "boolean"}}, "required": []any{"ok"}})
	if err != nil || o.Usage.InputTokens == nil || *o.Usage.InputTokens != 9 || o.Usage.RetryTokens == nil || *o.Usage.RetryTokens != 0 {
		t.Fatalf("decode usage: %#v, %v", o, err)
	}
}

func TestDecodeReviewStreamClassifiesTerminalWithoutBody(t *testing.T) {
	raw := []byte(`{"type":"result","is_error":true,"subtype":"error_max_budget_usd","num_turns":2,"stop_reason":"refusal","usage":{"input_tokens":1,"cache_read_input_tokens":0,"cache_creation_input_tokens":0,"output_tokens":1}}`)
	o, err := DecodeReviewStream(raw, nil)
	if err != nil || o.Failure != "native result failed/refused; subtype=error_max_budget_usd; num_turns=2; stop_reason=refusal; raw usage retained" {
		t.Fatalf("failure=%q err=%v", o.Failure, err)
	}
}

func TestValidateReviewSchemaRejectsUnknownKeyword(t *testing.T) {
	if err := ValidateReviewSchema(map[string]any{"ok": true}, map[string]any{"wat": true}); err == nil {
		t.Fatal("unknown schema keyword accepted")
	}
}
