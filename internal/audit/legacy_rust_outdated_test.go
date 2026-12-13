package audit

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestParseRustOutdatedReportCountsChangesAndMajorUpdates(t *testing.T) {
	raw := []byte(`{"crate_name":"root","dependencies":[{"name":"serde","project":"1.0.1","compat":"1.0.2","latest":"2.0.0","kind":"Normal","platform":null},{"name":"log","project":"0.4.1","compat":"---","latest":"---","kind":null,"platform":"x86_64"}]}`)
	report, err := ParseRustOutdatedReport(raw)
	if err != nil {
		t.Fatal(err)
	}
	if report.CrateName != "root" || report.FindingCount != 1 || report.MajorsBehind != 1 || len(report.Dependencies) != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.Digest == "" {
		t.Fatal("missing report digest")
	}
}

func TestParseRustOutdatedReportExcludesZeroToOneMajor(t *testing.T) {
	raw := []byte(`{"crate_name":"root","dependencies":[{"name":"x","project":"0.9.0","compat":"0.9.0","latest":"1.0.0","kind":null,"platform":null}]}`)
	report, err := ParseRustOutdatedReport(raw)
	if err != nil || report.MajorsBehind != 0 {
		t.Fatalf("counted excluded zero-to-one major: %+v, %v", report, err)
	}
}

func TestParseRustOutdatedReportRejectsClosedShapeViolations(t *testing.T) {
	cases := [][]byte{
		[]byte(`{"crate_name":"root","dependencies":[],"extra":true}`),
		[]byte(`{"crate_name":"root","dependencies":[{"name":"x","project":"1.0.0","compat":"wat","latest":"1.0.0","kind":null,"platform":null}]}`),
		[]byte(`{"crate_name":"root","dependencies":[{"name":"x","project":"1.0.0","compat":"---","latest":"1.0.0","kind":null,"platform":null},{"name":"x","project":"1.0.0","compat":"---","latest":"1.0.0","kind":null,"platform":null}]}`),
	}
	for _, raw := range cases {
		if _, err := ParseRustOutdatedReport(raw); err == nil {
			t.Fatalf("accepted malformed report %s", raw)
		}
	}
}

func TestVerifyRustOutdatedEvidenceBindsRootLockAndExit(t *testing.T) {
	raw := []byte(`{"crate_name":"root","dependencies":[]}`)
	code := 0
	digest := "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	evidence := RustOutdatedEvidence{ExpectedCrate: "root", ExecutedLock: "Cargo.lock", ExecutedLockDigest: digest, Denominator: []RustOutdatedDenominatorEntry{{Path: "Cargo.lock", Digest: digest}}, ExitCode: &code, Completed: true, Cwd: "copy", ExpectedCwd: "copy", SourceDigest: digest, CopiedSourceDigest: digest, RuntimeDigest: digest, CopiedRuntimeDigest: digest}
	verified, err := VerifyRustOutdatedEvidence(raw, evidence)
	if err != nil || !verified.Covered || !verified.ExecutionProven || len(verified.Gaps) != 0 {
		t.Fatalf("unexpected verification: %+v, %v", verified, err)
	}
	evidence.Denominator = append(evidence.Denominator, RustOutdatedDenominatorEntry{Path: "sub/Cargo.lock", Digest: digest})
	incomplete, err := VerifyRustOutdatedEvidence(raw, evidence)
	if err != nil || incomplete.Covered || !contains(incomplete.Gaps, "cargo-outdated-lock-uncovered:sub/Cargo.lock") {
		t.Fatalf("extra lock ignored: %v %v", incomplete, err)
	}
	evidence.Denominator = evidence.Denominator[:1]
	evidence.ExpectedCrate = "other"
	verified, err = VerifyRustOutdatedEvidence(raw, evidence)
	if err != nil || len(verified.Gaps) != 1 || verified.Gaps[0] != "cargo-outdated-input-or-report-unproven" {
		t.Fatalf("unexpected mismatch: %+v, %v", verified, err)
	}
}

func TestVerifyRustOutdatedEvidenceRejectsUnattestedSuccess(t *testing.T) {
	raw := []byte(`{"crate_name":"root","dependencies":[]}`)
	code := 0
	verified, err := VerifyRustOutdatedEvidence(raw, RustOutdatedEvidence{ExpectedCrate: "root", ExecutedLock: "Cargo.lock", Denominator: []RustOutdatedDenominatorEntry{{Path: "Cargo.lock", Digest: "sha256:lock"}}, ExitCode: &code})
	if err != nil || verified.Covered || verified.ExecutionProven || len(verified.Gaps) != 4 {
		t.Fatalf("accepted unattested success: %+v, %v", verified, err)
	}
}

func TestVerifyRustOutdatedObservationFailsClosedBeforeReportInterpretation(t *testing.T) {
	if err := verifyRustOutdatedObservation(".", map[string]any{}, map[string]any{}, nil, ""); err == nil {
		t.Fatal("accepted observation without signed provider configuration")
	}
}

func TestRustCopyRequiresCompleteBoundInventory(t *testing.T) {
	root, copyRoot := t.TempDir(), t.TempDir()
	if runtime.GOOS == "windows" {
		root, copyRoot = windowsHistoryRoot(root), windowsHistoryRoot(copyRoot)
	}
	pre := map[string]any{"pkg/Cargo.lock": bytesDigest([]byte("old")), "pkg/Cargo.toml": bytesDigest([]byte("manifest"))}
	post := map[string]any{"pkg/Cargo.lock": bytesDigest([]byte("new")), "pkg/Cargo.toml": pre["pkg/Cargo.toml"]}
	hash, err := canonicalResultDigest(marshalRuntimeJSON(pre))
	if err != nil {
		t.Fatal(err)
	}
	resolution := map[string]any{"sourceRoot": root, "executionRoot": copyRoot, "sourceCwd": filepath.Join(root, "pkg"), "executionCwd": filepath.Join(copyRoot, "pkg"), "preimageDigest": hash, "deltas": []map[string]any{{"path": "pkg/Cargo.lock", "beforeDigest": pre["pkg/Cargo.lock"], "afterDigest": post["pkg/Cargo.lock"]}}}
	check := func(n int) error {
		return verifyRustCopy(root, resolution, pre, post, "pkg/Cargo.toml", "pkg/Cargo.lock", n)
	}
	if err := check(2); err != nil {
		t.Fatal(err)
	}
	if check(3) == nil {
		t.Fatal("partial copy accepted")
	}
	for field, invalid := range map[string]any{"sourceRoot": copyRoot, "executionRoot": root, "executionCwd": copyRoot, "preimageDigest": bytesDigest(nil), "deltas": []any{}} {
		saved := resolution[field]
		resolution[field] = invalid
		if check(2) == nil {
			t.Errorf("accepted invalid %s", field)
		}
		resolution[field] = saved
	}
	pre[".cargo/config.toml"] = bytesDigest(nil)
	post[".cargo/config.toml"] = bytesDigest(nil)
	resolution["preimageDigest"], _ = canonicalResultDigest(marshalRuntimeJSON(pre))
	if check(3) == nil {
		t.Fatal("cargo configuration accepted")
	}
}
