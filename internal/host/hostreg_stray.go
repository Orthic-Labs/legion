package host

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// StrayFinding is one leftover registration found by a read-only scan.
type StrayFinding struct {
	Kind   string `json:"kind"`
	File   string `json:"file"`
	Detail string `json:"detail"`
}

// FindStray scans the files a spec lists and reports removable leftovers.
// It never writes.
func FindStray(spec HostSpec, env HostEnv) []StrayFinding {
	var out []StrayFinding
	for _, s := range spec.Stray {
		path := env.ConfigPath(s.File)
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		switch s.Kind {
		case StrayClaudeNonUserScope:
			for _, d := range claudeNonUserEntries(raw, s.Key) {
				out = append(out, StrayFinding{Kind: s.Kind, File: path, Detail: d})
			}
		case StrayJSONDeadMCP:
			if d := deadMCPEntry(raw, s.Key); d != "" {
				out = append(out, StrayFinding{Kind: s.Kind, File: path, Detail: d})
			}
		case StrayPiLegacyPackage:
			for _, d := range piLegacyEntries(raw, path, env.Current) {
				out = append(out, StrayFinding{Kind: s.Kind, File: path, Detail: d})
			}
		case StrayCodexDeadHook:
			if _, dead, err := emptyCodexDeadHooks(raw, env.Current); err == nil && dead > 0 {
				out = append(out, StrayFinding{Kind: s.Kind, File: path, Detail: fmt.Sprintf("%d hook(s) start Legion from %s/core/hooks, where no release keeps a program", dead, filepath.ToSlash(env.Current))})
			}
		}
	}
	return out
}

func piPackageSource(item json.RawMessage) string {
	var plain string
	if json.Unmarshal(item, &plain) == nil {
		return plain
	}
	var obj struct {
		Source string `json:"source"`
	}
	if json.Unmarshal(item, &obj) == nil {
		return obj.Source
	}
	return ""
}

