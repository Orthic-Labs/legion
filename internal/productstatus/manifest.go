// Package productstatus validates a release manifest against local release inputs.
package productstatus

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const (
	rightKitAXVersion = "0.2.1"
	rightKitAXCommit  = "4c1a414269d8ffdb95b4b1e685440bd34784b41b"
)

type Manifest struct {
	ReleaseVersion          string              `json:"releaseVersion"`
	Runtime                 RuntimeIdentity     `json:"runtime"`
	CapabilityCatalogSHA256 string              `json:"capabilityCatalogSha256"`
	MCPToolSchemaSHA256     string              `json:"mcpToolSchemaSha256"`
	DeclarativeAssetsSHA256 string              `json:"declarativeAssetsSha256"`
	StateSchemaVersion      uint32              `json:"stateSchemaVersion"`
	RightKitAX              RightKitAXIdentity  `json:"rightkitAx"`
	PortableCoreSHA256      *string             `json:"portableCoreSha256,omitempty"`
	PluginSHA256            *string             `json:"pluginSha256,omitempty"`
	NativeMarketplaces      *NativeMarketplaces `json:"nativeMarketplaces,omitempty"`
	SourceRevision          *string             `json:"sourceRevision,omitempty"`
}

type RuntimeIdentity struct {
	Platform     string `json:"platform"`
	Architecture string `json:"architecture"`
	SHA256       string `json:"sha256"`
	Provenance   string `json:"provenance"`
}
type RightKitAXIdentity struct {
	Version      string `json:"version"`
	SourceCommit string `json:"sourceCommit"`
}
type NativeMarketplaces struct {
	Name       string                  `json:"name"`
	Plugin     string                  `json:"plugin"`
	SourcePath string                  `json:"sourcePath"`
	Files      []NativeMarketplaceFile `json:"files"`
}
type NativeMarketplaceFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type BindingInputs struct {
	Version, Executable, Provenance, CatalogPath, SchemaPath, AssetsPath, AssetsKind string
}

func loadManifest(path string) (Manifest, error) {
	var m Manifest
	if err := readStrict(path, &m); err != nil {
		return m, err
	}
	if err := validateManifest(m, path); err != nil {
		return m, err
	}
	return m, nil
}

func verifyBinding(m Manifest, in BindingInputs) error {
	if err := validateManifest(m, "release.json"); err != nil {
		return err
	}
	if m.StateSchemaVersion != 1 {
		return mismatch("state schema version")
	}
	if m.ReleaseVersion != in.Version {
		return mismatch("release version")
	}
	if m.Runtime.Provenance != in.Provenance {
		return mismatch("runtime provenance")
	}
	if err := verifyRuntime(m, in.Executable); err != nil {
		return err
	}
	if err := verifyFile("capability catalog", m.CapabilityCatalogSHA256, in.CatalogPath); err != nil {
		return err
	}
	if err := verifyFile("MCP tool schema", m.MCPToolSchemaSHA256, in.SchemaPath); err != nil {
		return err
	}
	var got string
	var err error
	switch in.AssetsKind {
	case "file":
		got, err = fileDigest(in.AssetsPath)
	case "directory":
		got, err = directoryDigest(in.AssetsPath)
	default:
		return fmt.Errorf("assets kind must be file or directory")
	}
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, m.DeclarativeAssetsSHA256) {
		return mismatch("declarative assets digest")
	}
	return nil
}

