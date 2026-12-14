package cognition

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type cargoDecl struct {
	name  string
	attrs map[string]string
	ws    bool
}

type cargoManifest struct {
	dir     string
	pkg     string
	members []string
	decls   []*cargoDecl
}

var cargoDepSection = regexp.MustCompile(`^(workspace\.|target\..+?\.)?(dependencies|dev-dependencies|build-dependencies)(?:\.(.+))?$`)

func parseCargoManifest(dir, data string) cargoManifest {
	m := cargoManifest{dir: dir}
	index := map[string]*cargoDecl{}
	get := func(name string, ws bool) *cargoDecl {
		k := name
		if ws {
			k = "ws:" + name
		}
		if d, ok := index[k]; ok {
			return d
		}
		d := &cargoDecl{name: name, attrs: map[string]string{}, ws: ws}
		index[k] = d
		m.decls = append(m.decls, d)
		return d
	}
	for _, e := range parseTOML(data) {
		switch {
		case e.section == "package" && e.key == "name":
			m.pkg = unquote(e.value)
		case e.section == "workspace" && e.key == "members":
			m.members = parseStringArray(e.value)
		}
		sm := cargoDepSection.FindStringSubmatch(e.section)
		if sm == nil {
			continue
		}
		ws := sm[1] == "workspace."
		if sm[3] != "" {
			get(unquote(sm[3]), ws).attrs[e.key] = unquote(e.value)
			continue
		}
		name, rest := e.key, ""
		if i := strings.IndexByte(e.key, '.'); i >= 0 {
			name, rest = e.key[:i], e.key[i+1:]
		}
		d := get(name, ws)
		switch {
		case rest != "":
			d.attrs[rest] = unquote(e.value)
		case strings.HasPrefix(e.value, "{"):
			for k, v := range parseInlineTable(e.value) {
				d.attrs[k] = v
			}
		default:
			d.attrs["version"] = unquote(e.value)
		}
	}
	return m
}

func parseCargoLock(data string) map[string][]string {
	out := map[string][]string{}
	name := ""
	for _, raw := range strings.Split(data, "\n") {
		line := strings.TrimRight(raw, "\r ")
		switch {
		case line == "[[package]]":
			name = ""
		case strings.HasPrefix(line, "name = "):
			name = unquote(line[len("name = "):])
		case strings.HasPrefix(line, "version = ") && name != "":
			v := unquote(line[len("version = "):])
			dup := false
			for _, x := range out[name] {
				if x == v {
					dup = true
				}
			}
			if !dup {
				out[name] = append(out[name], v)
			}
			name = ""
		}
	}
	return out
}

func pickCargoVersion(cands []string, req string) string {
	switch len(cands) {
	case 0:
		return ""
	case 1:
		return cands[0]
	}
	req = strings.TrimSpace(strings.SplitN(req, ",", 2)[0])
	req = strings.TrimLeft(req, "^~=<> ")
	if i := strings.IndexAny(req, "* "); i >= 0 {
		req = req[:i]
	}
	req = strings.TrimSuffix(req, ".")
	if req == "" {
		return ""
	}
	found := ""
	for _, v := range cands {
		if v == req || strings.HasPrefix(v, req+".") {
			if found != "" {
				return ""
			}
			found = v
		}
	}
	return found
}

func (e Env) cargoHome() string {
	if e.CargoHome != "" {
		return e.CargoHome
	}
	if e.Home != "" {
		return filepath.Join(e.Home, ".cargo")
	}
	return ""
}

func cargoSource(env Env, name, version string) string {
	home := env.cargoHome()
	if home == "" {
		return ""
	}
	pattern := filepath.Join(escapeGlob(home), "registry", "src", "*", escapeGlob(name+"-"+version))
	matches, _ := filepath.Glob(pattern)
	sort.Strings(matches)
	for _, m := range matches {
		if isDir(m) {
			return m
		}
	}
	return ""
}

func cargoDeps(root string, env Env) []Dep {
	data, ok := readCapped(filepath.Join(root, "Cargo.toml"))
	if !ok {
		return nil
	}
	rm := parseCargoManifest(root, string(data))
	manifests := []cargoManifest{rm}
	seen := map[string]bool{filepath.Join(root, "Cargo.toml"): true}
	for _, pat := range rm.members {
		clean := filepath.Clean(filepath.FromSlash(pat))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(escapeGlob(root), clean, "Cargo.toml"))
		sort.Strings(matches)
		for _, mp := range matches {
			if len(manifests) >= maxManifests {
				break
			}
			if seen[mp] {
				continue
			}
			seen[mp] = true
			md, ok := readCapped(mp)
			if !ok {
				continue
			}
			manifests = append(manifests, parseCargoManifest(filepath.Dir(mp), string(md)))
		}
	}
	memberNames := map[string]bool{}
	wsDecls := map[string]*cargoDecl{}
	for _, m := range manifests {
		if m.pkg != "" {
			memberNames[m.pkg] = true
		}
	}
	for _, d := range rm.decls {
		if d.ws {
			wsDecls[d.name] = d
		}
	}

	lockData, lockOK := readCapped(filepath.Join(root, "Cargo.lock"))
	var lock map[string][]string
	if lockOK {
		lock = parseCargoLock(string(lockData))
	}

	var deps []Dep
	seenDep := map[string]bool{}
	for _, m := range manifests {
		for _, d := range m.decls {
			attrs := map[string]string{}
			for k, v := range d.attrs {
				attrs[k] = v
			}
			pathBase := m.dir
			if attrs["workspace"] == "true" && !d.ws {
				if w, ok := wsDecls[d.name]; ok {
					for _, k := range []string{"package", "version", "path"} {
						if _, has := attrs[k]; !has {
							if v, ok := w.attrs[k]; ok {
								attrs[k] = v
								if k == "path" {
									pathBase = root
								}
							}
						}
					}
				}
			}
			real := d.name
			if p := attrs["package"]; p != "" {
				real = p
			}
			if attrs["path"] != "" && memberNames[real] {
				continue
			}
			if seenDep[real] {
				continue
			}
			seenDep[real] = true
			dep := Dep{Name: real, Ecosystem: "cargo"}
			if real != d.name {
				dep.Alias = d.name
			}
			if v := pickCargoVersion(lock[real], attrs["version"]); v != "" {
				dep.Version = v
				dep.From = "Cargo.lock"
			}
			if p := attrs["path"]; p != "" {
				dir := filepath.FromSlash(p)
				if !filepath.IsAbs(dir) {
					dir = filepath.Join(pathBase, dir)
				}
				if isDir(dir) {
					dep.Source = filepath.Clean(dir)
				}
			} else if dep.Version != "" {
				dep.Source = cargoSource(env, real, dep.Version)
			}
			deps = append(deps, dep)
		}
	}
	return deps
}
