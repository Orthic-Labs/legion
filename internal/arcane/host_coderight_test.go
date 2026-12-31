package arcane

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodeRightContractProbeIsNoModelAndBindsDigest(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "coderight")
	if err := os.WriteFile(exe, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	a := CodeRightHostAdapter{Executable: exe}
	argv, err := a.ContractArgv()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(argv, " ") != exe+" contract --json" {
		t.Fatalf("argv=%v", argv)
	}
	raw, _ := json.Marshal(CodeRightContract{Contract: "coderight-cli", ContractVersion: 2, Schema: "rightkit-agent-tools/app-contract/1", App: "coderight", AppVersion: "1.0.0", BundleID: "app.coderight", Platforms: []string{"linux"}})
	c, digest, err := a.ParseContract(raw)
	if err != nil || c.App != "coderight" || !digestOK(digest) {
		t.Fatalf("contract=%+v digest=%q err=%v", c, digest, err)
	}
	if _, _, err := a.QualifyContract(raw, "windows"); err == nil {
		t.Fatal("accepted undeclared target")
	}
	if _, _, err := a.QualifyContract(raw, "linux"); err != nil {
		t.Fatal(err)
	}
	q := CodeRightQualification{ContractHash: digest, AppVersion: "1.0.0", Target: "linux", OrderID: "o1", OrderRevision: 2, AttemptID: "a1", RequestID: "req-1", Candidate: strings.Repeat("a", 40), Tree: digest}
	run, err := a.BindRun(t.TempDir(), "bounded prompt", q)
	if err != nil {
		t.Fatal(err)
	}
	if containsAny(run.Argv, "--ephemeral", "--no-session") || !contains(run.Argv, "--request-id") {
		t.Fatalf("unsafe/id-less argv: %v", run.Argv)
	}
	q.AppVersion = ""
	run, err = a.BindQualifiedRun(raw, t.TempDir(), "bounded prompt", q)
	if err != nil || run.Qualification.AppVersion != "1.0.0" {
		t.Fatalf("qualified run=%+v err=%v", run, err)
	}
	if err := ValidateCodeRightReceipt(CodeRightHostReceipt{Qualification: run.Qualification, Status: "pass"}, run.Qualification); err != nil {
		t.Fatal(err)
	}
	bad := run.Qualification
	bad.OrderRevision++
	if err := ValidateCodeRightReceipt(CodeRightHostReceipt{Qualification: run.Qualification, Status: "pass"}, bad); err == nil {
		t.Fatal("accepted stale receipt")
	}
}

func TestCodeRightAdapterRejectsStaleOrIncompleteQualification(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "coderight")
	if err := os.WriteFile(exe, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	a := CodeRightHostAdapter{Executable: exe}
	if _, err := a.BindRun(t.TempDir(), "prompt", CodeRightQualification{Target: "linux"}); err == nil {
		t.Fatal("accepted incomplete binding")
	}
	if _, _, err := a.ParseContract([]byte(`{"contract":"coderight-cli","contract_version":1,"schema":"rightkit-agent-tools/app-contract/1","app":"coderight","app_version":"1","bundle_id":"app.coderight"}`)); err == nil {
		t.Fatal("accepted stale contract")
	}
}

func digestOK(s string) bool { return strings.HasPrefix(s, "sha256:") && len(s) == 71 }
func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}
func containsAny(xs []string, wants ...string) bool {
	for _, x := range xs {
		for _, w := range wants {
			if x == w {
				return true
			}
		}
	}
	return false
}
