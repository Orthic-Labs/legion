package legioncli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupMovesOnlyLegionsOldPiCopies(t *testing.T) {
	home, current, rec := useFakeHostEnv(t, "pi")
	rec.effect = piRegisters(t, home, current)
	pi := filepath.Join(home, ".pi", "agent", "skills")
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	skill := func(name, body string) string {
		return "---\nname: " + name + "\ndescription: \"d\"\nmetadata:\n  legion:\n    domain: engineering\n    tier: domain\n---\n\n" + body + "\n"
	}
	write(filepath.Join(current, "plugin", "skills", "plan", "SKILL.md"), skill("plan", "# Plan now"))
	write(filepath.Join(current, "plugin", "skills", "build", "SKILL.md"), skill("build", "# Build now"))
	write(filepath.Join(pi, "legion-plan", "SKILL.md"), skill("legion-plan", "# Plan once, then `lg-verify`"))
	write(filepath.Join(pi, "legion-gone", "SKILL.md"), skill("legion-gone", "# A skill Legion no longer ships"))
	write(filepath.Join(pi, "legion-build", "SKILL.md"), skill("legion-build", "# Build now"))
	write(filepath.Join(pi, "legion-mine", "SKILL.md"), "---\nname: legion-mine\ndescription: \"my notes on lg-verify\"\n---\n\nRun lg-verify.\n")
	write(filepath.Join(pi, "legion-plan-b", "SKILL.md"), skill("something-else", "# Mine"))
	write(filepath.Join(pi, "notes", "SKILL.md"), skill("notes", "# lg-risk"))

	names := func() string {
		entries, err := os.ReadDir(pi)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return strings.Join(out, " ")
	}
	before := names()
	if _, code, diag := runSetupJSON(t, "install", "--client", "pi", "--home", home, "--current", current); code != 0 || names() != before {
		t.Fatalf("a preview changed the folder: code=%d diag=%s now %s", code, diag, names())
	}
	if _, code, diag := runSetupJSON(t, "install", "--client", "pi", "--home", home, "--current", current, "--confirm"); code != 0 {
		t.Fatalf("code=%d diag=%s", code, diag)
	}
	if got := names(); got != "legion-build legion-mine legion-plan-b notes" {
		t.Errorf("left in Pi's folder: %s", got)
	}
	kept, err := filepath.Glob(filepath.Join(home, ".legion", "replaced", "pi-skills-*", "*", "SKILL.md"))
	if err != nil || len(kept) != 2 {
		t.Errorf("kept copies: %v, %v", kept, err)
	}
}
