package arcanehistory

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bogusyogi/rightkit/rundb"
)

func TestSnapshotPrivacyCursorReplayAndParity(t *testing.T) {
	root := t.TempDir()
	j := rundb.Journal{Dir: filepath.Join(root, "journal")}
	file := j.File("session", time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC))
	for _, r := range []rundb.Record{
		{Schema: rundb.RecordVersion, Producer: "legion", ProducerVersion: "test", EventID: "e1", Kind: "run.started", RunID: "run", SessionID: "session", At: "2026-12-31T12:00:00.000Z", Evidence: rundb.Observed, Data: json.RawMessage(`{"count":1,"secret":"/private"}`)},
		{Schema: rundb.RecordVersion, Producer: "legion", ProducerVersion: "test", EventID: "e2", Kind: "run.ended", RunID: "run", SessionID: "session", At: "2026-12-31T12:00:01.000Z", Outcome: rundb.Pass, Evidence: rundb.Observed},
	} {
		if err := rundb.Append(file, r); err != nil {
			t.Fatal(err)
		}
	}
	policy := Policy{IncludeData: true, SafeDataKeys: []string{"count"}}
	b, err := Snapshot(context.Background(), j, "generation-1", nil, policy)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Check(); err != nil {
		t.Fatal(err)
	}
	if len(b.Events) != 2 || b.Events[0].Data["count"] != float64(1) || strings.Contains(b.Events[0].DataString(), "private") {
		t.Fatalf("privacy filtering failed: %#v", b.Events[0])
	}
	if strings.Contains(b.Source, root) || strings.Contains(b.To.Source, root) {
		t.Fatal("portable batch leaked local source path")
	}

	var seen []string
	cursor, err := b.Replay(context.Background(), ImportCursor{}, func(_ context.Context, e Event) error {
		seen = append(seen, e.ID)
		return nil
	})
	if err != nil || cursor.Index != 2 || len(seen) != 2 {
		t.Fatalf("replay failed: cursor=%#v seen=%v err=%v", cursor, seen, err)
	}
	if report := CompareParity(b, b); !report.Complete {
		t.Fatalf("identical batches not at parity: %#v", report)
	}
	missing := b
	missing.Events = missing.Events[:1]
	if report := CompareParity(b, missing); report.Complete || len(report.Missing) != 1 {
		t.Fatalf("missing event not reported: %#v", report)
	}
}

func TestCursorRejectsWrongSourceAndReceiptStates(t *testing.T) {
	root := t.TempDir()
	j := rundb.Journal{Dir: filepath.Join(root, "journal")}
	seq, _ := Read(context.Background(), j, &Cursor{Source: "other", File: "2026-12-31/session.ndjson", Line: 1, Digest: "digest"}, Policy{})
	for _, err := range seq {
		if err == nil || !strings.Contains(err.Error(), "another source") {
			t.Fatalf("wrong cursor source was accepted: %v", err)
		}
		break
	}
	b := Batch{Schema: Schema, Source: "journal-id", Generation: "g", To: Cursor{Source: "journal-id", Generation: "g"}}
	b.Digest = b.digest()
	r := b.Receipt(Prepared, "local", "")
	if err := r.Check(); err != nil {
		t.Fatal(err)
	}
	r.State = ReceiptState("accepted-but-unrecorded")
	if err := r.Check(); err == nil {
		t.Fatal("unknown receipt state was accepted")
	}
}

func TestExportRundbUsesSafePortableRecords(t *testing.T) {
	root := t.TempDir()
	j := rundb.Journal{Dir: filepath.Join(root, "journal")}
	file := j.File("session", time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC))
	r := rundb.Record{Schema: rundb.RecordVersion, Producer: "legion", ProducerVersion: "test", EventID: "e1", Kind: "run.started", RunID: "run", SessionID: "session", Evidence: rundb.Observed, Data: json.RawMessage(`{"secret":"/private","count":2}`)}
	if err := rundb.Append(file, r); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(root, "export")
	m, err := ExportRundb(context.Background(), j, folder, "g", nil, Policy{IncludeData: true, SafeDataKeys: []string{"count"}})
	if err != nil || m.Records != 1 {
		t.Fatalf("export failed: manifest=%#v err=%v", m, err)
	}
	raw, err := os.ReadFile(filepath.Join(folder, rundb.ExportRecords))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "private") {
		t.Fatal("portable rundb export leaked filtered data")
	}
}
