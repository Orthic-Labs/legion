package xtask

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// designerImportRE finds a relative module specifier in an import, a dynamic
// import or a require.
var designerImportRE = regexp.MustCompile(`(?:from |import\(|require\()['"](\.{1,2}/[^'"]+)['"]`)

// TestDesignerFilesAreClosed checks the designer files the release ships: each
// dispatch entry is listed, every file exists in the checkout, and every
// relative import of a listed file resolves to a listed file. A release that
// lacked one of those modules would fail only when the tool ran.
func TestDesignerFilesAreClosed(t *testing.T) {
	tree := filepath.Join("..", "..", "tools", "designer")
	listed := map[string]bool{}
	for _, rel := range assembleDesignerFiles {
		if listed[rel] {
			t.Errorf("%s is listed twice", rel)
		}
		listed[rel] = true
	}
	for _, entry := range []string{
		"engine/scripts/detector/cli/main.mjs",
		"engine/scripts/context.mjs",
		"engine/scripts/live-commit-manual-edits.mjs",
	} {
		if !listed[entry] {
			t.Errorf("dispatch entry %s is not shipped", entry)
		}
	}
	for rel := range listed {
		raw, err := os.ReadFile(filepath.Join(tree, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		for _, m := range designerImportRE.FindAllStringSubmatch(string(raw), -1) {
			target := path.Clean(path.Join(path.Dir(rel), m[1]))
			if !listed[target] {
				t.Errorf("%s imports %s, which is not shipped", rel, target)
			}
		}
	}
	for rel := range listed {
		if strings.Contains(rel, "tests/") {
			t.Errorf("%s is a test file and must not ship", rel)
		}
	}
}
