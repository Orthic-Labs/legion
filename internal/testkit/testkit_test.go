package testkit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestARepoIsBuiltOnceReusedAndPutBack(t *testing.T) {
	builds := 0
	build := func(dir string) {
		builds++
		if err := os.MkdirAll(filepath.Join(dir, "refs", "empty"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one"), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	var first string
	t.Run("a test changes it", func(t *testing.T) {
		first = Repo(t, "x", build)
		if second := Repo(t, "x", build); second == first {
			t.Fatal("a test that asks twice got one folder")
		}
		_ = os.RemoveAll(filepath.Join(first, "refs"))
		_ = os.Remove(filepath.Join(first, "a.txt"))
		if err := os.WriteFile(filepath.Join(first, "b.txt"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("the next test gets it put back", func(t *testing.T) {
		if got := Repo(t, "x", build); got != first {
			t.Fatalf("got a new folder %s, want %s", got, first)
		}
		raw, err := os.ReadFile(filepath.Join(first, "a.txt"))
		if err != nil || string(raw) != "one" {
			t.Fatalf("a.txt = %q %v", raw, err)
		}
		if _, err := os.Stat(filepath.Join(first, "refs", "empty")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(first, "b.txt")); err == nil {
			t.Fatal("a file of the last test is still there")
		}
	})
	if builds != 1 {
		t.Fatalf("built %d times", builds)
	}
}
