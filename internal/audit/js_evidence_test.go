package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"
)

func jsEvidenceDigest(b []byte) string {
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}

func jsEvidenceInput(t *testing.T, l JSLinter, report []byte) JSEvidenceInput {
	t.Helper()
	src := []byte("const x: string = 'ok'\n")
	fd := jsEvidenceDigest(src)
	es := jsSelSorted(jsSelEntry("pkg/package.json", true), jsSelEntry("pkg/a.tsx", true))
	es[0].Digest = &fd
	raw, inventoryDigest := jsSelInventory(t, es)
	digest := "sha256:" + "a" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	return JSEvidenceInput{Inventory: raw, ExpectedInventoryDigest: inventoryDigest, PackageDir: "pkg", SourceBytes: map[string][]byte{"pkg/a.tsx": src}, Linter: l, PinVersion: "1.2.3", PinDigest: digest, ToolDigest: digest,
		ConfigDigest: digest, Probe: JSProbeEvidence{Available: true, HasExit: true, ExitCode: 0, Output: []byte("tool 1.2.3\n")}, ExitCode: ptrInt(0), Stdout: report, MaxFindings: 20}
}

func ptrInt(v int) *int { return &v }

func TestVerifyJSUnitTSXAndNoCoverageClaim(t *testing.T) {
	in := jsEvidenceInput(t, JSLinterOxlint, []byte(`{"diagnostics":[],"number_of_files":1}`))
	out, err := VerifyJSUnit(in)
	if err != nil || out.Status != string(JSOxlintClean) || out.CoverageProven || out.ExecutionProven || out.ProvenanceProven {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestVerifyJSUnitRejectsWrongVersionAndSource(t *testing.T) {
	in := jsEvidenceInput(t, JSLinterOxlint, []byte(`{"diagnostics":[]}`))
	in.Probe.Output = []byte("oxlint 1.2.4")
	out, err := VerifyJSUnit(in)
	if err != nil || !strings.Contains(strings.Join(out.Gaps, "\n"), "version-mismatch") {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	in = jsEvidenceInput(t, JSLinterOxlint, []byte(`{"diagnostics":[]}`))
	in.SourceBytes["pkg/a.tsx"] = []byte("different")
	if _, err = VerifyJSUnit(in); err == nil {
		t.Fatal("wrong source accepted")
	}
}

func TestVerifyJSUnitRetainsReportWhenProbeIsMissing(t *testing.T) {
	report := []byte(`{"diagnostics":[{"message":"debugger","code":"eslint(no-debugger)","severity":"warning","filename":"pkg/a.tsx","labels":[{"span":{"line":1}}]}],"number_of_files":1}`)
	in := jsEvidenceInput(t, JSLinterOxlint, report)
	in.Probe = JSProbeEvidence{}
	out, err := VerifyJSUnit(in)
	wantDigest := jsEvidenceDigest(report)
	if err != nil || out.Status != string(JSOxlintIncomplete) || len(out.Findings) != 1 || len(out.Gaps) == 0 || out.ReportDigest != wantDigest || out.ExecutionProven || out.ProvenanceProven {
		t.Fatalf("incomplete report lost evidence: %+v %v", out, err)
	}
}

func TestVerifyJSUnitMalformedReportAndNoCoverage(t *testing.T) {
	in := jsEvidenceInput(t, JSLinterOxlint, []byte(`not-json`))
	out, err := VerifyJSUnit(in)
	if err != nil || out.Status != string(JSOxlintMalformedReport) || len(out.Gaps) == 0 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	in = jsEvidenceInput(t, JSLinterBiome, []byte(`{"diagnostics":[]}`))
	out, err = VerifyJSUnit(in)
	if err != nil || out.CoverageProven || !reflect.DeepEqual(out.Findings, []JSFinding(nil)) {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestVerifyJSUnitPreservesFindingsWithSelectionGaps(t *testing.T) {
	in := jsEvidenceInput(t, JSLinterOxlint, []byte(`{"diagnostics":[{"message":"debugger","code":"eslint(no-debugger)","severity":"warning","filename":"pkg/a.tsx","labels":[{"span":{"line":1}}]}],"number_of_files":1}`))
	fd := jsEvidenceDigest(in.SourceBytes["pkg/a.tsx"])
	es := jsSelSorted(jsSelEntry("pkg/package.json", true), inventoryEntryDoc{Path: "pkg/a.tsx", Digest: &fd}, jsSelEntry("loose.js", true))
	in.Inventory, in.ExpectedInventoryDigest = jsSelInventory(t, es)
	in.ExitCode = ptrInt(1)
	out, err := VerifyJSUnit(in)
	if err != nil || len(out.Findings) != 1 || len(out.Gaps) == 0 || out.Status != string(JSOxlintIncomplete) {
		t.Fatalf("lost finding or gap: %+v %v", out, err)
	}
}

func TestVerifyJSUnitScopeDigestUsesUnitInputs(t *testing.T) {
	in := jsEvidenceInput(t, JSLinterOxlint, []byte(`{"diagnostics":[]}`))
	sel, err := SelectJSNativeFromInventory(in.Inventory, in.ExpectedInventoryDigest)
	if err != nil {
		t.Fatal(err)
	}
	unit := sel.Units[0]
	first := jsUnitScopeDigest(in, unit)
	in.ConfigDigest = "sha256:" + "b" + "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if got := jsUnitScopeDigest(in, unit); got == first || got == in.ExpectedInventoryDigest {
		t.Fatalf("scope digest not bound to config: %q", got)
	}
}
