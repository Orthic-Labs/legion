package audit

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const pythonTreeMaxNodes = PythonStageMaxFiles * 4

var (
	ErrPythonTree           = errors.New("python tree rejected")
	ErrPythonTreePath       = errors.New("python tree rejected: python-stage-path")
	ErrPythonTreeInventory  = errors.New("python tree rejected: python-stage-inventory-limit")
	ErrPythonTreeType       = errors.New("python tree rejected: python-stage-unfrozen-link-or-special")
	ErrPythonTreeUnreadable = errors.New("python tree rejected: python-input-unreadable")
)

// SnapshotPythonTree is the filesystem boundary for SnapshotPython. It only
// reads an already materialized source root and staged root; it never executes,
// creates, or modifies anything. inputs.json remains the independently
// supplied manifest digest boundary.
func SnapshotPythonTree(inventory []byte, expectedInventoryDigest string, rawManifest []byte, expectedSourceDigest string, stageRoot string) (PythonSnapshot, error) {
	if len(rawManifest) == 0 || len(rawManifest) > PythonManifestMaxBytes {
		return PythonSnapshot{}, ErrPythonSnapshotManifest
	}
	if blobContentDigest(rawManifest) != expectedSourceDigest {
		return PythonSnapshot{}, ErrPythonSnapshotDigest
	}
	scope, err := PythonScopeFor(inventory, expectedInventoryDigest)
	if err != nil {
		return PythonSnapshot{}, ErrPythonStageScope
	}
	var m struct {
		Schema       string            `json:"schema"`
		OriginalRoot string            `json:"originalRoot"`
		Files        map[string]string `json:"files"`
	}
	if pwScanDocument(rawManifest) != nil || json.Unmarshal(rawManifest, &m) != nil || m.Schema != "legion-python-frozen-inputs/1" || m.OriginalRoot == "" || len(m.Files) == 0 || len(m.Files) > PythonStageMaxFiles {
		return PythonSnapshot{}, ErrPythonSnapshotManifest
	}
	if stageRoot == "" || !filepath.IsAbs(stageRoot) || !filepath.IsAbs(m.OriginalRoot) {
		return PythonSnapshot{}, ErrPythonTreePath
	}
	if len(scope.Entries) != len(m.Files) {
		return PythonSnapshot{}, ErrPythonSnapshotManifest
	}
	allowed := make(map[string]struct{}, len(m.Files))
	for _, e := range scope.Entries {
		if !pythonStagePathOK(e.Path) {
			return PythonSnapshot{}, ErrPythonTreePath
		}
		if e.Digest == "" || m.Files[e.Path] != e.Digest {
			return PythonSnapshot{}, ErrPythonSnapshotManifest
		}
		allowed[e.Path] = struct{}{}
	}
	stageFiles, err := readPythonTree(stageRoot, allowed)
	if err != nil {
		return PythonSnapshot{}, err
	}
	sourceFiles, err := readPythonFiles(m.OriginalRoot, allowed)
	if err != nil {
		return PythonSnapshot{}, err
	}
	return SnapshotPython(inventory, expectedInventoryDigest, rawManifest, expectedSourceDigest, m.OriginalRoot, sourceFiles, stageFiles)
}

// Pin each root while walking. Check both directory entries & open handles
// so replacing a file with a same-sized file or link cannot satisfy identity.
func openPythonTree(root string) (*os.Root, error) {
	before, err := os.Lstat(root)
	if err != nil || !before.IsDir() {
		return nil, ErrPythonTreeType
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, ErrPythonTreeUnreadable
	}
	opened, err := r.Stat(".")
	if err != nil || !os.SameFile(before, opened) {
		r.Close()
		return nil, ErrPythonTreeType
	}
	return r, nil
}

func readPythonTree(root string, allowed map[string]struct{}) (map[string][]byte, error) {
	r, err := openPythonTree(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	nodes := 0
	files := make(map[string][]byte, len(allowed))
	var total int64
	var walk func(string, int) error
	walk = func(rel string, depth int) error {
		nodes++
		if nodes > pythonTreeMaxNodes || depth > 64 {
			return ErrPythonTreeInventory
		}
		name := filepath.FromSlash(rel)
		fi, err := r.Lstat(name)
		if err != nil {
			return ErrPythonTreeUnreadable
		}
		if fi.IsDir() {
			dir, err := r.Open(name)
			if err != nil {
				return ErrPythonTreeUnreadable
			}
			defer dir.Close()
			opened, err := dir.Stat()
			if err != nil || !os.SameFile(fi, opened) {
				return ErrPythonTreeType
			}
			for {
				entries, err := dir.ReadDir(128)
				if err != nil && err != io.EOF {
					return ErrPythonTreeUnreadable
				}
				for _, entry := range entries {
					child := entry.Name()
					if rel != "." {
						child = rel + "/" + child
					}
					if !pythonStagePathOK(child) {
						return ErrPythonTreePath
					}
					if err := walk(child, depth+1); err != nil {
						return err
					}
				}
				if err == io.EOF {
					break
				}
			}
			after, err := r.Lstat(name)
			if err != nil || !after.IsDir() || !os.SameFile(fi, after) || !fi.ModTime().Equal(after.ModTime()) {
				return ErrPythonTreeType
			}
			return nil
		}
		if !fi.Mode().IsRegular() {
			return ErrPythonTreeType
		}
		if _, ok := allowed[rel]; !ok {
			return ErrPythonSnapshotSource
		}
		data, err := readPythonFile(r, name, fi, PythonStageMaxBytes-total)
		if err != nil {
			return err
		}
		total += int64(len(data))
		files[rel] = data
		return nil
	}
	if err := walk(".", 0); err != nil {
		return nil, err
	}
	if len(files) != len(allowed) {
		return nil, ErrPythonSnapshotSource
	}
	return files, nil
}

func readPythonFiles(root string, allowed map[string]struct{}) (map[string][]byte, error) {
	r, err := openPythonTree(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	files := make(map[string][]byte, len(allowed))
	var total int64
	for p := range allowed {
		name := filepath.FromSlash(p)
		fi, err := r.Lstat(name)
		if err != nil {
			return nil, ErrPythonTreeUnreadable
		}
		data, err := readPythonFile(r, name, fi, PythonStageMaxBytes-total)
		if err != nil {
			return nil, err
		}
		total += int64(len(data))
		files[p] = data
	}
	return files, nil
}

func readPythonFile(r *os.Root, name string, before os.FileInfo, remaining int64) ([]byte, error) {
	size := before.Size()
	if !before.Mode().IsRegular() {
		return nil, ErrPythonTreeType
	}
	if size < 0 || size > remaining {
		return nil, ErrPythonTreeInventory
	}
	stable := func(info os.FileInfo, err error) bool {
		return err == nil && info.Mode().IsRegular() && os.SameFile(before, info) && info.Size() == size && info.ModTime().Equal(before.ModTime())
	}
	clear := func() bool {
		for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
			fi, err := r.Lstat(dir)
			if err != nil || !fi.IsDir() {
				return false
			}
		}
		return stable(r.Lstat(name))
	}
	if !clear() {
		return nil, ErrPythonTreeType
	}
	f, err := r.Open(name)
	if err != nil {
		return nil, ErrPythonTreeUnreadable
	}
	defer f.Close()
	if !stable(f.Stat()) {
		return nil, ErrPythonTreeType
	}
	data, err := io.ReadAll(io.LimitReader(f, size+1))
	if err != nil || int64(len(data)) != size || !stable(f.Stat()) || !clear() {
		return nil, ErrPythonTreeUnreadable
	}
	return data, nil
}
