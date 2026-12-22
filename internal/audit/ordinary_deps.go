package audit

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	depVirtualPrefix = "~dep/cargo/"
	maxDepFile       = 256 << 10
	maxDepWalk       = 400
)

// DependencyPackage is a dependency on a reviewed path. Its source is read only
// when its resolved name and version match a folder the caller named; otherwise
// the limitation says why it was not. Its files never count as the app's files.
type DependencyPackage struct {
	Ecosystem  string `json:"ecosystem"`
	Name       string `json:"name"`
	Version    string `json:"version"`
	Binding    string `json:"binding"`
	Prefix     string `json:"prefix"`
	Root       string `json:"root,omitempty"`
	Available  bool   `json:"available"`
	Included   int    `json:"included"`
	Limitation string `json:"limitation,omitempty"`
}

var crateWord = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`)

type lockPackage struct{ name, version, source string }

var lockBlock = regexp.MustCompile(`(?m)^\[\[package\]\]\nname = "([^"]+)"\nversion = "([^"]+)"(?:\nsource = "([^"]*)")?`)

func parseCargoLock(raw []byte) []lockPackage {
	var out []lockPackage
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for _, m := range lockBlock.FindAllStringSubmatch(text, -1) {
		out = append(out, lockPackage{m[1], m[2], m[3]})
	}
	return out
}

type depResolver struct {
	root, depRoot string
	locks         map[string][]lockPackage
	pkgs          map[string]*DependencyPackage
}

func newDepResolver(root, depRoot string) *depResolver {
	return &depResolver{root: root, depRoot: depRoot, locks: map[string][]lockPackage{}, pkgs: map[string]*DependencyPackage{}}
}

// lockFor reads the nearest Cargo.lock at or above the folder of a first-party file.
func (d *depResolver) lockFor(fromFile string) []lockPackage {
	for dir := path.Dir(fromFile); ; dir = path.Dir(dir) {
		if pkgs, ok := d.locks[dir]; ok {
			return pkgs
		}
		raw, err := readInRoot(d.root, path.Join(dir, "Cargo.lock"), 8<<20)
		if err == nil {
			d.locks[dir] = parseCargoLock(raw)
			return d.locks[dir]
		}
		if dir == "." || dir == "/" {
			return nil
		}
	}
}

// resolve binds a crate named in first-party code to its Cargo.lock entry. A
// workspace or path member has no source and is first-party, so it returns nil.
func (d *depResolver) resolve(fromFile, crate string) *DependencyPackage {
	var matches []lockPackage
	for _, p := range d.lockFor(fromFile) {
		if strings.ReplaceAll(p.name, "-", "_") == crate && p.source != "" {
			matches = append(matches, p)
		}
	}
	if len(matches) == 0 {
		return nil
	}
	if len(matches) > 1 {
		return &DependencyPackage{Ecosystem: "cargo", Name: crate, Binding: "Cargo.lock", Prefix: depVirtualPrefix + crate + "@ambiguous", Limitation: "Cargo.lock holds several versions of " + crate + "; the one this path uses is not bound"}
	}
	p := matches[0]
	if !crateWord.MatchString(p.name) || !crateWord.MatchString(p.version) {
		return &DependencyPackage{Ecosystem: "cargo", Name: crate, Binding: "Cargo.lock", Prefix: depVirtualPrefix + crate + "@invalid", Limitation: "Cargo.lock names a package or version with unsafe characters"}
	}
	key := p.name + "@" + p.version
	if known, ok := d.pkgs[key]; ok {
		return known
	}
	pkg := &DependencyPackage{Ecosystem: "cargo", Name: p.name, Version: p.version, Binding: "Cargo.lock", Prefix: depVirtualPrefix + key}
	d.pkgs[key] = pkg
	switch {
	case !strings.HasPrefix(p.source, "registry+"):
		pkg.Limitation = "the source of " + key + " is not a registry; a pinned revision is not read"
	case d.depRoot == "":
		pkg.Limitation = "no dependency source folder was named; pass --dependency-root to read " + key
	default:
		d.verify(pkg)
	}
	return pkg
}

var (
	manifestName    = regexp.MustCompile(`(?m)^name\s*=\s*"([^"]+)"`)
	manifestVersion = regexp.MustCompile(`(?m)^version\s*=\s*"([^"]+)"`)
)

func (d *depResolver) verify(pkg *DependencyPackage) {
	dir := filepath.Join(d.depRoot, pkg.Name+"-"+pkg.Version)
	raw, err := readInRoot(dir, "Cargo.toml", 1<<20)
	if err != nil {
		pkg.Limitation = "source for " + pkg.Name + "@" + pkg.Version + " is not under the dependency folder" + foundVersions(d.depRoot, pkg.Name)
		return
	}
	n, v := manifestName.FindSubmatch(raw), manifestVersion.FindSubmatch(raw)
	if n == nil || v == nil || string(n[1]) != pkg.Name || string(v[1]) != pkg.Version {
		pkg.Limitation = "the folder named for " + pkg.Name + "@" + pkg.Version + " declares a different package or version"
		return
	}
	pkg.Root, pkg.Available = dir, true
}

func foundVersions(depRoot, name string) string {
	entries, err := os.ReadDir(depRoot)
	if err != nil {
		return ""
	}
	var found []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), name+"-") && len(found) < 5 {
			found = append(found, e.Name())
		}
	}
	if len(found) == 0 {
		return ""
	}
	sort.Strings(found)
	return "; found only " + strings.Join(found, ", ")
}

