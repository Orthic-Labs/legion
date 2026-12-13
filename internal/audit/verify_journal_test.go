package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyRunJournalRejectsMissingCustodyKey(t *testing.T) {
	if _, err := VerifyRunJournal(filepath.Join(t.TempDir(), "run"), []byte(`{"seal":{"digest":"sha256:x"}}`), nil); err == nil {
		t.Fatal("expected missing key to fail closed")
	}
}

func TestVerifyRunJournalFailsClosedOnOversizeEvents(t *testing.T) {
	run := t.TempDir()
	if err := os.WriteFile(filepath.Join(run, "events.jsonl"), make([]byte, journalMaxBytes+1), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := VerifyRunJournal(run, []byte(`{"seal":{"digest":"sha256:x"}}`), []byte("key"))
	if err != nil || got["status"] != "failed" {
		t.Fatalf("got result=%v err=%v", got, err)
	}
}
