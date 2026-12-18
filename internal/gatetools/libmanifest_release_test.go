package gatetools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReleaseVersionReadsAPreReleaseFromVersionJSON(t *testing.T) {
	for version, want := range map[string]string{
		"1.0.6":      "1.0.6",
		"1.0.6-rc.1": "1.0.6-rc.1",
		"1.0.6-rc":   "1.0.6-rc",
		"1.0.6+b.5":  libDefaultVersion,
		"1.0":        libDefaultVersion,
		"1.0.6-":     libDefaultVersion,
	} {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "release"), 0o755); err != nil {
			t.Fatal(err)
		}
		body := `{"schemaVersion":1,"kind":"legion-release-version","version":"` + version + `"}`
		if err := os.WriteFile(filepath.Join(root, "release", "version.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := LibFlavorTools.ReleaseVersion(root); got != want {
			t.Errorf("version %q read as %q, want %q", version, got, want)
		}
	}
}
