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

func TestJournalSealRejectsWireDrift(t *testing.T) {
	events := []journalEvent{{Digest: "d", PlanDigest: "p"}}
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{`{"sequence":1,"digest":"d","planDigest":"p","finalized":true}`, true},
		{`{"sequence":1,"digest":"d","planDigest":"p","finalized":true,"extra":false}`, false},
		{`{"Sequence":1,"digest":"d","planDigest":"p","finalized":true}`, false},
		{`{"sequence":1,"digest":"d","planDigest":"p","finalized":true,"finalized":true}`, false},
	} {
		var defects []string
		verifyJournalHead([]byte(tc.raw), events, "p", &defects)
		if (len(defects) == 0) != tc.valid {
			t.Errorf("head %s: %v", tc.raw, defects)
		}
	}
	var defects []string
	verifyJournalAnchor([]byte(`{"format":"audit-journal-anchor/v1","planDigest":"p","effectivePlanDigest":"p","sequence":1,"digest":"d","signature":"x","extra":true}`), events, "p", []byte("k"), &defects)
	if len(defects) != 1 || defects[0] != "journal-defect:anchor_invalid: invalid anchor" {
		t.Fatalf("unexpected anchor result %v", defects)
	}
}
