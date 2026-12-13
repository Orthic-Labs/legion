package audit

import (
	"strings"
	"testing"
)

func TestVerifyHistoryAnchorFailsClosedWithoutAuthorizedRoot(t *testing.T) {
	if verifyHistoryAnchor(t.TempDir(), map[string]any{}, map[string]any{}) {
		t.Fatal("accepted proof without authorized historical root")
	}
}

func TestVerifyHistoryAnchorRejectsUnboundFinding(t *testing.T) {
	if verifyHistoryAnchor("", map[string]any{"mode": "history"}, map[string]any{"manifest": map[string]any{}}) {
		t.Fatal("accepted unbound historical finding")
	}
}

func TestHistoryFindingPathMatchesRustPrecedence(t *testing.T) {
	if path, ok := historyFindingPath(map[string]any{"file": "valid.go"}); !ok || path != "valid.go" {
		t.Fatalf("file fallback = %q, %v", path, ok)
	}
	if path, ok := historyFindingPath(map[string]any{"path": "valid.go", "file": "other.go"}); !ok || path != "valid.go" {
		t.Fatalf("path precedence = %q, %v", path, ok)
	}
	if _, ok := historyFindingPath(map[string]any{"path": "../escape", "file": "valid.go"}); !ok {
		t.Fatal("missing malformed path")
	}
	if path, ok := historyFindingPath(map[string]any{"path": 7, "file": "valid.go"}); ok || path != "" {
		t.Fatalf("malformed path fell back to file = %q, %v", path, ok)
	}
}

func TestHistoryManifestTypedParentsAndScope(t *testing.T) {
	oid := strings.Repeat("a", 40)
	digest := "sha256:" + strings.Repeat("b", 64)
	commit := map[string]any{"files": map[string]any{}, "parents": []any{}}
	m := map[string]any{"schemaVersion": 1, "shallow": false, "repositoryId": "demo", "inventoryDigest": digest, "head": oid, "tips": []any{oid}, "current": map[string]any{}, "refs": map[string]any{}, "historySelection": "snapshot-scope", "selectedOid": oid, "snapshotDigest": digest, "scopeDigest": digest, "commits": map[string]any{oid: commit}}
	for _, k := range []string{"executionRoot", "sourceRoot", "objectRoot", "commonRoot", "repositoryIdentity", "objectIdentity"} {
		m[k] = "root"
	}
	if !validHistoryManifest(m) {
		t.Fatal("typed root commit rejected")
	}
	for _, k := range []string{"snapshotDigest", "scopeDigest"} {
		m[k] = true
		if validHistoryManifest(m) {
			t.Fatalf("accepted non-string %s", k)
		}
		m[k] = digest
	}
	delete(commit, "parents")
	if validHistoryManifest(m) {
		t.Fatal("missing parent array accepted")
	}
	commit["parents"] = []any{strings.Repeat("d", 40)}
	if validHistoryManifest(m) {
		t.Fatal("missing ancestor accepted")
	}
}
