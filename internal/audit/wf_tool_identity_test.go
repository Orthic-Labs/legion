package audit

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestQualifyToolAvailable(t *testing.T) {
	exe, args := "", []string{}
	if runtime.GOOS == "windows" {
		exe, args = "cmd.exe", []string{"/c", "echo tool 1.2.3"}
	} else {
		exe, args = "/bin/sh", []string{"-c", "printf 'tool 1.2.3\\n'"}
	}
	// This reads the version, not the speed; TestQualifyToolTimeout holds the
	// limit. Starting cmd.exe has taken over 5 s on a busy Windows machine.
	got := QualifyTool(context.Background(), "tool", exe, args, 30*time.Second)
	if got.Status != ToolAvailable || got.Version == nil || !strings.Contains(*got.Version, "tool 1.2.3") {
		t.Fatalf("unexpected qualification: %+v", got)
	}
}

func TestQualifyToolMissing(t *testing.T) {
	got := QualifyTool(context.Background(), "missing", "definitely-not-a-real-tool-9f2", nil, time.Second)
	if got.Status != ToolMissingExecutable {
		t.Fatalf("status = %q", got.Status)
	}
}

// A missing program is missing even when its PATH search outlasts the timeout,
// as on a loaded Windows machine: the test spends the whole timeout up front.
func TestQualifyToolMissingAfterTimeout(t *testing.T) {
	got := QualifyTool(context.Background(), "missing", "definitely-not-a-real-tool-9f2", nil, time.Nanosecond)
	if got.Status != ToolMissingExecutable {
		t.Fatalf("status = %q", got.Status)
	}
}

func TestQualifyToolTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("portable shell timeout fixture is unavailable")
	}
	got := QualifyTool(context.Background(), "slow", "/bin/sh", []string{"-c", "sleep 1"}, 10*time.Millisecond)
	if got.Status != ToolTimeout {
		t.Fatalf("status = %q", got.Status)
	}
}

func TestLicenseCheckerVersionProtocolIsToolSpecific(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX tool protocol fixture")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "license-checker")
	for _, tc := range []struct {
		name, output string
		ok           bool
	}{
		{"license-checker", "25.0.1", true}, {"license-checker", "unexpected failure", false}, {"another", "25.0.1", false},
	} {
		if err := os.WriteFile(exe, []byte("#!/bin/sh\necho '"+tc.output+"' >&2\nexit 1\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		q := QualifyTool(context.Background(), tc.name, exe, nil, 0)
		if (q.Status == ToolAvailable) != tc.ok || q.Probe.ExitCode == nil || *q.Probe.ExitCode != 1 {
			t.Fatalf("%s: %+v", tc.name, q)
		}
	}
}
