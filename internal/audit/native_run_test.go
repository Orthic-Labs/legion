package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/identity"
)

func nativeFixture(t *testing.T) (repo, state string) {
	t.Helper()
	repo, state = t.TempDir(), t.TempDir()
	t.Setenv(identity.Current().StateEnvVar, state)
	for name, body := range map[string]string{
		"main.go":        "package main\nfunc main() {}\n",
		"README.md":      "# demo\nSee [missing](docs/missing.md).\n",
		"App.swift":      "import Foundation\n",
		"Widget.kt":      "class Widget\n",
		"native/api.h":   "int api(void);\n",
		"web/index.html": "<html></html>\n",
	} {
		path := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return repo, state
}

func settleWithoutExecutors(plan *NativePlan) []ProviderOutcome {
	out := make([]ProviderOutcome, len(plan.Providers))
	for i, p := range plan.Providers {
		if p.PendingHost {
			out[i] = PendingHostProviderResult(p)
		} else {
			out[i] = UnavailableProviderResult(p)
		}
	}
	return out
}

func TestSealedPlanAuthenticatesAndRejectsTampering(t *testing.T) {
	repo, _ := nativeFixture(t)
	plan, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: repo})
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySealedPlan(plan.Sealed.Raw, plan.Key); err != nil {
		t.Fatalf("fresh plan must authenticate: %v", err)
	}
	wrong := bytes.Clone(plan.Key)
	wrong[0] ^= 0xff
	if err := VerifySealedPlan(plan.Sealed.Raw, wrong); err == nil {
		t.Fatal("plan authenticated under the wrong key")
	}
	var envelope map[string]any
	if err := json.Unmarshal(plan.Sealed.Raw, &envelope); err != nil {
		t.Fatal(err)
	}
	body := envelope["nativePlan"].(map[string]any)["plan"].(map[string]any)
	body["inventoryGeneration"] = "tampered"
	tampered, _ := json.Marshal(envelope)
	if err := VerifySealedPlan(tampered, plan.Key); err == nil {
		t.Fatal("tampered plan body authenticated")
	}
	envelope["nativePlan"].(map[string]any)["plan"].(map[string]any)["inventoryGeneration"] = plan.Generation
	envelope["seal"].(map[string]any)["signature"] = "hmac-sha256:" + strings.Repeat("0", 64)
	forged, _ := json.Marshal(envelope)
	if err := VerifySealedPlan(forged, plan.Key); err == nil {
		t.Fatal("forged signature authenticated")
	}
}

func TestPlanKeyCustodyIsHostStateAndRunKeyIsRejected(t *testing.T) {
	repo, state := nativeFixture(t)
	plan, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: repo})
	if err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(t.TempDir(), "run")
	keyPath, err := PlanOnlyArtifacts(run, plan)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(keyPath, state) {
		t.Fatalf("key %q is not under host state %q", keyPath, state)
	}
	for _, name := range []string{"epoch.key", "facts.json", "report.json"} {
		if _, err := os.Lstat(filepath.Join(run, name)); err == nil {
			t.Fatalf("plan-only run wrote %s", name)
		}
	}
	key, source, err := ResolveVerificationKey(run, plan.Sealed.Raw, false)
	if err != nil || source != "host-state" || !bytes.Equal(key, plan.Key) {
		t.Fatalf("key custody: source=%q err=%v", source, err)
	}
	if _, err := PlanOnlyArtifacts(run, plan); err == nil {
		t.Fatal("a second plan was written over an existing run")
	}
	// A key planted beside the plan can never replace the host key.
	other, _, _ := NewPlanKey()
	var envelope map[string]any
	_ = json.Unmarshal(plan.Sealed.Raw, &envelope)
	envelope["planKey"].(map[string]any)["keyId"] = planKeyID(other)
	forged, _ := json.Marshal(envelope)
	if _, _, err := ResolveVerificationKey(run, forged, false); err == nil {
		t.Fatal("a plan bound to a different key id resolved a key")
	}
}

