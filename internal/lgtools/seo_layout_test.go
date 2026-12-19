package lgtools

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func seoWriteUpstream(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "UPSTREAM"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func seoRun(t *testing.T, root string) (int, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	var out, errOut bytes.Buffer
	code := RunSEO(root, nil, strings.NewReader(""), &out, &errOut)
	return code, errOut.String()
}

// The UPSTREAM record is found in the layout the program runs from. A record
// that is found but names no entry stops at the entry check, which is how these
// tests tell it was read.
func TestSEOFindsUpstreamInEachLayout(t *testing.T) {
	record := "repository: x/SEO\npin: abc1234\nentry: unrecorded (set at install)\n"
	for name, rel := range map[string]string{
		"installed assets": "share/legion/assets/skills/seo",
		"installed plugin": "plugin/skills/seo",
		"checkout":         "skill-library/library/marketing/seo",
	} {
		root := t.TempDir()
		seoWriteUpstream(t, filepath.Join(root, filepath.FromSlash(rel)), record)
		code, stderr := seoRun(t, root)
		if code != 2 || !strings.HasPrefix(stderr, "legion seo: upstream entry is not recorded; follow ") || !strings.Contains(stderr, filepath.Join(filepath.FromSlash(rel), "references", "setup.md")) {
			t.Errorf("%s: code %d, stderr %q: want the entry check, naming the setup guide of the skill found", name, code, stderr)
		}
	}
}

func TestSEOPrefersTheInstalledRecordOverACheckoutOne(t *testing.T) {
	root := t.TempDir()
	seoWriteUpstream(t, filepath.Join(root, "share", "legion", "assets", "skills", "seo"), "pin: abc1234\nentry: unrecorded\n")
	seoWriteUpstream(t, filepath.Join(root, "skill-library", "library", "marketing", "seo"), "repository: x\n")
	code, stderr := seoRun(t, root)
	if code != 2 || !strings.Contains(stderr, "entry is not recorded") {
		t.Fatalf("the installed record names a pin and the checkout one does not: code %d, stderr %q", code, stderr)
	}
}

func TestSEOWithNoRecordNamesWhereItLookedAndTheRealRemedy(t *testing.T) {
	root := t.TempDir()
	// The place the program looked before: library/ directly under root.
	seoWriteUpstream(t, filepath.Join(root, "library", "marketing", "seo"), "pin: abc1234\n")
	code, stderr := seoRun(t, root)
	if code != 2 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if !strings.HasPrefix(stderr, "legion seo: ") || strings.Contains(stderr, "lg-seo") {
		t.Errorf("the prefix is legion seo: %q", stderr)
	}
	if strings.Contains(stderr, "legion install library") {
		t.Errorf("legion install library is rejected and must not be the remedy: %q", stderr)
	}
	for _, want := range []string{
		filepath.Join("share", "legion", "assets", "skills", "seo", "UPSTREAM"),
		filepath.Join("skill-library", "library", "marketing", "seo", "UPSTREAM"),
		"legion update",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q: %q", want, stderr)
		}
	}
}
