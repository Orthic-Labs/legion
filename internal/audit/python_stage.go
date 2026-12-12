package audit

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unicode/utf8"
)

// Mirrors engine/crates/legion-audit/src/native_providers/code/python_commands.rs
// stage() lines 5-7, 21-26, 70-105: 1..4096 files, relative Normal-component
// paths, a cumulative 64 MiB byte budget, every digest equal to the content
// sha256 and no duplicate path. This adapter is pure: it reads no files, writes
// no stage, runs nothing and makes no coverage claim.
const (
	PythonStageMaxFiles = 4096
	PythonStageMaxBytes = 64 * 1024 * 1024
)

// Errors carry fixed codes only (the Rust stage codes where one exists); no
// path, digest or byte count is ever put in an error.
var (
	ErrPythonStage          = errors.New("python stage rejected")
	ErrPythonStageScope     = fmt.Errorf("%w: python-scope-unverified", ErrPythonStage)
	ErrPythonStageCount     = fmt.Errorf("%w: python-input-count", ErrPythonStage)
	ErrPythonStagePath      = fmt.Errorf("%w: python-input-path", ErrPythonStage)
	ErrPythonStageDuplicate = fmt.Errorf("%w: python-frozen-digest-or-duplicate (duplicate path)", ErrPythonStage)
	ErrPythonStageMissing   = fmt.Errorf("%w: python-input-missing", ErrPythonStage)
	ErrPythonStageUnknown   = fmt.Errorf("%w: python-input-unknown", ErrPythonStage)
	ErrPythonStageDigest    = fmt.Errorf("%w: python-frozen-digest-or-duplicate (digest)", ErrPythonStage)
	ErrPythonStageLimit     = fmt.Errorf("%w: python-input-limit", ErrPythonStage)
)

// PythonStageLimitations lists what a PythonStage result does not prove.
var PythonStageLimitations = []string{
	"bytes are checked against the digests of a PythonScope in memory only; nothing is read from or written to a filesystem and no stage directory exists",
	"the inputs.json manifest, its 2 MiB limit and the staged-tree snapshot of the Rust engine are not reproduced here",
	"only plain content sha256 digests are accepted: oversize, sha1, missing and unknown digests are refused, never synthesized",
	"paths are compared byte for byte; case-folding or Unicode-normalization collisions on a target filesystem are not detected",
	"a passing result proves frozen bytes match the scope, not that python, ruff, mypy, pytest or build ran, and makes no coverage claim",
}

// PythonStagedFile records one verified input. Bytes are not retained.
type PythonStagedFile struct {
	Path   string
	Size   uint64
	Digest string
}

// PythonStage is the verified result, in scope order.
type PythonStage struct {
	Files      []PythonStagedFile
	TotalBytes uint64
}

// stagePythonBytes checks supplied bytes against every entry of a verified
// PythonScope. A key present with an empty or nil slice is an empty file and
// must match the empty-content digest; an absent key is a missing input.
// Scope entries must be unique, valid relative paths, 1..4096 in number, each
// digest a content sha256 matching its bytes, and the running total must stay
// within 64 MiB (a file larger than the remaining budget is refused, as in
// Rust). Supplied paths the scope does not list are refused. Any failure
// returns a zero PythonStage and a redacted error.
func stagePythonBytes(scope PythonScope, files map[string][]byte) (PythonStage, error) {
	if !scope.DigestVerified {
		return PythonStage{}, ErrPythonStageScope
	}
	n := len(scope.Entries)
	if n == 0 || n > PythonStageMaxFiles {
		return PythonStage{}, ErrPythonStageCount
	}
	seen := make(map[string]bool, n)
	for _, e := range scope.Entries {
		if !pythonStagePathOK(e.Path) {
			return PythonStage{}, ErrPythonStagePath
		}
		if seen[e.Path] {
			return PythonStage{}, ErrPythonStageDuplicate
		}
		seen[e.Path] = true
	}
	for p := range files {
		if !seen[p] {
			return PythonStage{}, ErrPythonStageUnknown
		}
	}
	out := PythonStage{Files: make([]PythonStagedFile, 0, n)}
	for _, e := range scope.Entries {
		data, ok := files[e.Path]
		if !ok {
			return PythonStage{}, ErrPythonStageMissing
		}
		remaining := uint64(PythonStageMaxBytes) - out.TotalBytes
		if uint64(len(data)) > remaining {
			return PythonStage{}, ErrPythonStageLimit
		}
		digest := e.Digest
		seal, err := SealInventoryBlob(&digest, data)
		if err != nil || seal.Kind != BlobSealContentSHA256 {
			return PythonStage{}, ErrPythonStageDigest
		}
		out.TotalBytes += seal.Size
		out.Files = append(out.Files, PythonStagedFile{Path: e.Path, Size: seal.Size, Digest: seal.ContentSHA256})
	}
	return out, nil
}

// Inventory paths use slash separators. NUL is invalid on every host.
// POSIX permits colons & newlines within names.
func pythonStagePathOK(p string) bool {
	return pythonStagePathOKForHost(p, runtime.GOOS == "windows")
}

func pythonStagePathOKForHost(p string, windows bool) bool {
	if p == "" || !utf8.ValidString(p) {
		return false
	}
	if strings.ContainsAny(p, "\\\x00") || (windows && strings.ContainsRune(p, ':')) {
		return false
	}
	if windows {
		for i := 0; i < len(p); i++ {
			if p[i] < 0x20 || p[i] == 0x7f {
				return false
			}
		}
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// StagePythonBytes binds the entries to the independently expected inventory
// before checking the bytes. A caller-supplied scope cannot attest to itself.
func StagePythonBytes(inventory []byte, expectedDigest string, files map[string][]byte) (PythonStage, error) {
	scope, err := PythonScopeFor(inventory, expectedDigest)
	if err != nil {
		return PythonStage{}, ErrPythonStageScope
	}
	return stagePythonBytes(scope, files)
}
