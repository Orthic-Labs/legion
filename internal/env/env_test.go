package env

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvironmentResolutionAndSecrets(t *testing.T) {
	e := NewFor(false, map[string]string{
		"HOME": "/home/one", "USERPROFILE": "/home/two", "TOKEN": "hunter2",
		"LEGION_STATE_ROOT": "/state", "CODEX_THREAD_ID": "thread-1", "CLAUDE_SESSION_ID": "later",
		"GITHUB_ACTIONS": "true", "GITHUB_RUN_ID": "42",
	})
	if h, _ := e.Home(); h != "/home/one" {
		t.Fatalf("home=%q", h)
	}
	if got, _ := e.SessionID(); got != "thread-1" {
		t.Fatalf("session=%q", got)
	}
	if got, _ := e.StateRoot(); got != "/state" {
		t.Fatalf("state=%q", got)
	}
	if !e.CI().IsGithubActions() || e.CI().GithubRunID != "42" {
		t.Fatalf("ci=%+v", e.CI())
	}
	secret, ok := e.Secret("TOKEN")
	if !ok || secret.Expose() != "hunter2" {
		t.Fatal("secret unavailable")
	}
	for _, rendered := range []string{fmt.Sprintf("%v", secret), fmt.Sprintf("%#v", secret), fmt.Sprintf("%v", e), fmt.Sprintf("%#v", e)} {
		if strings.Contains(rendered, "hunter2") {
			t.Fatalf("secret leaked in %q", rendered)
		}
	}
}

func TestWindowsNamesAndExistingHome(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	rel := filepath.Join(".legion", "state")
	if err := os.MkdirAll(filepath.Join(second, ".legion"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(second, rel), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := NewFor(true, map[string]string{"home": first, "USERPROFILE": second, "Path": "p"})
	if got, _ := e.Path(); got != "p" {
		t.Fatalf("path=%q", got)
	}
	dirs := e.HomeDirs()
	if len(dirs) != 2 || dirs[0] != second || dirs[1] != first {
		t.Fatalf("home dirs=%v", dirs)
	}
	if got, _ := e.ExistingInHome(rel); got != filepath.Join(second, rel) {
		t.Fatalf("existing=%q", got)
	}
}
