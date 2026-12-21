package legioncli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
	"github.com/Orthic-Labs/legion/internal/identity"
)

func TestSameLineNativeDiagnosticsHaveStableIDs(t *testing.T) {
	a := toolFinding("code.javascript.native", "biome", "dependencies", "warning", "file.tsx", "missing a", 20)
	b := toolFinding("code.javascript.native", "biome", "dependencies", "warning", "file.tsx", "missing b", 20)
	for _, input := range [][]audit.ResultFinding{{a, b}, {b, a}} {
		orderNativeFindings(input)
		if input[0].ID != a.ID || input[0].Message != "missing a" || input[1].ID != b.ID+"#2" || input[1].Message != "missing b" {
			t.Fatalf("unstable same-line diagnostics: %+v", input)
		}
	}
}

func nativeRepo(t *testing.T) (repo, state string) {
	t.Helper()
	repo, state = t.TempDir(), t.TempDir()
	t.Setenv(identity.Current().StateEnvVar, state)
	for name, body := range map[string]string{
		"main.go":        "package main\nfunc main() {}\n",
		"README.md":      "# demo\nSee [missing](docs/missing.md).\n",
		"App.swift":      "import Foundation\n",
		"Widget.kt":      "class Widget\n",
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

func auditCLI(t *testing.T, args ...string) (int, map[string]any, string) {
	t.Helper()
	var out, diag bytes.Buffer
	code := runAudit(args, &out, &diag, true)
	var doc map[string]any
	_ = json.Unmarshal(out.Bytes(), &doc)
	return code, doc, diag.String()
}

func TestExtractNativeAuditOptions(t *testing.T) {
	var diag bytes.Buffer
	opts, rest, code := extractNativeAuditOptions([]string{"repo", "--coverage", "exhaustive", "--profile=release", "--only", "a.b,c.d", "--skip", "e.f", "--plan-only", "--out", "run"}, &diag)
	if code != 0 || opts.coverage != "exhaustive" || opts.profile != "release" || !opts.planOnly || len(opts.only) != 2 || len(opts.skip) != 1 {
		t.Fatalf("opts=%+v code=%d %s", opts, code, diag.String())
	}
	if strings.Join(rest, " ") != "repo --out run" {
		t.Fatalf("rest=%q", rest)
	}
	for _, bad := range [][]string{{"--coverage", "all"}, {"--profile", "weekly"}, {"--coverage", "auto", "--coverage", "auto"}, {"--only"}, {"--skip", "-x"}, {"--plan-only=1"}} {
		diag.Reset()
		if _, _, code := extractNativeAuditOptions(bad, &diag); code != 2 || diag.Len() == 0 {
			t.Errorf("%q: code=%d diag=%q", bad, code, diag.String())
		}
	}
}

func TestNativeOptionsRouteValidation(t *testing.T) {
	var diag bytes.Buffer
	code, _, msg := auditCLI(t, t.TempDir(), "--plan-only")
	if code != 2 || msg != "--plan-only needs --out <dir>: the plan is signed with a per-run key kept in host state\n" {
		t.Fatalf("code=%d %q", code, msg)
	}
	if code, _, msg := auditCLI(t, t.TempDir(), "--coverage", "auto"); code != 2 || !strings.Contains(msg, "--out") {
		t.Fatalf("code=%d %q", code, msg)
	}
	if code, _, msg := auditCLI(t, t.TempDir(), "--plan", "p.json", "--only", "x.y"); code != 2 || !strings.Contains(msg, "cannot be combined with --plan") {
		t.Fatalf("code=%d %q", code, msg)
	}
	_ = diag
}

func TestAuditOutPlansSignsAndWritesVerifiableArtifacts(t *testing.T) {
	repo, state := nativeRepo(t)
	run := filepath.Join(t.TempDir(), "run")
	code, doc, msg := auditCLI(t, repo, "--out", run)
	if code != 2 || doc == nil || doc["status"] != "incomplete" || doc["fullScope"] != true {
		t.Fatalf("code=%d doc=%v diag=%s", code, doc, msg)
	}
	for _, name := range []string{"plan.json", "facts.json", "execution.json", "report.json", "report.sarif", "inventory.json", "events.jsonl", "events.head.json", "journal-anchor.json"} {
		if _, err := os.Stat(filepath.Join(run, name)); err != nil {
			t.Fatalf("run lacks %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(run, "epoch.key")); err == nil {
		t.Fatal("key material was written into the run directory")
	}
	keys, _ := filepath.Glob(filepath.Join(state, "audit-plan-keys", "*.key"))
	if len(keys) != 1 {
		t.Fatalf("expected one host plan key, got %v", keys)
	}
	providers, _ := doc["providers"].(map[string]any)
	if providers == nil || len(providers["pendingHost"].([]any)) == 0 || len(providers["unavailable"].([]any)) == 0 {
		t.Fatalf("honest provider coverage missing: %v", doc["providers"])
	}
	scope, _ := doc["scope"].(map[string]any)
	if scope["unclassified"].(float64) > 2 {
		t.Fatalf("source languages stayed unclassified: %v", scope)
	}

	// legion audit verify: no missing-artifact errors, authenticated journal and receipts.
	var vout, verr bytes.Buffer
	runVerify([]string{run}, &vout, &verr, true)
	var verified map[string]any
	if err := json.Unmarshal(vout.Bytes(), &verified); err != nil {
		t.Fatalf("verify output: %v: %s", err, vout.String())
	}
	if errs, _ := verified["errors"].([]any); len(errs) != 0 {
		t.Fatalf("verify rejected a native run: %v", errs)
	}
	journal, _ := verified["journal"].(map[string]any)
	if verified["keyCustody"] != "host-state" || journal["status"] != "verified" || verified["verifiedProviderCount"] != float64(providers["planned"].(float64)) {
		t.Fatalf("verify did not authenticate the run: %v", verified)
	}
	if verified["status"] != "incomplete" {
		t.Fatalf("a run with pending lenses must stay incomplete: %v", verified["status"])
	}
	var legacy, legacyErr bytes.Buffer
	if code := Run([]string{"verify", run, "--json"}, &legacy, &legacyErr); code != 1 || !bytes.Equal(vout.Bytes(), legacy.Bytes()) {
		t.Fatalf("verify RUN returned different signed evidence: exit %d, %s", code, legacyErr.String())
	}

	// legion report reads the audit's own report.json unchanged.
	for _, format := range []string{"json", "md", "html", "sarif"} {
		var rout, rerr bytes.Buffer
		if code := runReport([]string{filepath.Join(run, "report.json"), "--format", format}, &rout, &rerr, false); code != 0 || rout.Len() == 0 {
			t.Fatalf("report --format %s: code=%d %s", format, code, rerr.String())
		}
	}

	// A rerun into the same directory is refused rather than overwritten.
	if code, _, msg := auditCLI(t, repo, "--out", run); code == 0 || !strings.Contains(msg, "already holds") {
		t.Fatalf("rerun code=%d %q", code, msg)
	}

	// The gate rebuilds the verdict and never calls this run eligible.
	var gout, gerr bytes.Buffer
	if code := runAuditGate([]string{"--run", run}, &gout, &gerr, true); code != gateIncomplete {
		t.Fatalf("gate code=%d out=%s err=%s", code, gout.String(), gerr.String())
	}
	var gate map[string]any
	_ = json.Unmarshal(gout.Bytes(), &gate)
	if gate["verdict"] != "incomplete" || len(gate["reasons"].([]any)) == 0 {
		t.Fatalf("gate: %v", gate)
	}

	// Editing the finalized report is an integrity failure, not a soft gap.
	reportPath := filepath.Join(run, "report.json")
	raw, _ := os.ReadFile(reportPath)
	if err := os.WriteFile(reportPath, bytes.Replace(raw, []byte(`"incomplete"`), []byte(`"clean"`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	gout.Reset()
	if code := runAuditGate([]string{"--run", run}, &gout, &gerr, true); code != gateIntegrity {
		t.Fatalf("tampered gate code=%d out=%s", code, gout.String())
	}
}

func TestAuditPlanOnlyHoldsKeyInHostStateAndWritesNoFacts(t *testing.T) {
	repo, state := nativeRepo(t)
	run := filepath.Join(t.TempDir(), "run")
	code, doc, msg := auditCLI(t, repo, "--plan-only", "--out", run)
	if code != 0 || doc["planOnly"] != true || doc["planSignature"] == "" {
		t.Fatalf("code=%d doc=%v msg=%s", code, doc, msg)
	}
	seal, _ := doc["seal"].(map[string]any)
	if seal["signature"] != doc["planSignature"] {
		t.Fatalf("seal and planSignature disagree: %v", doc)
	}
	if _, err := os.Stat(filepath.Join(run, "facts.json")); err == nil {
		t.Fatal("plan-only wrote facts.json")
	}
	keys, _ := filepath.Glob(filepath.Join(state, "audit-plan-keys", "*.key"))
	if len(keys) != 1 {
		t.Fatalf("keys=%v", keys)
	}
	keyText, _ := os.ReadFile(keys[0])
	planText, _ := os.ReadFile(filepath.Join(run, "plan.json"))
	if bytes.Contains(planText, bytes.TrimSpace(keyText)) {
		t.Fatal("plan.json contains key material")
	}
}

func TestAuditFilteredRunIsIncompleteForEveryProfile(t *testing.T) {
	repo, _ := nativeRepo(t)
	run := filepath.Join(t.TempDir(), "run")
	code, doc, msg := auditCLI(t, repo, "--out", run, "--only", "architecture.core")
	if code != 2 || doc["fullScope"] != false {
		t.Fatalf("code=%d doc=%v msg=%s", code, doc, msg)
	}
	var gout, gerr bytes.Buffer
	for _, profile := range []string{"pre-pr", "repository", "release"} {
		gout.Reset()
		if code := runAuditGate([]string{"--run", run, "--profile", profile}, &gout, &gerr, true); code != gateIncomplete {
			t.Fatalf("%s gate code=%d %s", profile, code, gout.String())
		}
		if !strings.Contains(gout.String(), "filtered-run:only=architecture.core") {
			t.Fatalf("%s gate hides the filter: %s", profile, gout.String())
		}
	}
	if code, _, msg := auditCLI(t, repo, "--out", filepath.Join(t.TempDir(), "x"), "--only", "no.such.provider"); code != 2 || !strings.Contains(msg, "unknown provider") {
		t.Fatalf("code=%d %q", code, msg)
	}
}

func TestAuditRunInsideRepositoryMustSitUnderAuditDirectory(t *testing.T) {
	repo, _ := nativeRepo(t)
	if code, _, msg := auditCLI(t, repo, "--out", filepath.Join(repo, "run")); code != 2 || !strings.Contains(msg, ".audit") {
		t.Fatalf("code=%d %q", code, msg)
	}
	if code, doc, msg := auditCLI(t, repo, "--out", filepath.Join(repo, ".audit", "run1"), "--plan-only"); code != 0 {
		t.Fatalf("code=%d doc=%v %s", code, doc, msg)
	}
}

func TestSignedPlanRejectsTamperedInventoryAndForeignKey(t *testing.T) {
	repo, _ := nativeRepo(t)
	run := filepath.Join(t.TempDir(), "run")
	if code, _, msg := auditCLI(t, repo, "--out", run, "--plan-only"); code != 0 {
		t.Fatalf("plan-only failed: %s", msg)
	}
	planPath := filepath.Join(run, "plan.json")
	plan, _ := os.ReadFile(planPath)
	inventory, _ := os.ReadFile(filepath.Join(run, "inventory.json"))
	if ids, digest, authenticated := frozenAuditProviders(planPath, plan, inventory); !authenticated || digest == "" || len(ids) == 0 {
		t.Fatal("the plan this run signed must authenticate against its own inventory")
	}
	tampered := bytes.Replace(inventory, []byte("main.go"), []byte("evil.go"), 1)
	if _, _, authenticated := frozenAuditProviders(planPath, plan, tampered); authenticated {
		t.Fatal("inventory that does not match the signed digest authenticated")
	}
	var envelope map[string]any
	_ = json.Unmarshal(plan, &envelope)
	envelope["planKey"].(map[string]any)["runId"] = "run-ffffffffffffffffffffffff"
	forged, _ := json.Marshal(envelope)
	if _, _, authenticated := frozenAuditProviders(planPath, forged, inventory); authenticated {
		t.Fatal("a plan naming a key that is not in host custody authenticated")
	}
	unsigned := bytes.Replace(plan, []byte("hmac-sha256:"), []byte("hmac-sha256:0"), 1)
	if _, _, authenticated := frozenAuditProviders(planPath, unsigned, inventory); authenticated {
		t.Fatal("a plan with a corrupted signature authenticated")
	}
}

func seedFindingStore(t *testing.T, repo string) {
	t.Helper()
	record := `{"schemaVersion":1,"id":"F-1","repositoryId":"r","scopeId":"s","auditGeneration":"g1","linkedGraphGeneration":"g","severity":"high","category":"c","title":"t","evidenceLoci":[{"path":"a.go","startLine":1,"endLine":2}],"confidence":"likely","status":"open","firstSeenGeneration":"g1","lastSeenGeneration":"g1","firstSeenAt":"2026-01-01T00:00:00Z","lastSeenAt":"2026-01-01T00:00:00Z","provenance":{}}` + "\n"
	path := filepath.Join(repo, ".audit", "audit", "findings.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(record), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAuditFindingsDismissNeedsAuthorityAndResolveNeedsGateVerifiedEvidence(t *testing.T) {
	repo, _ := nativeRepo(t)
	seedFindingStore(t, repo)
	code, doc, msg := auditCLI(t, "findings", "list", "--active", "--repo", repo)
	if code != 0 || doc["count"] != float64(1) {
		t.Fatalf("list: code=%d %v %s", code, doc, msg)
	}
	if code, _, msg := auditCLI(t, "findings", "dismiss", "F-1", "--repo", repo); code != 2 || !strings.Contains(msg, "authority and a reason") {
		t.Fatalf("anonymous dismissal accepted: code=%d %q", code, msg)
	}
	if code, _, msg := auditCLI(t, "findings", "resolve", "F-1", "--repo", repo); code != 2 || !strings.Contains(msg, "ResolutionEvidence") {
		t.Fatalf("resolve without evidence accepted: code=%d %q", code, msg)
	}
	run := filepath.Join(t.TempDir(), "run")
	if code, _, msg := auditCLI(t, repo, "--out", run); code != 2 {
		t.Fatalf("audit: %d %s", code, msg)
	}
	evidence := filepath.Join(t.TempDir(), "evidence.json")
	_ = os.WriteFile(evidence, []byte(`{}`), 0o644)
	if code, _, msg := auditCLI(t, "findings", "resolve", "F-1", "--repo", repo, "--evidence", evidence, "--run", run); code != 2 || !strings.Contains(msg, "not verified by the gate") {
		t.Fatalf("an incomplete run resolved a finding: code=%d %q", code, msg)
	}
	if code, doc, msg := auditCLI(t, "findings", "dismiss", "F-1", "--repo", repo, "--authority", "adrian", "--reason", "accepted risk"); code != 0 || doc["finding"].(map[string]any)["status"] != "dismissed" {
		t.Fatalf("dismiss: code=%d %v %s", code, doc, msg)
	}
	if code, doc, _ := auditCLI(t, "findings", "list", "--active", "--repo", repo); code != 0 || doc["count"] != float64(0) {
		t.Fatalf("dismissed finding still active: %v", doc)
	}
	if code, doc, msg := auditCLI(t, "findings", "reopen", "F-1", "--repo", repo); code != 0 || doc["finding"].(map[string]any)["status"] != "open" {
		t.Fatalf("reopen: code=%d %v %s", code, doc, msg)
	}
}

func TestAuditIngestFailsClosedWithoutPacket(t *testing.T) {
	repo, _ := nativeRepo(t)
	run := filepath.Join(t.TempDir(), "run")
	if code, _, msg := auditCLI(t, repo, "--out", run); code != 2 {
		t.Fatalf("audit: %d %s", code, msg)
	}
	result := filepath.Join(t.TempDir(), "result.json")
	_ = os.WriteFile(result, []byte(`{"schemaVersion":1}`), 0o644)
	if code, _, msg := auditCLI(t, "ingest", "--run", run, "--provider", "reasoning.security", "--result", result); code != 2 {
		t.Fatalf("ingest of an unbound result must fail closed: code=%d %q", code, msg)
	}
	if code, _, msg := auditCLI(t, "ingest", "--provider", "reasoning.security"); code != 2 || !strings.Contains(msg, "--run") {
		t.Fatalf("code=%d %q", code, msg)
	}
}
