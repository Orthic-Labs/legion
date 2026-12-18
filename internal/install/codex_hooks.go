package install

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var codexLauncherRef = regexp.MustCompile(`PLUGIN_ROOT%?\}?[\\/]([^\s"']+)`)

// codexHookReport is what the Codex hook definition of one plugin directory
// runs on one OS: how many hooks, which launchers they name and what is wrong.
type codexHookReport struct {
	Hooks     int
	Launchers []string
	Problems  []string
}

// checkCodexHooks reads the hook file the Codex manifest names and checks, for
// goos, that every command hook starts a launcher the plugin directory holds.
// On Windows Codex runs commandWindows in place of command, and no hook may
// need sh there.
func checkCodexHooks(pluginDir, goos string) codexHookReport {
	var r codexHookReport
	fail := func(format string, args ...any) {
		r.Problems = append(r.Problems, fmt.Sprintf(format, args...))
	}
	raw, err := os.ReadFile(filepath.Join(pluginDir, ".codex-plugin", "plugin.json"))
	if err != nil {
		fail("%v", err)
		return r
	}
	var manifest struct {
		Hooks any `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		fail(".codex-plugin/plugin.json is not JSON: %v", err)
		return r
	}
	ref, _ := manifest.Hooks.(string)
	rel, ok := strings.CutPrefix(ref, "./")
	if !ok || rel == "" || strings.Contains(rel, "..") {
		fail(".codex-plugin/plugin.json names no ./ hooks file")
		return r
	}
	raw, err = os.ReadFile(filepath.Join(pluginDir, filepath.FromSlash(rel)))
	if err != nil {
		fail("%v", err)
		return r
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Type           string `json:"type"`
				Command        string `json:"command"`
				CommandWindows string `json:"commandWindows"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		fail("%s is not JSON: %v", rel, err)
		return r
	}
	seen := map[string]bool{}
	for event, groups := range doc.Hooks {
		for _, group := range groups {
			for _, h := range group.Hooks {
				if h.Type != "command" {
					continue
				}
				r.Hooks++
				command := h.Command
				if goos == "windows" && h.CommandWindows != "" {
					command = h.CommandWindows
				}
				fields := strings.Fields(command)
				if goos == "windows" && (len(fields) == 0 || strings.TrimSuffix(strings.ToLower(fields[0]), ".exe") != "cmd") {
					fail("%s starts %q on Windows, which has no sh; it needs a commandWindows that runs cmd", event, command)
					continue
				}
				if goos == "windows" && !strings.HasPrefix(command, `cmd /d /s /c ""%PLUGIN_ROOT%\`) {
					fail("%s runs %q, which does not quote PLUGIN_ROOT; a user folder with a space would split it", event, command)
					continue
				}
				m := codexLauncherRef.FindStringSubmatch(command)
				if m == nil {
					fail("%s names no launcher under PLUGIN_ROOT: %q", event, command)
					continue
				}
				launcher := strings.ReplaceAll(m[1], `\`, "/")
				if info, err := os.Stat(filepath.Join(pluginDir, filepath.FromSlash(launcher))); err != nil || !info.Mode().IsRegular() {
					fail("%s launcher %s is missing from the plugin", event, launcher)
					continue
				}
				seen[launcher] = true
			}
		}
	}
	if r.Hooks == 0 {
		fail("%s holds no command hooks", rel)
	}
	for launcher := range seen {
		r.Launchers = append(r.Launchers, launcher)
	}
	sort.Strings(r.Launchers)
	return r
}
