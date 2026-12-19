package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ProjectionRegistrationAbsent reports whether client-owned host registration
// is absent. It reads only the client's known registration fields and never
// mutates or logs host configuration.
//
// Claude Code and Codex register Legion as a native plugin, so they are read
// with the probes that `legion setup status` uses (probeClaudePlugins and
// probeCodexConfig): one reading of the plugin record, not a second one. A
// registration that is stale is still a registration; staleness is that
// probe's finding, not an absence. Legion declares no MCP server, so an MCP
// entry is no registration. Devin has no plugin mechanism and Legion registers
// nothing there itself; its hook file is read for a hook that runs `legion hook`.
func ProjectionRegistrationAbsent(clientID, configRoot string) bool {
	home := configRoot
	var roots map[string]string
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return clientID == "codex" || clientID == "devin" || clientID == "claude-code"
		}
		roots = ConfigRootsFromEnvironment()
	}
	switch clientID {
	case "claude-code", "codex":
		return !nativePluginRegistered(clientID, home, roots)
	case "devin":
		return !devinRegistrationPresent(home)
	default:
		return false
	}
}

// nativePluginRegistered runs the descriptor's own state probe against home.
// A record that cannot be read counts as no registration.
func nativePluginRegistered(clientID, home string, roots map[string]string) bool {
	spec, ok := FindHost(DefaultHosts(), clientID)
	if !ok {
		return false
	}
	probe, ok := hostProbes[spec.Probe.Kind]
	if !ok {
		return false
	}
	res := probe(spec, HostEnv{Home: home, ConfigRoots: roots})
	return res.Err == nil && res.Registered
}

func devinRegistrationPresent(home string) bool {
	root := filepath.Join(home, ".config", "devin")
	if runtime.GOOS == "windows" {
		root = filepath.Join(home, "AppData", "Roaming", "devin")
	}
	hooks, ok := readJSON(filepath.Join(root, "config.json"))
	if !ok {
		return false
	}
	events, ok := hooks["hooks"].(map[string]any)
	if !ok {
		return false
	}
	for _, entries := range events {
		list, ok := entries.([]any)
		if !ok {
			continue
		}
		for _, raw := range list {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			inner, ok := entry["hooks"].([]any)
			if !ok {
				continue
			}
			for _, hook := range inner {
				item, ok := hook.(map[string]any)
				command, isString := item["command"].(string)
				if ok && isString && runsLegionHook(command) {
					return true
				}
			}
		}
	}
	return false
}

// runsLegionHook reports whether a hook command line runs `legion hook`: the
// word legion (a path to it or legion.exe also counts) followed by hook.
func runsLegionHook(command string) bool {
	words := strings.Fields(strings.ReplaceAll(command, `"`, " "))
	for i := 0; i+1 < len(words); i++ {
		name := strings.ToLower(strings.ReplaceAll(words[i], "\\", "/"))
		if k := strings.LastIndexByte(name, '/'); k >= 0 {
			name = name[k+1:]
		}
		name = strings.TrimSuffix(name, ".exe")
		if name == "legion" && strings.EqualFold(words[i+1], "hook") {
			return true
		}
	}
	return false
}

func readJSON(path string) (map[string]any, bool) {
	data, err := readProjectionFile(filepath.Dir(path), filepath.Base(path))
	if err != nil {
		return nil, false
	}
	var value map[string]any
	if json.Unmarshal(data, &value) != nil {
		return nil, false
	}
	return value, true
}
