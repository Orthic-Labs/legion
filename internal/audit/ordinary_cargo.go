package audit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const (
	cargoDataVariable = "LEGION_AUDIT_CARGO_CACHE"
	cargoPublicIndex  = "index.crates.io-1949cf8c6b5b557f"
	cargoScannerHome  = "{cargo-data}"
	// cargo-deny's directory for the public RustSec database. cargo-audit
	// populates it once per run. No repository URL or credential is inherited.
	rustSecDatabase = "/advisory-dbs/advisory-db-3157b0e258782691"
)

type cargoScannerData struct {
	setup, seed   sync.Once
	dir           string
	err, cacheErr error
}

func (d *cargoScannerData) prepare(ctx context.Context, project string, needsCache bool) (string, error) {
	d.setup.Do(func() {
		d.dir, d.err = os.MkdirTemp("", "legion-rust-data-")
		if d.err == nil {
			d.err = os.Mkdir(filepath.Join(d.dir, "advisory-dbs"), 0700)
		}
	})
	if d.err != nil || !needsCache {
		return d.dir, d.err
	}
	d.seed.Do(func() {
		source := os.Getenv(cargoDataVariable)
		explicit := source != ""
		if !explicit {
			source = os.Getenv("CARGO_HOME")
			if source == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return
				}
				source = filepath.Join(home, ".cargo")
			}
		}
		if _, err := os.Stat(source); os.IsNotExist(err) && !explicit {
			return
		}
		d.cacheErr = copyCargoCache(ctx, project, source, d.dir, explicit)
	})
	return d.dir, d.cacheErr
}

func (d *cargoScannerData) close() {
	if d.dir != "" {
		_ = os.RemoveAll(d.dir)
	}
}

var cargoPublicArchive = regexp.MustCompile(`^[A-Za-z0-9_-]+-[0-9]+\.[0-9]+\.[0-9]+[A-Za-z0-9.+_-]*\.crate$`)
var cargoIndexPath = regexp.MustCompile(`^(?:1|2|3/[a-z0-9_-]|[a-z0-9_-]{2}/[a-z0-9_-]{2})/[a-z0-9_-]+$`)
var cargoGitPack = regexp.MustCompile(`^[A-Za-z0-9_.-]+-[a-f0-9]{16}/objects/pack/pack-[a-f0-9]{40}\.(?:idx|pack)$`)
var cargoGitRef = regexp.MustCompile(`^[A-Za-z0-9_.-]+-[a-f0-9]{16}/refs/(?:heads/|tags/|remotes/origin/)[A-Za-z0-9._/-]+$`)
var cargoObjectID = regexp.MustCompile(`^[0-9a-f]{40}\n?$`)

// Copy only public crates.io data. Never expose a user's Cargo home, sources,
// executable hooks, registry configuration or credentials to a scanner. An
// explicit data export can also supply packed dependencies already fetched by
// the gate. Never copy a Git configuration, working copy, alternates or hooks.
func copyCargoCache(ctx context.Context, project, source, dst string, withGit bool) error {
	real, err := filepath.EvalSymlinks(source)
	if err != nil || !filepath.IsAbs(source) || !outsideCustodyRun(project, real) || !outsideCustodyRun(project, source) {
		return errors.New("use an absolute offline Cargo data directory outside the audited checkout")
	}
	src, err := os.OpenRoot(real)
	if err != nil {
		return errors.New("cannot open offline Cargo data directory")
	}
	defer src.Close()
	out, err := os.OpenRoot(dst)
	if err != nil {
		return errors.New("cannot stage offline Cargo data")
	}
	defer out.Close()
	index := "registry/index/" + cargoPublicIndex
	cache := "registry/cache/" + cargoPublicIndex
	subtrees := []string{cache, index + "/.cache"}
	if withGit {
		subtrees = append(subtrees, "git/db")
	}
	remaining := int64(2 << 30)
	visited := 0
	gitDirs := map[string]bool{}
	for _, sub := range subtrees {
		if _, err := src.Lstat(filepath.FromSlash(sub)); os.IsNotExist(err) {
			continue
		}
		err := fs.WalkDir(src.FS(), sub, func(name string, entry fs.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if walkErr != nil {
				return walkErr
			}
			visited++
			if visited > 150000 {
				return errors.New("offline Cargo data exceeds file limit")
			}
			if entry.IsDir() || !entry.Type().IsRegular() {
				return nil
			}
			rel := strings.TrimPrefix(name, sub+"/")
			ref := false
			switch sub {
			case cache:
				if !cargoPublicArchive.MatchString(rel) {
					return nil
				}
			case "git/db":
				ref = cargoGitRef.MatchString(rel)
				if !ref && !cargoGitPack.MatchString(rel) {
					return nil
				}
				db, _, _ := strings.Cut(rel, "/")
				gitDirs[db] = true
			default:
				if !cargoIndexPath.MatchString(rel) {
					return nil
				}
			}
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() || info.Size() > remaining || ref && info.Size() > 41 {
				return errors.New("invalid or oversized offline Cargo data")
			}
			remaining -= info.Size()
			return copyCargoDatum(src, out, filepath.FromSlash(name), info, ref)
		})
		if err != nil {
			return errors.New("offline Cargo data is unavailable or exceeds staging limits")
		}
	}
	if err := out.MkdirAll(filepath.FromSlash(index), 0700); err != nil {
		return err
	}
	if err := out.WriteFile(filepath.FromSlash(index+"/config.json"), []byte(`{"dl":"https://static.crates.io/crates","api":"https://crates.io"}`), 0600); err != nil {
		return err
	}
	for db := range gitDirs {
		dir := filepath.Join("git", "db", db)
		if err := out.MkdirAll(filepath.Join(dir, "refs", "heads"), 0700); err != nil {
			return err
		}
		if err := out.WriteFile(filepath.Join(dir, "HEAD"), []byte("ref: refs/heads/main\n"), 0600); err != nil {
			return err
		}
		if err := out.WriteFile(filepath.Join(dir, "config"), []byte("[core]\n\tbare = true\n\trepositoryformatversion = 0\n"), 0600); err != nil {
			return err
		}
	}
	return nil
}

func copyCargoDatum(src, dst *os.Root, name string, info fs.FileInfo, ref bool) error {
	in, err := src.Open(name)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil || !os.SameFile(st, info) {
		return errors.New("offline data changed")
	}
	if err := dst.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return err
	}
	if ref {
		id, err := io.ReadAll(io.LimitReader(in, 42))
		if err != nil || !cargoObjectID.Match(id) {
			return errors.New("expected a direct object reference")
		}
		return dst.WriteFile(name, id, 0600)
	}
	out, err := dst.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.CopyN(out, in, info.Size())
	return errors.Join(err, out.Close())
}

func cargoScannerInvocation(inv ToolInvocation, exe, version, home string, n int) ToolInvocation {
	inv.cargoHome = home
	switch exe {
	case "cargo-audit":
		inv.Args = append(slices.Clone(inv.Args), "--db", cargoScannerHome+rustSecDatabase)
		if n > 0 {
			inv.Args = append(inv.Args, "--no-fetch")
		}
	case "cargo-deny":
		// New releases incorporate --disable-fetch into --frozen.
		var major, minor, patch int
		if count, err := fmt.Sscanf(version, "cargo-deny %d.%d.%d", &major, &minor, &patch); count == 3 && err == nil && (major > 0 || minor >= 22) {
			inv.Args = slices.DeleteFunc(slices.Clone(inv.Args), func(arg string) bool { return arg == "--disable-fetch" })
		}
		inv.OKExits = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	}
	return inv
}
