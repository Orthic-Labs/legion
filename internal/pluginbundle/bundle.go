package pluginbundle

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type Author struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	URL   string `json:"url,omitempty"`
}

type RootManifestSpec struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Author      *Author  `json:"author,omitempty"`
	License     string   `json:"license,omitempty"`
	Homepage    string   `json:"homepage,omitempty"`
	Repository  string   `json:"repository,omitempty"`
	Keywords    []string `json:"keywords,omitempty"`
}

type AntigravityManifestSpec struct {
	DisplayName      string   `json:"displayName,omitempty"`
	Logo             string   `json:"logo,omitempty"`
	Homepage         string   `json:"homepage,omitempty"`
	Repository       string   `json:"repository,omitempty"`
	Author           *Author  `json:"author,omitempty"`
	SuggestedPrompts []string `json:"suggestedPrompts,omitempty"`
	DropKeys         []string `json:"dropKeys,omitempty"`
}

type AntigravityAgentSpec struct {
	SourceDir string            `json:"sourceDir"`
	OutDir    string            `json:"outDir,omitempty"`
	ModelMap  map[string]string `json:"modelMap,omitempty"`
}

func DefaultAntigravityModelMap() map[string]string {
	return map[string]string{
		"opus":       "pro",
		"sonnet":     "pro",
		"haiku":      "flash",
		"pro":        "pro",
		"flash":      "flash",
		"flash_lite": "flash_lite",
		"inherit":    "inherit",
	}
}

func ProjectAntigravityAgents(pluginDir string, spec AntigravityAgentSpec) (int, error) {
	if strings.TrimSpace(spec.SourceDir) == "" {
		return 0, nil
	}
	srcDir := filepath.Join(pluginDir, filepath.FromSlash(spec.SourceDir))
	entries, err := os.ReadDir(srcDir)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("pluginbundle: read agents %s: %w", spec.SourceDir, err)
	}
	outRel := spec.OutDir
	if outRel == "" {
		outRel = "agents"
	}
	outDir := filepath.Join(pluginDir, filepath.FromSlash(outRel))
	modelMap := DefaultAntigravityModelMap()
	for k, v := range spec.ModelMap {
		modelMap[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(srcDir, entry.Name()))
		if err != nil {
			return count, fmt.Errorf("pluginbundle: read agent %s: %w", entry.Name(), err)
		}
		projected, ok, err := ConvertClaudeAgentToAntigravity(raw, strings.TrimSuffix(entry.Name(), ".md"), modelMap)
		if err != nil {
			return count, fmt.Errorf("pluginbundle: convert agent %s: %w", entry.Name(), err)
		}
		if !ok {
			continue
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return count, err
		}
		if err := os.WriteFile(filepath.Join(outDir, entry.Name()), projected, 0o644); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func ConvertClaudeAgentToAntigravity(raw []byte, fallbackName string, modelMap map[string]string) ([]byte, bool, error) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return nil, false, nil
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return nil, false, nil
	}
	header := text[4 : 4+end]
	body := text[4+end+5:]

	name := fallbackName
	description := ""
	model := ""
	var tools []string
	for _, line := range strings.Split(header, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "name":
			name = trimYAMLQuotes(val)
		case "description":
			description = trimYAMLQuotes(val)
		case "model":
			model = strings.ToLower(trimYAMLQuotes(val))
		case "tools":
			for _, part := range strings.Split(trimYAMLQuotes(val), ",") {
				if p := strings.TrimSpace(part); p != "" {
					tools = append(tools, p)
				}
			}
		}
	}
	if name == "" {
		return nil, false, fmt.Errorf("agent lacks name")
	}
	if description == "" {
		description = name
	}
	tier := "inherit"
	if mapped, ok := modelMap[model]; ok && mapped != "" {
		tier = mapped
	}
	writeTools := false
	subagentTools := false
	for _, t := range tools {
		switch strings.ToLower(t) {
		case "edit", "write", "multiedit", "notebookedit":
			writeTools = true
		case "agent":
			subagentTools = true
		}
	}

	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "name: %s\n", name)
	fmt.Fprintf(&b, "description: %s\n", strconv.Quote(description))
	fmt.Fprintf(&b, "model: %s\n", tier)
	fmt.Fprintf(&b, "enableWriteTools: %t\n", writeTools)
	if subagentTools {
		b.WriteString("enableSubagentTools: true\n")
	}
	b.WriteString("---\n")
	b.WriteString(body)
	return []byte(b.String()), true, nil
}

