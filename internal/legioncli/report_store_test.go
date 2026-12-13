package legioncli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeStoredReport(t *testing.T, root, body string) {
	t.Helper()
	dir := filepath.Join(root, ".audit", "state", "reports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte(body))
	path := filepath.Join(dir, hex.EncodeToString(h[:])+".json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func reportTarget(root string) string { return filepath.ToSlash(root) }

func TestTrendProjectionUsesGapsForCompleteness(t *testing.T) {
	root := t.TempDir()
	writeStoredReport(t, root, `{"schema_version":1,"report_id":"r1","status":"clean","findings":[],"gaps":["provider missing"],"claims":{},"targets":["`+reportTarget(root)+`"]}`)
	out, err := trendProjection(root, "json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, `"complete": true`) {
		t.Fatal("incomplete report was marked complete")
	}
}

func TestAssuranceProjectionReadsAuditAssuranceExtension(t *testing.T) {
	root := t.TempDir()
	body := `{"schema_version":1,"report_id":"r1","status":"findings","findings":[],"gaps":[],"claims":{},"targets":["` + reportTarget(root) + `"],"auditAssuranceV1":{"schemaVersion":1,"profile":{"profile":"repository","revision":"legion-audit-profile/1","runtimeConstraint":"no-node-python","mandatoryEvidenceKinds":["provider-execution","test","build"]},"runtimeConstraint":"no-node-python","productTarget":{"product":"demo","target":"repository","snapshots":[{"repositoryId":"repo","snapshotDigest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]},"obligations":[],"summary":{"completion":"not-examined","findingOutcome":"unproven","releaseEligibility":"not-assessed","total":0,"satisfied":0,"findings":0,"unmet":0,"deferred":0,"waived":0,"inapplicable":0}}}`
	var report map[string]any
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&report); err != nil {
		t.Fatal(err)
	}
	out, err := assuranceProjection(report, "json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "audit-assurance-projection") {
		t.Fatal("missing assurance projection kind")
	}
	ext := report["auditAssuranceV1"].(map[string]any)
	profile := ext["profile"].(map[string]any)
	delete(profile, "runtimeConstraint")
	if _, err := assuranceProjection(report, "json"); err == nil {
		t.Fatal("accepted missing runtime constraint")
	}
	profile["runtimeConstraint"] = "no-node-python"
	ext["summary"].(map[string]any)["completion"] = "complete"
	if _, err := assuranceProjection(report, "json"); err == nil {
		t.Fatal("accepted invented completeness")
	}
}
