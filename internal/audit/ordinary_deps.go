package audit

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const (
	depVirtualPrefix = "~dep/cargo/"
	maxDepFile       = 256 << 10
	maxDepWalk       = 400
	cratesIOSource   = "registry+https://github.com/rust-lang/crates.io-index"
)

// cratesIOFolder matches the folder names cargo gives the sources it unpacks from crates.io.
var cratesIOFolder = regexp.MustCompile(`^(?:index\.crates\.io-[0-9a-f]{16}|github\.com-1ecc6299db9ec823)$`)

// Provenance of inspected dependency source. Neither value shows that the bytes
// are the package Cargo.lock locks: that needs the downloaded archive, which lies
// outside the authorized dependency folder and is not read.
const (
	provenanceRecord = "local-checksum-record"
	provenanceName   = "unverified-cache-name"
)

// provenanceNote says what a provenance value establishes, or returns "" for an unknown value.
func provenanceNote(p string) string {
	switch p {
	case provenanceRecord:
		return "local files agree with a .cargo-checksum.json beside them whose package checksum equals Cargo.lock; that is local consistency, not proof that they are the locked package"
	case provenanceName:
		return "the folder name and the Cargo.toml inside match the locked name and version; its bytes are not checked against Cargo.lock, so it is not shown to be the locked source"
	}
	return ""
}

// DependencyPackage is a dependency on a reviewed path. Its local source is
// inspected only when Cargo.toml and Cargo.lock bind it and a folder below Root
// carries its name and version; Provenance says how far that folder is trusted,
// and otherwise the limitation says why it was not read. Its files never count
// as the app's files.
type DependencyPackage struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Binding   string `json:"binding"`
	Prefix    string `json:"prefix"`
	// Root is the dependency folder the caller authorized. The package is opened below it.
	Root       string `json:"root,omitempty"`
	Available  bool   `json:"available"`
	Provenance string `json:"provenance,omitempty"`
	Included   int    `json:"included"`
	Limitation string `json:"limitation,omitempty"`
}

func (p DependencyPackage) label() string {
	if p.Version == "" {
		return p.Name
	}
	return p.Name + "@" + p.Version
}

func (p DependencyPackage) folder() string { return p.Name + "-" + p.Version }

