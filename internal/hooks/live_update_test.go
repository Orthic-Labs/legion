package hooks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/updatecheck"
)

func liveUpdateInstall(t *testing.T) (string, *[]string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "Legion")
	identity := filepath.Join(root, "current", "share", "legion", "release.json")
	if err := os.MkdirAll(filepath.Dir(identity), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(identity, []byte(`{"releaseVersion":"1.0.1","sourceRevision":"a"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LEGION_UPDATE_CHECK", "")
	started := &[]string{}
	keepExe, keepStart, keepNow := liveUpdateExecutable, liveUpdateStart, liveUpdateNow
	t.Cleanup(func() { liveUpdateExecutable, liveUpdateStart, liveUpdateNow = keepExe, keepStart, keepNow })
	liveUpdateExecutable = func() (string, error) { return filepath.Join(root, "current", "bin", "lg-hook"), nil }
	liveUpdateStart = func(at string) error { *started = append(*started, at); return nil }
	liveUpdateNow = func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) }
	return root, started
}

func TestSessionStartBeginsTheDailyCheckAndNeverReadsTheNetwork(t *testing.T) {
	root, started := liveUpdateInstall(t)
	if line := liveUpdateLine(); line != "" {
		t.Fatalf("nothing is recorded yet: %q", line)
	}
	if len(*started) != 1 || (*started)[0] != root {
		t.Fatalf("the first session start begins one check: %v", *started)
	}
	liveUpdateLine()
	liveUpdateLine()
	if len(*started) != 1 {
		t.Fatalf("a check was begun %d times inside a day", len(*started))
	}
	if err := updatecheck.Write(root, updatecheck.Check{CheckedAt: "2026-12-15T11:00:00Z", Available: updatecheck.Identity{Version: "1.0.2", Revision: "b"}}); err != nil {
		t.Fatal(err)
	}
	result, err := liveSessionStartCfg(context.Background(), liveSessionStores{}, Envelope{Host: HostClaude, Cwd: t.TempDir()}, DefaultHookConfig())
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(result.Context, "legion update: release 1.0.2 is available (installed: 1.0.1)"); n != 1 {
		t.Fatalf("the session start carries the line %d times:\n%s", n, result.Context)
	}
	liveUpdateNow = func() time.Time { return time.Date(2026, 12, 16, 13, 0, 0, 0, time.UTC) }
	liveUpdateLine()
	if len(*started) != 2 {
		t.Fatalf("a day later the check is begun again: %d", len(*started))
	}
}

func TestSessionStartBeginsNoCheckWhenItIsOffOrNotInstalled(t *testing.T) {
	root, started := liveUpdateInstall(t)
	t.Setenv("LEGION_UPDATE_CHECK", "0")
	if err := updatecheck.Write(root, updatecheck.Check{CheckedAt: "2026-12-01T00:00:00Z", Available: updatecheck.Identity{Version: "1.0.2", Revision: "b"}}); err != nil {
		t.Fatal(err)
	}
	if line := liveUpdateLine(); !strings.Contains(line, "release 1.0.2 is available") {
		t.Fatalf("a recorded check is still shown with the check off: %q", line)
	}
	if len(*started) != 0 {
		t.Fatalf("LEGION_UPDATE_CHECK=0 began a check: %v", *started)
	}
	t.Setenv("LEGION_UPDATE_CHECK", "")
	home, _ := os.UserHomeDir()
	if err := os.MkdirAll(filepath.Join(home, ".legion"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".legion", "config.json"), []byte(`{"update":{"check":false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	liveUpdateLine()
	if len(*started) != 0 {
		t.Fatalf("update.check false began a check: %v", *started)
	}
	if err := os.Remove(filepath.Join(home, ".legion", "config.json")); err != nil {
		t.Fatal(err)
	}
	liveUpdateExecutable = func() (string, error) { return filepath.Join(t.TempDir(), "bin", "lg-hook"), nil }
	if line := liveUpdateLine(); line != "" || len(*started) != 0 {
		t.Fatalf("a hook program outside an installation: %q %v", line, *started)
	}
}
