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

func TestShellBatchReceiptChecksProjectedStatePolicyAndOptionalIDs(t *testing.T) {
	// Deliberately incomplete. Exercise identity parsing without manufacturing a
	// usable receipt. No case can establish that ShellCheck executed.
	partial := map[string]any{
		"receiptId": shellReceiptPrefix + shellEmptyConfig,
		"complete":  true, "offline": true, "exitCode": 0,
		"state": "completed", "policyId": shellPolicyID,
	}
	for _, ids := range []map[string]string{nil, {"requestId": "security-producer:" + shellPlanProviderID + ":" + shellEmptyConfig, "providerId": shellPlanProviderID, "planId": shellEmptyConfig}} {
		for k, v := range ids {
			partial[k] = v
		}
		if id, reason := shellBatchReceipt(mustJSON(t, partial), nil, shellEmptyConfig); id != "" || reason != "invalid-tool-identity" {
			t.Fatalf("unexpected identity handling: %s", reason)
		}
	}
	for k, reason := range map[string]string{"requestId": "invalid-request-id", "providerId": "invalid-provider-id", "planId": "invalid-plan-id", "state": "invalid-execution-state", "policyId": "invalid-policy-id"} {
		orig := partial[k]
		for _, bad := range []any{nil, "wrong", false} {
			partial[k] = bad
			if id, got := shellBatchReceipt(mustJSON(t, partial), nil, shellEmptyConfig); id != "" || got != reason {
				t.Fatalf("%s: got %q, want %q", k, got, reason)
			}
		}
		partial[k] = orig
	}
}

func TestShellPolicyIDNeverSubstitutesForExecutionEvidence(t *testing.T) {
	for _, id := range []string{shellPolicyID, shellOwnerPolicyID, shellOwnerPolicyID + "-other"} {
		partial := map[string]any{
			"receiptId": shellReceiptPrefix + shellEmptyConfig, "complete": true, "offline": true,
			"exitCode": 0, "state": "completed", "policyId": id,
		}
		want := "invalid-tool-identity"
		if id != shellPolicyID && id != shellOwnerPolicyID {
			want = "invalid-policy-id"
		}
		if receipt, reason := shellBatchReceipt(mustJSON(t, partial), nil, shellEmptyConfig); receipt != "" || reason != want {
			t.Fatalf("policy %q: got %q want %q", id, reason, want)
		}
	}
}
