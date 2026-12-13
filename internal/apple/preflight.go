package apple

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Orthic-Labs/legion/internal/env"
)

//go:embed tool-catalog.json
var toolCatalog []byte

type catalogTool struct {
	ID              string
	Executables     []string
	Platforms       []string
	Scope           any
	RecipeReference any
}

func preflight(args map[string]any) (map[string]any, error) {
	var catalog struct{ Tools []catalogTool }
	if err := json.Unmarshal(toolCatalog, &catalog); err != nil {
		return nil, err
	}
	if catalog.Tools == nil {
		return nil, fmt.Errorf("catalog tools must be an array")
	}
	ids := make([]string, 0, len(catalog.Tools))
	index := make(map[string]catalogTool, len(catalog.Tools))
	for _, tool := range catalog.Tools {
		if tool.ID == "" {
			return nil, fmt.Errorf("catalog tool is missing string id")
		}
		ids = append(ids, tool.ID)
		index[tool.ID] = tool
	}
	if v, exists := args["list"]; exists {
		list, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("list must be a boolean")
		}
		if list {
			return map[string]any{"tools": ids}, nil
		}
	}
	selected, err := selectedTools(args)
	if err != nil {
		return nil, err
	}
	system, ok := args["environment"].(string)
	if !ok {
		system = map[string]string{"windows": "Windows", "darwin": "Darwin", "linux": "Linux"}[runtime.GOOS]
		if system == "" {
			system = runtime.GOOS
		}
	}
	switch system {
	case "Darwin", "Linux", "Windows":
	default:
		return nil, fmt.Errorf("unsupported environment: %s", system)
	}
	environment := env.Capture()
	search, _ := environment.Path()
	for _, key := range []string{"path", "PATH"} {
		if value, present := args[key]; present {
			search, ok = value.(string)
			if !ok {
				return nil, fmt.Errorf("path must be a string")
			}
			break
		}
	}
	var unknown []string
	for _, id := range selected {
		if _, exists := index[id]; !exists {
			unknown = append(unknown, id)
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return nil, fmt.Errorf("Unknown tool ids: %s", strings.Join(unknown, ", "))
	}
	results := make([]map[string]any, 0, len(selected))
	for _, id := range selected {
		tool := index[id]
		if tool.Executables == nil {
			return nil, fmt.Errorf("catalog tool executables must be an array")
		}
		found := []map[string]string{}
		for _, name := range tool.Executables {
			if candidate := locateTool(name, system, search, environment); candidate != "" {
				found = append(found, map[string]string{"command": name, "path": candidate})
			}
		}
		var state, next string
		switch {
		case len(found) > 0:
			state, next = "installed-candidate", "Verify version/schema and reuse if compatible; do not reinstall."
		case !slices.Contains(tool.Platforms, system):
			state, next = "unsupported-environment", "Use a supported authorized environment; do not install here."
		case len(tool.Executables) == 0:
			state, next = "manual-check", "Inspect the existing project/app/source integration before proposing setup."
		default:
			state, next = "not-on-path", "Check connected MCP tools and alternate existing locations, then follow the setup recipe if genuinely missing."
		}
		results = append(results, map[string]any{"id": id, "state": state, "found": found, "nextStep": next, "scope": tool.Scope, "recipe": tool.RecipeReference, "versionVerified": false, "mcpRegistrationVerified": false})
	}
	return map[string]any{"environment": system, "readOnly": true, "tools": results, "note": "PATH evidence only; no compatibility, MCP, authorization or native-validation pass is implied."}, nil
}

func selectedTools(args map[string]any) ([]string, error) {
	var selected []string
	seen := map[string]bool{}
	for _, key := range []string{"tool", "tools", "selectedIDs"} {
		value, exists := args[key]
		if !exists {
			continue
		}
		var ids []string
		switch v := value.(type) {
		case string:
			ids = []string{v}
		case []string:
			ids = v
		case []any:
			for _, entry := range v {
				id, ok := entry.(string)
				if !ok {
					return nil, fmt.Errorf("%s entries must be strings", key)
				}
				ids = append(ids, id)
			}
		default:
			return nil, fmt.Errorf("%s must be a string or array of strings", key)
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				selected = append(selected, id)
			}
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("select at least one tool; do not probe every tool")
	}
	return selected, nil
}

func locateTool(command, system, search string, environment *env.Env) string {
	suffixes := []string{""}
	if system == "Windows" && filepath.Ext(command) == "" {
		exts, ok := environment.Value("PATHEXT")
		if !ok {
			exts = ".COM;.EXE;.BAT;.CMD"
		}
		for _, suffix := range strings.Split(exts, ";") {
			if suffix != "" {
				suffixes = append(suffixes, suffix)
			}
		}
	}
	dirs := filepath.SplitList(search)
	if len(dirs) == 0 {
		dirs = []string{""}
	}
	for _, dir := range dirs {
		for _, suffix := range suffixes {
			candidate := filepath.Join(dir, command+suffix)
			info, err := os.Stat(candidate)
			if err == nil && info.Mode().IsRegular() && (system == "Windows" || (runtime.GOOS != "windows" && info.Mode().Perm()&0111 != 0)) {
				return candidate
			}
		}
	}
	return ""
}
