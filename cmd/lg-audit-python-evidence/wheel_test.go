package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunWheelRequiresSeparateExplicitFlags(t *testing.T) {
	var stderr bytes.Buffer
	if got := runWheel([]string{"--expected-source-digest", "sha256:" + strings.Repeat("a", 64)}, &bytes.Buffer{}, &stderr); got != exitInvalid {
		t.Fatalf("exit=%d, want %d", got, exitInvalid)
	}
	if !strings.Contains(stderr.String(), "all explicit flags") {
		t.Fatalf("stderr=%q", stderr.String())
	}
}

func TestRunWheelRejectsUnparseableReport(t *testing.T) {
	dir := t.TempDir()
	report := filepath.Join(dir, "report.json")
	if err := os.WriteFile(report, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	args := []string{
		"--expected-source-digest", "sha256:" + strings.Repeat("a", 64),
		"--package-name", "demo", "--package-version", "1",
		"--output-dir", dir, "--report-file", report,
	}
	if got := runWheel(args, &bytes.Buffer{}, &stderr); got != exitInvalid {
		t.Fatalf("exit=%d, want %d", got, exitInvalid)
	}
	if !strings.Contains(stderr.String(), "python wheel completion rejected") {
		t.Fatalf("stderr=%q", stderr.String())
	}
}

func TestNormalizeWheelNameMatchesRustSeparators(t *testing.T) {
	if got := normalizeWheelName("My_Package.Name-Extra"); got != "my-package-name-extra" {
		t.Fatalf("normalized=%q", got)
	}
}
