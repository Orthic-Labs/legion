package seam

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

// This file ports the manifest provider of core/lib/seam.py: _discover_cargo,
// _discover_npm, _discover_swift, _discover_python, _discover_go, discover,
// _owners and _owned_files.

var (
	testPathRE  = regexp.MustCompile(`(^|/)(tests?|__tests__|spec|specs)/|(^|/)test_[^/]*\.py$|_test\.(py|go|rs|swift)$|\.(test|spec)\.[cm]?[jt]sx?$|Tests?\.swift$|(^|/)Tests/`)
	swiftNameRE = regexp.MustCompile(`Package\(\s*name:\s*"([^"]+)"`)
	swiftDepRE  = regexp.MustCompile(`\.package\(\s*(?:name:\s*"[^"]*"\s*,\s*)?path:\s*"([^"]+)"`)
	goModuleRE  = regexp.MustCompile(`(?m)^\s*module\s+(\S+)`)
	goReplaceRE = regexp.MustCompile(`=>\s*(\.{1,2}/\S*)`)
	depNameRE   = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._\-]*)`)
	quotedRE    = regexp.MustCompile(`["']([^"']+)["']`)
	nameSepRE   = regexp.MustCompile(`[-_.]+`)
)

var (
	npmLocks   = []string{"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", "pnpm-workspace.yaml", ".nvmrc", ".npmrc"}
	cargoShare = []string{"Cargo.toml", "Cargo.lock", ".cargo/config.toml", "rust-toolchain.toml"}
	pyLocks    = []string{"uv.lock", "poetry.lock", "requirements.txt", "requirements-dev.txt", "setup.cfg", "tox.ini", "pytest.ini"}
	skipDirs   = []string{"node_modules/", ".build/", "target/", ".venv/", "__pycache__/"}
)

// pkg is one manifest package: its ecosystem, its directory, its name, the
// directories it depends on and the files that belong to it as a unit.
type pkg struct {
	eco   string
	dir   string
	name  string
	deps  map[string]bool
	named map[string]bool
	extra []string
}

type pkgKey struct {
	eco string
	dir string
}

func (p *pkg) key() pkgKey {
	return pkgKey{eco: p.eco, dir: p.dir}
}

// dirOf is seam._dir: the directory of a repository-relative path, "." at the top.
func dirOf(rel string) string {
	i := strings.LastIndex(rel, "/")
	if i < 0 {
		return "."
	}
	if i == 0 {
		return "."
	}
	return rel[:i]
}

// baseOf is the last path segment.
func baseOf(rel string) string {
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[i+1:]
	}
	return rel
}

// join is seam._join: base and rel joined and normalized, "." when empty. An
// absolute rel ignores base, as os.path.join does.
func join(base, rel string) string {
	if base == "." || strings.HasPrefix(rel, "/") {
		base = ""
	}
	p := path.Join(base, rel)
	if p == "" || p == "." {
		return "."
	}
	return p
}

// at is seam._at: name inside dirpath.
func at(dirpath, name string) string {
	if dirpath == "." {
		return name
	}
	return dirpath + "/" + name
}

// owns is seam._owns: whether path is dirpath or inside it.
func owns(dirpath, p string) bool {
	return dirpath == "." || p == dirpath || strings.HasPrefix(p, dirpath+"/")
}

// filesNamed returns the files whose last segment is name, in input order.
func filesNamed(files []string, name string) []string {
	var out []string
	for _, f := range files {
		if baseOf(f) == name {
			out = append(out, f)
		}
	}
	return out
}

// keepFiles keeps the candidates that are in files (the `e in files` filter).
func keepFiles(candidates []string, files map[string]bool) []string {
	var out []string
	for _, c := range candidates {
		if files[c] {
			out = append(out, c)
		}
	}
	return out
}

// sortedByLenDesc orders directories longest first (sorted(roots, key=len,
// reverse=True)), keeping input order for ties.
func sortedByLenDesc(dirs []string) []string {
	out := append([]string(nil), dirs...)
	sort.SliceStable(out, func(i, j int) bool {
		return repoctx.RuneLen(out[i]) > repoctx.RuneLen(out[j])
	})
	return out
}

// normName is seam._norm_name: lower case, with runs of -, _ and . as one -.
func normName(name string) string {
	return nameSepRE.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-")
}

// depName is seam._dep_name: the normalized name at the start of a requirement.
func depName(spec string) string {
	m := depNameRE.FindStringSubmatch(spec)
	if m == nil {
		return ""
	}
	return normName(m[1])
}

// discover is seam.discover: the packages of every supported manifest.
func discover(proj string, files []string) []*pkg {
	var out []*pkg
	out = append(out, discoverCargo(proj, files)...)
	out = append(out, discoverNpm(proj, files)...)
	out = append(out, discoverSwift(proj, files)...)
	out = append(out, discoverPython(proj, files)...)
	out = append(out, discoverGo(proj, files)...)
	return out
}

func discoverCargo(proj string, files []string) []*pkg {
	fileSet := toSet(files)
	manifests := filesNamed(files, "Cargo.toml")
	parsed := map[string]*tomlDoc{}
	roots := map[string]*tomlDoc{}
	var rootDirs []string
	for _, f := range manifests {
		parsed[f] = tomlLite(readProjectFile(proj, f))
	}
	for _, f := range manifests {
		if parsed[f].has("workspace") {
			d := dirOf(f)
			if _, seen := roots[d]; !seen {
				rootDirs = append(rootDirs, d)
			}
			roots[d] = parsed[f]
		}
	}
	var out []*pkg
	for _, f := range manifests {
		t := parsed[f]
		d := dirOf(f)
		if !t.has("package") {
			continue
		}
		wsDir, hasWs := "", false
		for _, cand := range sortedByLenDesc(rootDirs) {
			if owns(cand, d) {
				wsDir, hasWs = cand, true
				break
			}
		}
		deps, wsNames := cargoDepPaths(t)
		wsPaths := map[string]string{}
		if hasWs {
			rootPaths, _ := cargoDepPaths(roots[wsDir])
			for _, dp := range rootPaths {
				wsPaths[dp.name] = join(wsDir, dp.path)
			}
		}
		dirs := map[string]bool{}
		for _, dp := range deps {
			dirs[join(d, dp.path)] = true
		}
		for _, n := range wsNames {
			if p, ok := wsPaths[n]; ok {
				dirs[p] = true
			}
		}
		base := d
		if hasWs {
			base = wsDir
		}
		extra := []string{f}
		for _, n := range cargoShare {
			extra = append(extra, at(base, n))
		}
		raw, ok := t.tables["package"].vals["name"]
		if !ok {
			raw = d
		}
		name := unquote(raw)
		out = append(out, &pkg{eco: "cargo", dir: d, name: name, deps: dirs, extra: keepFiles(extra, fileSet)})
	}
	return out
}

func discoverNpm(proj string, files []string) []*pkg {
	fileSet := toSet(files)
	manifests := filesNamed(files, "package.json")
	data := map[string]map[string]any{}
	for _, f := range manifests {
		var obj map[string]any
		if err := json.Unmarshal([]byte(readProjectFile(proj, f)), &obj); err != nil || obj == nil {
			obj = map[string]any{}
		}
		data[f] = obj
	}
	roots := map[string]string{}
	var rootDirs []string
	for _, f := range manifests {
		ws := data[f]["workspaces"]
		if m, ok := ws.(map[string]any); ok {
			ws = m["packages"]
		}
		if list, ok := ws.([]any); ok && len(list) > 0 {
			d := dirOf(f)
			if _, seen := roots[d]; !seen {
				rootDirs = append(rootDirs, d)
			}
			roots[d] = f
		}
	}
	names := map[string]string{}
	for _, f := range manifests {
		if _, isRoot := roots[dirOf(f)]; !isRoot {
			names[npmName(data[f], dirOf(f))] = dirOf(f)
		}
	}
	var out []*pkg
	for _, f := range manifests {
		d := dirOf(f)
		if _, isRoot := roots[d]; isRoot {
			continue
		}
		deps := map[string]bool{}
		for _, field := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"} {
			obj, _ := data[f][field].(map[string]any)
			for dep := range obj {
				if target, ok := names[dep]; ok && target != d {
					deps[target] = true
				}
			}
		}
		wsDir, hasWs := "", false
		for _, cand := range sortedByLenDesc(rootDirs) {
			if cand != d && owns(cand, d) {
				wsDir, hasWs = cand, true
				break
			}
		}
		base := d
		extra := []string{f}
		if hasWs {
			base = wsDir
			extra = append(extra, roots[wsDir])
		}
		for _, n := range npmLocks {
			extra = append(extra, at(base, n))
		}
		out = append(out, &pkg{eco: "npm", dir: d, name: npmName(data[f], d), deps: deps, extra: keepFiles(extra, fileSet)})
	}
	return out
}

// npmName is data.get("name") or dir: the package name when it is a non-empty string.
func npmName(obj map[string]any, dir string) string {
	if s, ok := obj["name"].(string); ok && s != "" {
		return s
	}
	return dir
}

func discoverSwift(proj string, files []string) []*pkg {
	fileSet := toSet(files)
	var out []*pkg
	for _, f := range filesNamed(files, "Package.swift") {
		d := dirOf(f)
		text := readProjectFile(proj, f)
		deps := map[string]bool{}
		for _, m := range swiftDepRE.FindAllStringSubmatch(text, -1) {
			deps[join(d, m[1])] = true
		}
		name := d
		if m := swiftNameRE.FindStringSubmatch(text); m != nil {
			name = m[1]
		}
		extra := []string{f, at(d, "Package.resolved")}
		out = append(out, &pkg{eco: "swift", dir: d, name: name, deps: deps, extra: keepFiles(extra, fileSet)})
	}
	return out
}

func discoverPython(proj string, files []string) []*pkg {
	fileSet := toSet(files)
	var out []*pkg
	for _, f := range filesNamed(files, "pyproject.toml") {
		d := dirOf(f)
		t := tomlLite(readProjectFile(proj, f))
		raw := t.value("project", "name")
		if raw == "" {
			raw = t.value("tool.poetry", "name")
		}
		if raw == "" {
			raw = d
		}
		deps := map[string]bool{}
		named := map[string]bool{}
		for _, table := range t.names {
			entries := t.tables[table]
			if strings.HasSuffix(table, ".dependencies") || table == "tool.uv.sources" {
				for _, k := range entries.keys {
					if m := pathValueRE.FindStringSubmatch(entries.vals[k]); m != nil {
						deps[join(d, m[1])] = true
					}
				}
			}
			if table == "project" || strings.HasPrefix(table, "project.optional-dependencies") || table == "dependency-groups" {
				for _, k := range entries.keys {
					if k == "dependencies" || table != "project" {
						for _, m := range quotedRE.FindAllStringSubmatch(entries.vals[k], -1) {
							named[depName(m[1])] = true
						}
					}
				}
			} else if strings.HasSuffix(table, "poetry.dependencies") {
				for _, k := range entries.keys {
					named[normName(k)] = true
				}
			}
		}
		extra := []string{f}
		for _, n := range pyLocks {
			extra = append(extra, at(d, n))
		}
		out = append(out, &pkg{eco: "python", dir: d, name: unquote(raw), deps: deps, named: named, extra: keepFiles(extra, fileSet)})
	}
	byName := map[string]string{}
	for _, p := range out {
		byName[normName(p.name)] = p.dir
	}
	for _, p := range out {
		for n := range p.named {
			if target, ok := byName[n]; ok && target != p.dir {
				p.deps[target] = true
			}
		}
		p.named = nil
	}
	return out
}

func discoverGo(proj string, files []string) []*pkg {
	fileSet := toSet(files)
	var out []*pkg
	for _, f := range filesNamed(files, "go.mod") {
		d := dirOf(f)
		text := readProjectFile(proj, f)
		deps := map[string]bool{}
		for _, m := range goReplaceRE.FindAllStringSubmatch(text, -1) {
			deps[join(d, m[1])] = true
		}
		name := d
		if m := goModuleRE.FindStringSubmatch(text); m != nil {
			name = m[1]
		}
		extra := []string{f, at(d, "go.sum"), "go.work", "go.work.sum"}
		out = append(out, &pkg{eco: "go", dir: d, name: name, deps: deps, extra: keepFiles(extra, fileSet)})
	}
	return out
}

// owners is seam._owners: the packages whose directory is the longest one
// that owns path.
func owners(p string, pkgs []*pkg) []*pkg {
	best := -1
	var out []*pkg
	for _, q := range pkgs {
		if !owns(q.dir, p) {
			continue
		}
		size := 0
		if q.dir != "." {
			size = repoctx.RuneLen(q.dir)
		}
		if size > best {
			best, out = size, []*pkg{q}
		} else if size == best {
			out = append(out, q)
		}
	}
	return out
}

// ownedFiles is seam._owned_files: the files under a package's directory that
// no nested package owns.
func ownedFiles(q *pkg, pkgs []*pkg, files []string) []string {
	var inner []string
	for _, other := range pkgs {
		if other.dir != q.dir && owns(q.dir, other.dir) {
			inner = append(inner, other.dir)
		}
	}
	var out []string
	for _, f := range files {
		if !owns(q.dir, f) {
			continue
		}
		nested := false
		for _, d := range inner {
			if owns(d, f) {
				nested = true
				break
			}
		}
		if !nested {
			out = append(out, f)
		}
	}
	return out
}

// readProjectFile is seam._read: the file as text with universal newlines and
// invalid UTF-8 replaced, "" when it cannot be read.
func readProjectFile(proj, rel string) string {
	data, err := os.ReadFile(filepath.Join(proj, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	return repoctx.NormalizeText(strings.ToValidUTF8(string(data), "�"))
}

// skippedPath reports whether a path is under one of the skipped build or
// dependency directories (seam._files).
func skippedPath(f string) bool {
	for _, d := range skipDirs {
		if strings.Contains("/"+f, "/"+d) {
			return true
		}
	}
	return false
}

func toSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, s := range items {
		out[s] = true
	}
	return out
}
