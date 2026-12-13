package host

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestProjectionSourceAliasesAndDigest(t *testing.T) {
	root := t.TempDir()
	writeProjectionTestFile(t, root, "plugin.json", []byte("plugin"))
	writeProjectionTestFile(t, root, "mcp.json", []byte("mcp"))
	writeProjectionTestFile(t, root, "skills/demo/SKILL.md", []byte("skill"))
	files, digest, err := ProjectionSource(root, "claude-code")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]byte{
		"plugin.json":                []byte("plugin"),
		".claude-plugin/plugin.json": []byte("plugin"),
		"mcp.json":                   []byte("mcp"),
		".mcp.json":                  []byte("mcp"),
		"skills/demo/SKILL.md":       []byte("skill"),
	}
	if !reflect.DeepEqual(files, want) || digest == "" {
		t.Fatalf("projection = %#v, digest = %q", files, digest)
	}
	if got := ProjectionMissingSurfaces("claude-code", files); len(got) != 0 {
		t.Fatalf("missing surfaces = %#v", got)
	}
}

func TestProjectionSourceDevinPrefixesSubtrees(t *testing.T) {
	root := t.TempDir()
	writeProjectionTestFile(t, root, "skills/demo/SKILL.md", []byte("skill"))
	writeProjectionTestFile(t, root, "agents/reviewer.md", []byte("agent"))
	files, _, err := ProjectionSource(root, "devin")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files["skills/demo/SKILL.md"]; !ok {
		t.Fatalf("missing prefixed skill: %#v", files)
	}
	if got := ProjectionMissingSurfaces("devin", files); len(got) != 0 {
		t.Fatalf("missing surfaces = %#v", got)
	}
}

func TestProjectionSourceRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "outside")
	writeProjectionTestFile(t, root, "outside", []byte("x"))
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, _, err := ProjectionSource(root, "cursor"); err == nil {
		t.Fatal("expected symlink rejection")
	}
}

func writeProjectionTestFile(t *testing.T, root, relative string, bytes []byte) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes, 0600); err != nil {
		t.Fatal(err)
	}
}
