package legioncli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/browser"
)

func emptyPinManager(t *testing.T) (*browser.Manager, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "browser")
	pin := browser.Pin{SchemaVersion: 1, Product: "chrome-for-testing", Version: "1.2.3.4", Artifacts: map[string]browser.Artifact{
		browser.PlatformKey(): {URL: "https://storage.googleapis.com/chrome-for-testing-public/1.2.3.4/x/x.zip", Bytes: 5, Executable: "x/chrome"},
	}}
	return browser.NewManagerWith(root, pin, browser.PlatformKey()), root
}

func useVisualManager(t *testing.T, m *browser.Manager) {
	t.Helper()
	previous := newVisualManager
	newVisualManager = func() (*browser.Manager, error) { return m, nil }
	t.Cleanup(func() { newVisualManager = previous })
}

func TestVisualCaptureWithoutAPinnedHashIsAGapWithTheFetchCommand(t *testing.T) {
	manager, root := emptyPinManager(t)
	useVisualManager(t, manager)
	dir := t.TempDir()
	page := filepath.Join(dir, "index.html")
	if err := os.WriteFile(page, []byte("<p>x</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	shot := filepath.Join(dir, "shots", "a.png")
	var out, diag bytes.Buffer
	code := Run([]string{"audit", "visual", "capture", "--url", page, "--viewport", "800x600", "--out", shot}, &out, &diag)
	if code != 1 {
		t.Fatalf("exit %d, stdout %q stderr %q", code, out.String(), diag.String())
	}
	for _, want := range []string{"GAP visual-capture", "no SHA-256", "legion audit visual fetch"} {
		if !strings.Contains(diag.String(), want) {
			t.Errorf("stderr lacks %q: %s", want, diag.String())
		}
	}
	if _, err := os.Stat(shot); err == nil {
		t.Error("a PNG was written without a capture")
	}
	if _, err := os.Stat(root); err == nil {
		t.Error("Legion's browser folder was created for a refused pin")
	}
}

func TestVisualCaptureGapAsJSON(t *testing.T) {
	manager, _ := emptyPinManager(t)
	useVisualManager(t, manager)
	page := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(page, []byte("<p>x</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	code := Run([]string{"audit", "visual", "capture", "--json", "--url=" + page, "--out=" + filepath.Join(t.TempDir(), "a.png")}, &out, &diag)
	var got map[string]string
	if code != 1 || json.Unmarshal(out.Bytes(), &got) != nil || got["status"] != "GAP" || got["fetch"] != "legion audit visual fetch" || got["reason"] == "" {
		t.Fatalf("exit %d, stdout %q stderr %q", code, out.String(), diag.String())
	}
}

func TestVisualFetchWithoutAPinnedHashIsAGap(t *testing.T) {
	manager, root := emptyPinManager(t)
	useVisualManager(t, manager)
	var out, diag bytes.Buffer
	if code := Run([]string{"audit", "visual", "fetch"}, &out, &diag); code != 1 || !strings.Contains(diag.String(), "GAP visual-capture") {
		t.Fatalf("exit %d, stdout %q stderr %q", code, out.String(), diag.String())
	}
	if _, err := os.Stat(root); err == nil {
		t.Error("Legion's browser folder was created for a refused pin")
	}
}

func TestVisualCaptureUsageErrors(t *testing.T) {
	manager, _ := emptyPinManager(t)
	useVisualManager(t, manager)
	page := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(page, []byte("<p>x</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := [][]string{
		{"audit", "visual", "capture"},
		{"audit", "visual", "capture", "--url", page},
		{"audit", "visual", "capture", "--out", "a.png"},
		{"audit", "visual", "capture", "--url", page, "--out", "a.png", "--viewport", "wide"},
		{"audit", "visual", "capture", "--url", page, "--out", "a.png", "--viewport", "0x0"},
		{"audit", "visual", "capture", "--url", page, "--out", "a.png", "--timeout", "soon"},
		{"audit", "visual", "capture", "--url", page, "--out", "a.png", "--browser", "/usr/bin/google"},
		{"audit", "visual", "capture", "--url", page, "--url", page, "--out", "a.png"},
		{"audit", "visual", "capture", "--url", "javascript:alert(1)", "--out", "a.png"},
		{"audit", "visual", "capture", "--url", filepath.Join(filepath.Dir(page), "missing.html"), "--out", "a.png"},
		{"audit", "visual", "fetch", "--url", "https://example.com"},
	}
	for _, args := range cases {
		var out, diag bytes.Buffer
		if code := Run(args, &out, &diag); code != 2 {
			t.Errorf("%v: exit %d, stdout %q stderr %q", args, code, out.String(), diag.String())
		}
	}
}

func TestVisualHelpPrintsItsOwnUsage(t *testing.T) {
	for _, args := range [][]string{{"audit", "visual", "--help"}, {"audit", "visual", "help"}} {
		var out, diag bytes.Buffer
		if code := Run(args, &out, &diag); code != 0 || out.String() != visualUsage || diag.Len() != 0 {
			t.Fatalf("%v: exit %d, stdout %q stderr %q", args, code, out.String(), diag.String())
		}
	}
}

func TestVisualUsageNamesTheContainmentRules(t *testing.T) {
	for _, want := range []string{"--url", "--viewport", "--out", "GAP", "throwaway profile", "No installed browser"} {
		if !strings.Contains(visualUsage, want) {
			t.Errorf("usage omits %q", want)
		}
	}
	if strings.Contains(visualUsage, "--browser") || strings.Contains(visualUsage, "--chrome") {
		t.Error("usage offers a way to name another browser")
	}
}
