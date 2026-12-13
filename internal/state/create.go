package state

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	if err := CheckManagedDirectory(parent); err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return fmt.Errorf("state: create private directory %q: %w", parent, err)
	}
	if err := os.Chmod(parent, 0o700); err != nil {
		return fmt.Errorf("state: protect private directory %q: %w", parent, err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		if closeErr := file.Close(); closeErr != nil {
			return fmt.Errorf("state: close new store %q: %w", path, closeErr)
		}
		return nil
	}
	if errors.Is(err, os.ErrExist) {
		info, statErr := os.Lstat(path)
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

// CheckManagedDirectory checks managed directories before MkdirAll can follow
// one. The absolute home/common base is trusted (including macOS /var aliases).
// A concurrent replacement after this check remains a TOCTOU race.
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
