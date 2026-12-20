package audit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestScannerCopiesOnlyFrozenBytesAndRejectsDrift(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"src/main.go": "package main\n", ".audit/stale.out": "old", ".npmrc": "ignore-scripts=false", "unselected.py": "pass"})
	in := toolPlanInput{Paths: []string{"src/main.go", ".npmrc"}, digests: map[string]string{"src/main.go": bytesDigest([]byte("package main\n"))}}
	dst := t.TempDir()
	if err := copyScannerInputs(context.Background(), root, dst, in); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".audit/stale.out", ".npmrc", "unselected.py"} {
		if _, err := os.Lstat(filepath.Join(dst, name)); !os.IsNotExist(err) {
			t.Fatalf("unselected %s reached scanner", name)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dst, "src/main.go")); err != nil || string(b) != "package main\n" {
		t.Fatalf("staged file: %q %v", b, err)
	}
	writeTree(t, root, map[string]string{"src/main.go": "package changed\n"})
	if err := copyScannerInputs(context.Background(), root, t.TempDir(), in); err == nil {
		t.Fatal("accepted file changed after freeze")
	}
}

func TestScannerEnvironmentAndProbeExcludeProjectSettings(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX environment probe")
	}
	root := realPath(t, t.TempDir())
	external := t.TempDir()
	projectBin := filepath.Join(root, "bin")
	writeTree(t, root, map[string]string{"sample.ts": "export const n=1;", "bin/local": "project", "knip.config.ts": "throw new Error('project config')"})
	script := `#!/bin/sh
[ -z "$TEST_SCANNER_AMBIENT$NODE_OPTIONS" ] || exit 4
case "$PATH" in *"` + projectBin + `"*) exit 5;; esac
[ "$PWD" != "` + root + `" ] || exit 6
if [ "$1" = "--version" ]; then
 [ ! -e sample.ts ] || exit 7
 echo "scanner 1"
 exit 0
fi
[ -f sample.ts ] || exit 8
echo '[]'
`
	if err := os.WriteFile(filepath.Join(external, "gitleaks"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_SCANNER_AMBIENT", "should-not-cross")
	t.Setenv("NODE_OPTIONS", "--project-option")
	res := runTable(t, root, strings.Join([]string{projectBin, ".", external}, ":"), only("legacy.security.secrets"))
	if o := res.Outcomes["legacy.security.secrets"]; len(o.Gaps) != 0 || len(res.Records) != 1 || res.Records[0].Version != "scanner 1" {
		t.Fatalf("%+v, %+v", o, res.Records)
	}
}

func TestNodeScansDisableDiscoveryAndOnlyUseDependencyInputs(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"web/package.json":   `{"name":"example","dependencies":{"test":"1.0.0"},"packageManager":"other","knip":"custom","scripts":{"prepare":"command"}}`,
		"web/pnpm-lock.yaml": "lockfileVersion: '9.0'", "web/.pnpmfile.cjs": "throw new Error('hook')", "web/.npmrc": "ignore-scripts=false",
	})
	dst := t.TempDir()
	if err := packageScannerDir(root, "web", dst); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dst)
	if err != nil || len(entries) != 2 {
		t.Fatalf("staged %v: %v", entries, err)
	}
	b, err := os.ReadFile(filepath.Join(dst, "package.json"))
	if err != nil || string(b) != `{"dependencies":{"test":"1.0.0"},"name":"example"}` {
		t.Fatalf("manifest: %s %v", b, err)
	}
	var flags map[string]bool
	if err := json.Unmarshal([]byte(scannerKnipConfig()), &flags); err != nil || len(flags) != 224 {
		t.Fatalf("Knip profile: %d %v", len(flags), err)
	}
	for _, key := range []string{"vite", "webpack", "astro", "jest"} {
		if v, ok := flags[key]; !ok || v {
			t.Errorf("enabled: %s", key)
		}
	}
}
