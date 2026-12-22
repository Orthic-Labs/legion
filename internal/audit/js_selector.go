package audit

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Sources mirrored here:
//   engine/crates/legion-audit/src/native_providers/code/javascript_native.rs
//     MAX_FILES_PER_UNIT, JS_EXTENSIONS, EXCLUDED_SEGMENTS 50-61, excluded_segment 547-550,
//     owner_of 852-857, plan_native_lint source loop and per-package slots 919-987.
//
// Not ported: package.json manifest reads, framework facts, repository lint
// config context, pin validation, argv and scope digests. Nothing is executed.

// JSMaxFilesPerUnit is the per-package file cap. Over it the unit keeps its
// files but carries a cap gap, so the caller must not run it.
const JSMaxFilesPerUnit = 2000

var jsExtensions = map[string]bool{
	"js": true, "jsx": true, "ts": true, "tsx": true,
	"mjs": true, "cjs": true, "mts": true, "cts": true,
}

var jsExcludedSegments = map[string]bool{
	"node_modules": true, "dist": true, ".next": true,
	".output": true, ".qwik": true, "coverage": true,
}

// JSSelectorLimitations lists what a JSSelection does not prove.
var JSSelectorLimitations = []string{
	"selection only: no linter ran and no audit coverage is claimed",
	"package.json readability, framework facts and pin validity are not evaluated",
	"inventory-only selection has not re-read source bytes",
}

// JSEvidence records what this adapter has actually established. Selection
// never implies execution, linting, or audit coverage.
type JSEvidence string

const (
	JSInventoryOnly       JSEvidence = "inventory-only"
	JSVerifiedSourceBytes JSEvidence = "verified-source-bytes"
)

type JSSourceFile struct {
	Path   string
	Digest string
}

type JSExcludedSource struct {
	Path   string
	Reason string
}

// JSUnit is one package. A package with no sources is kept with ZeroFiles set.
type JSUnit struct {
	Dir       string // "" is the repository root
	Files     []JSSourceFile
	Gaps      []string
	ZeroFiles bool
	OverCap   bool
}

type JSSelection struct {
	RepositoryID    string
	Generation      string
	InventoryDigest string
	Units           []JSUnit
	Excluded        []JSExcludedSource
	Unowned         []JSExcludedSource
	Gaps            []string
	DigestVerified  bool
	Evidence        JSEvidence
}

func jsName(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[i+1:]
	}
	return path
}

func jsDirOf(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[:i]
	}
	return ""
}

func jsIsSource(path string) bool {
	name := jsName(path)
	i := strings.LastIndexByte(name, '.')
	return i >= 0 && jsExtensions[strings.ToLower(name[i+1:])]
}

func jsExcludedSegment(path string) (string, bool) {
	for _, seg := range strings.Split(path, "/") {
		if jsExcludedSegments[seg] {
			return seg, true
		}
	}
	if sampleOrBundle(path) {
		return "sample", true
	}
	return "", false
}

// jsOwnerOf returns the nearest ancestor directory (self first, root last)
// that holds a package.json.
func jsOwnerOf(path string, packageDirs map[string]bool) (string, bool) {
	dir := jsDirOf(path)
	for {
		if packageDirs[dir] {
			return dir, true
		}
		if dir == "" {
			return "", false
		}
		dir = jsDirOf(dir)
	}
}

func jsLabel(dir string) string {
	if dir == "" {
		return "."
	}
	return dir
}

