package state

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// CreateOrOpenRepo creates the private parent and repository state file when
// absent, then opens it through OpenExistingRepo. O_EXCL makes first creation
// safe when several processes initialize the same store concurrently.
func CreateOrOpenRepo(ctx context.Context, sqlite driver.Driver, p Platform, home, project, commonDir string) (*Store, error) {
	path, err := RepoDBPath(p, home, project, commonDir)
	if err != nil {
		return nil, err
	}
	if sqlite == nil {
		return nil, errors.New("state: nil SQLite driver")
	}
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err := ensurePrivateStoreFile(path); err != nil {
		return nil, err
	}
	return OpenExistingRepo(ctx, sqlite, p, home, project, commonDir)
}

// CreateOrOpenUser creates the private parent and user state file when absent,
// then opens it through OpenExistingUser. O_EXCL makes first creation safe
// when several processes initialize the same store concurrently.
func CreateOrOpenUser(ctx context.Context, sqlite driver.Driver, p Platform, home string) (*Store, error) {
	path, err := UserDBPath(p, home)
	if err != nil {
		return nil, err
	}
	if sqlite == nil {
		return nil, errors.New("state: nil SQLite driver")
	}
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err := ensurePrivateStoreFile(path); err != nil {
		return nil, err
	}
	return OpenExistingUser(ctx, sqlite, p, home)
}

func ensurePrivateStoreFile(path string) error {
	parent := filepath.Dir(path)
	root, err := openCreationRoot(parent)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := protectDirectory(root); err != nil {
		return fmt.Errorf("state: protect private directory %q: %w", parent, err)
	}
	file, err := root.OpenFile(filepath.Base(path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		if closeErr := file.Close(); closeErr != nil {
			return fmt.Errorf("state: close new store %q: %w", path, closeErr)
		}
		return nil
	}
	if errors.Is(err, os.ErrExist) {
		info, statErr := root.Lstat(filepath.Base(path))
		if statErr != nil {
			return statErr
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("state: %q is not a regular file", path)
		}
		return nil
	}
	return fmt.Errorf("state: create store %q: %w", path, err)
}

// Open every managed component relative to its verified parent. A trusted
// home or Git common directory may itself have platform aliases.
func openCreationRoot(parent string) (*os.Root, error) {
	if runtime.GOOS == "js" || runtime.GOOS == "plan9" {
		return nil, errors.New("state: rooted creation unavailable")
	}
	parent = filepath.Clean(parent)
	base := filepath.Dir(parent)
	for dir := parent; filepath.Dir(dir) != dir; dir = filepath.Dir(dir) {
		name := filepath.Base(dir)
		if strings.EqualFold(name, ".legion") || strings.EqualFold(name, "legion") {
			base = filepath.Dir(dir)
			break
		}
	}
	for {
		_, err := os.Stat(base)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(base) == base {
			return nil, err
		}
		base = filepath.Dir(base)
	}
	rel, err := filepath.Rel(base, parent)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return nil, errors.New("state: invalid private directory")
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	for _, name := range strings.Split(rel, string(filepath.Separator)) {
		child, openErr := openPrivateChild(root, name)
		root.Close()
		if openErr != nil {
			return nil, openErr
		}
		root = child
	}
	return root, nil
}

func openPrivateChild(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		if err := root.Mkdir(name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, err = root.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("state: expected a private directory")
	}
	child, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := child.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		child.Close()
		return nil, errors.New("state: private directory changed")
	}
	return child, nil
}

func protectDirectory(root *os.Root) error {
	// Windows directory ACLs are inherited. File.Chmod there controls only
	// the read-only attribute and requires a writable directory handle.
	if runtime.GOOS == "windows" {
		return nil
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Chmod(0700)
}

// CheckManagedDirectory screens existing store paths before the SQLite
// driver opens them. A pathname-based driver can still race a later rename.
func CheckManagedDirectory(parent string) error {
	var ancestors []string
	managed := -1
	for current := parent; ; current = filepath.Dir(current) {
		ancestors = append(ancestors, current)
		name := filepath.Base(current)
		if strings.EqualFold(name, ".legion") || strings.EqualFold(name, "legion") {
			managed = len(ancestors) - 1
			break
		}
		next := filepath.Dir(current)
		if next == current {
			break
		}
	}
	if managed < 0 {
		return nil
	}
	for i := managed; i >= 0; i-- {
		info, err := os.Lstat(ancestors[i])
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return fmt.Errorf("state: inspect private directory %q: %w", ancestors[i], err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("state: private directory %q is a symbolic link", ancestors[i])
		}
		if !info.IsDir() {
			return fmt.Errorf("state: private path %q is not a directory", ancestors[i])
		}
	}
	return nil
}
