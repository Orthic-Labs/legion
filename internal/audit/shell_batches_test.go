package audit

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestShellBatchRejectsAbsentFalseNullAndUnboundReceipt(t *testing.T) {
	for _, key := range []string{"complete", "offline", "receiptId", "exitCode"} {
		for _, bad := range []any{nil, false, "", "false"} {
			receipt := map[string]any{"complete": true, "offline": true, "exitCode": 0, "receiptId": shellReceiptPrefix + shellEmptyConfig}
			receipt[key] = bad
			id, reason := shellBatchReceipt(mustJSON(t, receipt), []string{"a.sh"}, shellEmptyConfig)
			expected := "invalid-execution-flags"
			if key == "receiptId" {
				expected = "invalid-receipt-id"
			}
			if id != "" || reason != expected {
				t.Fatalf("%s=%v: %s", key, bad, reason)
			}
			delete(receipt, key)
			if _, reason := shellBatchReceipt(mustJSON(t, receipt), nil, shellEmptyConfig); reason != expected {
				t.Fatalf("missing %s: %s", key, reason)
			}
		}
	}
}
func TestShellBatchMalformedRowsNeverSupplyCoverage(t *testing.T) {
	run := map[string]any{"base": "", "paths": []string{"a.sh", "b.sh", "dir/foo:bar.sh"}, "ownedConfigDigest": shellEmptyConfig, "receipt": map[string]any{"receiptId": shellReceiptPrefix + shellEmptyConfig, "complete": false}}
	raw := mustJSON(t, map[string]any{"producer": map[string]any{"tool": "shellcheck", "mode": "tool", "offline": true, "runs": []any{run, run}}})
	o, err := ParseShellBatchObservation(raw, []string{"a.sh"}, shellEmptyConfig)
	if err != nil || o.Status != ShellBatchUnknown || len(o.MissingPaths) != 1 || len(o.DuplicatePaths) != 2 || !slices.Contains(o.UnexpectedPaths, "b.sh") || o.ReceiptMatchesLast || !slices.Contains(o.Diagnostics, "invalid-execution-flags") || !slices.Contains(o.Diagnostics, "invalid-batch-path") {
		t.Fatalf("%+v %v", o, err)
	}
	if _, err := ParseShellBatchObservation(json.RawMessage("{\"producer\":null,\"producer\":null}"), nil, shellEmptyConfig); err == nil {
		t.Fatal("accepted duplicate field")
	}
}
