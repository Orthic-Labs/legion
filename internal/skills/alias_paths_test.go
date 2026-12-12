package skills

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func aliasLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func aliasPathFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "stubs", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"adapters/plugin/library.lock.json", "stubs/x/SKILL.md"} {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestReadAliasFileRegular(t *testing.T) {
	root := aliasPathFixture(t)
	for _, rel := range []string{"adapters/plugin/library.lock.json", "stubs/x/SKILL.md"} {
		got, err := readAliasFile(root, rel)
		if err != nil || string(got) != "data" {
			t.Fatalf("%s: %q %v", rel, got, err)
		}
	}
}

func TestReadAliasFileMissingKeepsNotExist(t *testing.T) {
	root := aliasPathFixture(t)
	for _, rel := range []string{"stubs/x/none.md", "stubs/none/SKILL.md", "none.json"} {
		if _, err := readAliasFile(root, rel); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: want ErrNotExist, got %v", rel, err)
		}
	}
	if _, err := readAliasFile(filepath.Join(root, "absent"), "a.json"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing root: %v", err)
	}
}

func TestReadAliasFileRejectsUnsafeRel(t *testing.T) {
	root := aliasPathFixture(t)
	for _, rel := range []string{"", "../x", "a/../b", "/abs", "a//b", `a\b`, "./a", "c:/x"} {
		if _, err := readAliasFile(root, rel); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%q: want refusal, got %v", rel, err)
		}
	}
}

func TestReadAliasFileRejectsLinks(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "SKILL.md"), []byte("out"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("lock leaf link", func(t *testing.T) {
		root := aliasPathFixture(t)
		lock := filepath.Join(root, "adapters", "plugin", "library.lock.json")
		os.Remove(lock)
		aliasLink(t, filepath.Join(outside, "SKILL.md"), lock)
		assertAliasRefused(t, root, "adapters/plugin/library.lock.json")
	})
	t.Run("lock ancestor link", func(t *testing.T) {
		root := aliasPathFixture(t)
		plugin := filepath.Join(root, "adapters", "plugin")
		if err := os.RemoveAll(plugin); err != nil {
			t.Fatal(err)
		}
		aliasLink(t, outside, plugin)
		assertAliasRefused(t, root, "adapters/plugin/library.lock.json")
	})
	t.Run("stub ancestor link", func(t *testing.T) {
		root := aliasPathFixture(t)
		stub := filepath.Join(root, "stubs", "x")
		if err := os.RemoveAll(stub); err != nil {
			t.Fatal(err)
		}
		aliasLink(t, outside, stub)
		assertAliasRefused(t, root, "stubs/x/SKILL.md")
	})
	t.Run("stub leaf link", func(t *testing.T) {
		root := aliasPathFixture(t)
		leaf := filepath.Join(root, "stubs", "x", "SKILL.md")
		os.Remove(leaf)
		aliasLink(t, filepath.Join(outside, "SKILL.md"), leaf)
		assertAliasRefused(t, root, "stubs/x/SKILL.md")
	})
	t.Run("dangling leaf link", func(t *testing.T) {
		root := aliasPathFixture(t)
		leaf := filepath.Join(root, "stubs", "x", "SKILL.md")
		os.Remove(leaf)
		aliasLink(t, filepath.Join(outside, "missing"), leaf)
		assertAliasRefused(t, root, "stubs/x/SKILL.md")
	})
	t.Run("dangling ancestor link", func(t *testing.T) {
		root := aliasPathFixture(t)
		stub := filepath.Join(root, "stubs", "x")
		if err := os.RemoveAll(stub); err != nil {
			t.Fatal(err)
		}
		aliasLink(t, filepath.Join(outside, "missing"), stub)
		assertAliasRefused(t, root, "stubs/x/SKILL.md")
	})
	t.Run("root link", func(t *testing.T) {
		real := aliasPathFixture(t)
		link := filepath.Join(t.TempDir(), "root")
		aliasLink(t, real, link)
		assertAliasRefused(t, link, "stubs/x/SKILL.md")
	})
}

func assertAliasRefused(t *testing.T, root, rel string) {
	t.Helper()
	got, err := readAliasFile(root, rel)
	if err == nil {
		t.Fatalf("%s read through link: %q", rel, got)
	}
	if errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s: link refusal reported as missing: %v", rel, err)
	}
}
