package audit

import (
	"bytes"
	"errors"
)

var (
	ErrPythonSnapshot         = errors.New("python snapshot rejected")
	ErrPythonSnapshotManifest = errors.New("python snapshot rejected: python-input-manifest")
	ErrPythonSnapshotDigest   = errors.New("python snapshot rejected: python-input-manifest-changed")
	ErrPythonSnapshotSource   = errors.New("python snapshot rejected: python-source-changed")
)

// PythonSnapshot is the read-back identity of a frozen Python source/stage
// pair. It proves bytes and manifest identity only; it does not prove that any
// Python tool executed.
type PythonSnapshot struct {
	ManifestDigest string
	OriginalRoot   string
	OriginalFiles  map[string]string
	StagedFiles    map[string]string
}

// SnapshotPython compares independently supplied source bytes with staged
// bytes and a raw inputs.json manifest. It performs no filesystem I/O,
// staging, or execution. expectedSourceDigest is the independently captured
// digest of rawManifest (the Rust command source_digest).
func SnapshotPython(
	inventory []byte,
	expectedInventoryDigest string,
	rawManifest []byte,
	expectedSourceDigest string,
	originalRoot string,
	sourceFiles map[string][]byte,
	stagedFiles map[string][]byte,
) (PythonSnapshot, error) {
	if len(rawManifest) == 0 || len(rawManifest) > PythonManifestMaxBytes {
		return PythonSnapshot{}, ErrPythonSnapshotManifest
	}
	if expectedSourceDigest == "" || blobContentDigest(rawManifest) != expectedSourceDigest {
		return PythonSnapshot{}, ErrPythonSnapshotDigest
	}

	sourceStage, _, err := StagePythonManifest(inventory, expectedInventoryDigest, originalRoot, sourceFiles)
	if err != nil {
		return PythonSnapshot{}, ErrPythonSnapshotSource
	}
	stagedStage, manifest, err := StagePythonManifest(inventory, expectedInventoryDigest, originalRoot, stagedFiles)
	if err != nil {
		return PythonSnapshot{}, ErrPythonSnapshot
	}
	if !bytes.Equal(rawManifest, manifest.Bytes) || manifest.Digest != expectedSourceDigest {
		return PythonSnapshot{}, ErrPythonSnapshotManifest
	}
	if len(sourceStage.Files) != len(stagedStage.Files) {
		return PythonSnapshot{}, ErrPythonSnapshotSource
	}

	original := make(map[string]string, len(sourceStage.Files))
	staged := make(map[string]string, len(stagedStage.Files))
	for i, source := range sourceStage.Files {
		stage := stagedStage.Files[i]
		if source.Path != stage.Path || source.Digest != stage.Digest || source.Size != stage.Size {
			return PythonSnapshot{}, ErrPythonSnapshotSource
		}
		original[source.Path] = source.Digest
		staged[stage.Path] = stage.Digest
	}
	return PythonSnapshot{
		ManifestDigest: manifest.Digest,
		OriginalRoot:   originalRoot,
		OriginalFiles:  original,
		StagedFiles:    staged,
	}, nil
}

// SnapshotPythonManifest is the descriptive alias used by callers that treat
// inputs.json as the snapshot boundary.
func SnapshotPythonManifest(
	inventory []byte,
	expectedInventoryDigest string,
	rawManifest []byte,
	expectedSourceDigest string,
	originalRoot string,
	sourceFiles map[string][]byte,
	stagedFiles map[string][]byte,
) (PythonSnapshot, error) {
	return SnapshotPython(inventory, expectedInventoryDigest, rawManifest, expectedSourceDigest, originalRoot, sourceFiles, stagedFiles)
}
