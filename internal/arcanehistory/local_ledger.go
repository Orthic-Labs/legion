package arcanehistory

// This file is a disposable local verification sink. It models the Ledger
// import boundary and durable imported receipt without claiming Membrane,
// cloud upload, or recipient-device commit.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/bogusyogi/rightkit/rundb"
)

const LocalLedgerSchema = "legion.arcane.local-ledger.v1"

type LocalImportReceipt struct {
	ReceiptID string       `json:"receipt_id"`
	Batch     string       `json:"batch"`
	Cursor    ImportCursor `json:"cursor"`
	EventIDs  []string     `json:"event_ids,omitempty"`
	Rows      int          `json:"rows"`
	State     ReceiptState `json:"state"`
	At        string       `json:"at"`
	Error     string       `json:"error,omitempty"`
}

type localLedgerState struct {
	Schema   string                        `json:"schema"`
	Events   map[string]Event              `json:"events"`
	Receipts map[string]LocalImportReceipt `json:"receipts"`
}

// LocalLedger is a small, disposable JSON-backed import sink for qualification
// fixtures. It is deliberately not the Membrane Ledger and has no sync path.
type LocalLedger struct {
	path  string
	state localLedgerState
}

func OpenLocalLedger(path string) (*LocalLedger, error) {
	if path == "" {
		return nil, errors.New("local ledger path is required")
	}
	l := &LocalLedger{path: filepath.Clean(path), state: localLedgerState{Schema: LocalLedgerSchema, Events: map[string]Event{}, Receipts: map[string]LocalImportReceipt{}}}
	raw, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &l.state); err != nil {
		return nil, fmt.Errorf("local ledger state: %w", err)
	}
	if l.state.Schema != LocalLedgerSchema {
		return nil, errors.New("local ledger schema mismatch")
	}
	if l.state.Events == nil {
		l.state.Events = map[string]Event{}
	}
	if l.state.Receipts == nil {
		l.state.Receipts = map[string]LocalImportReceipt{}
	}
	return l, nil
}

// Import commits one event and its cursor at a time. Repeating the same batch
// is idempotent; an identical event ID with different content is refused.
func (l *LocalLedger) Import(ctx context.Context, b Batch) (LocalImportReceipt, error) {
	if l == nil {
		return LocalImportReceipt{}, errors.New("local ledger is nil")
	}
	if err := b.Check(); err != nil {
		return LocalImportReceipt{}, err
	}
	receipt := l.state.Receipts[b.Digest]
	if receipt.Batch != "" && receipt.Batch != b.Digest {
		return LocalImportReceipt{}, errors.New("local receipt belongs to another batch")
	}
	if receipt.ReceiptID == "" {
		receipt = LocalImportReceipt{ReceiptID: rundb.NewID(), Batch: b.Digest, Cursor: ImportCursor{Batch: b.Digest}, State: Prepared}
	}
	if receipt.Cursor.Batch == "" {
		receipt.Cursor.Batch = b.Digest
	}
	if receipt.Cursor.Batch != b.Digest || receipt.Cursor.Index < 0 || receipt.Cursor.Index > len(b.Events) {
		return receipt, errors.New("local receipt cursor does not match batch")
	}
	for receipt.Cursor.Index < len(b.Events) {
		if err := ctx.Err(); err != nil {
			receipt.Error = err.Error()
			_ = l.persistReceipt(b.Digest, receipt)
			return receipt, err
		}
		event := b.Events[receipt.Cursor.Index]
		if existing, ok := l.state.Events[event.ID]; ok {
			if eventDigest(existing) != eventDigest(event) {
				receipt.State = Unknown
				receipt.Error = "conflicting duplicate event: " + event.ID
				_ = l.persistReceipt(b.Digest, receipt)
				return receipt, errors.New(receipt.Error)
			}
		} else {
			l.state.Events[event.ID] = event
		}
		if !contains(receipt.EventIDs, event.ID) {
			receipt.EventIDs = append(receipt.EventIDs, event.ID)
		}
		receipt.Cursor.Index++
		receipt.Rows = len(receipt.EventIDs)
		receipt.At = rundb.Stamp(time.Now())
		if err := l.persistReceipt(b.Digest, receipt); err != nil {
			return receipt, err
		}
	}
	receipt.State = Imported
	receipt.Error = ""
	receipt.At = rundb.Stamp(time.Now())
	if err := l.persistReceipt(b.Digest, receipt); err != nil {
		return receipt, err
	}
	return receipt, nil
}

func (l *LocalLedger) persistReceipt(batch string, receipt LocalImportReceipt) error {
	receipt.Batch = batch
	l.state.Receipts[batch] = receipt
	raw, err := json.MarshalIndent(l.state, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(l.path), ".local-ledger-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, l.path)
}

func eventDigest(e Event) string {
	raw, _ := json.Marshal(e)
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// Parity returns report parity against the rows committed for a batch. It
// exposes no remote/cloud status.
func (l *LocalLedger) Parity(b Batch) (Parity, error) {
	if l == nil {
		return Parity{}, errors.New("local ledger is nil")
	}
	if err := b.Check(); err != nil {
		return Parity{}, err
	}
	receipt, ok := l.state.Receipts[b.Digest]
	if !ok || receipt.State != Imported || receipt.Cursor.Index != len(b.Events) {
		return Parity{Missing: eventIDs(b.Events)}, nil
	}
	actual := b
	actual.Events = make([]Event, 0, len(receipt.EventIDs))
	for _, id := range receipt.EventIDs {
		if e, ok := l.state.Events[id]; ok {
			actual.Events = append(actual.Events, e)
		}
	}
	return CompareParity(b, actual), nil
}

func eventIDs(events []Event) []string {
	ids := make([]string, 0, len(events))
	for _, e := range events {
		ids = append(ids, e.ID)
	}
	return ids
}
