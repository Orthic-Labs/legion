package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyRuntimeCallsEmptyRunIsNotRun(t *testing.T) {
	run := t.TempDir()
	got, err := VerifyRuntimeCalls(run)
	if err != nil || got["status"] != "not-run" || got["count"] != 0 {
		t.Fatalf("empty runtime run = %#v, %v", got, err)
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
	if err != nil || got["status"] != "invalid" || got["count"] != 1 {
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
