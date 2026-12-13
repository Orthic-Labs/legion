package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const continuationActiveArtifact = "continuation-active.json"

var continuationFoundation = map[string]struct{}{
	"plan.json": {}, "facts.json": {}, "execution.json": {}, "inventory.json": {},
}

func continuationArtifactExcluded(name string) bool {
	switch name {
	case "epoch.key", ".next-state.lock", "review-runtime.lock", continuationActiveArtifact, ContinuationFile:
		return true
	default:
		return false
	}
}

func continuationRecipeArtifact(name string) bool {
	top := strings.SplitN(name, "/", 2)[0]
	if _, ok := continuationFoundation[top]; ok {
		return true
	}
	return top == "lens-dispatch.json" || top == "lens-packets" || top == "candidate-routing.json" || strings.HasPrefix(top, "promotion.")
}

// ContinuationFileHashes returns SHA-256 digests for eligible regular files.
// Symlinks and other non-regular artifacts in the selected scope are refused.
func ContinuationFileHashes(root string, recipe bool) (map[string]string, error) {
	info, err := os.Lstat(root)
	if err != nil {
		return nil, continuationError(fmt.Sprintf("cannot inspect continuation root: %v", err))
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, continuationError("continuation root is not a regular directory")
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, continuationError("invalid continuation root")
	}
	files := make(map[string]string)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if continuationArtifactExcluded(name) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if recipe && !continuationRecipeArtifact(name) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return continuationError(fmt.Sprintf("continuation refuses symlink artifact %s", name))
		}
		if entry.IsDir() {
			return nil
		}
		st, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return continuationError(fmt.Sprintf("continuation refuses symlink artifact %s", name))
		}
		if !st.Mode().IsRegular() {
			return continuationError("continuation refuses non-file artifact")
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		opened, err := file.Stat()
		if err != nil || !opened.Mode().IsRegular() || !os.SameFile(st, opened) {
			return continuationError("continuation artifact changed before hashing")
		}
		h := sha256.New()
		n, err := io.Copy(h, io.LimitReader(file, st.Size()+1))
		if err != nil || n != st.Size() {
			return continuationError("continuation artifact size changed")
		}
		stAfter, err := os.Lstat(path)
		if err != nil || !stAfter.Mode().IsRegular() || !os.SameFile(st, stAfter) || stAfter.Size() != st.Size() || !st.ModTime().Equal(stAfter.ModTime()) {
			return continuationError(fmt.Sprintf("continuation artifact changed while hashing %s", name))
		}
		files[name] = hex.EncodeToString(h.Sum(nil))
		return nil
	})
	if err != nil {
		return nil, continuationError(err.Error())
	}
	return files, nil
}

// checkContinuationFiles validates complete equality without trusting manifest
// keys as paths to read.
func checkContinuationFiles(root string, recipe bool, expected any) error {
	want, ok := expected.(map[string]any)
	if !ok {
		return continuationError("continuation file manifest is not an object")
	}
	actual, err := ContinuationFileHashes(root, recipe)
	if err != nil {
		return err
	}
	if len(want) != len(actual) {
		return continuationError("continuation immutable artifact set changed")
	}
	for name, value := range want {
		digest, ok := value.(string)
		got, present := actual[name]
		if !ok || !present || got != digest {
			return continuationError(fmt.Sprintf("continuation immutable artifact changed: %s", name))
		}
	}
	return nil
}
