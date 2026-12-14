package devcli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Orthic-Labs/legion/internal/productstatus"
)

// checkVersionParity verifies version-bearing product records against Go's
// canonical product version. It returns zero only when every record agrees.
func checkVersionParity(root string, out, errOut io.Writer) int {
	issues := []string{}
	expected := productstatus.Version
	check := func(rel string) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			issues = append(issues, fmt.Sprintf("%s: unreadable: %v", rel, err))
			return
		}
		var v struct {
			SchemaVersion int    `json:"schemaVersion"`
			Kind          string `json:"kind"`
			Version       string `json:"version"`
		}
		if err := json.Unmarshal(b, &v); err != nil || v.Version == "" {
			issues = append(issues, fmt.Sprintf("%s: invalid version record", rel))
			return
		}
		if v.Version != expected {
			issues = append(issues, fmt.Sprintf("%s: version %s differs from %s", rel, v.Version, expected))
		}
	}
	check("release/version.json")
	for _, rel := range []string{"package.json", ".claude-plugin/plugin.json", ".codex-plugin/plugin.json", ".antigravity-plugin/plugin.json", ".muse-plugin/plugin.json", "src/registry/plugin-surface.json"} {
		check(rel)
	}
	if len(issues) != 0 {
		for _, issue := range issues {
			fmt.Fprintln(errOut, issue)
		}
		return 1
	}
	fmt.Fprintf(out, "version parity: PASS (%s)\n", expected)
	return 0
}
