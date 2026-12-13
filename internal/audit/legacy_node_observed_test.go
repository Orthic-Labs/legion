package audit

import "testing"

func TestVerifyNodeOutdatedObservationFailsClosedWithoutAuthenticatedEvidence(t *testing.T) {
	cases := []map[string]any{
		{},
		{"provider": "legacy.stack.node-outdated", "applicable": true, "complete": true, "status": "complete"},
	}
	for _, result := range cases {
		if err := verifyNodeOutdatedObservation(t.TempDir(), map[string]any{}, result, nil, ""); err == nil {
			t.Fatalf("accepted unauthenticated result: %#v", result)
		}
	}
}

func TestVerifyNodeOutdatedObservationRejectsWrongProvider(t *testing.T) {
	result := map[string]any{"provider": "legacy.stack.other", "applicable": true, "complete": true, "status": "complete"}
	if err := verifyNodeOutdatedObservation(t.TempDir(), map[string]any{}, result, nil, ""); err == nil {
		t.Fatal("accepted wrong provider identity")
	}
}
