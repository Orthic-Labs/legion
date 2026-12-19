package legioncli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyFileUsesSiblingOrEmbeddedPlan(t *testing.T) {
	dir := t.TempDir()
	facts := filepath.Join(dir, "evidence.json")
	plan := "{\"schemaVersion\":1,\"kind\":\"audit-provider-plan\",\"providers\":[],\"binding\":{\"repositoryRevision\":\"abc\"},\"seal\":{\"digest\":\"sha256:" + strings.Repeat("a", 64) + "\"}}"
	data := "{\"kind\":\"audit-facts\",\"checks\":[],\"provider_reconciliation\":{\"providerResults\":[]},\"plan\":" + plan + "}"
	if err := os.WriteFile(facts, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	for _, sibling := range []bool{false, true} {
		if sibling {
			if err := os.WriteFile(filepath.Join(dir, "plan.json"), []byte(strings.ReplaceAll(plan, "abc", "xyz")), 0600); err != nil {
				t.Fatal(err)
			}
		}
		var out, diag bytes.Buffer
		if Run([]string{"audit", "verify", facts}, &out, &diag) == 0 {
			t.Fatal("accepted unverified plan")
		}
		want := "unverifiable-signature"
		if sibling {
			want = "facts.plan binding differs from plan binding"
		}
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %s in %s %s", want, out.String(), diag.String())
		}
	}
}
func TestExplainKeepsFirstFindingAndDetails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "report.json"), []byte("{\"findings\":[{\"ruleId\":\"r\",\"title\":\"first\",\"detail\":\"detail\",\"severity\":\"medium\"},{\"id\":\"r\",\"title\":\"second\"}]}"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if Run([]string{"explain", "--run", dir, "r"}, &out, &diag) != 0 {
		t.Fatal(diag.String())
	}
	var result struct{ Detail string }
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Detail != "first \u2014 detail (severity medium)" {
		t.Fatal(out.String())
	}
}
func TestFixApplyCannotReportSuccessWithoutApplier(t *testing.T) {
	var out, diag bytes.Buffer
	if Run([]string{"fix", "--apply", "--class", "projection-repair"}, &out, &diag) == 0 || !strings.Contains(out.String(), "\"mutationApplied\": false") {
		t.Fatalf("%s %s", out.String(), diag.String())
	}
}
func TestAuditRejectsIgnoredScope(t *testing.T) {
	for _, args := range [][]string{{"audit", ".", "."}, {"audit", "--only", "shellcheck"}, {"audit", "--out", "--base"}} {
		var out, diag bytes.Buffer
		if Run(args, &out, &diag) != 2 {
			t.Fatalf("accepted invalid scope: %v", args)
		}
	}
}