// piResolvePackage turns a Pi package source into a filesystem path, or ""
// for npm:, git: and other non-path sources.
func piResolvePackage(settingsPath, source string) string {
	if source == "" || strings.Contains(source, ":") && !filepath.IsAbs(source) && !strings.HasPrefix(source, `\\?\`) {
		return ""
	}
	resolved := filepath.FromSlash(source)
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(filepath.Dir(settingsPath), resolved)
	}
	return resolved
}

// piLegacyEntries lists packages entries that point at the payload root. Pi
// loads a package from its directory, and the payload root is no longer the
// plugin: the plugin is its plugin/ subdirectory.
func piLegacyEntries(raw []byte, settingsPath, current string) []string {
	if current == "" {
		return nil
	}
	var doc struct {
		Packages []json.RawMessage `json:"packages"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	var out []string
	for _, item := range doc.Packages {
		source := piPackageSource(item)
		if resolved := piResolvePackage(settingsPath, source); resolved != "" && hostSamePath(resolved, current) {
			out = append(out, "packages entry "+source+" points at the payload root, not its plugin directory")
		}
	}
	return out
}

func dropPiLegacyEntries(raw []byte, settingsPath, current string) ([]byte, error) {
	root, err := hostParseObject(raw)
	if err != nil {
		return nil, err
	}
	for i := range root {
		if root[i].key != "packages" {
			continue
		}
		var items []json.RawMessage
		if err := json.Unmarshal(root[i].value, &items); err != nil {
			return nil, fmt.Errorf("packages is not an array: %w", err)
		}
		kept := []byte("[")
		first := true
		for _, item := range items {
			if resolved := piResolvePackage(settingsPath, piPackageSource(item)); resolved != "" && hostSamePath(resolved, current) {
				continue
			}
			if !first {
				kept = append(kept, ',')
			}
			kept = append(kept, item...)
			first = false
		}
		root[i].value = append(kept, ']')
	}
	return hostIndentJSON(hostEncodeObject(root))
}

// RemoveStray deletes every finding FindStray reports, one file at a time,
// keeping a backup beside each file it rewrites. It returns the files
// changed. A file that changed between scan and write is left untouched.
func RemoveStray(spec HostSpec, env HostEnv) ([]string, error) {
	var changed []string
	for _, s := range spec.Stray {
		path := env.ConfigPath(s.File)
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var next []byte
		switch s.Kind {
		case StrayClaudeNonUserScope:
			if len(claudeNonUserEntries(raw, s.Key)) == 0 {
				continue
			}
			next, err = dropClaudeNonUserEntries(raw, s.Key)
		case StrayJSONDeadMCP:
			if deadMCPEntry(raw, s.Key) == "" {
				continue
			}
			next, err = dropJSONMember(raw, []string{"mcpServers", s.Key})
		case StrayPiLegacyPackage:
			if len(piLegacyEntries(raw, path, env.Current)) == 0 {
				continue
			}
			next, err = dropPiLegacyEntries(raw, path, env.Current)
		case StrayCodexDeadHook:
			var dead int
			if next, dead, err = emptyCodexDeadHooks(raw, env.Current); err == nil && dead == 0 {
				continue
			}
		default:
			continue
		}
		if err != nil {
			return changed, fmt.Errorf("%s: %w", path, err)
		}
		if err := hostWriteWithBackup(path, raw, next, env); err != nil {
			return changed, err
		}
		changed = append(changed, path)
	}
	return changed, nil
}

type claudeStoreEntry struct {
	Scope       string `json:"scope"`
	ProjectPath string `json:"projectPath"`
}

func claudeNonUserEntries(raw []byte, key string) []string {
	var doc struct {
		Plugins map[string][]claudeStoreEntry `json:"plugins"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	var out []string
	for _, e := range doc.Plugins[key] {
		if e.Scope != "user" {
			detail := key + " registered at " + e.Scope + " scope"
			if e.ProjectPath != "" {
				detail += " for " + e.ProjectPath
			}
			out = append(out, detail)
		}
	}
	return out
}

func dropClaudeNonUserEntries(raw []byte, key string) ([]byte, error) {
	root, err := hostParseObject(raw)
	if err != nil {
		return nil, err
	}
	for i := range root {
		if root[i].key != "plugins" {
			continue
		}
		plugins, err := hostParseObject(root[i].value)
		if err != nil {
			return nil, err
		}
		kept := plugins[:0]
		for _, m := range plugins {
			if m.key != key {
				kept = append(kept, m)
				continue
			}
			var entries []json.RawMessage
			if err := json.Unmarshal(m.value, &entries); err != nil {
				return nil, fmt.Errorf("%s is not an array: %w", key, err)
			}
			var keep []json.RawMessage
			for _, e := range entries {
				var probe claudeStoreEntry
				if json.Unmarshal(e, &probe) == nil && probe.Scope == "user" {
					keep = append(keep, e)
				}
			}
			if len(keep) == 0 {
				continue // no user registration left: drop the key itself
			}
			joined := []byte("[")
			for j, e := range keep {
				if j > 0 {
					joined = append(joined, ',')
				}
				joined = append(joined, e...)
			}
			m.value = append(joined, ']')
			kept = append(kept, m)
		}
		root[i].value = hostEncodeObject(kept)
	}
	return hostIndentJSON(hostEncodeObject(root))
}

// deadMCPEntry reports an mcpServers entry that launches `legion mcp server`,
// a command the native CLI does not have. A working `legion serve --stdio`
// entry is left alone.
func deadMCPEntry(raw []byte, key string) string {
	var doc struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	entry, ok := doc.MCPServers[key]
	if !ok {
		return ""
	}
	name := strings.ToLower(strings.TrimSuffix(strings.ToLower(filepath.Base(strings.ReplaceAll(entry.Command, `\`, "/"))), ".exe"))
	if name != "legion" {
		return ""
	}
	for i := 0; i+1 < len(entry.Args); i++ {
		if entry.Args[i] == "mcp" && entry.Args[i+1] == "server" {
			return "mcpServers." + key + " runs the nonexistent `legion mcp server`"
		}
	}
	return ""
}

// dropJSONMember removes the object member at path, preserving key order and
// every other byte value.
func dropJSONMember(raw []byte, path []string) ([]byte, error) {
	out, err := dropMember(raw, path)
	if err != nil {
		return nil, err
	}
	return hostIndentJSON(out)
}

func dropMember(raw []byte, path []string) ([]byte, error) {
	members, err := hostParseObject(raw)
	if err != nil {
		return nil, err
	}
	kept := members[:0]
	for _, m := range members {
		if m.key != path[0] {
			kept = append(kept, m)
			continue
		}
		if len(path) == 1 {
			continue
		}
		inner, err := dropMember(m.value, path[1:])
		if err != nil {
			return nil, err
		}
		m.value = inner
		kept = append(kept, m)
	}
	return hostEncodeObject(kept), nil
}

type hostMember struct {
	key   string
	value json.RawMessage
}

func hostParseObject(raw []byte) ([]hostMember, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, fmt.Errorf("expected a JSON object")
	}
	var members []hostMember
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("object key is not a string")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		members = append(members, hostMember{key: key, value: value})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing data after JSON object")
	}
	return members, nil
}

func hostEncodeObject(members []hostMember) []byte {
	out := []byte{'{'}
	for i, m := range members {
		if i > 0 {
			out = append(out, ',')
		}
		k, _ := json.Marshal(m.key)
		out = append(out, k...)
		out = append(out, ':')
		out = append(out, m.value...)
	}
	return append(out, '}')
}

func hostIndentJSON(compact []byte) ([]byte, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, compact, "", "  "); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

// hostWriteWithBackup replaces path with next only if it still holds before.
// The backup is written first and never overwritten.
func hostWriteWithBackup(path string, before, next []byte, env HostEnv) error {
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, before) {
		return fmt.Errorf("%s changed since it was scanned; leaving it untouched", path)
	}
	backup := path + ".legion-backup-" + env.now().UTC().Format("20060102T150405Z")
	if _, err := os.Lstat(backup); err == nil {
		return fmt.Errorf("backup already exists: %s", backup)
	}
	if err := os.WriteFile(backup, before, 0o600); err != nil {
		return fmt.Errorf("cannot write backup: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".legion-edit-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(next); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if again, err := os.ReadFile(path); err != nil || !bytes.Equal(again, before) {
		return fmt.Errorf("%s changed while editing; leaving it untouched", path)
	}
	return os.Rename(tmpName, path)
}
