package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifestRootRejectsDuplicateKeys(t *testing.T) {
	if _, err := manifestRoot([]byte(`{"schema":"legion-python-frozen-inputs/1","originalRoot":"x","originalRoot":"y","files":{}}`)); err == nil {
		t.Fatal("duplicate manifest key accepted")
	}
}

func TestManifestRootReadsAuthenticatedRoot(t *testing.T) {
	root, err := manifestRoot([]byte(`{"schema":"legion-python-frozen-inputs/1","originalRoot":"D:/source","files":{}}`))
	if err != nil || root != "D:/source" {
		t.Fatalf("root=%q err=%v", root, err)
	}
}

func TestRootMismatchFailsBeforeEvidenceOutput(t *testing.T) {
	manifest := filepath.Join(t.TempDir(), "manifest.json")
	if err := writeTestFile(manifest, []byte(`{"schema":"legion-python-frozen-inputs/1","originalRoot":"D:/authenticated","files":{}}`)); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := run([]string{"--inventory", manifest, "--inventory-digest", "sha256:" + zeros64(), "--manifest", manifest, "--manifest-digest", "sha256:" + zeros64(), "--original-source", "D:/other", "--stage-root", "D:/stage", "--tool", "ruff", "--exit-code", "0", "--stdout", manifest}, &out, &errOut)
	if code != exitInvalid || out.Len() != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
}

func writeTestFile(path string, data []byte) error { return os.WriteFile(path, data, 0600) }
func zeros64() string                              { return strings.Repeat("0", 64) }
