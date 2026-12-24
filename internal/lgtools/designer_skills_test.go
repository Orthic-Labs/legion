package lgtools

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// designerCallRE is a `legion designer <sub>` call written in a skill or
// contract, or a list of them (`legion designer a|b|c`). A placeholder such as
// <name> does not match.
var designerCallRE = regexp.MustCompile(`legion designer ([a-z][a-z0-9-]*(?:\|[a-z][a-z0-9-]*)*)`)

// Every `legion designer <sub>` the skill library names must be a subcommand
// the program dispatches, and its script must be in the designer tree that the
// release assembly copies (tools/designer, minus its test directories). A skill
// that tells the model to run a missing script fails this test.
func TestEveryDesignerCallInTheSkillLibraryHasAScript(t *testing.T) {
	library := filepath.Join("..", "..", "skill-library", "library")
	tree := filepath.Join("..", "..", "tools", "designer")
	calls := map[string][]string{}
	err := filepath.WalkDir(library, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if ext := filepath.Ext(path); ext != ".md" && ext != ".json" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range designerCallRE.FindAllStringSubmatch(string(raw), -1) {
			for _, sub := range strings.Split(m[1], "|") {
				calls[sub] = append(calls[sub], path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := calls["detect"]; !ok {
		t.Fatalf("no legion designer calls found under %s: the scan is broken", library)
	}
	subs := make([]string, 0, len(calls))
	for sub := range calls {
		subs = append(subs, sub)
	}
	sort.Strings(subs)
	for _, sub := range subs {
		script, ok := designerEntries[sub]
		if !ok {
			t.Errorf("legion designer %s is named in %s but has no script in the dispatch table", sub, calls[sub][0])
			continue
		}
		if strings.Contains(script, "tests/") {
			t.Errorf("legion designer %s runs %s, which the release does not ship", sub, script)
		}
		if info, err := os.Stat(filepath.Join(tree, filepath.FromSlash(script))); err != nil || info.IsDir() {
			t.Errorf("legion designer %s: script %s is missing from %s", sub, script, tree)
		}
	}
}

// A real first verb must not carry an absent one past the scan.
func TestDesignerCallScanReadsEveryPipeAlternative(t *testing.T) {
	var subs []string
	for _, m := range designerCallRE.FindAllStringSubmatch("run `legion designer detect|design-gate` first", -1) {
		subs = append(subs, strings.Split(m[1], "|")...)
	}
	if !slices.Equal(subs, []string{"detect", "design-gate"}) {
		t.Fatalf("scan read %v", subs)
	}
	if _, ok := designerEntries["design-gate"]; ok {
		t.Fatal("design-gate is not a designer command")
	}
}
