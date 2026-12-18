package browser

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func processesRunningFrom(t *testing.T, root string) int {
	t.Helper()
	if runtime.GOOS == "windows" {
		script := `@(Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -and $_.ExecutablePath.StartsWith($env:LEGION_JOURNEY_ROOT, [StringComparison]::OrdinalIgnoreCase) }).Count`
		cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
		cmd.Env = append(os.Environ(), "LEGION_JOURNEY_ROOT="+root)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		count, err := strconv.Atoi(strings.TrimSpace(string(out)))
		if err != nil {
			t.Fatal(err)
		}
		return count
	}
	out, err := exec.Command("/bin/ps", "-ax", "-o", "command=").Output()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, root) {
			count++
		}
	}
	return count
}

func TestRealBrowserJourney(t *testing.T) {
	if os.Getenv("LEGION_BROWSER_JOURNEY") != "1" {
		t.Skip("set LEGION_BROWSER_JOURNEY=1 to download the pinned Chrome for Testing and capture with it")
	}
	manager, err := NewManager()
	if err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(page, []byte(`<!doctype html><title>journey</title><body style="margin:0;background:#2a6f4e"><h1 style="color:#fff">Legion</h1></body>`), 0o600); err != nil {
		t.Fatal(err)
	}
	target, err := NormalizeTarget(page)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "shots", "journey.png")
	report, err := CaptureFile(context.Background(), manager, CaptureRequest{URL: target, Width: 800, Height: 600}, out)
	if err != nil {
		t.Fatalf("the capture did not run (fill the pin's SHA-256 if it is empty): %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil || img.Bounds().Dx() != 800 || img.Bounds().Dy() != 600 {
		t.Fatalf("the PNG is not 800x600: %v", err)
	}
	if !strings.Contains(report.Browser, manager.Version()) {
		t.Fatalf("the browser that ran is %q, the pin is %s", report.Browser, manager.Version())
	}
	if left := processesRunningFrom(t, manager.Root()); left != 0 {
		t.Fatalf("%d processes of Legion's browser tree remain after the capture", left)
	}
	entries, err := os.ReadDir(manager.ProfileRoot())
	if err != nil || len(entries) != 0 {
		t.Fatalf("profile folders remain: %v %v", entries, err)
	}
}
