package xtask

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReleaseSemverAcceptsPreReleasesAndRejectsTheRest(t *testing.T) {
	for _, value := range []string{"1.2.3", "1.0.6-rc.1", "1.0.6-rc", "2.0.0-alpha.beta.1", "1.0.0-0", "1.0.0-x-y.7"} {
		if !releaseSemver(value) {
			t.Errorf("releaseSemver refused %q", value)
		}
	}
	for _, value := range []string{"1.2.3x", " 1.2.3", "1.2.03", "1.2", "1.2.3-", "1.2.3-rc.", "1.2.3-rc..1", "1.2.3-01", "1.2.3-RC.1", "1.2.3+build.5", "1.2.3-rc.1+build.5", "v1.2.3", "1.2.3-rc 1"} {
		if releaseSemver(value) {
			t.Errorf("releaseSemver accepted %q", value)
		}
	}
}

func summaryFor(stage, platform, architecture string, exit int64) StageSummary {
	return StageSummary{SchemaVersion: 1, Stage: stage, Action: "finalize", Status: "SUCCEEDED", ExitCode: &exit, Version: "1.2.3", SourceRevision: "0123456789abcdef0123456789abcdef01234567", Platform: platform, Architecture: architecture, RunID: "run", RunAttempt: "1"}
}

func writeSummary(t *testing.T, root, name string, summary StageSummary) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stage-summary.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func completeEvidence(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	zero := int64(0)
	stages := []StageSummary{
		summaryFor("candidate", "windows", "x86_64", zero),
		summaryFor("candidate", "macos", "arm64", zero),
		summaryFor("windows-sign", "windows", "x86_64", zero),
		summaryFor("macos-sign", "macos", "arm64", zero),
		summaryFor("installed-qualification", "", "", zero),
	}
	for i, summary := range stages {
		writeSummary(t, root, string(rune('a'+i)), summary)
	}
	return root
}

func evidenceEnv(root string) map[string]string {
	return map[string]string{"RIGHT_GIT_RELEASE_VERSION": "1.2.3", "RIGHT_GIT_SOURCE_REVISION": "0123456789abcdef0123456789abcdef01234567", "RIGHT_GIT_RUN_ID": "run", "RIGHT_GIT_RUN_ATTEMPT": "1", "RIGHT_GIT_STAGE_SUMMARY_ROOT": root}
}

func TestBuildStageSummaryMissingEvidenceRootIsEmpty(t *testing.T) {
	env := map[string]string{"RIGHT_GIT_STAGE_ACTION": "init", "RIGHT_GIT_STAGE": "candidate", "RIGHT_GIT_RELEASE_VERSION": "1.2.3", "RIGHT_GIT_SOURCE_REVISION": "0123456789abcdef0123456789abcdef01234567"}
	summary, err := BuildStageSummary(env, filepath.Join(t.TempDir(), "missing"), nowForTest())
	if err != nil || len(summary.Evidence) != 0 {
		t.Fatalf("missing evidence root: summary=%+v err=%v", summary, err)
	}
}

func TestVerifyEvidenceRejectsDuplicateStage(t *testing.T) {
	root := completeEvidence(t)
	writeSummary(t, root, "duplicate", summaryFor("candidate", "windows", "x86_64", 0))
	if _, err := VerifyEvidence(evidenceEnv(root), root); err == nil {
		t.Fatal("duplicate required stage accepted")
	}
}

func TestVerifyEvidenceRejectsNonzeroSuccessfulExit(t *testing.T) {
	root := completeEvidence(t)
	writeSummary(t, root, "bad-exit", summaryFor("candidate", "windows", "x86_64", 7))
	if _, err := VerifyEvidence(evidenceEnv(root), root); err == nil {
		t.Fatal("nonzero successful exit accepted")
	}
}

func TestVerifyEvidenceRejectsSummarySchemaMismatch(t *testing.T) {
	root := completeEvidence(t)
	summary := summaryFor("candidate", "windows", "x86_64", 0)
	summary.SchemaVersion = 2
	writeSummary(t, root, "bad-schema", summary)
	if _, err := VerifyEvidence(evidenceEnv(root), root); err == nil {
		t.Fatal("summary schema mismatch accepted")
	}
}

func nowForTest() (now time.Time) { return time.Unix(0, 0).UTC() }
