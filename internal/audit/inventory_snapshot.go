package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type snapshotPlan struct {
	RepositoryID        string
	InventoryGeneration string
	InventoryDigest     string
	SnapshotKey         string
	SnapshotManifest    string
}

type snapshotFile struct {
	Digest string `json:"digest"`
	Bytes  uint64 `json:"bytes"`
	Mode   string `json:"mode"`
}

type snapshotUncoveredMeta struct {
	Bytes  uint64 `json:"bytes"`
	Digest string `json:"digest"`
	Mode   string `json:"mode"`
}

type snapshotUncovered struct {
	Selected *snapshotUncoveredMeta `json:"selected"`
	Base     *snapshotUncoveredMeta `json:"base"`
}

type snapshotManifest struct {
	SchemaVersion int                          `json:"schemaVersion"`
	Key           string                       `json:"key"`
	Files         map[string]snapshotFile      `json:"files"`
	BaseFiles     map[string]snapshotFile      `json:"baseFiles"`
	Uncovered     map[string]snapshotUncovered `json:"uncoveredFiles"`
	ExecutionRoot string                       `json:"executionRoot"`
	BaselineRoot  string                       `json:"baselineRoot"`
	Gaps          []string                     `json:"gaps"`
	DirtyDigest   string                       `json:"dirtyDigest"`

	Scope struct {
		SchemaVersion int      `json:"schemaVersion"`
		ChangedPaths  []string `json:"changedPaths"`
	} `json:"scope"`
	ExecutionPolicy string `json:"executionPolicy"`
}

// CollectSnapshotInventory consumes only a verified plan's sealed snapshot.
// Every manifest path and root must remain below root; live repository walks
// and Git are deliberately not consulted.
func CollectSnapshotInventory(ctx context.Context, root string, verifiedPlan []byte) ([]byte, error) {
	return collectSnapshotInventory(ctx, root, verifiedPlan, nil)
}

func snapshotHistorySource(ctx context.Context, root string, plan []byte) (string, error) {
	var source string
	_, err := collectSnapshotInventory(ctx, root, plan, &source)
	if err != nil || source == "" {
		return "", fmt.Errorf("invalid snapshot source")
	}
	return source, nil
}

