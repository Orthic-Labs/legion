package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdmitReviewHost(t *testing.T) {
	if err := AdmitReviewHost("claude-code"); err != nil {
		t.Fatal(err)
	}
	if err := AdmitReviewHost("codex"); err == nil || !strings.Contains(err.Error(), "codex-controlled-generation-unavailable") {
		t.Fatalf("codex unexpectedly admitted: %v", err)
	}
}

func TestValidateReviewExecutableRejectsScriptAndForbiddenRoot(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "claude")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho no\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateReviewExecutable(script, nil); err == nil || !strings.Contains(err.Error(), "script") {
		t.Fatalf("script accepted: %v", err)
	}
	if _, err := ValidateReviewExecutable(script, []string{dir}); err == nil {
		t.Fatal("forbidden executable accepted")
	}
}

func TestResolveReviewHostDoesNotAcceptMissingExplicitPath(t *testing.T) {
	if _, err := ResolveReviewHost(ReviewHostOptions{Claude: filepath.Join(t.TempDir(), "claude")}, nil); err == nil || !strings.Contains(err.Error(), "invalid Claude executable") {
		t.Fatalf("missing host result: %v", err)
	}
}
