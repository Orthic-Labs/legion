package audit

import (
	"context"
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
	got := QualifyTool(context.Background(), "tool", exe, args, time.Second)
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
