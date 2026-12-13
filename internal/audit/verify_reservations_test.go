package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReconcileRuntimeReservationsAbsent(t *testing.T) {
	got, err := reconcileRuntimeReservations(t.TempDir(), nil)
	if err != nil || got != nil {
		t.Fatalf("absent accounting = %#v, %v", got, err)
	}
}

func TestReconcileRuntimeReservationsMatchesNativeLedger(t *testing.T) {
	run := t.TempDir()
	usage := map[string]any{"reservationId": "res-1", "receiptId": "receipt-1", "failed": false}
	state := map[string]any{"kind": "legion-audit-next-state", "schemaVersion": 1, "reservations": map[string]any{"res-1": map[string]any{"transportAuthorized": true, "nativeCostRequired": true, "callId": "call-1", "usage": usage, "reportedApiCostUsd": "0.25"}}}
	b, _ := json.Marshal(state)
	if err := os.WriteFile(filepath.Join(run, "next-state.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	calls := []any{map[string]any{"callId": "call-1", "receiptRun": run, "usage": usage, "reportedApiEquivalentCostUsd": "0.25"}}
	got, err := reconcileRuntimeReservations(run, calls)
	if err != nil || got != 1 {
		t.Fatalf("matched accounting = %#v, %v", got, err)
	}
}
