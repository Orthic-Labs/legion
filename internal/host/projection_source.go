package host

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ProjectionSource reads one source snapshot & returns files visible to client,
// its deterministic snapshot digest, & any read or safety error.
func ProjectionSource(sourceRoot, clientID string, skillIDs ...string) (map[string][]byte, string, error) {
	profile, ok := projectionProfiles[clientID]
	if !ok {
		return nil, "", fmt.Errorf("unsupported client projection target %s", clientID)
	}
	files, err := collectProjectionSource(sourceRoot, profile.projection, skillIDs)
	if err != nil {
		return nil, "", err
	}
	addProjectionAliases(clientID, sourceRoot, files)
	return files, projectionSnapshotDigest(files), nil
}

func collectProjectionSource(root, projection string, skillIDs []string) (map[string][]byte, error) {
	files := make(map[string][]byte)
	if projection == "skills-only" {
		for _, id := range skillIDs {
			if !safeProjectionPath(id) || strings.Contains(id, "/") {
				continue
			}
			if err := collectProjectionTree(filepath.Join(root, id), id, files); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
		}
		return files, nil
	}
	if projection == "devin-user" {
		for _, subtree := range []string{"skills", "agents"} {
			if err := collectProjectionTree(filepath.Join(root, subtree), subtree, files); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
		}
		return files, nil
	}
	if err := collectProjectionTree(root, "", files); err != nil {
		if os.IsNotExist(err) {
			return files, nil
		}
		return nil, err
	}
	return files, nil
}

func collectProjectionTree(root, prefix string, files map[string][]byte) error {
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("projection source contains symlink: %s", root)
	}
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("projection source contains symlink: %s", path)
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if prefix != "" {
			rel = filepath.ToSlash(filepath.Join(prefix, rel))
		}
		if !safeProjectionPath(rel) {
			return fmt.Errorf("projection source has unsafe relative path %q", rel)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("projection source is not regular")
		}
		local, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		bytes, err := readProjectionFile(root, filepath.ToSlash(local))
		if err != nil {
			return err
		}
		files[rel] = append([]byte(nil), bytes...)
		return nil
	})
}

func addProjectionAliases(clientID, root string, files map[string][]byte) {
	if clientID == "claude-code" {
		if bytes, ok := files["plugin.json"]; ok {
			files[filepath.ToSlash(filepath.Join(".claude-plugin", "plugin.json"))] = append([]byte(nil), bytes...)
		}
		if bytes, ok := files["mcp.json"]; ok {
			if _, exists := files[".mcp.json"]; !exists {
				files[".mcp.json"] = append([]byte(nil), bytes...)
			}
		}
	}
	if clientID == "antigravity" {
		if bytes, ok := files["mcp.json"]; ok {
			files["mcp_config.json"] = append([]byte(nil), bytes...)
		}
	}
}

func projectionSnapshotDigest(files map[string][]byte) string {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, path := range paths {
		h.Write([]byte(path))
		h.Write([]byte{0})
		h.Write([]byte(DigestBytes(files[path])))
		h.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// ProjectionMissingSurfaces reports semantic surfaces absent from snapshot.
func ProjectionMissingSurfaces(clientID string, files map[string][]byte) []string {
	profile, ok := projectionProfiles[clientID]
	if !ok {
		return []string{"skills"}
	}
	missing := make([]string, 0, 4)
	hasSkill := false
	for path := range files {
		if path == "SKILL.md" || strings.HasPrefix(path, "skills/") || strings.Contains(path, "/SKILL.md") {
			hasSkill = true
			break
		}
	}
	if !hasSkill {
		missing = append(missing, "skills")
	}
	if profile.executable && profile.projection != "devin-user" && !hasMCP(files) {
		missing = append(missing, "executableToolSurface", "mcpLifecycle")
	}
	if profile.projection == "devin-user" && !hasPrefix(files, "agents/") {
		missing = append(missing, "agents")
	}
	if clientID == "antigravity" && profile.projection == "native-plugin" {
		for _, surface := range []struct{ name, marker string }{{"mcpConfig", "mcp_config.json"}, {"hooks", "hooks/"}, {"agents", "agents/"}, {"rules", "rules/"}} {
			if !hasPathOrPrefix(files, surface.marker) {
				missing = append(missing, surface.name)
			}
		}
	}
	if profile.projection == "skills-only" {
		filtered := missing[:0]
		for _, surface := range missing {
			if surface == "skills" || surface == "instructions" {
				filtered = append(filtered, surface)
			}
		}
		missing = filtered
	}
	sort.Strings(missing)
	return uniqueStrings(missing)
}

func hasMCP(files map[string][]byte) bool {
	for path := range files {
		if path == "mcp.json" || path == "mcp_config.json" || strings.HasSuffix(path, "/mcp.json") {
			return true
		}
	}
	return false
}
func hasPrefix(files map[string][]byte, prefix string) bool {
	for path := range files {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
func hasPathOrPrefix(files map[string][]byte, marker string) bool {
	_, ok := files[marker]
	return ok || hasPrefix(files, marker)
}
func uniqueStrings(values []string) []string {
	out := values[:0]
	for _, value := range values {
		if len(out) == 0 || out[len(out)-1] != value {
			out = append(out, value)
		}
	}
	return out
}
