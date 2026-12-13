package productstatus

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

func validID(id string) bool {
	return strings.TrimSpace(id) != "" && strings.IndexFunc(id, unicode.IsControl) < 0
}

func validateRequirements(entry object, key string) error {
	raw, exists := entry[key]
	if !exists {
		entry[key] = []any{}
		return nil
	}
	list, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("expected array for %s", key)
	}
	scoped := key == "scopedRequirementDetails"
	seen := map[string]bool{}
	for _, v := range list {
		detail, _ := v.(object)
		id := stringValue(detail["id"])
		if !validID(id) || (!scoped && seen[id]) {
			return fmt.Errorf("invalid or duplicate requirement %q", id)
		}
		seen[id] = true
		if scoped {
			if _, ok := detail["scope"].(string); !ok {
				return fmt.Errorf("missing requirement scope for %s", id)
			}
		}
		for _, field := range []string{"degradation", "remedy", "scopeKind"} {
			if value, exists := detail[field]; exists {
				if _, ok := value.(string); !ok {
					return fmt.Errorf("invalid %s for %s", field, id)
				}
			}
		}
	}
	return nil
}

type aliasDocument struct {
	SchemaVersion int               `json:"schemaVersion"`
	Aliases       map[string]string `json:"aliases"`
}

// loadCatalog reads compact metadata only. Bodies are checked, but never
// returned, when installed is true so status cannot describe a partial tree.
func loadCatalog(root, index, aliases string, installed bool) ([]map[string]any, error) {
	indexPath, err := safeJoin(root, index)
	if err != nil {
		return nil, err
	}
	if installed && pathHasSymlinkComponent(root, indexPath) {
		return nil, fmt.Errorf("catalog index crosses symlink")
	}
	var fields map[string]json.RawMessage
	if err := readStrict(indexPath, &fields); err != nil {
		return nil, err
	}
	var version *uint32
	var entries []object
	if err := json.Unmarshal(fields["schemaVersion"], &version); err != nil || version == nil {
		return nil, fmt.Errorf("invalid catalog schemaVersion")
	}
	if err := json.Unmarshal(fields["bundles"], &entries); err != nil || entries == nil {
		return nil, fmt.Errorf("invalid catalog bundles")
	}
	ids := map[string]struct{}{}
	paths := map[string]bool{}
	for _, entry := range entries {
		id := stringValue(entry["id"])
		if !validID(id) {
			return nil, fmt.Errorf("invalid catalog id %q", id)
		}
		if _, exists := ids[id]; exists {
			return nil, fmt.Errorf("duplicate catalog id %q", id)
		}
		ids[id] = struct{}{}
		entry["canonicalId"] = id
		source, err := normalizeCatalogPath(stringValue(entry["source"]))
		if err != nil {
			return nil, fmt.Errorf("catalog entry %q: %w", id, err)
		}
		entry["source"] = source
		bodyPath := filepath.Join(root, filepath.FromSlash(source))
		if paths[source] {
			return nil, fmt.Errorf("duplicate source %q", bodyPath)
		}
		paths[source] = true
		if entry["manifest"] != nil {
			manifest, err := normalizeCatalogPath(stringValue(entry["manifest"]))
			if err != nil {
				return nil, err
			}
			entry["manifest"] = manifest
		}
		for _, field := range []string{"name", "description", "kind", "discoverability"} {
			if entry[field] != nil {
				if _, ok := entry[field].(string); !ok {
					return nil, fmt.Errorf("invalid %s for %s", field, id)
				}
			}
		}
		for _, key := range []string{"hostRequirementDetails", "scopedRequirementDetails"} {
			if err := validateRequirements(entry, key); err != nil {
				return nil, fmt.Errorf("catalog entry %q: %w", id, err)
			}
		}
		if installed {
			if pathHasSymlinkComponent(root, bodyPath) {
				return nil, fmt.Errorf("catalog body crosses symlink for %q", id)
			}
			if _, err := fileDigest(bodyPath); err != nil {
				return nil, fmt.Errorf("snapshot installed capability %q: %w", id, err)
			}
		}
	}
	if aliases != "" {
		if err := validateAliases(aliases, ids); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return stringValue(entries[i]["canonicalId"]) < stringValue(entries[j]["canonicalId"])
	})
	return entries, nil
}

func validateAliases(path string, catalogIDs map[string]struct{}) error {
	var document aliasDocument
	if err := readStrict(path, &document); err != nil {
		return fmt.Errorf("read aliases %q: %w", path, err)
	}
	if document.SchemaVersion != 1 || document.Aliases == nil {
		return fmt.Errorf("aliases %q has unsupported schemaVersion %d", path, document.SchemaVersion)
	}
	for alias := range document.Aliases {
		if !validSlashToken(alias) {
			return fmt.Errorf("invalid explicit alias %q", alias)
		}
		if err := resolveAlias(alias, document.Aliases, catalogIDs); err != nil {
			return fmt.Errorf("aliases %q: %w", path, err)
		}
	}
	return nil
}

func resolveAlias(alias string, aliases map[string]string, catalogIDs map[string]struct{}) error {
	seen := map[string]bool{alias: true}
	for {
		target, ok := aliases[alias]
		if !ok {
			return fmt.Errorf("unknown alias %q", alias)
		}
		if strings.TrimSpace(target) != target || strings.Contains(target, "\t") || strings.Contains(target, "  ") {
			return fmt.Errorf("malformed target for %q", alias)
		}
		parts := strings.Split(target, " ")
		if !validSlashToken(parts[0]) {
			return fmt.Errorf("malformed target for %q", alias)
		}
		for _, mode := range parts[1:] {
			if !validModeToken(mode) {
				return fmt.Errorf("malformed target for %q", alias)
			}
		}
		command := parts[0]
		if _, ok := aliases[command]; ok {
			if seen[command] {
				return fmt.Errorf("explicit alias cycle at %q", command)
			}
			seen[command] = true
			alias = command
			continue
		}
		id := strings.TrimPrefix(command, "/")
		if _, ok := catalogIDs[id]; !ok {
			return fmt.Errorf("alias %q targets missing catalog id %q", alias, id)
		}
		return nil
	}
}

func validSlashToken(token string) bool {
	return strings.HasPrefix(token, "/") && validModeToken(strings.TrimPrefix(token, "/"))
}

func validModeToken(token string) bool {
	if token == "" || token[0] < 'a' || token[0] > 'z' {
		return false
	}
	for _, char := range token {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
			return false
		}
	}
	return true
}

func normalizeCatalogPath(relative string) (string, error) {
	relative = filepath.FromSlash(strings.ReplaceAll(relative, "\\", "/"))
	if !filepath.IsLocal(relative) || filepath.Clean(relative) == "." {
		return "", fmt.Errorf("invalid catalog path %q", relative)
	}
	return filepath.ToSlash(filepath.Clean(relative)), nil
}
func safeJoin(root, relative string) (string, error) {
	path, err := normalizeCatalogPath(relative)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.FromSlash(path)), nil
}

func stringValue(value any) string {
	result, _ := value.(string)
	return result
}
