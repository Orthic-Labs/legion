package audit

import (
	"fmt"
	"path/filepath"
	"strings"
)

// SnapshotManifest & ResolvedScope deny unknown fields. Case-insensitive
// Go struct decoding would otherwise allow two spellings of the same field.
func checkSnapshotKeys(obj map[string]any, keys string) error {
	allowed := strings.Fields(keys)
	for k := range obj {
		if !contains(allowed, k) {
			return fmt.Errorf("unexpected snapshot field %q", k)
		}
	}
	return nil
}
func snapshotTextFields(obj map[string]any, required, optional string) error {
	for _, k := range strings.Fields(required) {
		if _, ok := obj[k].(string); !ok {
			return fmt.Errorf("snapshot %s must be a string", k)
		}
	}
	for _, k := range strings.Fields(optional) {
		if _, ok := obj[k].(string); !ok && obj[k] != nil {
			return fmt.Errorf("snapshot %s must be a string or null", k)
		}
	}
	return nil
}
func validateResolvedScope(scope map[string]any) error {
	const required = "sourceRoot headOid headKind selectedOid indexDigest statusDigest gitVersion"
	const optional = "objectRoot baseRefOid mergeBaseOid baselineOid pathPrefix"
	if err := checkSnapshotKeys(scope, required+" "+optional+" schemaVersion spec changedPaths notices selectedEntries baselineEntries untrackedPaths"); err != nil {
		return err
	}
	if err := snapshotTextFields(scope, required, optional); err != nil {
		return err
	}
	for _, k := range []string{"notices", "untrackedPaths"} {
		if err := validateSnapshotStrings(scope[k], k); err != nil {
			return err
		}
	}
	for _, k := range []string{"selectedEntries", "baselineEntries"} {
		entries, ok := scope[k].(map[string]any)
		if !ok {
			return fmt.Errorf("snapshot %s must be an object", k)
		}
		for path, raw := range entries {
			entry, ok := raw.(map[string]any)
			if !ok || !filepath.IsLocal(filepath.FromSlash(path)) || len(entry) != 2 || snapshotTextFields(entry, "mode oid", "") != nil {
				return fmt.Errorf("invalid Git entry in %s", k)
			}
		}
	}
	spec, ok := scope["spec"].(map[string]any)
	if !ok || checkSnapshotKeys(spec, "kind value") != nil {
		return fmt.Errorf("invalid scope spec")
	}
	value, exists := spec["value"]
	switch spec["kind"] {
	case "repo", "local", "uncommitted", "staged", "committed", "since-last":
		if exists && value != nil {
			return fmt.Errorf("unexpected scope value")
		}
	case "revision", "pull-request", "branch":
		if _, ok := value.(string); !ok {
			return fmt.Errorf("invalid revision scope")
		}
	case "range":
		bounds, ok := value.(map[string]any)
		if !ok || len(bounds) != 2 || snapshotTextFields(bounds, "base head", "") != nil {
			return fmt.Errorf("invalid range scope")
		}
	default:
		return fmt.Errorf("unknown snapshot scope")
	}
	return nil
}

func validateSnapshotFields(m map[string]any) error {
	if err := checkSnapshotKeys(m, "schemaVersion scope key files baseFiles uncoveredFiles executionRoot baselineRoot gaps dirtyDigest sourceCache executionPolicy"); err != nil {
		return err
	}
	if err := snapshotTextFields(m, "key executionRoot baselineRoot dirtyDigest executionPolicy", ""); err != nil {
		return err
	}
	validateFile := func(raw any) bool {
		f, ok := raw.(map[string]any)
		if !ok || len(f) != 3 || snapshotTextFields(f, "mode digest", "") != nil {
			return false
		}
		_, ok = numberAny(f["bytes"])
		return ok
	}
	for _, k := range []string{"files", "baseFiles", "uncoveredFiles"} {
		raw, present := m[k]
		if !present && k == "uncoveredFiles" {
			continue
		}
		rows, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("snapshot %s is not an object", k)
		}
		for _, row := range rows {
			if k != "uncoveredFiles" {
				if !validateFile(row) {
					return fmt.Errorf("invalid snapshot file in %s", k)
				}
				continue
			}
			sides, ok := row.(map[string]any)
			if !ok || checkSnapshotKeys(sides, "selected base") != nil {
				return fmt.Errorf("invalid uncovered file")
			}
			for _, side := range sides {
				if side != nil && !validateFile(side) {
					return fmt.Errorf("invalid uncovered file metadata")
				}
			}
		}
	}
	if raw, exists := m["sourceCache"]; exists {
		stats, ok := raw.(map[string]any)
		if !ok || snapshotTextFields(stats, "mode", "unavailableReason") != nil {
			return fmt.Errorf("invalid snapshot source cache")
		}
		for _, k := range strings.Fields("immutableBlobHits misses verifiedBytes contentHits factHits rejectedEntries skippedWrites maxBytes storageBytes storageEntries evictions") {
			if _, ok := numberAny(stats[k]); !ok {
				return fmt.Errorf("invalid snapshot source cache count %s", k)
			}
		}
	}
	return nil
}
