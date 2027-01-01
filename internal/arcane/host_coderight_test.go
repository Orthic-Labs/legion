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
	q := CodeRightQualification{ExecutableHash: Digest([]byte("fixture")), Authority: "fixture-grant", Provider: "fixture-provider", Model: "fixture-model", Toolset: "fixture-tools", MaxTurns: 3, MaxSeconds: 60, MaxConcurrency: 1, Lease: "fixture-lease", BudgetMicros: 100000, ContractHash: digest, AppVersion: "1.0.0", Target: "linux", OrderID: "o1", OrderRevision: 2, AttemptID: "a1", RequestID: "req-1", Candidate: strings.Repeat("a", 40), Tree: digest}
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
	if !containsAny(run.Argv, "--max-turns", "--max-budget-usd") || !contains(run.Argv, "--no-mcp") {
		t.Fatal("missing bounds")
	}
	spend := int64(123)
	nativeSpend := json.RawMessage(`{"currency":"USD","limit_micro":100000,"reserved_micro":0,"spent_micro":123,"unknown_calls":0,"unknown_delegates":[]}`)
	receipt := CodeRightHostReceipt{NativeSpend: nativeSpend, Qualification: run.Qualification, Status: "pass", OutputDigest: Digest([]byte("output")), SettlementDigest: Digest(nativeSpend), SpendMicros: &spend, RequestID: run.Qualification.RequestID, SessionID: run.Qualification.SessionID}
	if err := ValidateCodeRightReceipt(receipt, run.Qualification); err != nil {
		t.Fatal(err)
	}
	bad := run.Qualification
	bad.OrderRevision++
	if err := ValidateCodeRightReceipt(receipt, bad); err == nil {
		t.Fatal("accepted stale receipt")
	}
	for name, mutate := range map[string]func(*CodeRightHostReceipt){
		"missing output": func(r *CodeRightHostReceipt) { r.OutputDigest = "" },
		"wrong request":  func(r *CodeRightHostReceipt) { r.RequestID = "other" },
		"wrong session":  func(r *CodeRightHostReceipt) { r.SessionID = "other" },
		"unsettled":      func(r *CodeRightHostReceipt) { r.SpendMicros = nil },
		"nonterminal":    func(r *CodeRightHostReceipt) { r.Status = "unknown" },
		"unpriced": func(r *CodeRightHostReceipt) {
			r.NativeSpend = json.RawMessage(`{"currency":"USD","limit_micro":100000,"reserved_micro":0,"spent_micro":123,"unknown_calls":1,"unknown_delegates":[]}`)
			r.SettlementDigest = Digest(r.NativeSpend)
		},
		"open reservation": func(r *CodeRightHostReceipt) {
			r.NativeSpend = json.RawMessage(`{"currency":"USD","limit_micro":100000,"reserved_micro":1,"spent_micro":123,"unknown_calls":0,"unknown_delegates":[]}`)
			r.SettlementDigest = Digest(r.NativeSpend)
		},
		"missing native spend": func(r *CodeRightHostReceipt) { r.NativeSpend = nil; r.SettlementDigest = Digest(nil) },
		"wrong exit":           func(r *CodeRightHostReceipt) { r.ExitCode = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			bad := receipt
			mutate(&bad)
			if ValidateCodeRightReceipt(bad, run.Qualification) == nil {
				t.Fatal("accepted invalid host receipt")
			}
		})
	}
	if err := os.WriteFile(exe, []byte("replacement"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := a.BindQualifiedRun(raw, t.TempDir(), "bounded prompt", q); err == nil {
		t.Fatal("accepted replaced executable")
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
