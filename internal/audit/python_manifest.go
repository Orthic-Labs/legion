package audit

import (
	"bytes"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"
)

// PythonManifestMaxBytes mirrors python_commands::MAX_MANIFEST (2 MiB).
const PythonManifestMaxBytes = 2 * 1024 * 1024

var (
	ErrPythonManifest      = errors.New("python manifest rejected")
	ErrPythonManifestRoot  = errors.New("python manifest rejected: python-original-root")
	ErrPythonManifestLimit = errors.New("python manifest rejected: python-manifest-limit")
)

// PythonInputManifest is the exact canonical inputs.json payload and its
// sha256 digest. Bytes contain no source contents, only paths and digests.
type PythonInputManifest struct {
	Bytes  []byte
	Digest string
}

// BuildPythonInputManifest serializes the Rust frozen-inputs manifest in
// memory. It performs no path resolution or I/O; root is an already
// independently authenticated canonical root string.
func BuildPythonInputManifest(root string, stage PythonStage) (PythonInputManifest, error) {
	if root == "" || strings.IndexByte(root, 0) >= 0 || !utf8.ValidString(root) {
		return PythonInputManifest{}, ErrPythonManifestRoot
	}
	if len(stage.Files) == 0 || len(stage.Files) > PythonStageMaxFiles {
		return PythonInputManifest{}, ErrPythonManifest
	}
	files := make(map[string]string, len(stage.Files))
	var total uint64
	for _, f := range stage.Files {
		if len(f.Digest) != len("sha256:")+64 || !strings.HasPrefix(f.Digest, "sha256:") || !pythonStagePathOK(f.Path) || !blobLowerHex(f.Digest[len("sha256:"):], 64) || files[f.Path] != "" {
			return PythonInputManifest{}, ErrPythonManifest
		}
		if f.Size > shellOversizeBytes || f.Size > PythonStageMaxBytes-total {
			return PythonInputManifest{}, ErrPythonManifest
		}
		total += f.Size
		files[f.Path] = f.Digest
	}
	if total != stage.TotalBytes {
		return PythonInputManifest{}, ErrPythonManifest
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b bytes.Buffer
	b.WriteString(`{"schema":"legion-python-frozen-inputs/1","originalRoot":`)
	b.Write(appendCanonString(nil, root))
	b.WriteString(`,"files":{`)
	for i, p := range paths {
		if i != 0 {
			b.WriteByte(',')
		}
		b.Write(appendCanonString(nil, p))
		b.WriteByte(':')
		b.Write(appendCanonString(nil, files[p]))
	}
	b.WriteString("}}")
	if b.Len() > PythonManifestMaxBytes {
		return PythonInputManifest{}, ErrPythonManifestLimit
	}
	raw := append([]byte(nil), b.Bytes()...)
	return PythonInputManifest{Bytes: raw, Digest: blobContentDigest(raw)}, nil
}

// StagePythonManifest binds bytes to the independently digest-authenticated
// inventory, then emits its canonical Rust-compatible manifest.
func StagePythonManifest(inventory []byte, expectedDigest, root string, files map[string][]byte) (PythonStage, PythonInputManifest, error) {
	stage, err := StagePythonBytes(inventory, expectedDigest, files)
	if err != nil {
		return PythonStage{}, PythonInputManifest{}, err
	}
	manifest, err := BuildPythonInputManifest(root, stage)
	if err != nil {
		return PythonStage{}, PythonInputManifest{}, err
	}
	return stage, manifest, nil
}
