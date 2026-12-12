package audit

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
)

// PythonWheelMaxBytes mirrors python_commands.rs MAX_BYTES.
const PythonWheelMaxBytes = 64 * 1024 * 1024

var PythonWheelLimitations = []string{
	"successful parsing is not audit coverage and does not prove a build or package command ran",
}

var (
	ErrPythonWheelCompletion = errors.New("python wheel completion rejected")
	ErrPythonWheelPath       = errors.New("python wheel output path rejected")
	ErrPythonWheelArtifact   = errors.New("python wheel artifact rejected")
)

type PythonWheelCompletion struct {
	Schema, Path, Digest, Name, Version, SourceDigest string
	Bytes                                             uint64
	Files                                             map[string]string
}

type PythonWheelResult struct {
	Completion     PythonWheelCompletion
	ArtifactDigest string
	ArtifactBytes  uint64
}

// ParsePythonWheelCompletion binds supplied JSON to expected source/version,
// an already-canonical output directory, and the real bounded regular file.
// It makes no claim about wheel RECORD verification or audit coverage.
func ParsePythonWheelCompletion(raw []byte, expectedSourceDigest, expectedVersion, outputDir string) (PythonWheelResult, error) {
	if !strings.HasPrefix(expectedSourceDigest, "sha256:") || !blobLowerHex(expectedSourceDigest[7:], 64) || pwScanDocument(raw) != nil {
		return PythonWheelResult{}, ErrPythonWheelCompletion
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return PythonWheelResult{}, ErrPythonWheelCompletion
	}
	var c PythonWheelCompletion
	if err := decodeWheelField(fields, "schema", &c.Schema); err != nil ||
		decodeWheelField(fields, "path", &c.Path) != nil || decodeWheelField(fields, "digest", &c.Digest) != nil ||
		decodeWheelField(fields, "name", &c.Name) != nil || decodeWheelField(fields, "version", &c.Version) != nil ||
		decodeWheelField(fields, "sourceDigest", &c.SourceDigest) != nil || decodeWheelField(fields, "bytes", &c.Bytes) != nil {
		return PythonWheelResult{}, ErrPythonWheelCompletion
	}
	if c.Schema != "legion-python-wheel/1" || c.SourceDigest != expectedSourceDigest || expectedVersion == "" || c.Version != expectedVersion || c.Name == "" || c.Bytes == 0 || c.Bytes > PythonWheelMaxBytes {
		return PythonWheelResult{}, ErrPythonWheelCompletion
	}
	if json.Unmarshal(fields["files"], &c.Files) != nil || len(c.Files) == 0 || len(c.Files) > PythonStageMaxFiles {
		return PythonWheelResult{}, ErrPythonWheelCompletion
	}
	for path, digest := range c.Files {
		if !pythonStagePathOK(path) || !strings.HasPrefix(digest, "sha256:") || !blobLowerHex(digest[7:], 64) {
			return PythonWheelResult{}, ErrPythonWheelCompletion
		}
	}
	out, err := filepath.EvalSymlinks(outputDir)
	if err != nil || !filepath.IsAbs(outputDir) || out != outputDir || filepath.Clean(c.Path) != c.Path || filepath.Dir(c.Path) != out || !pythonStagePathOK(filepath.Base(c.Path)) {
		return PythonWheelResult{}, ErrPythonWheelPath
	}
	root, err := openPythonTree(out)
	if err != nil {
		return PythonWheelResult{}, ErrPythonWheelPath
	}
	defer root.Close()
	name := filepath.Base(c.Path)
	before, err := root.Lstat(name)
	if err != nil || before.Size() != int64(c.Bytes) {
		return PythonWheelResult{}, ErrPythonWheelArtifact
	}
	data, err := readPythonFile(root, name, before, int64(c.Bytes))
	if err != nil || blobContentDigest(data) != c.Digest {
		return PythonWheelResult{}, ErrPythonWheelArtifact
	}
	if err := inspectPythonWheel(data, c.Name, c.Version, c.Files); err != nil {
		return PythonWheelResult{}, ErrPythonWheelArtifact
	}
	return PythonWheelResult{Completion: c, ArtifactDigest: c.Digest, ArtifactBytes: c.Bytes}, nil
}

func decodeWheelField(m map[string]json.RawMessage, key string, dst any) error {
	b, ok := m[key]
	if !ok {
		return errors.New(key)
	}
	return json.Unmarshal(b, dst)
}
