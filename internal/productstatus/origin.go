package productstatus

import (
	"errors"
	"fmt"
	"github.com/Orthic-Labs/legion/internal/env"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Origin describes where status' executable was launched from.
type Origin struct {
	Kind        string
	Executable  string
	InstallRoot *string
	Generation  *string
}

const (
	originInstalled   = "installed"
	originDevelopment = "development"
)

func stableProductRoot() (string, bool) {
	environment := env.Capture()
	var data string
	if runtime.GOOS == "windows" {
		data, _ = environment.Value("LOCALAPPDATA")
	} else if runtime.GOOS == "darwin" {
		data, _ = environment.ExistingInHome(filepath.Join("Library", "Application Support"))
	} else {
		data, _ = environment.Value("XDG_DATA_HOME")
		if data == "" {
			data, _ = environment.ExistingInHome(filepath.Join(".local", "share"))
		}
	}
	if data == "" {
		return "", false
	}
	return filepath.Join(data, "Orthic Labs", "Legion"), true
}

func detectOrigin(executable string) Origin {
	o := Origin{Kind: originDevelopment, Executable: executable}
	root, ok := stableProductRoot()
	if !ok {
		return o
	}
	current := filepath.Join(root, "current")
	if !stableExecutable(executable, current) {
		return o
	}
	stable := filepath.Join(current, "bin", executableName())
	o.Kind, o.Executable, o.InstallRoot = originInstalled, stable, stringPtr(root)
	return o
}

func installedManifest(executable string) (Origin, string, error) {
	origin := detectOrigin(executable)
	if origin.Kind != originInstalled || origin.InstallRoot == nil {
		return origin, "", fmt.Errorf("executable is not installed in stable current")
	}
	manifest := filepath.Join(*origin.InstallRoot, "current", "share", "legion", "release.json")
	for _, path := range []string{origin.Executable, manifest} {
		if err := checkInstalledPath(origin, path); err != nil {
			return origin, "", err
		}
		info, err := os.Stat(path)
		if err != nil {
			return origin, "", err
		}
		if !info.Mode().IsRegular() {
			return origin, "", fmt.Errorf("expected regular file at %q", path)
		}
	}
	return origin, manifest, nil
}

func checkInstalledPath(origin Origin, path string) error {
	if origin.Kind != originInstalled || origin.InstallRoot == nil {
		return errors.New("origin is not installed")
	}
	root := filepath.Join(*origin.InstallRoot, "current")
	if !isContained(root, path) && !windowsLocalCacheAlias(root, path) {
		return fmt.Errorf("path %q is outside stable current", path)
	}
	if pathHasSymlinkComponent(root, path) {
		return fmt.Errorf("path %q contains symlink component", path)
	}

	resolvedRoot, errRoot := filepath.EvalSymlinks(root)
	resolvedPath, errPath := filepath.EvalSymlinks(path)
	if errRoot != nil || errPath != nil || (!isContained(resolvedRoot, resolvedPath) && !windowsLocalCacheAlias(root, resolvedPath)) {
		return fmt.Errorf("resolved path %q is outside stable current", path)
	}
	return nil
}

func executableName() string {
	if runtime.GOOS == "windows" {
		return "legion.exe"
	}
	return "legion"
}
func stringPtr(s string) *string { return &s }

func stableExecutable(path, current string) bool {
	want := filepath.Join(current, "bin", executableName())
	for _, component := range components(path) {
		if component == ".." {
			return false
		}
	}
	if samePath(path, want) || windowsLocalCacheAlias(want, path) {
		return true
	}
	rp, ep := filepath.EvalSymlinks(path)
	rw, ew := filepath.EvalSymlinks(want)
	return ep == nil && ew == nil && (samePath(rp, rw) || windowsLocalCacheAlias(want, rp))
}

// Packaged Windows apps can expose LOCALAPPDATA through Packages/.../LocalCache/Local.
// Accept only that exact virtualization prefix and the original stable suffix.
func windowsLocalCacheAlias(root, path string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	local, _ := env.Capture().Value("LOCALAPPDATA")
	if local == "" {
		return false
	}
	l, r, p := components(local), components(root), components(path)
	if len(r) <= len(l) || len(p) <= len(l)+4 {
		return false
	}
	for i := range l {
		if !componentEqual(l[i], r[i]) || !componentEqual(l[i], p[i]) {
			return false
		}
	}
	if !componentEqual(p[len(l)], "Packages") || !componentEqual(p[len(l)+2], "LocalCache") || !componentEqual(p[len(l)+3], "Local") {
		return false
	}
	suffix := r[len(l):]
	virtual := p[len(l)+4:]
	for _, part := range p {
		if part == ".." {
			return false
		}
	}
	if len(virtual) < len(suffix) || (componentEqual(filepath.Base(root), executableName()) && len(virtual) != len(suffix)) {
		return false
	}
	for i := range suffix {
		if !componentEqual(suffix[i], virtual[i]) {
			return false
		}
	}
	return true
}

func isContained(root, path string) bool {
	if !filepath.IsAbs(root) || !filepath.IsAbs(path) {
		return false
	}
	r := components(root)
	p := components(path)
	for _, c := range p {
		if c == ".." {
			return false
		}
	}
	if len(p) < len(r) {
		return false
	}
	for i := range r {
		if !componentEqual(r[i], p[i]) {
			return false
		}
	}
	return true
}

func samePath(a, b string) bool { return len(components(a)) == len(components(b)) && isContained(a, b) }

func components(path string) []string {
	s := strings.ReplaceAll(path, "\\", "/")
	s = strings.TrimPrefix(s, "//?/")
	if strings.HasPrefix(s, "UNC/") {
		s = "//" + strings.TrimPrefix(s, "UNC/")
	}
	var out []string
	for _, c := range strings.Split(s, "/") {
		if c != "" && c != "." {
			out = append(out, c)
		}
	}
	return out
}
func componentEqual(a, b string) bool {
	return runtime.GOOS == "windows" && strings.EqualFold(a, b) || runtime.GOOS != "windows" && a == b
}

func pathHasSymlinkComponent(root, path string) bool {
	root = filepath.Clean(root)
	cur := filepath.Clean(path)
	for {
		if samePath(cur, root) {
			return false
		}
		if info, err := os.Lstat(cur); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return true
		}
		next := filepath.Dir(cur)
		if samePath(next, cur) {
			return false
		}
		cur = next
	}
}
