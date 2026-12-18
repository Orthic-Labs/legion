package council

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const adaQuote = "The engine might compose elaborate pieces of music of any degree of complexity."

func builtinRelease(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	council := filepath.Join(root, "skills", "council")
	brains := filepath.Join(council, "brains")
	writeFile(t, filepath.Join(brains, "roster.json"), `{"seats": [{"slug": "ada-lovelace", "name": "Ada Lovelace", "pillar": "Engines", "question": "Can the engine do it?", "dimension": "Generality"}]}`)
	writeFile(t, filepath.Join(brains, "boards.json"), `{"engines": {"red-team": "ada-lovelace"}}`)
	for _, name := range brainFiles {
		writeFile(t, filepath.Join(brains, "ada-lovelace", name), "# "+name+"\n")
	}
	writeFile(t, filepath.Join(brains, "ada-lovelace", "_hot.md"), "# Hot\n1. \""+adaQuote+"\" (S001)\n## Where this lens misfires\nWhen the machine is not general.\n")
	writeFile(t, filepath.Join(brains, "ada-lovelace", "sources.md"), "# Sources\n\n| id | title |\n|---|---|\n| S001 | Notes |\n")
	stance, err := os.ReadFile(filepath.Join(repoRoot(t), "skills", "council", "references", "stances", "red-team.md"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(council, "references", "stances", "red-team.md"), string(stance))
	return root
}

func digestTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		sum := sha256.Sum256(data)
		out[path] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func readOnly(t *testing.T, root string) {
	t.Helper()
	var dirs []string
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() {
			dirs = append(dirs, path)
		}
		return nil
	})
	for _, dir := range dirs {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, dir := range dirs {
			_ = os.Chmod(dir, 0o755)
		}
	})
}

func userBrains(home string) string {
	return filepath.Join(home, ".legion", "council", "brains")
}

func writeUserBrain(t *testing.T, home, slug, quote string) {
	t.Helper()
	dir := filepath.Join(userBrains(home), slug)
	for _, name := range brainFiles {
		writeFile(t, filepath.Join(dir, name), "# "+name+"\n")
	}
	writeFile(t, filepath.Join(dir, "_hot.md"), "# Hot\n1. \""+quote+"\" (S001)\n## Where this lens misfires\nWhen it is not compiled.\n")
	writeFile(t, filepath.Join(dir, "sources.md"), "# Sources\n\n| id | title |\n|---|---|\n| S001 | Notes |\n")
}

func addGrace(t *testing.T, deps Deps, extra ...string) run {
	t.Helper()
	args := []string{"brain-add", "--slug", "grace-hopper", "--name", "Grace Hopper", "--pillar", "Languages", "--question", "Can a person read it?", "--dimension", "Readability"}
	return runCLI(t, deps, append(args, extra...)...)
}

const graceQuote = "It is easier to ask for forgiveness than it is to get permission."

