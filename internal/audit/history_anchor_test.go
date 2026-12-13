package audit

import "testing"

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
