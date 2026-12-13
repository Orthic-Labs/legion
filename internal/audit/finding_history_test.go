package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckFindingHistoryEvidenceRequiresHostCustodyBoundary(t *testing.T) {
	e := FindingHistoryEvidence{Report: []byte(`{"findings":[{"id":"f1"}]}`), Ledger: []byte(`{"schemaVersion":1,"knownFindingIds":["f1"],"openFindingIds":["f1"]}`), Store: historyTestStore()}
	got, err := CheckFindingHistoryEvidence(e)
	if err != nil || !got.Consistent || got.CustodyProven || len(got.Gaps) != 1 {
		t.Fatalf("result=%+v err=%v", got, err)
	}
}

func TestCheckFindingHistoryEvidenceRejectsLedgerRollback(t *testing.T) {
	e := FindingHistoryEvidence{Report: []byte(`{"findings":[{"id":"f1"}]}`), Ledger: []byte(`{"schemaVersion":1,"knownFindingIds":["f1","f2"],"openFindingIds":["f1"]}`), Store: historyTestStore()}
	got, err := CheckFindingHistoryEvidence(e)
	if err != nil || got.Consistent || len(got.Gaps) != 2 {
		t.Fatalf("result=%+v err=%v", got, err)
	}
}

func TestHistoryReadBoundedRejectsOversizeAndSymlink(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "history")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(dir, "ledger.json")
	if err := os.WriteFile(original, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	parts := []string{"history", "ledger.json"}
	if b, err := historyBoundedRead(root, parts, 2, true); err != nil || string(b) != "{}" {
		t.Fatalf("valid ledger rejected %q %v", b, err)
	}
	if _, err := historyBoundedRead(root, parts, 1, true); err == nil {
		t.Fatal("oversized ledger accepted")
	}
	if err := os.Symlink(original, filepath.Join(dir, "link.json")); err == nil {
		if _, err := historyBoundedRead(root, []string{"history", "link.json"}, 2, true); err == nil {
			t.Fatal("linked ledger accepted")
		}
	}
}
func TestHistoryRejectsNullOrDuplicateEvidence(t *testing.T) {
	for _, raw := range []string{`{"schemaVersion":1,"knownFindingIds":null,"openFindingIds":[]}`, `{"schemaVersion":1,"knownFindingIds":[],"knownFindingIds":[],"openFindingIds":[]}`} {
		if _, _, err := parseFindingHistoryLedger([]byte(raw)); err == nil {
			t.Fatal("invalid ledger accepted")
		}
	}
}

func historyTestStore() []byte {
	return []byte(`{"schemaVersion":1,"id":"f1","status":"open","repositoryId":"repo","scopeId":"all","auditGeneration":"g","linkedGraphGeneration":null,"severity":"high","category":"quality","title":"finding","evidenceLoci":[{"path":"main.go","startLine":2,"endLine":3}],"confidence":"high","firstSeenGeneration":"g","lastSeenGeneration":"g","firstSeenAt":"2026-01-01","lastSeenAt":"2026-01-01","provenance":{}}` + "\n")
}
func TestHistoryRejectsMalformedRecordsBeforeFold(t *testing.T) {
	for _, record := range []string{`{"id":"f1","status":"open"}`, `{"schemaVersion":1,"id":"f1","status":"open","evidenceLoci":[]}`} {
		if _, _, err := parseFindingHistoryStore(append([]byte(record+"\n"), historyTestStore()...)); err == nil {
			t.Fatal("malformed superseded row accepted")
		}
	}
	if windowsHistoryRoot(`\\server\share\repo`) != `\\?\UNC\server\share\repo` || windowsHistoryRoot(`D:\repo`) != `\\?\D:\repo` {
		t.Fatal("incorrect Windows repository identity")
	}
}
