package topology

import "testing"

func TestEvidenceCapabilitiesOrderAndShape(t *testing.T) {
	got := evidenceCapabilities()
	if len(got) != len(capabilityIDs) {
		t.Fatalf("got %d capabilities", len(got))
	}
	first := got[0].(M)
	if first["id"] != "repository" || first["available"] != false || first["receipt"] != nil {
		t.Fatalf("unexpected first capability: %#v", first)
	}
}

func TestContextAndScenarioDigests(t *testing.T) {
	c := mergeReleaseContract()
	if c["kind"] != "legion-release-contract" || c["digest"] == nil {
		t.Fatal("contract missing kind or digest")
	}
	s := compileScenarios()
	if s["complete"] != false || s["digest"] == nil {
		t.Fatal("scenario output incomplete")
	}
}

func TestJourneysRecordTargetIds(t *testing.T) {
	j := buildJourneys(M{"targets": []any{M{"id": "t1"}}})
	gaps := j["gaps"].([]any)
	ids := gaps[0].(M)["targetIds"].([]any)
	if len(ids) != 1 || ids[0] != "t1" {
		t.Fatalf("unexpected target ids: %#v", ids)
	}
}
