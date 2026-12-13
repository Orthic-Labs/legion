package legioncli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/audit"
)

type debtSnapshotFile struct {
	Digest string `json:"digest"`
	Bytes  int64  `json:"bytes"`
	Mode   string `json:"mode"`
}

type debtSnapshotManifest struct {
	Scope struct {
		SchemaVersion int `json:"schemaVersion"`
	} `json:"scope"`
	SchemaVersion   int                         `json:"schemaVersion"`
	Files           map[string]debtSnapshotFile `json:"files"`
	BaseFiles       map[string]debtSnapshotFile `json:"baseFiles"`
	ExecutionRoot   string                      `json:"executionRoot"`
	BaselineRoot    string                      `json:"baselineRoot"`
	ExecutionPolicy string                      `json:"executionPolicy"`
}

type debtSnapshot struct {
	root  string
	files map[string]debtSnapshotFile
}

func debtSafeSnapshotPath(name string) bool {
	if !filepath.IsLocal(name) || strings.Contains(name, ":") || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00") {
		return false
	}
	parts := strings.Split(name, "/")
	if strings.HasSuffix(parts[0], ":") {
		return false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func debtCanonical(path string) (string, error) {
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(p), nil
}

func debtSnapshotRead(root, name string, expected debtSnapshotFile) ([]byte, error) {
	if !debtSafeSnapshotPath(name) {
		return nil, fmt.Errorf("invalid snapshot path: %s", name)
	}
	parts := strings.Split(name, "/")
	current := root
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("snapshot path uses symlink: %s", name)
		}
		if i < len(parts)-1 && !info.IsDir() {
			return nil, fmt.Errorf("snapshot path parent is not directory: %s", name)
		}
	}
	info, err := os.Lstat(current)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("snapshot path is not regular: %s", name)
	}
	if info.Size() != expected.Bytes {
		return nil, fmt.Errorf("snapshot length changed: %s", name)
	}
	// Git mode describes source, while snapshot files are materialized
	// read-only on both platforms. Validate mode in the manifest only.
	f, err := os.Open(current)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("snapshot identity changed: %s", name)
	}
	if expected.Bytes > 4<<20 {
		h := sha256.New()
		n, err := io.CopyN(h, f, expected.Bytes)
		var extra [1]byte
		_, end := f.Read(extra[:])
		if err != nil || end != io.EOF || n != expected.Bytes || expected.Digest != "sha256:"+hex.EncodeToString(h.Sum(nil)) {
			return nil, fmt.Errorf("snapshot digest changed: %s", name)
		}
		return nil, nil
	}
	b, err := io.ReadAll(io.LimitReader(f, expected.Bytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) != expected.Bytes {
		return nil, fmt.Errorf("snapshot bytes changed: %s", name)
	}
	h := sha256.Sum256(b)
	if expected.Digest != "sha256:"+hex.EncodeToString(h[:]) {
		return nil, fmt.Errorf("snapshot digest changed: %s", name)
	}
	return b, nil
}

func debtSnapshotVerifyTree(root string, files map[string]debtSnapshotFile) error {
	actual := make(map[string]bool)
	expectedDirs := make(map[string]bool)
	for name := range files {
		parts := strings.Split(name, "/")
		for i := 1; i < len(parts); i++ {
			expectedDirs[strings.Join(parts[:i], "/")] = true
		}
	}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 || (!entry.IsDir() && !info.Mode().IsRegular()) {
			return fmt.Errorf("snapshot contains non-regular entry: %s", name)
		}
		if entry.IsDir() {
			if !expectedDirs[name] {
				return fmt.Errorf("snapshot path set differs from sealed manifest: %s", name)
			}
			return nil
		}
		if name == ".git" || name == ".legion-audit-snapshot" {
			return nil
		}
		expected, ok := files[name]
		if !ok {
			return fmt.Errorf("snapshot path set differs from sealed manifest: %s", name)
		}
		actual[name] = true
		if _, err := debtSnapshotRead(root, name, expected); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(actual) != len(files) {
		return fmt.Errorf("snapshot path set differs from sealed manifest")
	}
	return nil
}

