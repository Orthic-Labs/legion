package council

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordDirCreatesTheFolderUnderTheLegionHome(t *testing.T) {
	home := t.TempDir()
	deps := Deps{PluginRoot: repoRoot(t), Home: home}
	got := runCLI(t, deps, "record-dir", "--mode", "DEBATE", "--id", "rate-limits-2026")
	want := filepath.Join(home, ".legion", "council", "debates", "rate-limits-2026")
	if got.code != 0 || strings.TrimSpace(got.out) != want {
		t.Fatalf("record-dir: %s", got.golden())
	}
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Fatalf("the folder was not created: %v", err)
	}
	if again := runCLI(t, deps, "record-dir", "--mode", "DEBATE", "--id", "rate-limits-2026"); again.code != 0 || again.out != got.out {
		t.Fatalf("a second call is not the same folder: %s", again.golden())
	}
	ideas := runCLI(t, deps, "record-dir", "--mode", "IDEATE", "--id", "pricing-ideas")
	if want := filepath.Join(home, ".legion", "council", "ideas", "pricing-ideas"); ideas.code != 0 || strings.TrimSpace(ideas.out) != want {
		t.Fatalf("ideas folder: %s", ideas.golden())
	}
}

func TestRecordDirRejectsUnsafeIDsAndModes(t *testing.T) {
	home := t.TempDir()
	deps := Deps{PluginRoot: repoRoot(t), Home: home}
	for _, id := range []string{"", "../escape", "a/b", `a\b`, "Upper", "a..b", ".hidden", "trailing-", "a_b", strings.Repeat("a", 65)} {
		got := runCLI(t, deps, "record-dir", "--mode", "DEBATE", "--id", id)
		if got.code != 2 || got.out != "" {
			t.Errorf("id %q was accepted: %s", id, got.golden())
		}
	}
	if bad := runCLI(t, deps, "record-dir", "--mode", "DECISION_CHALLENGE", "--id", "x"); bad.code != 2 {
		t.Errorf("a mode other than DEBATE or IDEATE was accepted: %s", bad.golden())
	}
	if _, err := os.Stat(filepath.Join(home, ".legion", "council", "escape")); err == nil {
		t.Fatal("an id escaped the council folder")
	}
}
