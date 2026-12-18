package browser

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func captureWithFake(t *testing.T, run fakeRun, req CaptureRequest) (CaptureResult, error) {
	t.Helper()
	var result CaptureResult
	err := Run(context.Background(), run.cfg, func(ctx context.Context, b *Browser) error {
		var captureErr error
		result, captureErr = b.Capture(ctx, req)
		return captureErr
	})
	return result, err
}

func skipWithoutFd3(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake protocol browser reads inherited descriptors 3 and 4, which Windows passes as handles")
	}
}

func TestCaptureWaitsForTheLoadOfItsOwnNavigation(t *testing.T) {
	skipWithoutFd3(t)
	run := newFakeRun(t, "cdp", "")
	result, err := captureWithFake(t, run, CaptureRequest{URL: "http://127.0.0.1:1/", Width: 64, Height: 48, ExpectVersion: "1.2.3.4"})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(result.PNG))
	if err != nil || img.Bounds().Dx() != 64 || img.Bounds().Dy() != 48 {
		t.Fatalf("the PNG is not 64x48: %v", err)
	}
	if result.Product != fakeProduct {
		t.Fatalf("product %q", result.Product)
	}
	raw, err := os.ReadFile(filepath.Join(run.pidDir, "events.log"))
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Fields(string(raw))
	want := []string{"load-sent", "evaluate", "screenshot", "close"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("the capture did not wait for its own page's load event: %v, want %v", got, want)
	}
	pids := run.pids(t)
	run.assertNothingRemains(t, pids)
}

func TestCaptureRefusesABrowserThatIsNotThePinnedVersion(t *testing.T) {
	skipWithoutFd3(t)
	run := newFakeRun(t, "cdp", "product")
	_, err := captureWithFake(t, run, CaptureRequest{URL: "http://127.0.0.1:1/", Width: 64, Height: 48, ExpectVersion: "1.2.3.4"})
	if err == nil || !strings.Contains(err.Error(), "not the pinned") {
		t.Fatalf("a browser of another version was accepted: %v", err)
	}
	run.assertNothingRemains(t, run.pids(t))
}

func TestCaptureRefusesAScreenshotOfTheWrongSize(t *testing.T) {
	skipWithoutFd3(t)
	run := newFakeRun(t, "cdp", "size")
	_, err := captureWithFake(t, run, CaptureRequest{URL: "http://127.0.0.1:1/", Width: 64, Height: 48})
	if err == nil || !strings.Contains(err.Error(), "viewport asked for") {
		t.Fatalf("a wrong-size screenshot was accepted: %v", err)
	}
	run.assertNothingRemains(t, run.pids(t))
}

func TestCaptureReportsANavigationFailure(t *testing.T) {
	skipWithoutFd3(t)
	run := newFakeRun(t, "cdp", "navigate")
	_, err := captureWithFake(t, run, CaptureRequest{URL: "http://127.0.0.1:1/", Width: 64, Height: 48})
	if err == nil || !strings.Contains(err.Error(), "ERR_CONNECTION_REFUSED") {
		t.Fatalf("a failed navigation produced a capture: %v", err)
	}
	run.assertNothingRemains(t, run.pids(t))
}

func TestCaptureOfABrowserThatDiesReportsAGapNotAScreenshot(t *testing.T) {
	skipWithoutFd3(t)
	run := newFakeRun(t, "orphan", "")
	_, err := captureWithFake(t, run, CaptureRequest{URL: "http://127.0.0.1:1/", Width: 64, Height: 48})
	if err == nil {
		t.Fatal("a capture came back from a browser that exited")
	}
	run.assertNothingRemains(t, run.pids(t))
}

func TestParseViewport(t *testing.T) {
	for text, want := range map[string][2]int{"1440x900": {1440, 900}, " 800X600 ": {800, 600}, "1x1": {1, 1}} {
		w, h, err := ParseViewport(text)
		if err != nil || w != want[0] || h != want[1] {
			t.Errorf("%q: %d %d %v", text, w, h, err)
		}
	}
	for _, text := range []string{"", "1440", "0x900", "1440x0", "axb", "9000x100", "8192x8192", "-1x5", "1440x900x2"} {
		if _, _, err := ParseViewport(text); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}

func TestNormalizeTarget(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "index.html")
	if err := os.WriteFile(page, []byte("<p>x</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"http://127.0.0.1:8080/a?b=1", "https://example.com/"} {
		got, err := NormalizeTarget(target)
		if err != nil || got != target {
			t.Errorf("%s: %q %v", target, got, err)
		}
	}
	got, err := NormalizeTarget(page)
	if err != nil || !strings.HasPrefix(got, "file:///") || !strings.HasSuffix(got, "/index.html") {
		t.Errorf("file path: %q %v", got, err)
	}
	for _, target := range []string{"", "  ", "javascript:alert(1)", "chrome://settings", "data:text/html,x", "localhost:3000", "ftp://example.com/x", "http://", filepath.Join(dir, "missing.html"), dir} {
		if got, err := NormalizeTarget(target); err == nil {
			t.Errorf("%q was accepted as %q", target, got)
		}
	}
}
