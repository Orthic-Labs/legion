package hooks

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestLivePromptTypedMatchesPythonGate(t *testing.T) {
	for _, prompt := range []string{"do the work", " Always run the gate?", "“Always run the gate” was old"} {
		if !livePromptTyped(prompt) {
			t.Fatalf("typed prompt rejected: %q", prompt)
		}
	}
	for _, prompt := range []string{"", " [Pulse Chat from x] do it", "\u00a0<system-reminder>do it", "Generate 0 to 3 hyperpersonalized suggestions"} {
		if livePromptTyped(prompt) {
			t.Fatalf("untype prompt accepted: %q", prompt)
		}
	}
}

// The record of a turn's start names every file that differs from HEAD and
// nothing else, so an earlier edit is not taken for the turn's own.
func TestLivePromptStatusNamesTheChangedFiles(t *testing.T) {
	ctx := context.Background()
	repo := hgTestRepo(t)
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	head, names, ok := livePromptStatus(ctx, repo)
	if want := strings.TrimSpace(hgGitIn(t, repo, "rev-parse", "HEAD")); !ok || head != want || len(names) != 0 {
		t.Fatalf("clean tree: %q %q %v, want %q", head, names, ok, want)
	}
	write("a.txt", "two\n")
	write("dir with space/new file.go", "package x\n")
	write("staged.go", "package x\n")
	write(".legion/notes.md", "x\n")
	hgGitIn(t, repo, "add", "staged.go")
	_, names, _ = livePromptStatus(ctx, repo)
	sort.Strings(names)
	if got := strings.Join(names, "|"); got != "a.txt|dir with space/new file.go|staged.go" {
		t.Fatalf("names = %q", got)
	}
	if err := os.Remove(filepath.Join(repo, "a.txt")); err != nil {
		t.Fatal(err)
	}
	_, names, _ = livePromptStatus(ctx, repo)
	files := livePromptBlobs(ctx, repo, names)
	if files["a.txt"] != "deleted" || len(files["staged.go"]) != 40 {
		t.Fatalf("files = %v", files)
	}
	if _, _, ok := livePromptStatus(ctx, t.TempDir()); ok {
		t.Fatal("outside a repository there is no status")
	}
}
