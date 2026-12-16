package hooks

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLiveSkillCommandClassification(t *testing.T) {
	if !liveIsCommit([]string{"git", "commit", "-m", "x"}) {
		t.Fatal("commit command not recognized")
	}
	if liveIsCommit([]string{"git", "push"}) {
		t.Fatal("push treated as commit")
	}
	if !liveIsCheckCommand([]string{"cargo", "test"}) || !liveIsCheckCommand([]string{"pnpm", "build"}) {
		t.Fatal("check command not recognized")
	}
}

func TestLiveNamedSkillUsesCatalogAndNegation(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "skills", "audit"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "skills", "audit", "SKILL.md"), []byte("---\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEGION_PLUGIN_ROOT", root)
	got := liveNamed("please use audit skill", "claude")
	if len(got) != 1 || got[0] != "legion:audit" {
		t.Fatalf("named skills = %#v", got)
	}
	if got = liveNamed("do not use audit skill", "claude"); len(got) != 0 {
		t.Fatalf("negated skills = %#v", got)
	}
}
