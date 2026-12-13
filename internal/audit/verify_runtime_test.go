package audit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Orthic-Labs/legion/internal/identity"
)

func TestRuntimeReceiptRequiresBothMACAndReservation(t *testing.T) {
	run, state := t.TempDir(), t.TempDir()
	t.Setenv(identity.Current().StateEnvVar, state)
	key := []byte("test-epoch-key-123456789")
	epoch := domainDigest("legion-audit-epoch:v1", key)
	for _, dir := range []string{filepath.Join(run, "runtime-calls"), filepath.Join(state, "audit-lens-epoch-keys")} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(state, "audit-lens-epoch-keys", epoch[7:]+".key"), []byte(hex.EncodeToString(key)), 0600); err != nil {
		t.Fatal(err)
	}
	write := func(name string, v any) {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(run, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	evidence := observationReceipt(t)
	evidence["schemaVersion"] = 1
	evidence["kind"] = "legion-runtime-call"
	evidence["modelAction"] = map[string]any{"kind": "unavailable"}
	evidence["authorization"].(map[string]any)["reservationId"] = "res"
	usage := map[string]any{"reservationId": "res", "receiptId": "receipt", "failed": false}
	evidence["observation"].(map[string]any)["usage"] = usage
	write("plan.json", map[string]any{"epoch": map[string]any{"digest": epoch}, "reviewContext": map[string]any{"snapshotKey": evidence["snapshotKey"]}})
	body, err := canonicalResultJSON(marshalRuntimeJSON(map[string]any{
		"schemaVersion": 1, "kind": "legion-audit-runtime-call", "macDomain": runtimeCallDomain, "epochDigest": epoch,
		"callId": "call-1", "requestDigest": evidence["requestDigest"], "snapshotKey": evidence["snapshotKey"], "evidence": evidence,
	}))
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(body)
	evidence["authentication"] = map[string]any{"alg": "HMAC-SHA256", "epochDigest": epoch, "macDomain": runtimeCallDomain, "mac": hex.EncodeToString(mac.Sum(nil))}
	write("runtime-calls/call.json", evidence)
	check := func(status string) {
		t.Helper()
		got, err := VerifyRuntimeCalls(run)
		if err != nil || got["status"] != status {
			t.Fatalf("wanted %s, got %v, %v", status, got, err)
		}
	}
	check("invalid")
	write("next-state.json", map[string]any{"kind": "legion-audit-next-state", "schemaVersion": 2, "reservations": map[string]any{"res": map[string]any{"callId": "call-1", "transportAuthorized": true, "nativeCostRequired": true, "usage": usage}}})
	check("verified")
	evidence["seatId"] = "changed-after-signing"
	write("runtime-calls/call.json", evidence)
	check("invalid")
}

func TestVerifyRuntimeCallsEmptyRunIsNotRun(t *testing.T) {
	run := t.TempDir()
	got, err := VerifyRuntimeCalls(run)
	if err != nil || got["status"] != "not-run" || got["count"] != 0 {
		t.Fatalf("empty runtime run = %#v, %v", got, err)
	}
}

func TestRuntimeDirectoryLimitIncludesNonReceipts(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "runtime-calls")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	entries := runtimeEntryCounts{all: maxRuntimeCalls}
	var calls []any
	var errs []string
	if err := walkRuntime(root, 0, &entries, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, &calls, &errs); err == nil || entries.json != 0 {
		t.Fatal("directory bound did not count non-receipt entries")
	}
}

func TestMissingFollowupCannotHavePhysicalCalls(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "review-runtime.json"), []byte(`{"kind":"legion-audit-runtime","calls":0,"followup":{"calls":1}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if result, err := VerifyRuntimeCalls(root); err != nil || result["status"] != "invalid" {
		t.Fatalf("missing child was accepted: %v %v", result, err)
	}
}

func TestVerifyRuntimeCallsRejectsUnverifiedReceipt(t *testing.T) {
	run := t.TempDir()
	if err := os.Mkdir(filepath.Join(run, "runtime-calls"), 0o700); err != nil {
		t.Fatal(err)
	}
	receipt := []byte(`{"callId":"call-1","authorization":{"reservationId":"res-1"},"observation":{"usage":{"reservationId":"res-1","receiptId":"usage-1","failed":false}}}`)
	if err := os.WriteFile(filepath.Join(run, "runtime-calls", "one.json"), receipt, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := VerifyRuntimeCalls(run)
	if err != nil || got["status"] != "invalid" || got["count"] != 0 {
		t.Fatalf("unverified runtime receipt = %#v, %v", got, err)
	}
}

func TestVerifyRuntimeCallsRejectsUnknownField(t *testing.T) {
	run := t.TempDir()
	if err := os.Mkdir(filepath.Join(run, "runtime-calls"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "runtime-calls", "one.json"), []byte(`{"callId":"call-1","unknown":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := VerifyRuntimeCalls(run)
	if err != nil || got["status"] != "invalid" || got["count"] != 0 {
		t.Fatalf("unknown runtime field = %#v, %v", got, err)
	}
}