func debtSnapshotMarker(root, name, want string) error {
	path := filepath.Join(root, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("snapshot marker is not regular: %s", path)
	}
	b, err := readQualityFile(path, 64)
	if err != nil || string(b) != want {
		return fmt.Errorf("snapshot marker changed: %s", path)
	}
	return nil
}

func debtFrozenSnapshot(root string) (*debtSnapshot, error) {
	marker := filepath.Join(root, ".legion-audit-snapshot")
	info, err := os.Lstat(marker)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not inspect Audit snapshot marker: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Audit snapshot marker must be a regular file")
	}
	markerBytes, err := readQualityFile(marker, 64)
	if err != nil || string(markerBytes) != "1\n" {
		return nil, fmt.Errorf("Audit snapshot marker has an unsupported identity")
	}
	canonicalRoot, err := debtCanonical(root)
	if err != nil {
		return nil, fmt.Errorf("could not resolve Audit snapshot root: %w", err)
	}
	manifestPath := filepath.Join(filepath.Dir(canonicalRoot), "manifest.json")
	raw, err := verifyRead(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("could not read Audit snapshot manifest: %w", err)
	}
	if audit.ValidateEvidenceJSON(raw) != nil {
		return nil, fmt.Errorf("invalid snapshot manifest JSON")
	}
	var manifest debtSnapshotManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("invalid Audit snapshot manifest: %w", err)
	}
	if manifest.SchemaVersion != 1 || manifest.Scope.SchemaVersion != 1 || manifest.ExecutionPolicy != "read-only-no-project-execution-without-host-isolation" {
		return nil, fmt.Errorf("unsupported Audit snapshot manifest")
	}
	parent := filepath.Dir(canonicalRoot)
	if !filepath.IsAbs(manifest.ExecutionRoot) || !filepath.IsAbs(manifest.BaselineRoot) || pathContainsSymlink(manifest.ExecutionRoot) || pathContainsSymlink(manifest.BaselineRoot) {
		return nil, fmt.Errorf("invalid snapshot roots")
	}
	selected, err := debtCanonical(manifest.ExecutionRoot)
	if err != nil {
		return nil, fmt.Errorf("invalid snapshot execution root: %w", err)
	}
	base, err := debtCanonical(manifest.BaselineRoot)
	if err != nil {
		return nil, fmt.Errorf("invalid snapshot baseline root: %w", err)
	}
	if selected != filepath.Join(parent, "selected") || base != filepath.Join(parent, "base") || manifest.Files == nil || manifest.BaseFiles == nil {
		return nil, fmt.Errorf("snapshot roots do not match manifest location")
	}
	var files map[string]debtSnapshotFile
	switch canonicalRoot {
	case selected:
		files = manifest.Files
	case base:
		files = manifest.BaseFiles
	default:
		return nil, fmt.Errorf("Audit snapshot root does not match its validated manifest")
	}
	if files == nil {
		return nil, fmt.Errorf("Audit snapshot manifest has no files")
	}
	for _, snapshotRoot := range []string{selected, base} {
		if err := debtSnapshotMarker(snapshotRoot, ".git", "immutable-audit-snapshot\n"); err != nil {
			return nil, err
		}
		if err := debtSnapshotMarker(snapshotRoot, ".legion-audit-snapshot", "1\n"); err != nil {
			return nil, err
		}
	}
	for dir, entries := range map[string]map[string]debtSnapshotFile{selected: manifest.Files, base: manifest.BaseFiles} {
		for name, expected := range entries {
			if !debtSafeSnapshotPath(name) || expected.Bytes < 0 || expected.Digest == "" || !oneOf(expected.Mode, "100644", "100755") {
				return nil, fmt.Errorf("invalid snapshot file entry: %s", name)
			}
		}
		if err := debtSnapshotVerifyTree(dir, entries); err != nil {
			return nil, err
		}
	}
	return &debtSnapshot{root: canonicalRoot, files: files}, nil
}