func collectSnapshotInventory(ctx context.Context, root string, verifiedPlan []byte, source *string) ([]byte, error) {
	if ctx == nil {
		return nil, fmt.Errorf("snapshot inventory context is nil")
	}
	plan, err := parseSnapshotPlan(verifiedPlan)
	if err != nil {
		return nil, err
	}
	if plan.SnapshotManifest == "" || plan.SnapshotKey == "" {
		return nil, fmt.Errorf("snapshot manifest and key are required")
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("could not resolve snapshot root: %w", err)
	}
	if st, e := os.Stat(base); e != nil || !st.IsDir() {
		return nil, fmt.Errorf("snapshot root must be a directory")
	}
	// Native plans name the selected tree. Only its fixed parent manifest
	// and sibling baseline are eligible when the caller supplied that tree.
	if filepath.Base(base) != "selected" || filepath.Clean(plan.RepositoryID) != base {
		return nil, fmt.Errorf("snapshot selected root differs from signed repository")
	}
	base = filepath.Dir(base)
	manifestPath, err := confinedPath(base, plan.SnapshotManifest)
	if err != nil {
		return nil, fmt.Errorf("snapshot manifest: %w", err)
	}
	if manifestPath != filepath.Join(base, "manifest.json") {
		return nil, fmt.Errorf("snapshot manifest is not adjacent to selected tree")
	}
	manifestBytes, err := readConfined(base, manifestPath, 64<<20)
	if err != nil {
		return nil, fmt.Errorf("snapshot manifest: %w", err)
	}
	var m snapshotManifest
	docFields, err := decodeVerifyDocument(manifestBytes)
	if err != nil || json.Unmarshal(manifestBytes, &m) != nil || m.SchemaVersion != 1 || m.Scope.SchemaVersion != 1 || m.Files == nil || m.BaseFiles == nil || m.DirtyDigest == "" {
		return nil, fmt.Errorf("invalid snapshot schema")
	}
	if err := validateSnapshotFields(docFields); err != nil {
		return nil, err
	}
	if err := validateSnapshotScope(docFields["scope"], m.Scope.ChangedPaths); err != nil {
		return nil, fmt.Errorf("invalid snapshot scope: %w", err)
	}
	if err := validateSnapshotStrings(docFields["gaps"], "gaps"); err != nil {
		return nil, err
	}
	if raw, ok := docFields["dirtyDigest"].(string); !ok || raw == "" || raw != m.DirtyDigest {
		return nil, fmt.Errorf("invalid snapshot dirty digest")
	}
	identity := []any{1, docFields["scope"], docFields["files"], docFields["baseFiles"]}
	if len(m.Uncovered) > 0 {
		identity = append(identity, docFields["uncoveredFiles"])
	}
	identity = append(identity, docFields["dirtyDigest"], docFields["gaps"], "read-only-no-project-execution")
	key, err := CanonicalEvidenceDigest(marshalRuntimeJSON(identity))
	if err != nil || m.Key != key {
		return nil, fmt.Errorf("snapshot key differs from manifest")
	}
	if m.Key != plan.SnapshotKey || m.ExecutionPolicy != "read-only-no-project-execution-without-host-isolation" {
		return nil, fmt.Errorf("snapshot identity or execution policy mismatch")
	}
	selectedRoot, err := confinedPath(base, m.ExecutionRoot)
	if err != nil {
		return nil, fmt.Errorf("selected root: %w", err)
	}
	baseRoot, err := confinedPath(base, m.BaselineRoot)
	if err != nil {
		return nil, fmt.Errorf("baseline root: %w", err)
	}
	if selectedRoot != filepath.Join(base, "selected") || baseRoot != filepath.Join(base, "base") {
		return nil, fmt.Errorf("snapshot roots differ from manifest location")
	}
	for path, meta := range m.Uncovered {
		if meta.Base == nil && meta.Selected == nil || !stringSet(docFields["gaps"])["oversized-file:"+path] {
			return nil, fmt.Errorf("unbound oversize path")
		}
		for side, item := range map[string]*snapshotUncoveredMeta{"base": meta.Base, "selected": meta.Selected} {
			if item == nil {
				continue
			}
			files := m.Files
			if side == "base" {
				files = m.BaseFiles
			}
			if _, overlap := files[path]; overlap || validateUncovered(path, item) != nil {
				return nil, fmt.Errorf("invalid oversize snapshot file")
			}
		}
	}
	if err := verifySnapshotSet(selectedRoot, m.Files); err != nil {
		return nil, fmt.Errorf("selected snapshot: %w", err)
	}
	if err := verifySnapshotSet(baseRoot, m.BaseFiles); err != nil {
		return nil, fmt.Errorf("base snapshot: %w", err)
	}
	entries := make([]inventoryEntryDoc, 0, len(m.Files)+len(m.Uncovered))
	for path, file := range m.Files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := readSnapshotFile(selectedRoot, path, file.Bytes)
		if err != nil {
			return nil, fmt.Errorf("selected %s: %w", path, err)
		}
		if blobContentDigest(data) != file.Digest {
			return nil, fmt.Errorf("selected digest mismatch: %s", path)
		}
		entries = append(entries, snapshotEntry(path, data, file.Digest))
	}
	for path, u := range m.Uncovered {
		if u.Selected != nil {
			if err := validateUncovered(path, u.Selected); err != nil {
				return nil, err
			}
			entries = append(entries, snapshotOversizeEntry(path, u.Selected))
		}
	}
	for _, path := range m.Scope.ChangedPaths {
		if _, ok := m.Files[path]; ok {
			continue
		}
		if u := m.Uncovered[path]; u.Selected != nil {
			continue
		}
		if _, ok := m.Uncovered[path]; ok && m.Uncovered[path].Base == nil {
			continue
		}
		if _, ok := m.BaseFiles[path]; !ok {
			if u := m.Uncovered[path]; u.Base == nil {
				continue
			}
		}
		if u := m.Uncovered[path]; u.Base != nil {
			if err := validateUncovered(path, u.Base); err != nil {
				return nil, err
			}
			entries = append(entries, snapshotOversizeEntry(path, u.Base))
			continue
		}
		file := m.BaseFiles[path]
		data, err := readSnapshotFile(baseRoot, path, file.Bytes)
		if err != nil {
			return nil, fmt.Errorf("deleted %s: %w", path, err)
		}
		if blobContentDigest(data) != file.Digest {
			return nil, fmt.Errorf("deleted digest mismatch: %s", path)
		}
		entries = append(entries, snapshotEntry(path, data, file.Digest))
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	doc := inventoryDoc{RepositoryID: plan.RepositoryID, Generation: plan.InventoryGeneration, Entries: entries}
	sum := sha256.Sum256(canonicalInventoryTuple(&doc))
	doc.Digest = "sha256:" + hex.EncodeToString(sum[:])
	if doc.Digest != plan.InventoryDigest {
		return nil, fmt.Errorf("snapshot inventory digest does not match plan")
	}
	out, err := json.Marshal(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &doc})
	if err != nil {
		return nil, err
	}
	if err := verifyInventoryDigest(out, doc.Digest); err != nil {
		return nil, err
	}
	if source != nil {
		*source, _ = nestedString(docFields, "scope", "sourceRoot")
	}
	return out, nil
}