func TestUserBrainsLiveBesideAnImmutableRelease(t *testing.T) {
	root, home := builtinRelease(t), t.TempDir()
	before := digestTree(t, root)
	readOnly(t, root)
	deps := Deps{PluginRoot: root, Home: home}

	if missing := addGrace(t, deps); missing.code != 2 || !strings.Contains(missing.err, filepath.Join(userBrains(home), "grace-hopper", "_hot.md")) {
		t.Fatalf("brain-add must say where the brain's files belong: %s", missing.golden())
	}
	writeUserBrain(t, home, "grace-hopper", graceQuote)
	if added := addGrace(t, deps, "--board", "mine", "--stance", "minimize"); added.code != 0 {
		t.Fatalf("brain-add on a read-only release: %s", added.golden())
	}
	if _, err := os.Stat(filepath.Join(userBrains(home), "roster.json")); err != nil {
		t.Errorf("the roster entry belongs in the user's brains folder: %v", err)
	}

	list := runCLI(t, deps, "board", "--list")
	if !strings.Contains(list.out, `"brain": "ada-lovelace"`) || !strings.Contains(list.out, `"brain": "grace-hopper"`) {
		t.Errorf("listing must show the built-in and the user's brain: %s", list.golden())
	}
	d := &deps
	boards, err := d.readBoards()
	if err != nil || boards["engines"]["red-team"] != "ada-lovelace" || boards["mine"]["minimize"] != "grace-hopper" {
		t.Errorf("boards must overlay the user's board on the built-in ones: %v %v", boards, err)
	}
	for _, brain := range []string{"ada-lovelace", "grace-hopper"} {
		td := testdata(t)
		if got := runCLI(t, deps, "seat-payload", "--instructions", td+"instructions.txt", "--packet", td+"packet.txt", "--stance", "red-team", "--brain", brain); got.code != 0 || !strings.Contains(got.out, "PRACTITIONER SEAT: ") {
			t.Errorf("seating %s: %s", brain, got.golden())
		}
	}
	reply := filepath.Join(t.TempDir(), "reply.md")
	writeFile(t, reply, "Mine: \""+graceQuote+"\" (S001)\n")
	if got := runCLI(t, deps, "check-quotes", "--brain", "grace-hopper", reply); got.code != 0 {
		t.Errorf("a user brain's own quote must check: %s", got.golden())
	}
	if got := runCLI(t, deps, "check-quotes", "--brain", "ada-lovelace", reply); got.code != 1 || !strings.Contains(got.out, "not ada-lovelace's") {
		t.Errorf("a user brain's quote is not a built-in's: %s", got.golden())
	}

	if again := addGrace(t, deps, "--board", "mine", "--stance", "red-team"); again.code != 0 {
		t.Errorf("a user brain can be updated: %s", again.golden())
	}
	if got := runCLI(t, deps, "board", "--list"); strings.Count(got.out, `"brain": "grace-hopper"`) != 1 {
		t.Errorf("updating must not repeat the practitioner: %s", got.golden())
	}

	swapped := Deps{PluginRoot: builtinRelease(t), Home: home}
	if got := runCLI(t, swapped, "board", "--list"); !strings.Contains(got.out, `"brain": "grace-hopper"`) {
		t.Errorf("user brains must survive a release swap: %s", got.golden())
	}

	after := digestTree(t, root)
	if len(after) != len(before) {
		t.Errorf("the release gained or lost files: %d before, %d after", len(before), len(after))
	}
	for path, sum := range before {
		if after[path] != sum {
			t.Errorf("the built-in file %s changed", path)
		}
	}
}

func TestUserBrainsCannotShadowABuiltIn(t *testing.T) {
	root, home := builtinRelease(t), t.TempDir()
	deps := Deps{PluginRoot: root, Home: home}
	writeUserBrain(t, home, "ada-lovelace", "A different Ada says something else entirely here.")
	args := []string{"brain-add", "--slug", "ada-lovelace", "--name", "Impostor", "--pillar", "P", "--question", "Q?", "--dimension", "D"}
	if got := runCLI(t, deps, args...); got.code != 2 || !strings.Contains(got.err, "built-in practitioner") {
		t.Errorf("a built-in slug must be refused: %s", got.golden())
	}
	if _, err := os.Stat(filepath.Join(userBrains(home), "roster.json")); err == nil {
		t.Error("a refused brain-add must write nothing")
	}
	writeFile(t, filepath.Join(userBrains(home), "roster.json"), `{"seats": [{"slug": "ada-lovelace", "name": "Impostor", "pillar": "P", "question": "Q?", "dimension": "D"}]}`)
	got := runCLI(t, deps, "board", "--list")
	if strings.Contains(got.out, "Impostor") || strings.Count(got.out, `"brain": "ada-lovelace"`) != 1 || !strings.Contains(got.out, "Ada Lovelace") {
		t.Errorf("a user roster entry with a built-in slug must be ignored: %s", got.golden())
	}
	reply := filepath.Join(t.TempDir(), "reply.md")
	writeFile(t, reply, "\""+adaQuote+"\" (S001)\n")
	if got := runCLI(t, deps, "check-quotes", "--brain", "ada-lovelace", reply); got.code != 0 {
		t.Errorf("the built-in brain's quotes still check under its slug: %s", got.golden())
	}
}

func TestBrainAddRefusesSlugsThatEscapeTheBrainsFolder(t *testing.T) {
	deps := Deps{PluginRoot: builtinRelease(t), Home: t.TempDir()}
	for _, slug := range []string{"../evil", "a/b", "Upper", "-lead", ""} {
		args := []string{"brain-add", "--slug", slug, "--name", "N", "--pillar", "P", "--question", "Q?", "--dimension", "D"}
		if got := runCLI(t, deps, args...); got.code != 2 {
			t.Errorf("slug %q must be refused: %s", slug, got.golden())
		}
	}
	writeFile(t, filepath.Join(userBrains(deps.Home), "roster.json"), `{"seats": [{"slug": "../evil", "name": "N"}]}`)
	if got := runCLI(t, deps, "board", "--list"); got.code != 2 || !strings.Contains(got.err, "lowercase letters, digits and hyphens") {
		t.Errorf("a user roster with an unsafe slug must be refused: %s", got.golden())
	}
}
