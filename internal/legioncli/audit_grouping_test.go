package legioncli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

// Two independent reviewers rarely describe the same cause in the same words.
// A third concern at the same line must still get its own challenge.
func TestSameCauseAcrossLensesWithDifferentWording(t *testing.T) {
	root := copyFixture(t, "service")
	run := newRun(t, root, noShellCheck(t)...)
	plan := planUnits(t, run)
	line, text := lineOf(t, root, "main.go", "value := compute(41)")
	seen := 0
	reviewEverything(t, run, plan, func(lens string, unit map[string]any) []map[string]any {
		if !contains(stringsOf(unit["files"]), "main.go") || seen >= 2 {
			return nil
		}
		seen++
		issue := func(id, severity, cause string) map[string]any {
			f := findingJSON(id, severity, cause, "main.go", line, text)
			f["reproduction"] = "TestComputeFortyOne"
			return f
		}
		if seen == 1 {
			return []map[string]any{issue("first", "low", "a missing increment"), issue("other", "medium", "time spent recomputing")}
		}
		return []map[string]any{issue("second", "high", "off by one in the result")}
	})
	r, err := audit.ComputeOrdinaryRun(run)
	if err != nil || seen != 2 || len(r.Groups) != 3 {
		t.Fatalf("expected three original observations, got %v: %v", seen, err)
	}
	a, b, other := r.Groups[0], r.Groups[1], r.Groups[2]
	put := func(name string, v any) string {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), name+".json")
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	merge := map[string]any{"digests": []string{b.Digest, a.Digest}, "cause": "missing increment", "reason": "Both results need the same change in compute."}
	input := map[string]any{"schemaVersion": 1, "kind": "legion-audit-grouping", "filesDigest": plan["filesDigest"], "reviewer": "host", "merges": []any{merge}}
	path := put("grouping", input)
	if code, _, diag := auditJSON(t, "groups", run, "--result", path); code != 0 {
		t.Fatalf("merge rejected: %s", diag)
	}
	if code, _, _ := auditJSON(t, "groups", run, "--result", path); code == 0 {
		t.Fatal("accepted an overwrite")
	}
	r, err = audit.ComputeOrdinaryRun(run)
	if err != nil || len(r.Groups) != 2 {
		t.Fatalf("expected one merged cause and one separate cause: %v", err)
	}
	g := r.Groups[0]
	if g.ID != a.ID || g.Digest == a.Digest || g.Digest == b.Digest || len(g.Members) != 2 || g.Severity != "high" || g.Cause != "missing increment" || r.Groups[1].Digest != other.Digest {
		t.Fatalf("lost separation, severity or binding: %+v", r.Groups)
	}
	challenge := func(id, digest string) int {
		t.Helper()
		path := put("challenge", map[string]any{"schemaVersion": 1, "kind": "legion-audit-challenge", "groups": []any{map[string]any{"group": id, "digest": digest, "verdict": "confirmed", "reason": "Checked both claims against the source."}}})
		code, doc, diag := auditJSON(t, "challenge", run, "--result", path)
		if code != 0 {
			t.Fatal(diag)
		}
		return len(doc["recorded"].([]any))
	}
	if challenge(a.ID, a.Digest) != 0 || challenge(b.ID, b.Digest) != 0 || challenge(g.ID, g.Digest) != 1 || challenge(g.ID, g.Digest) != 0 {
		t.Fatal("challenge must bind both members exactly once")
	}
	if _, err := audit.WriteOrdinaryReport(run); err != nil {
		t.Fatal(err)
	}
	if report, err := audit.VerifyOrdinaryRun(run); err != nil || len(report.Problems) > 0 || len(report.Drift) > 0 {
		t.Fatalf("verification failed: %+v %v", report, err)
	}
	records, err := audit.ReadReviewRecords(run)
	if err != nil || len(audit.GroupFindings(records)) != 3 {
		t.Fatal("original reviews changed")
	}
	merge["reason"] = "different reason"
	raw, _ := json.Marshal(input)
	if err := os.WriteFile(filepath.Join(run, "grouping", "decisions.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if result, err := audit.VerifyOrdinaryRun(run); err == nil && len(result.Problems) == 0 {
		t.Fatal("edited basis of a challenged merge passed verification")
	}
}