func validateSnapshotScope(raw any, changedPaths []string) error {
	scope, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("scope must be an object")
	}
	if err := validateResolvedScope(scope); err != nil {
		return err
	}
	version, ok := scope["schemaVersion"].(json.Number)
	if !ok || version != "1" {
		return fmt.Errorf("scope schema version must be 1")
	}
	paths, ok := scope["changedPaths"].([]any)
	if !ok || len(paths) != len(changedPaths) {
		return fmt.Errorf("scope changedPaths must be a string array")
	}
	for i, value := range paths {
		path, ok := value.(string)
		if !ok || path == "" || !filepath.IsLocal(filepath.FromSlash(path)) || path != changedPaths[i] {
			return fmt.Errorf("scope changedPaths contains invalid path")
		}
	}
	return nil
}

func validateSnapshotStrings(raw any, name string) error {
	values, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("snapshot %s must be a string array", name)
	}
	for _, value := range values {
		if _, ok := value.(string); !ok {
			return fmt.Errorf("snapshot %s must be a string array", name)
		}
	}
	return nil
}

func parseSnapshotPlan(raw []byte) (snapshotPlan, error) {
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil {
		return snapshotPlan{}, fmt.Errorf("verified plan is malformed")
	}
	outer := top
	var native map[string]json.RawMessage
	top = nil
	if json.Unmarshal(outer["nativePlan"], &native) != nil || json.Unmarshal(native["plan"], &top) != nil {
		return snapshotPlan{}, fmt.Errorf("missing signed plan")
	}
	var p snapshotPlan
	p.RepositoryID = jsonString(top["repositoryId"])
	p.InventoryGeneration = jsonString(top["inventoryGeneration"])
	p.InventoryDigest = jsonString(top["inventoryDigest"])
	var review map[string]json.RawMessage
	_ = json.Unmarshal(top["reviewContext"], &review)
	if len(review) == 0 {
		var metadata map[string]json.RawMessage
		_ = json.Unmarshal(top["metadata"], &metadata)
		_ = json.Unmarshal(metadata["reviewContext"], &review)
	}
	if len(review) == 0 {
		_ = json.Unmarshal(outer["reviewContext"], &review)
	}
	p.SnapshotKey = jsonString(review["snapshotKey"])
	p.SnapshotManifest = jsonString(review["snapshotManifest"])
	return p, nil
}
func jsonString(raw json.RawMessage) string { var s string; _ = json.Unmarshal(raw, &s); return s }
func confinedPath(root, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("path is empty")
	}
	p := name
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, filepath.FromSlash(p))
	}
	p, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", err
	}
	if real, rootErr := filepath.EvalSymlinks(root); rootErr == nil {
		root = real
	}
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("path escapes authorized root")
	}
	return p, nil
}
func readConfined(root, path string, cap int64) ([]byte, error) {
	p, err := confinedPath(root, path)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(root, p)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("snapshot file outside root")
	}
	info, err := os.Lstat(p)
	if err != nil || !info.Mode().IsRegular() || info.Size() > cap {
		return nil, fmt.Errorf("invalid snapshot file")
	}
	f, err := os.OpenInRoot(root, rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(info, st) || !st.Mode().IsRegular() {
		return nil, fmt.Errorf("snapshot file identity changed")
	}
	data, err := io.ReadAll(io.LimitReader(f, cap+1))
	if err != nil || int64(len(data)) != info.Size() {
		return nil, fmt.Errorf("snapshot file size changed")
	}
	return data, nil
}
func readSnapshotFile(root, rel string, n uint64) ([]byte, error) {
	if n > inventoryReadLimit {
		return nil, fmt.Errorf("file exceeds readable cap")
	}
	p, err := confinedPath(root, rel)
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(p)
	if err != nil || !st.Mode().IsRegular() {
		return nil, fmt.Errorf("file is not regular")
	}
	if uint64(st.Size()) != n {
		return nil, fmt.Errorf("file size changed")
	}
	return readConfined(root, p, int64(n))
}
func verifySnapshotSet(root string, files map[string]snapshotFile) error {
	for name, want := range map[string]string{".git": "immutable-audit-snapshot\n", ".legion-audit-snapshot": "1\n"} {
		marker := filepath.Join(root, name)
		info, err := os.Lstat(marker)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("snapshot isolation marker missing")
		}
		raw, err := readConfined(root, marker, 128)
		if err != nil || string(raw) != want {
			return fmt.Errorf("snapshot isolation marker changed")
		}
	}
	dirs := map[string]bool{}
	for name := range files {
		for parent := filepath.Dir(filepath.FromSlash(name)); parent != "." && parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			dirs[filepath.ToSlash(parent)] = true
		}
	}
	actual := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || !filepath.IsLocal(rel) {
			return fmt.Errorf("path escapes snapshot root")
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if !dirs[rel] {
				return fmt.Errorf("unexpected snapshot directory: %s", rel)
			}
			delete(dirs, rel)
			return nil
		}
		if rel == ".git" || rel == ".legion-audit-snapshot" {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
			return fmt.Errorf("snapshot contains non-regular entry: %s", rel)
		}
		info, err := d.Info()
		if err != nil || uint64(info.Size()) != files[rel].Bytes {
			return fmt.Errorf("snapshot length changed: %s", rel)
		}
		actual[rel] = true
		return nil
	})
	if err != nil {
		return err
	}
	if len(dirs) != 0 || len(actual) != len(files) {
		return fmt.Errorf("snapshot path set differs from manifest")
	}
	for path := range files {
		if !actual[path] {
			return fmt.Errorf("snapshot path set differs from manifest: %s", path)
		}
	}
	return nil
}
func snapshotEntry(path string, data []byte, digest string) inventoryEntryDoc {
	entry := inventoryEntryDoc{Path: path, Symbols: []string{}, Dependencies: inventoryDependencies(filepath.Base(path), data), PackageScripts: []string{}, SourceFile: inventorySourcePath(path), Digest: &digest}
	if filepath.Base(path) == "package.json" {
		var doc struct{ Scripts map[string]json.RawMessage }
		if json.Unmarshal(data, &doc) == nil {
			for name := range doc.Scripts {
				entry.PackageScripts = append(entry.PackageScripts, name)
			}
			sort.Strings(entry.PackageScripts)
		}
	}
	return entry
}
func snapshotOversizeEntry(path string, m *snapshotUncoveredMeta) inventoryEntryDoc {
	d := "oversize:" + fmt.Sprintf("%d:%s", m.Bytes, m.Digest)
	return inventoryEntryDoc{Path: path, Symbols: []string{}, Dependencies: []string{}, PackageScripts: []string{}, SourceFile: inventorySourcePath(path), Digest: &d}
}
func validateUncovered(path string, m *snapshotUncoveredMeta) error {
	format, oid, _ := strings.Cut(m.Digest, ":")
	if (m.Mode != "100644" && m.Mode != "100755") || m.Bytes <= inventoryReadLimit || !filepath.IsLocal(filepath.FromSlash(path)) || checkGitOID(format, oid) != nil {
		return fmt.Errorf("invalid uncovered snapshot metadata: %s", path)
	}
	return nil
}

func CollectPlanInventory(ctx context.Context, root string, verifiedPlan []byte) ([]byte, error) {
	plan, err := parseSnapshotPlan(verifiedPlan)
	if err != nil {
		return nil, err
	}
	if plan.SnapshotKey != "" || plan.SnapshotManifest != "" {
		return CollectSnapshotInventory(ctx, root, verifiedPlan)
	}
	return CollectAuditInventory(ctx, root, plan.RepositoryID, plan.InventoryGeneration)
}
