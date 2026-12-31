package arcanehistory

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureBatch(events ...Event) Batch {
	b := Batch{Schema: Schema, Source: "journal-fixture", Generation: "g1", Events: events, To: Cursor{Source: "journal-fixture", Generation: "g1", File: "2026-12-31/s.ndjson", Line: int64(len(events)), Digest: "tail"}}
	b.Digest = b.digest()
	return b
}

func TestLocalLedgerImportRestartAndParityWithoutModel(t *testing.T) {
	batch := fixtureBatch(
		Event{ID: "e1", Kind: "arcane.run.started", Producer: "legion-arcane", ProducerVer: "1", Origin: "device-1", RunID: "run-1", Evidence: "observed"},
		Event{ID: "e2", Kind: "arcane.order.settled", Producer: "legion-arcane", ProducerVer: "1", Origin: "device-1", RunID: "run-1", Outcome: "pass", Evidence: "observed"},
	)
	path := filepath.Join(t.TempDir(), "ledger.json")
	ledger, err := OpenLocalLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := ledger.Import(context.Background(), batch)
	if err != nil || first.Cursor.Index != 2 || first.Rows != 2 || first.State != Imported {
		t.Fatalf("first import: receipt=%#v err=%v", first, err)
	}
	if first.ReceiptID == "" {
		t.Fatal("local import has no durable receipt identity")
	}
	ledger, err = OpenLocalLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	restarted, err := ledger.Import(context.Background(), batch)
	if err != nil || restarted.ReceiptID != first.ReceiptID || restarted.Cursor.Index != 2 {
		t.Fatalf("restart was not idempotent: receipt=%#v err=%v", restarted, err)
	}
	report, err := ledger.Parity(batch)
	if err != nil || !report.Complete {
		t.Fatalf("local readback parity failed: report=%#v err=%v", report, err)
	}
	if batch.Events[0].Model != "" || batch.Events[1].Model != "" {
		t.Fatal("fixture unexpectedly contains model data")
	}
}

func TestLocalLedgerRejectsConflictingDuplicate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	ledger, err := OpenLocalLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	original := fixtureBatch(Event{ID: "same", Kind: "arcane.run.started", RunID: "run", Evidence: "observed"})
	if _, err := ledger.Import(context.Background(), original); err != nil {
		t.Fatal(err)
	}
	conflict := fixtureBatch(Event{ID: "same", Kind: "arcane.order.settled", RunID: "run", Outcome: "pass", Evidence: "observed"})
	if _, err := ledger.Import(context.Background(), conflict); err == nil || !strings.Contains(err.Error(), "conflicting duplicate event") {
		t.Fatalf("conflicting duplicate was accepted: %v", err)
	}
	receipt := ledger.state.Receipts[conflict.Digest]
	if receipt.State != Unknown {
		t.Fatalf("conflict did not quarantine receipt: %#v", receipt)
	}
}