func trimYAMLQuotes(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

func NormalizeAntigravityManifest(pluginDir string, spec AntigravityManifestSpec) error {
	path := filepath.Join(pluginDir, ".antigravity-plugin", "plugin.json")
	doc, err := readJSONObject(path)
	if err != nil {
		return err
	}
	if spec.DisplayName != "" {
		doc["displayName"] = spec.DisplayName
	}
	if spec.Logo != "" {
		if _, err := os.Stat(filepath.Join(pluginDir, filepath.FromSlash(strings.TrimPrefix(spec.Logo, "./")))); err != nil {
			return fmt.Errorf("pluginbundle: antigravity logo %s missing in plugin", spec.Logo)
		}
		doc["logo"] = spec.Logo
	}
	if spec.Homepage != "" {
		doc["homepage"] = spec.Homepage
	}
	if spec.Repository != "" {
		doc["repository"] = spec.Repository
	}
	if spec.Author != nil && spec.Author.Name != "" {
		doc["author"] = spec.Author
	}
	if len(spec.SuggestedPrompts) > 0 {
		doc["suggestedPrompts"] = spec.SuggestedPrompts
	}
	drop := spec.DropKeys
	if len(drop) == 0 {
		drop = []string{"keywords", "license"}
	}
	for _, k := range drop {
		delete(doc, k)
	}
	return writeJSONObject(path, doc)
}

func RewriteMuseSkillPaths(pluginDir string) error {
	path := filepath.Join(pluginDir, ".muse-plugin", "plugin.json")
	doc, err := readJSONObject(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	caps, _ := doc["capabilities"].(map[string]any)
	if caps == nil {
		return nil
	}
	skills, _ := caps["skills"].([]any)
	changed := false
	for _, item := range skills {
		entry, _ := item.(map[string]any)
		if entry == nil {
			continue
		}
		id, _ := entry["id"].(string)
		oldPath, _ := entry["path"].(string)
		if id == "" || !strings.HasPrefix(oldPath, "library/") {
			continue
		}
		flat := "skills/" + id + "/SKILL.md"
		if _, err := os.Stat(filepath.Join(pluginDir, filepath.FromSlash(flat))); err == nil {
			entry["path"] = flat
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return writeJSONObject(path, doc)
}

func WriteRootManifest(pluginDir string, spec RootManifestSpec) error {
	doc := map[string]any{
		"$schema":     "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
		"name":        spec.Name,
		"version":     spec.Version,
		"description": spec.Description,
	}
	if spec.Author != nil && spec.Author.Name != "" {
		doc["author"] = spec.Author
	}
	if spec.License != "" {
		doc["license"] = spec.License
	}
	if spec.Homepage != "" {
		doc["homepage"] = spec.Homepage
	}
	if spec.Repository != "" {
		doc["repository"] = spec.Repository
	}
	if len(spec.Keywords) > 0 {
		kw := append([]string(nil), spec.Keywords...)
		sort.Strings(kw)
		doc["keywords"] = kw
	}
	if codex, err := readJSONObject(filepath.Join(pluginDir, ".codex-plugin", "plugin.json")); err == nil {
		openai := map[string]any{}
		for _, key := range []string{"skills", "hooks", "interface"} {
			if value, ok := codex[key]; ok {
				openai[key] = value
			}
		}
		doc["extensions"] = map[string]any{"com.openai": openai}
	}
	return writeJSONObject(filepath.Join(pluginDir, "plugin.json"), doc)
}

func readJSONObject(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		return nil, fmt.Errorf("pluginbundle: %s is not a JSON object", path)
	}
	return doc, nil
}

func writeJSONObject(path string, value any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