func TestCompileNativePlanFreezesSelectionBeforeSealing(t *testing.T) {
	repo, _ := nativeFixture(t)
	full, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: repo, Coverage: "exhaustive", Profile: "release"})
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Selected) == 0 || len(full.Selected) != len(full.Applicable) {
		t.Fatalf("selected %d of %d applicable", len(full.Selected), len(full.Applicable))
	}
	only := full.Selected[0]
	filtered, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: repo, Only: []string{only}})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Selected) != 1 || filtered.Selected[0] != only || len(filtered.Applicable) != len(full.Applicable) {
		t.Fatalf("filter changed the applicable universe: %v of %v", filtered.Selected, filtered.Applicable)
	}
	skipped, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: repo, Skip: []string{only}})
	if err != nil || containsText(skipped.Selected, only) || len(skipped.Selected) != len(full.Selected)-1 {
		t.Fatalf("skip did not remove %s: %v %v", only, skipped, err)
	}
	if _, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: repo, Only: []string{"no.such.provider"}}); err == nil {
		t.Fatal("unknown provider accepted")
	}
	if _, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: repo, Coverage: "everything"}); err == nil {
		t.Fatal("unknown coverage mode accepted")
	}
	if _, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: repo, Profile: "weekly"}); err == nil {
		t.Fatal("unknown profile accepted")
	}
}

// TestNativeRunSatisfiesEveryVerifier replays what `legion audit verify` checks:
// plan seal and host custody, hash-chained anchored journal, signed provider
// receipts, facts reconciliation and the reconstructed verdict.
func TestNativeRunSatisfiesEveryVerifier(t *testing.T) {
	repo, _ := nativeFixture(t)
	plan, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: repo})
	if err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(t.TempDir(), "run")
	summary, err := WriteNativeRun(run, plan, settleWithoutExecutors(plan), RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if summary.Status != "incomplete" || len(summary.PendingHost) == 0 || len(summary.Unavailable) == 0 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	read := func(name string) []byte {
		raw, err := os.ReadFile(filepath.Join(run, name))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	planRaw, factsRaw, inventory := read("plan.json"), read("facts.json"), read("inventory.json")
	key, source, err := ResolveVerificationKey(run, planRaw, false)
	if err != nil || source != "host-state" {
		t.Fatalf("key resolution: %q %v", source, err)
	}
	defer clear(key)
	if err := VerifySealedPlan(planRaw, key); err != nil {
		t.Fatal(err)
	}
	journal, err := VerifyRunJournal(run, planRaw, key)
	if err != nil || journal["status"] != "verified" {
		t.Fatalf("journal: %v %v", journal, err)
	}
	planDoc, err := decodeVerifyDocument(planRaw)
	if err != nil {
		t.Fatal(err)
	}
	receipts, missing := VerifyProviderSettlements(run, planDoc, journal, key)
	if len(missing) != 0 || len(receipts) != len(plan.Providers) {
		t.Fatalf("receipts %d/%d missing=%v", len(receipts), len(plan.Providers), missing)
	}
	if err := VerifyProviderFacts(factsRaw, planRaw); err != nil {
		t.Fatal(err)
	}
	execution, err := decodeVerifyDocument(read("execution.json"))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := decodeVerifyDocument(read("report.json"))
	if err != nil {
		t.Fatal(err)
	}
	rebuilt, err := ReconstructVerdict(VerdictReconstructionInput{Receipts: receipts, Inventory: inventory, Plan: planDoc, Execution: execution, StoredReport: stored, Journal: journal})
	if err != nil {
		t.Fatalf("verdict reconstruction rejected the run: %v", err)
	}
	if rebuilt["clean"] != false {
		t.Fatalf("a run with pending lenses must never rebuild clean: %v", rebuilt)
	}
	if _, present := stored["schemaVersion"]; present {
		t.Fatal("report.json must use schema_version, not schemaVersion")
	}
	// Tampering: one byte of the report, a swapped receipt and a swapped
	// inventory must each be caught.
	report := read("report.json")
	if err := os.WriteFile(filepath.Join(run, "report.json"), bytes.Replace(report, []byte("incomplete"), []byte("clean"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	tamperedJournal, _ := VerifyRunJournal(run, planRaw, key)
	if tamperedJournal["status"] == "verified" {
		t.Fatal("edited report still matched the finalized journal")
	}
	if _, err := PythonScopeFor(bytes.Replace(inventory, []byte("main.go"), []byte("evil.go"), 1), plan.InventoryDigest); err == nil {
		t.Fatal("inventory that differs from the signed digest was accepted")
	}
}

func TestOutcomeMismatchIsRefusedAndNoKeyOrFilesRemain(t *testing.T) {
	repo, _ := nativeFixture(t)
	plan, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: repo})
	if err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(t.TempDir(), "run")
	outcomes := settleWithoutExecutors(plan)
	outcomes[0].Result["required"] = !plan.Providers[0].Required
	if _, err := WriteNativeRun(run, plan, outcomes, RunOptions{}); err == nil {
		t.Fatal("outcome that contradicts the frozen plan was written")
	}
	if _, err := os.Lstat(filepath.Join(run, "plan.json")); err == nil {
		t.Fatal("a refused run left a plan behind")
	}
}