// findFn locates the implementation of fn below the package's src folder and
// returns it as a cited site. It follows no link out of the package root.
func (d *depResolver) findFn(pkg *DependencyPackage, fn string) (flowSite, bool) {
	if !pkg.Available {
		return flowSite{}, false
	}
	root, err := os.OpenRoot(pkg.Root)
	if err != nil {
		return flowSite{}, false
	}
	defer root.Close()
	decl := regexp.MustCompile(`(?m)^\s*(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?fn\s+` + regexp.QuoteMeta(fn) + `\b`)
	var site flowSite
	seen := 0
	_ = fs.WalkDir(root.FS(), "src", func(p string, e fs.DirEntry, err error) error {
		if err != nil || site.Path != "" {
			return fs.SkipAll
		}
		if seen++; seen > maxDepWalk {
			return fs.SkipAll
		}
		if !e.Type().IsRegular() || path.Ext(p) != ".rs" {
			return nil
		}
		raw, err := readInRoot(pkg.Root, p, maxDepFile)
		if err != nil {
			return nil
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if loc := decl.FindStringIndex(text); loc != nil {
			line := strings.Count(text[:loc[0]], "\n") + 1
			site = flowSite{Role: "dependency", Path: pkg.Prefix + "/" + p, Line: line, Digest: bytesDigest(raw), Excerpt: excerptAround(text, line)}
			return fs.SkipAll
		}
		return nil
	})
	return site, site.Path != ""
}

// splitDependencyPath splits ~dep/cargo/<name>@<version>/<rel> into its package prefix and file.
func splitDependencyPath(p string) (prefix, rel string, ok bool) {
	rest, found := strings.CutPrefix(p, depVirtualPrefix)
	if !found {
		return "", "", false
	}
	pkg, rel, found := strings.Cut(rest, "/")
	if !found || pkg == "" || !safeReasoningPath(rel) || !filepath.IsLocal(filepath.FromSlash(rel)) {
		return "", "", false
	}
	return depVirtualPrefix + pkg, rel, true
}

// readDependencyFile re-reads one file of a verified package and returns its bytes.
func (p ReviewPlan) readDependencyFile(virtual string) ([]byte, error) {
	prefix, rel, ok := splitDependencyPath(virtual)
	if !ok {
		return nil, fmt.Errorf("%q is not a dependency path", virtual)
	}
	i := slices.IndexFunc(p.Dependencies, func(d DependencyPackage) bool { return d.Prefix == prefix })
	if i < 0 || !p.Dependencies[i].Available {
		return nil, fmt.Errorf("the plan has no readable source for %s", prefix)
	}
	return readInRoot(p.Dependencies[i].Root, rel, maxDepFile)
}
