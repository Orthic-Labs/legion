package devcli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLibrarySkillIDsReadsCanonicalManifest(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "manifest.json")
	if err := os.WriteFile(p, []byte(`{"skills":[{"id":"writing"},{"id":"audit"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := librarySkillIDs(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "audit" || got[1] != "writing" {
		t.Fatalf("manifest ids = %#v", got)
	}
}

func TestCheckLocalCommandsRejectsLegacyOrLibrarySkills(t *testing.T) {
	if err := checkLocalCommands([]string{"alchemist", "council", "debugger", "delivery", "dispatch", "gotchas", "oracle", "tasklist", "wake", "watchdog"}); err != nil {
		t.Fatal(err)
	}
	if err := checkLocalCommands([]string{"audit"}); err == nil {
		t.Fatal("expected non-command skill to be rejected")
	}
}
