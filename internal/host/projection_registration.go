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
func ProjectionRegistrationAbsent(clientID, configRoot string) bool {
	home := configRoot
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return clientID == "codex" || clientID == "devin" || clientID == "claude-code"
		}
	}
	switch clientID {
	case "claude-code":
		return !claudeRegistrationPresent(home)
	case "codex":
		return !codexRegistrationPresent(home)
	case "devin":
		return !devinRegistrationPresent(home)
	default:
		return false
	}
}

func claudeRegistrationPresent(home string) bool {
	if value, ok := readJSON(filepath.Join(home, ".claude.json")); ok {
		if servers, ok := value["mcpServers"].(map[string]any); ok {
			if _, present := servers["legion"]; present {
				return true
			}
		}
	}
	info, err := os.Lstat(filepath.Join(home, ".claude", "skills", "legion", ".claude-plugin", "plugin.json"))
	return err == nil && info.Mode().IsRegular()
}

func codexRegistrationPresent(home string) bool {
	return tomlTableContains(filepath.Join(home, ".codex", "config.toml"), "mcp_servers", "legion")
}

func devinRegistrationPresent(home string) bool {
	root := filepath.Join(home, ".config", "devin")
	if runtime.GOOS == "windows" {
		root = filepath.Join(home, "AppData", "Roaming", "devin")
	}
	mcp, ok := readJSON(filepath.Join(root, "mcp_config.json"))
	if !ok {
		return false
	}
	servers, ok := mcp["mcpServers"].(map[string]any)
	if !ok {
		return false
	}
	if _, ok := servers["legion"]; !ok {
		return false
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
				if ok && isString && strings.Contains(command, "legion-hook") {
					return true
				}
			}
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

// Parse the whole document before accepting any registration. Malformed
// trailing content must invalidate an otherwise recognizable header.
func tomlTableContains(path, table, key string) bool {
	data, err := readProjectionFile(filepath.Dir(path), filepath.Base(path))
	if err != nil {
		return false
	}
	doc, err := parseRegistrationTOML(string(data))
	if err != nil {
		return false
	}
	servers, _ := doc[table].(map[string]any)
	_, present := servers[key]
	return present
}