func fileDigest(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

func validateManifest(m Manifest, path string) error {
	if !semver(m.ReleaseVersion) {
		return fmt.Errorf("%s: releaseVersion must be major.minor.patch", path)
	}
	if strings.TrimSpace(m.Runtime.Platform) == "" || strings.TrimSpace(m.Runtime.Architecture) == "" || strings.TrimSpace(m.Runtime.Provenance) == "" {
		return fmt.Errorf("%s: runtime identity is incomplete", path)
	}
	for name, value := range map[string]string{"runtime.sha256": m.Runtime.SHA256, "capabilityCatalogSha256": m.CapabilityCatalogSHA256, "mcpToolSchemaSha256": m.MCPToolSchemaSHA256, "declarativeAssetsSha256": m.DeclarativeAssetsSHA256} {
		if !digest(value) {
			return fmt.Errorf("%s: %s must be SHA-256 hex", path, name)
		}
	}
	if m.RightKitAX.Version != rightKitAXVersion || m.RightKitAX.SourceCommit != rightKitAXCommit {
		return errors.New("manifest RightKit AX identity is not frozen")
	}
	if m.PortableCoreSHA256 != nil && !digest(*m.PortableCoreSHA256) {
		return fmt.Errorf("%s: invalid portableCoreSha256", path)
	}
	if m.SourceRevision != nil && !sha40(*m.SourceRevision) {
		return fmt.Errorf("%s: sourceRevision must be lowercase 40-character hex", path)
	}
	if (m.PluginSHA256 == nil) != (m.NativeMarketplaces == nil) {
		return fmt.Errorf("%s: pluginSha256 and nativeMarketplaces must appear together", path)
	}
	if m.PluginSHA256 != nil && !digest(*m.PluginSHA256) {
		return fmt.Errorf("%s: pluginSha256 must be SHA-256 hex", path)
	}
	if m.NativeMarketplaces != nil {
		n := m.NativeMarketplaces
		if n.Name != "legion-installed" || n.Plugin != "legion" || n.SourcePath != "./plugin" || len(n.Files) == 0 {
			return fmt.Errorf("%s: invalid nativeMarketplaces identity", path)
		}
		for _, f := range n.Files {
			parts := strings.Split(f.Path, "/")
			badPart := f.Path == "" || filepath.IsAbs(f.Path)
			for _, part := range parts {
				if part == "" || part == ".." {
					badPart = true
				}
			}
			if badPart || !digest(f.SHA256) {
				return fmt.Errorf("%s: invalid native marketplace file", path)
			}
		}
	}
	return nil
}

func semver(v string) bool {
	if end := strings.IndexAny(v, "-+"); end >= 0 {
		v = v[:end]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return false
	}
	for _, x := range parts {
		if x == "" {
			return false
		}
		for _, c := range x {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}
func digest(v string) bool {
	if len(v) != 64 {
		return false
	}
	_, err := hex.DecodeString(v)
	return err == nil
}
func sha40(v string) bool {
	if len(v) != 40 {
		return false
	}
	for _, c := range v {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func mismatch(s string) error { return fmt.Errorf("%s mismatch", s) }
func verifyFile(name, want, path string) error {
	if path == "" {
		return fmt.Errorf("%s path is empty", name)
	}
	got, err := fileDigest(path)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, want) {
		return mismatch(name + " digest")
	}
	return nil
}
func runtimeIdentity() (string, string) {
	p := runtime.GOOS
	if p == "darwin" {
		p = "macos"
	}
	a := runtime.GOARCH
	if a == "amd64" {
		a = "x86_64"
	}
	if a == "arm64" {
		if p == "windows" {
			a = "arm64"
		} else {
			a = "aarch64"
		}
	}
	return p, a
}

func directoryDigest(root string) (string, error) {
	st, err := os.Lstat(root)
	if err != nil {
		return "", err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("assets must be non-symlink directory")
	}
	var paths []string
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if path != root && d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("assets may not contain symlinks")
		}
		if path != root && !d.IsDir() {
			if !d.Type().IsRegular() {
				return fmt.Errorf("asset is not a regular file")
			}
			r, _ := filepath.Rel(root, path)
			paths = append(paths, filepath.ToSlash(r))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	b := sha256.New()
	for _, p := range paths {
		x, e := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if e != nil {
			return "", e
		}
		b.Write([]byte(p))
		b.Write([]byte{0})
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(x)))
		b.Write(n[:])
		b.Write(x)
	}
	return hex.EncodeToString(b.Sum(nil)), nil
}

func verifyRuntime(m Manifest, executable string) error {
	platform, arch := runtimeIdentity()
	if m.Runtime.Platform != platform {
		return mismatch("runtime platform")
	}
	if m.Runtime.Architecture != arch {
		return mismatch("runtime architecture")
	}
	return verifyFile("runtime", m.Runtime.SHA256, executable)
}