var crateWord = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`)

type lockPackage struct {
	Name     string `toml:"name"`
	Version  string `toml:"version"`
	Source   string `toml:"source"`
	Checksum string `toml:"checksum"`
}

type depResolver struct {
	root, depRoot string
	// unpackedBy is the real folder name of the dependency root, where cargo names the registry.
	unpackedBy string
	locks      map[string][]lockPackage
	manifests  map[string]map[string]any
	pkgs       map[string]*DependencyPackage
	locked     map[string]lockPackage
	checksums  map[string]map[string]string
}

func newDepResolver(root, depRoot string) *depResolver {
	d := &depResolver{root: root, depRoot: depRoot, locks: map[string][]lockPackage{}, manifests: map[string]map[string]any{},
		pkgs: map[string]*DependencyPackage{}, locked: map[string]lockPackage{}, checksums: map[string]map[string]string{}}
	if depRoot != "" {
		if resolved, err := filepath.EvalSymlinks(depRoot); err == nil {
			d.unpackedBy = filepath.Base(resolved)
		}
	}
	return d
}

// lockFor reads the nearest Cargo.lock at or above the folder of a first-party file.
func (d *depResolver) lockFor(fromFile string) []lockPackage {
	for dir := path.Dir(fromFile); ; dir = path.Dir(dir) {
		if pkgs, ok := d.locks[dir]; ok {
			return pkgs
		}
		raw, err := readInRoot(d.root, path.Join(dir, "Cargo.lock"), 8<<20)
		if err == nil {
			var doc struct {
				Package []lockPackage `toml:"package"`
			}
			if toml.Unmarshal(raw, &doc) != nil {
				doc.Package = nil
			}
			d.locks[dir] = doc.Package
			return doc.Package
		}
		if dir == "." || dir == "/" {
			return nil
		}
	}
}

// manifestAbove returns the nearest Cargo.toml at or above dir that holds the table.
func (d *depResolver) manifestAbove(dir, table string) (string, map[string]any) {
	for ; ; dir = path.Dir(dir) {
		doc, known := d.manifests[dir]
		if !known {
			raw, err := readInRoot(d.root, path.Join(dir, "Cargo.toml"), 1<<20)
			if err == nil && toml.Unmarshal(raw, &doc) != nil {
				doc = nil
			}
			d.manifests[dir] = doc
		}
		if _, ok := doc[table].(map[string]any); ok {
			return dir, doc
		}
		if dir == "." || dir == "/" {
			return "", nil
		}
	}
}

// declared returns the package that crate names in the Cargo.toml above the
// calling file, following a package alias. It returns an empty name for a crate
// that is first-party or not a dependency, and a limitation when it cannot tell.
func (d *depResolver) declared(fromFile, crate string) (name, limitation string) {
	dir, doc := d.manifestAbove(path.Dir(fromFile), "package")
	if doc == nil {
		return "", ""
	}
	tables := []any{doc["dependencies"]}
	targets, _ := doc["target"].(map[string]any)
	for _, t := range targets {
		if target, ok := t.(map[string]any); ok {
			tables = append(tables, target["dependencies"])
		}
	}
	names := map[string]bool{}
	for _, raw := range tables {
		table, _ := raw.(map[string]any)
		for key, value := range table {
			if strings.ReplaceAll(key, "-", "_") != crate {
				continue
			}
			spec, _ := value.(map[string]any)
			if inherit, _ := spec["workspace"].(bool); inherit {
				_, parent := d.manifestAbove(dir, "workspace")
				workspace, _ := parent["workspace"].(map[string]any)
				shared, _ := workspace["dependencies"].(map[string]any)
				inherited, ok := shared[key]
				if !ok {
					return "", "Cargo.toml takes " + crate + " from a workspace that does not declare it"
				}
				spec, _ = inherited.(map[string]any)
			}
			if _, local := spec["path"]; local {
				return "", ""
			}
			target, renamed := spec["package"].(string)
			if !renamed {
				target = key
			}
			names[target] = true
		}
	}
	if len(names) > 1 {
		return "", "Cargo.toml gives the name " + crate + " to different packages by target"
	}
	for target := range names {
		name = target
	}
	return name, ""
}

func unboundDependency(crate, limitation string) *DependencyPackage {
	return &DependencyPackage{Ecosystem: "cargo", Name: crate, Binding: "Cargo.lock", Prefix: depVirtualPrefix + crate + "@unresolved", Limitation: limitation}
}

// resolve binds a crate named in first-party code to the package that Cargo.toml
// declares and Cargo.lock pins. A workspace or path member is first-party, so it returns nil.
func (d *depResolver) resolve(fromFile, crate string) *DependencyPackage {
	name, limitation := d.declared(fromFile, crate)
	if limitation != "" {
		return unboundDependency(crate, limitation)
	}
	if name == "" {
		return nil
	}
	var matches []lockPackage
	for _, p := range d.lockFor(fromFile) {
		if p.Name == name {
			matches = append(matches, p)
		}
	}
	switch {
	case len(matches) == 0:
		return unboundDependency(crate, "Cargo.toml declares "+crate+", but no Cargo.lock entry pins "+name)
	case len(matches) > 1:
		return unboundDependency(crate, "Cargo.lock holds several packages named "+name+"; the one this path uses is not bound")
	case matches[0].Source == "":
		return nil
	case !crateWord.MatchString(name) || !crateWord.MatchString(matches[0].Version):
		return unboundDependency(crate, "Cargo.lock names a package or version with unsafe characters")
	}
	p := matches[0]
	key := p.Name + "@" + p.Version
	if known, ok := d.pkgs[key]; ok {
		if d.locked[key] != p {
			return unboundDependency(crate, "two Cargo.lock files pin "+key+" to different sources")
		}
		return known
	}
	pkg := &DependencyPackage{Ecosystem: "cargo", Name: p.Name, Version: p.Version, Binding: "Cargo.lock", Prefix: depVirtualPrefix + key}
	d.pkgs[key], d.locked[key] = pkg, p
	switch {
	case !strings.HasPrefix(p.Source, "registry+") && !strings.HasPrefix(p.Source, "sparse+"):
		pkg.Limitation = "the source of " + key + " is not a registry; a pinned revision is not read"
	case d.depRoot == "":
		pkg.Limitation = "no dependency source folder was named; pass --dependency-root to read " + key
	default:
		d.verify(pkg, p)
	}
	return pkg
}

// openPackage opens one package folder through the authorized dependency root,
// so a link that leaves that root is refused.
func openPackage(depRoot, folder string) (*os.Root, error) {
	root, err := os.OpenRoot(depRoot)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.OpenRoot(folder)
}

// verify decides whether a folder may be inspected and records how far it is
// trusted. A checksum record beside the files only makes them consistent with
// that record, and a cargo cache folder name is only a name; neither is proof of origin.
func (d *depResolver) verify(pkg *DependencyPackage, locked lockPackage) {
	src, err := openPackage(d.depRoot, pkg.folder())
	if err != nil {
		pkg.Limitation = "source for " + pkg.label() + " is not under the dependency folder" + foundVersions(d.depRoot, pkg.Name)
		return
	}
	defer src.Close()
	var manifest struct {
		Package struct {
			Name    string `toml:"name"`
			Version string `toml:"version"`
		} `toml:"package"`
	}
	raw, err := readFromRoot(src, "Cargo.toml", 1<<20)
	if err != nil || toml.Unmarshal(raw, &manifest) != nil || manifest.Package.Name != pkg.Name || manifest.Package.Version != pkg.Version {
		pkg.Limitation = "the folder named for " + pkg.label() + " declares a different package or version"
		return
	}
	record, err := readFromRoot(src, ".cargo-checksum.json", 8<<20)
	switch {
	case err == nil:
		var sums struct {
			Package string            `json:"package"`
			Files   map[string]string `json:"files"`
		}
		if json.Unmarshal(record, &sums) != nil || locked.Checksum == "" || sums.Package != locked.Checksum {
			pkg.Limitation = "the checksum record in the folder for " + pkg.label() + " does not equal the checksum in Cargo.lock"
			return
		}
		d.checksums[pkg.Prefix] = sums.Files
		pkg.Provenance = provenanceRecord
	case locked.Source == cratesIOSource && cratesIOFolder.MatchString(d.unpackedBy):
		pkg.Provenance = provenanceName
	default:
		pkg.Limitation = "nothing on disk proves that the folder for " + pkg.label() + " came from the registry Cargo.lock names: it has no .cargo-checksum.json, and the dependency folder is not one cargo unpacked from crates.io"
		return
	}
	pkg.Root, pkg.Available = d.depRoot, true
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

// findFn binds a call of crate::fn to its one public top-level definition, in
// src/lib.rs or in a module that src/lib.rs re-exports it from. Otherwise it
// returns why the link is unresolved.
func (d *depResolver) findFn(pkg *DependencyPackage, fn string) (flowSite, string) {
	unresolved := func(why string) (flowSite, string) {
		return flowSite{}, pkg.label() + "::" + fn + " is not resolved: " + why
	}
	src, err := openPackage(pkg.Root, pkg.folder())
	if err != nil {
		return unresolved("the package folder cannot be opened")
	}
	defer src.Close()
	decl := regexp.MustCompile(`(?m)^pub\s+(?:(?:async|const|unsafe)\s+)*fn\s+` + regexp.QuoteMeta(fn) + `\b`)
	sums, recorded := d.checksums[pkg.Prefix]
	var sites []flowSite
	lib, why, seen := "", "", 0
	walkErr := fs.WalkDir(src.FS(), "src", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if seen++; seen > maxDepWalk {
			why = "the package has too many files to search"
			return fs.SkipAll
		}
		if !e.Type().IsRegular() || path.Ext(p) != ".rs" {
			return nil
		}
		raw, err := readFromRoot(src, p, maxDepFile)
		if err != nil {
			why = p + " cannot be searched"
			return fs.SkipAll
		}
		if recorded && bytesDigest(raw) != "sha256:"+sums[p] {
			why = p + " differs from the checksum record of the package"
			return fs.SkipAll
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if p == "src/lib.rs" {
			lib = text
		}
		for _, loc := range decl.FindAllStringIndex(text, -1) {
			line := lineAt(text, loc[0])
			sites = append(sites, flowSite{Role: "dependency", Path: pkg.Prefix + "/" + p, Line: line, Digest: bytesDigest(raw), Excerpt: excerptAround(text, line), Provenance: pkg.Provenance})
		}
		return nil
	})
	switch {
	case walkErr != nil:
		return unresolved("its source folder cannot be read")
	case why != "":
		return unresolved(why)
	case len(sites) == 0:
		return unresolved("the source holds no public function of that name")
	case len(sites) > 1:
		return unresolved(fmt.Sprintf("the source holds %d public functions of that name", len(sites)))
	}
	file := strings.TrimPrefix(sites[0].Path, pkg.Prefix+"/")
	if file != "src/lib.rs" && !reexports(lib, moduleName(file), fn) {
		return unresolved(file + " defines it, but src/lib.rs does not re-export it from there")
	}
	return sites[0], ""
}

func moduleName(file string) string {
	name := strings.TrimSuffix(path.Base(file), ".rs")
	if name == "mod" {
		return path.Base(path.Dir(file))
	}
	return name
}

func reexports(lib, module, fn string) bool {
	fn = regexp.QuoteMeta(fn)
	return regexp.MustCompile(`\bpub\s+use\s+(?:[A-Za-z0-9_]+::)*` + regexp.QuoteMeta(module) + `::(?:\*|` + fn + `|\{(?:[^;}]*,)?\s*` + fn + `\s*[,}][^;]*)\s*;`).MatchString(lib)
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

// readDependencyFile re-reads one file of a verified package and refuses it unless it still has the frozen digest.
func (p ReviewPlan) readDependencyFile(virtual, digest string) ([]byte, error) {
	prefix, rel, ok := splitDependencyPath(virtual)
	if !ok {
		return nil, fmt.Errorf("%q is not a dependency path", virtual)
	}
	i := slices.IndexFunc(p.Dependencies, func(d DependencyPackage) bool { return d.Prefix == prefix })
	if i < 0 || !p.Dependencies[i].Available {
		return nil, fmt.Errorf("the plan has no readable source for %s", prefix)
	}
	changed := fmt.Errorf("dependency source %s changed or cannot be read", virtual)
	src, err := openPackage(p.Dependencies[i].Root, p.Dependencies[i].folder())
	if err != nil {
		return nil, changed
	}
	defer src.Close()
	raw, err := readFromRoot(src, rel, maxDepFile)
	if err != nil || bytesDigest(raw) != digest {
		return nil, changed
	}
	return raw, nil
}