// SelectJSNativeFromInventory binds to an independently supplied inventory
// digest, then assigns each JS/TS source to its nearest package.json owner.
// Any digest or structure failure returns a zero selection and an error.
func SelectJSNativeFromInventory(inventory []byte, expectedDigest string) (JSSelection, error) {
	if !utf8.Valid(inventory) {
		return JSSelection{}, fmt.Errorf("%w: invalid UTF-8", ErrShellInventory)
	}
	if err := verifyInventoryDigest(inventory, expectedDigest); err != nil {
		return JSSelection{}, err
	}
	inv, err := parseShellInventory(inventory)
	if err != nil {
		return JSSelection{}, err
	}

	packageDirs := map[string]bool{}
	for _, e := range inv.entries {
		if jsName(e.path) != "package.json" {
			continue
		}
		if _, ex := jsExcludedSegment(e.path); ex || strings.HasPrefix(e.path, "-") {
			continue
		}
		packageDirs[jsDirOf(e.path)] = true
	}

	sel := JSSelection{
		RepositoryID:    inv.scope.RepositoryID,
		Generation:      inv.scope.Generation,
		InventoryDigest: inv.scope.InventoryDigest,
		DigestVerified:  true,
		Evidence:        JSInventoryOnly,
	}
	files := map[string][]JSSourceFile{}
	slotGaps := map[string][]string{}
	for _, e := range inv.entries {
		if !jsIsSource(e.path) {
			continue
		}
		if strings.HasPrefix(e.path, "-") {
			sel.Gaps = append(sel.Gaps, jsGap("javascript-source-path-unsafe:"+e.path))
			continue
		}
		if seg, ex := jsExcludedSegment(e.path); ex {
			sel.Excluded = append(sel.Excluded, JSExcludedSource{Path: e.path, Reason: "excluded-segment:" + seg})
			continue
		}
		owner, ok := jsOwnerOf(e.path, packageDirs)
		if !ok {
			sel.Unowned = append(sel.Unowned, JSExcludedSource{Path: e.path, Reason: "no-owning-package"})
			continue
		}
		if e.digest != nil && validSHA256Digest(*e.digest) {
			files[owner] = append(files[owner], JSSourceFile{Path: e.path, Digest: *e.digest})
		} else {
			slotGaps[owner] = append(slotGaps[owner], jsGap("javascript-source-unsealed:"+e.path))
		}
	}
	if len(sel.Unowned) > 0 {
		sel.Gaps = append(sel.Gaps, jsGap(fmt.Sprintf("javascript-unowned-source:%d", len(sel.Unowned))))
	}

	dirs := make([]string, 0, len(packageDirs))
	for d := range packageDirs {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		fs := files[dir]
		sort.Slice(fs, func(i, j int) bool { return fs[i].Path < fs[j].Path })
		u := JSUnit{Dir: dir, Files: fs, Gaps: slotGaps[dir], ZeroFiles: len(fs) == 0}
		if u.ZeroFiles {
			u.Gaps = append(u.Gaps, jsGap("javascript-zero-files:"+jsLabel(dir)))
		}
		if len(fs) > JSMaxFilesPerUnit {
			u.OverCap = true
			u.Gaps = append(u.Gaps, jsGap(fmt.Sprintf("javascript-file-cap:%s:%d", jsLabel(dir), len(fs))))
		}
		sel.Units = append(sel.Units, u)
	}
	if len(sel.Units) == 0 || !jsSelectionHasFiles(sel) {
		sel.Gaps = append(sel.Gaps, jsGap("javascript-not-applicable"))
	}
	return sel, nil
}

func jsSelectionHasFiles(sel JSSelection) bool {
	for _, u := range sel.Units {
		if len(u.Files) != 0 {
			return true
		}
	}
	return false
}

// VerifyJSNativeSelection verifies every selected source against supplied
// bytes. It performs no I/O or execution, rejects missing bytes, and
// never claims lint execution or audit coverage. A successful result is the
// only state that carries verified source-byte evidence.
func VerifyJSNativeSelection(sel JSSelection, sourceBytes map[string][]byte) (JSSelection, error) {
	if !sel.DigestVerified {
		return JSSelection{}, fmt.Errorf("javascript inventory unverified")
	}
	verified := sel
	verified.Evidence = JSInventoryOnly
	if !jsSelectionHasFiles(sel) {
		return verified, nil
	}
	for _, u := range sel.Units {
		for _, f := range u.Files {
			data, ok := sourceBytes[f.Path]
			if !ok {
				return JSSelection{}, fmt.Errorf("javascript source bytes missing")
			}
			if len(data) > shellOversizeBytes {
				return JSSelection{}, fmt.Errorf("javascript source is oversize")
			}
			digest := f.Digest
			if _, err := SealInventoryBlob(&digest, data); err != nil {
				return JSSelection{}, fmt.Errorf("javascript source bytes do not match inventory: %w", err)
			}
		}
	}
	verified.Evidence = JSVerifiedSourceBytes
	return verified, nil
}
