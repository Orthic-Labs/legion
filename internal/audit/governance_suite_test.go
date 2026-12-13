package audit

import (
	"testing"
	"time"
)

func TestValidPolicyRequiresEvidenceAndFutureExpiry(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	base := map[string]any{"policy": "retention", "owner": "security", "authority": "board", "status": "verified", "disposition": "allow", "expiresAt": "2027-01-01T00:00:00Z", "evidence": []any{"receipt:1"}}
	if err := validPolicy(base, now); err != nil {
		t.Fatal(err)
	}
	base["evidence"] = []any{}
	if err := validPolicy(base, now); err == nil {
		t.Fatal("accepted verified policy without evidence")
	}
	base["evidence"] = []any{"receipt:1"}
	base["expiresAt"] = "2026-12-12T00:00:00Z"
	if err := validPolicy(base, now); err == nil {
		t.Fatal("accepted expired policy")
	}
}

func TestGovernanceUnavailableAndCounts(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	missing := evaluateGovernancePolicies(map[string]any{}, nil, now)
	availability, _ := nestedMap(missing, "details", "availability")
	if missing["complete"] != false || availability["state"] != "unavailable" {
		t.Fatal(missing)
	}
	policy := map[string]any{"policy": "storage", "owner": "ops", "authority": "board", "status": "pending", "disposition": "review", "expiresAt": "2027-01-01T00:00:00Z", "certificationClaim": true}
	result := evaluateGovernancePolicies(map[string]any{}, map[string]any{"policies": []any{nil, nil, policy}}, now)
	denominator, _ := nestedMap(result, "analysis", "denominator")
	analysis, _ := nestedMap(result, "analysis")
	rows := anySlice(analysis["findings"])
	if denominator["examined"] != 1 || denominator["expected"] != 3 || len(rows) != 1 || rows[0].(map[string]any)["certificationClaim"] != false || policy["certificationClaim"] != true {
		t.Fatal(result)
	}
}
