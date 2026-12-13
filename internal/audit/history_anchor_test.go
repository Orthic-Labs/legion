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
