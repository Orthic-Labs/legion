package research

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckLedgerBlocksClaimWithUnknownEvidence(t *testing.T) {
	evidence := []map[string]any{{"id": "e1"}}
	claims := []map[string]any{{"id": "c1", "source_ids": []any{"missing"}}}
	result := CheckLedger(evidence, claims)
	if result["overall_ok"] != false {
		t.Fatal("claim with unknown source must block ledger")
	}
}

func TestCheckLedgerDoesNotRegisterEmptyEvidenceID(t *testing.T) {
	result := CheckLedger(
		[]map[string]any{{"id": ""}},
		[]map[string]any{{"id": "c1", "source_ids": []any{""}}},
	)
	if result["overall_ok"] != false {
		t.Fatal("empty evidence id must not satisfy claim source reference")
	}
}

func TestCitecheckBlocksUnknownDraftCitation(t *testing.T) {
	result := citecheck("Supported [e1], invented [bogus]", []map[string]any{{"id": "e1"}})
	if result["ok"] != false {
		t.Fatal("unknown draft citation must block citecheck")
	}
}

func TestCitecheckAcceptsPlusEvidenceCitation(t *testing.T) {
	result := citecheck("Supported [+e1]", []map[string]any{{"id": "e1"}})
	if result["ok"] != true {
		t.Fatalf("plus evidence citation should resolve: %#v", result)
	}
}

func TestLedgerRenderRefusesInvalidLedger(t *testing.T) {
	dir := t.TempDir()
	evidence := filepath.Join(dir, "evidence.jsonl")
	claims := filepath.Join(dir, "claims.jsonl")
	out := filepath.Join(dir, "brief.md")
	if err := os.WriteFile(evidence, []byte(`{"id":"e1"}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claims, []byte(`{"id":"c1","source_ids":["missing"]}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := Run(Options{Step: "ledger-render", Evidence: evidence, Claims: claims, Out: out})
	if err != nil || result["status"] != "failed" {
		t.Fatalf("invalid ledger must fail without command error: result=%v err=%v", result, err)
	}
	if _, readErr := os.Stat(out); !os.IsNotExist(readErr) {
		t.Fatal("invalid ledger must not write brief")
	}
}

func TestCapabilityStepsRejectMissingInputs(t *testing.T) {
	for _, step := range []string{"meter", "retraction", "issue-patch", "apply-patch"} {
		result, err := Run(Options{Step: step})
		if err == nil || err.Code != 4 || result != nil {
			t.Fatalf("%s must reject absent required inputs: result=%v err=%v", step, result, err)
		}
	}
}

func TestRunRejectsMalformedSourceRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source.json")
	if err := os.WriteFile(path, []byte(`{"source_id":"s1","provider":"host"}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := Run(Options{Query: "q", SourceRecords: []string{path}})
	if err == nil || err.Code != 4 {
		t.Fatalf("expected usage rejection, got %#v", err)
	}
}

func TestRunRejectsEmptySourceFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source.json")
	if err := os.WriteFile(path, []byte(`{"source_id":"s1","provider":"host","text":"","uri":"https://example.test"}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := Run(Options{Query: "q", SourceRecords: []string{path}})
	if err == nil || err.Code != 4 {
		t.Fatalf("expected empty source rejection, got %#v", err)
	}
}

func TestRunRejectsDeniedRoute(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "route.json")
	route := map[string]any{
		"provider": "notebooklm",
		"subject":  map[string]any{"query": "q"},
	}
	b, _ := json.Marshal(route)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	_, err := Run(Options{Query: "q", RouteJSON: path})
	if err == nil || err.Code != 4 {
		t.Fatalf("expected denied route, got %#v", err)
	}
}

func TestRunWithoutSourcesReturnsValidatedUnprovenResult(t *testing.T) {
	result, err := Run(Options{Query: "offline query"})
	if err == nil || err.Code != 2 {
		t.Fatalf("expected typed incomplete result, got result=%v err=%v", result, err)
	}
	if result["status"] != "unproven" || result["verdict"] != "UNPROVEN" {
		t.Fatalf("unexpected result: %#v", result)
	}
}
