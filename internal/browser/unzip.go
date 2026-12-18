package browser

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	unzipMaxEntries = 200000
	unzipMaxBytes   = 4 << 30
)

func unzipInto(archive, dest string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("browser: the archive is not a readable zip: %w", err)
	}
	defer reader.Close()
	if len(reader.File) == 0 || len(reader.File) > unzipMaxEntries {
		return errors.New("browser: the archive has no entries or too many")
	}
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	realDest, err := filepath.EvalSymlinks(dest)
	if err != nil {
		return err
	}
	var total uint64
	for _, entry := range reader.File {
		total += entry.UncompressedSize64
		if total > unzipMaxBytes {
			return errors.New("browser: the archive unpacks to more than the allowed size")
		}
		if err := unzipEntry(entry, realDest); err != nil {
			return err
		}
	}
	return nil
}

func entryPath(realDest, name string) (string, error) {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, `\`) || strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("browser: the archive entry %q is not a relative slash-separated path", name)
	}
	if runtime.GOOS == "windows" && strings.Contains(name, ":") {
		return "", fmt.Errorf("browser: the archive entry %q names a drive or stream", name)
	}
	for _, part := range strings.Split(strings.TrimSuffix(name, "/"), "/") {
		if part == ".." || part == "" {
			return "", fmt.Errorf("browser: the archive entry %q escapes the folder it unpacks into", name)
		}
	}
	return filepath.Join(realDest, filepath.FromSlash(strings.TrimSuffix(name, "/"))), nil
}

func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func unzipEntry(entry *zip.File, realDest string) error {
	target, err := entryPath(realDest, entry.Name)
	if err != nil {
		return err
	}
	mode := entry.Mode()
	if entry.FileInfo().IsDir() {
		return mkdirInside(realDest, target)
	}
	if err := mkdirInside(realDest, filepath.Dir(target)); err != nil {
		return err
	}
	switch {
	case mode&os.ModeSymlink != 0:
		return unzipLink(entry, realDest, target)
	case mode.IsRegular():
		return unzipFile(entry, target)
	}
	return fmt.Errorf("browser: the archive entry %q is neither a file, a folder nor a link", entry.Name)
}

func mkdirInside(realDest, dir string) error {
	if !inside(realDest, dir) {
		return fmt.Errorf("browser: %s is outside the folder the archive unpacks into", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	if !inside(realDest, resolved) {
		return fmt.Errorf("browser: %s resolves outside the folder the archive unpacks into", dir)
	}
	return nil
}

func unzipLink(entry *zip.File, realDest, target string) error {
	if runtime.GOOS == "windows" {
		return fmt.Errorf("browser: the archive entry %q is a link, which a Windows archive does not carry", entry.Name)
	}
	if entry.UncompressedSize64 == 0 || entry.UncompressedSize64 > 4096 {
		return fmt.Errorf("browser: the link %q has an unreasonable target", entry.Name)
	}
	src, err := entry.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	raw, err := io.ReadAll(io.LimitReader(src, 4097))
	if err != nil {
		return err
	}
	link := string(raw)
	if filepath.IsAbs(link) || strings.ContainsRune(link, 0) {
		return fmt.Errorf("browser: the link %q points at an absolute path", entry.Name)
	}
	resolved, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return err
	}
	if !inside(realDest, filepath.Join(resolved, link)) {
		return fmt.Errorf("browser: the link %q points outside the folder the archive unpacks into", entry.Name)
	}
	return os.Symlink(link, target)
}

func unzipFile(entry *zip.File, target string) error {
	src, err := entry.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	perm := entry.Mode().Perm() | 0o600
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(src, int64(entry.UncompressedSize64)+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if uint64(n) != entry.UncompressedSize64 {
		return fmt.Errorf("browser: the archive entry %q is not the size its header says", entry.Name)
	}
	return os.Chmod(target, perm)
}
