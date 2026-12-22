package audit

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	registrydata "github.com/Orthic-Labs/legion/src/registry"
)

// The pinned Biome 2.6.2 arm64 executable alone is over 69 MiB.
const jsDistributionMaxBytes = 128 << 20

var ErrJSDistribution = errors.New("javascript native distribution rejected")

type jsDistributionPinFile struct {
	Linters map[string]struct {
		Version string `json:"version"`
		Assets  map[string]struct {
			Name   string `json:"name"`
			URL    string `json:"url"`
			Digest string `json:"digest"`
			Kind   string `json:"kind"`
		} `json:"assets"`
	} `json:"linters"`
}

// ResolveJSDistribution validates a caller-supplied native asset against the
// release-owned pin. Archives are inspected in memory and only their one
// exact linter binary is written to a private temporary directory.
func ResolveJSDistribution(linter JSLinter, absoluteAssetPath string) (JSDistribution, func(), error) {
	var evidence JSDistribution
	path, version, hash, cleanup, err := resolveJSAsset(linter, absoluteAssetPath, &evidence)
	if err != nil {
		return JSDistribution{}, cleanup, err
	}
	evidence.linter = linter
	evidence.executable, evidence.version, evidence.executableDigest = path, version, hash
	return evidence, cleanup, nil
}

// Unexported fields keep the archive attestation tied to its verified binary.
type JSDistribution struct {
	linter                                                                  JSLinter
	executable, version, executableDigest, distributionDigest, pinnedDigest string
}

func resolveJSAsset(linter JSLinter, absoluteAssetPath string, evidence *JSDistribution) (executable, version, executableDigest string, cleanup func(), err error) {
	cleanup = func() {}
	if !linter.Known() || absoluteAssetPath == "" || !filepath.IsAbs(absoluteAssetPath) || strings.ContainsRune(absoluteAssetPath, 0) {
		return "", "", "", cleanup, ErrJSDistribution
	}
	pins, err := loadJSDistributionPins()
	if err != nil {
		return "", "", "", cleanup, fmt.Errorf("%w: pins: %v", ErrJSDistribution, err)
	}
	platform := jsDistributionPlatform(runtime.GOOS, runtime.GOARCH)
	linterPin, ok := pins.Linters[string(linter)]
	asset, okAsset := linterPin.Assets[platform]
	if !ok || !okAsset || linterPin.Version == "" || asset.Name == "" || asset.Kind == "" || !jsIsSha256Digest(asset.Digest) {
		return "", "", "", cleanup, fmt.Errorf("%w: unsupported platform or malformed pin", ErrJSDistribution)
	}
	data, err := readJSDistributionAsset(absoluteAssetPath)
	if err != nil {
		return "", "", "", cleanup, fmt.Errorf("%w: asset: %v", ErrJSDistribution, err)
	}
	evidence.distributionDigest = jsDistributionDigest(data)
	evidence.pinnedDigest = asset.Digest
	if evidence.distributionDigest != evidence.pinnedDigest {
		return "", "", "", cleanup, fmt.Errorf("%w: asset digest mismatch", ErrJSDistribution)
	}
	if linter == JSLinterBiome && asset.Kind == "binary" {
		return writeJSDistributionBinary(data, linterPin.Version, cleanup)
	}
	if linter != JSLinterOxlint || asset.Kind != "archive" {
		return "", "", "", cleanup, ErrJSDistribution
	}
	binaryName := "oxlint"
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}
	kind := asset.Kind
	switch {
	case strings.HasSuffix(asset.Name, ".zip"):
		kind = "zip"
	case strings.HasSuffix(asset.Name, ".tar.gz"):
		kind = "archive"
	default:
		return "", "", "", cleanup, ErrJSDistribution
	}
	// Some releases retain the platform triple in the executable name.
	// Only exact names derived from the verified pin are admissible.
	stem := strings.TrimSuffix(strings.TrimSuffix(asset.Name, ".tar.gz"), ".zip")
	binary, err := extractJSDistributionArchive(data, kind, binaryName, stem+filepath.Ext(binaryName))
	if err != nil {
		return "", "", "", cleanup, fmt.Errorf("%w: archive: %v", ErrJSDistribution, err)
	}
	return writeJSDistributionBinary(binary, linterPin.Version, cleanup)
}

func loadJSDistributionPins() (jsDistributionPinFile, error) {
	raw, err := fs.ReadFile(registrydata.Files(), "native-lint-pins.json")
	if err != nil || len(raw) > jsDistributionMaxBytes {
		return jsDistributionPinFile{}, errors.New("bounded pin read failed")
	}
	var pins jsDistributionPinFile
	if err := json.Unmarshal(raw, &pins); err != nil {
		return jsDistributionPinFile{}, err
	}
	return pins, nil
}
func readJSDistributionAsset(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() < 0 || info.Size() > jsDistributionMaxBytes {
		return nil, errors.New("asset is not a bounded regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return nil, ErrJSDistribution
	}
	b, err := io.ReadAll(io.LimitReader(f, jsDistributionMaxBytes+1))
	if err != nil || len(b) > jsDistributionMaxBytes {
		return nil, errors.New("asset read exceeded bound")
	}
	return b, nil
}

func extractJSDistributionArchive(data []byte, kind string, binaryNames ...string) ([]byte, error) {
	var found []byte
	foundCount := 0
	accept := func(name string, mode os.FileMode, r io.Reader) error {
		if !slices.Contains(binaryNames, filepath.Base(filepath.ToSlash(name))) || mode&os.ModeSymlink != 0 || !mode.IsRegular() {
			return nil
		}
		foundCount++
		if foundCount > 1 {
			return errors.New("duplicate binary basename")
		}
		b, err := io.ReadAll(io.LimitReader(r, jsDistributionMaxBytes+1))
		if err != nil || len(b) > jsDistributionMaxBytes {
			return errors.New("binary read exceeded bound")
		}
		found = b
		return nil
	}
	switch kind {
	case "zip":
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		for _, entry := range z.File {
			if err := func() error {
				r, err := entry.Open()
				if err != nil {
					return err
				}
				defer r.Close()
				return accept(entry.Name, entry.Mode(), r)
			}(); err != nil {
				return nil, err
			}
		}
	case "archive":
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		tr := tar.NewReader(io.LimitReader(gz, 4*jsDistributionMaxBytes))
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, err
			}
			if err := accept(h.Name, h.FileInfo().Mode(), tr); err != nil {
				return nil, err
			}
		}
	default:
		return nil, errors.New("unsupported archive kind")
	}
	if foundCount != 1 || len(found) == 0 {
		return nil, errors.New("exact binary basename not found")
	}
	return found, nil
}

func writeJSDistributionBinary(data []byte, version string, cleanup func()) (string, string, string, func(), error) {
	tmp, err := os.MkdirTemp("", "legion-js-distribution-")
	if err != nil {
		return "", "", "", cleanup, err
	}
	var once sync.Once
	cleanup = func() { once.Do(func() { _ = os.RemoveAll(tmp) }) }
	name := "linter"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(tmp, name)
	if err := os.WriteFile(path, data, 0700); err != nil {
		cleanup()
		return "", "", "", func() {}, err
	}
	return path, version, jsDistributionDigest(data), cleanup, nil
}

func jsDistributionDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func jsDistributionPlatform(system, arch string) string {
	if arch == "amd64" {
		arch = "x64"
	}
	return system + "-" + arch
}
