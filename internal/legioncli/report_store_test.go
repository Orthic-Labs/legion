package legioncli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	root := realTempDir(t)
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
	root := realTempDir(t)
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

func TestExaminedObligationRequiresFullCoverage(t *testing.T) {
	snapshots := []any{map[string]any{"repositoryId": "repo", "snapshotDigest": "sha256:" + strings.Repeat("a", 64)}}
	target := map[string]any{"product": "demo", "target": "repository", "snapshots": snapshots}
	id := map[string]any{"product": "demo", "target": "repository", "snapshots": snapshots, "concern": "build", "evidenceKind": "build", "ruleProfileRevision": "r1"}
	for _, status := range []string{"satisfied", "findings"} {
		for _, tc := range []struct {
			raw           string
			waived, valid bool
		}{
			{`{"applicableUniverse":1,"required":1,"examined":1}`, false, true},
			{`{"applicableUniverse":0,"required":0,"examined":0}`, false, true},
			{`{"applicableUniverse":1,"required":1,"examined":0}`, false, false},
			{`{"applicableUniverse":1,"required":1,"examined":1,"gaps":["missing"]}`, false, false},
			{`{"applicableUniverse":1,"required":0,"examined":0,"provenInapplicable":1}`, false, false},
			{`{"applicableUniverse":1,"required":1,"examined":1}`, true, false},
		} {
			d := json.NewDecoder(strings.NewReader(tc.raw))
			d.UseNumber()
			var denominator map[string]any
			if err := d.Decode(&denominator); err != nil {
				t.Fatal(err)
			}
			o := map[string]any{"id": id, "requiredIn": []any{"repository"}, "status": status, "denominator": denominator, "evidenceRefs": []any{"result"}}
			if tc.waived {
				o["waiver"] = map[string]any{"grantedBy": "owner", "rationale": "accepted", "scope": []any{"build"}, "expiresAt": "2030-01-01T00:00:00Z"}
			}
			if got := validObligation(o, target, snapshots, "repository", "r1", time.Unix(0, 0), map[string]bool{}); got != tc.valid {
				t.Errorf("%s %s waived=%t: got %t", status, tc.raw, tc.waived, got)
			}
		}
	}
}

func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
