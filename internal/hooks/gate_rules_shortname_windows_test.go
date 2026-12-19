//go:build windows

package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// A cd to the checkout by its 8.3 short name (C:/Users/RUNNER~1/...) before a
// named add still scans only the named path.
func TestSecretScanFollowsACdByTheCheckoutsShortName(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "secret-scan-long-checkout-name")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	hgGitIn(t, repo, "init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hgGitIn(t, repo, "add", "a.txt")
	hgGitIn(t, repo, "commit", "-q", "-m", "init")
	long, err := syscall.UTF16PtrFromString(repo)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, 1024)
	n, err := syscall.GetShortPathName(long, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 {
		t.Skipf("no short name: %v", err)
	}
	short := syscall.UTF16ToString(buf[:n])
	if !strings.Contains(short, "~") {
		t.Skipf("8.3 names are off on this volume: %s", short)
	}
	for name, body := range map[string]string{".gate.toml": "setup = []\n", "qa/fixture_test.txt": "aws=AKIA" + "ABCDEFGHIJKLMNOP\n"} {
		p := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scan := func(command string) bool {
		t.Helper()
		return hgGateRun(t, repo, command, nil).Code == "secret_scan"
	}
	if scan("cd '" + filepath.ToSlash(short) + `' && git add .gate.toml && git commit -m "gate"`) {
		t.Fatalf("cd %s (the checkout's short name) then a named add scans only the named path", short)
	}
	if !scan("cd '" + filepath.ToSlash(short) + `' && git add . && git commit -m "all"`) {
		t.Fatal("cd by the short name then git add . still scans the file that holds the key")
	}
}
