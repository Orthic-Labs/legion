package cognition

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

type goReq struct{ path, version string }

type goRepl struct{ old, oldVer, target, targetVer string }

func parseGoMod(data string) ([]goReq, []goRepl) {
	var reqs []goReq
	var repls []goRepl
	block := ""
	for _, raw := range strings.Split(data, "\n") {
		line := strings.TrimSpace(raw)
		indirect := false
		if i := strings.Index(line, "//"); i >= 0 {
			indirect = strings.Contains(line[i:], "indirect")
			line = strings.TrimSpace(line[:i])
		}
		if line == "" {
			continue
		}
		f := strings.Fields(line)
		if block != "" {
			if f[0] == ")" {
				block = ""
				continue
			}
			addGoEntry(block, f, indirect, &reqs, &repls)
			continue
		}
		if len(f) >= 2 && f[1] == "(" {
			block = f[0]
			continue
		}
		if len(f) >= 2 {
			addGoEntry(f[0], f[1:], indirect, &reqs, &repls)
		}
	}
	return reqs, repls
}

func addGoEntry(kind string, f []string, indirect bool, reqs *[]goReq, repls *[]goRepl) {
	switch kind {
	case "require":
		if len(f) >= 2 && !indirect {
			*reqs = append(*reqs, goReq{path: unquote(f[0]), version: f[1]})
		}
	case "replace":
		arrow := -1
		for i, t := range f {
			if t == "=>" {
				arrow = i
				break
			}
		}
		if arrow < 1 || arrow+1 >= len(f) {
			return
		}
		r := goRepl{old: unquote(f[0]), target: unquote(f[arrow+1])}
		if arrow >= 2 {
			r.oldVer = f[1]
		}
		if len(f) > arrow+2 {
			r.targetVer = f[arrow+2]
		}
		*repls = append(*repls, r)
	}
}

func isLocalPath(p string) bool {
	return strings.HasPrefix(p, "./") || strings.HasPrefix(p, "../") || strings.HasPrefix(p, ".\\") ||
		strings.HasPrefix(p, "..\\") || p == "." || p == ".." || filepath.IsAbs(p) || strings.HasPrefix(p, "/")
}

func findRepl(repls []goRepl, req goReq) (goRepl, bool) {
	for _, r := range repls {
		if r.old == req.path && r.oldVer == req.version {
			return r, true
		}
	}
	for _, r := range repls {
		if r.old == req.path && r.oldVer == "" {
			return r, true
		}
	}
	return goRepl{}, false
}

func (e Env) modCache() string {
	if e.GoModCache != "" {
		return e.GoModCache
	}
	gopath := ""
	if e.GoPath != "" {
		gopath = filepath.SplitList(e.GoPath)[0]
	}
	if gopath == "" && e.Home != "" {
		gopath = filepath.Join(e.Home, "go")
	}
	if gopath == "" {
		return ""
	}
	return filepath.Join(gopath, "pkg", "mod")
}

func escapeModPath(p string) string {
	var b strings.Builder
	for _, r := range p {
		if unicode.IsUpper(r) {
			b.WriteByte('!')
			b.WriteRune(unicode.ToLower(r))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func goSource(root, modcache, modPath, version string) string {
	if modcache != "" {
		dir := filepath.Join(modcache, filepath.FromSlash(escapeModPath(modPath))+"@"+version)
		if isDir(dir) {
			return dir
		}
	}
	vendor := filepath.Join(root, "vendor", filepath.FromSlash(modPath))
	if isDir(vendor) {
		return vendor
	}
	return ""
}

func goDeps(root string, env Env) []Dep {
	data, ok := readCapped(filepath.Join(root, "go.mod"))
	if !ok {
		return nil
	}
	reqs, repls := parseGoMod(string(data))
	modcache := env.modCache()
	var deps []Dep
	seen := map[string]bool{}
	for _, r := range reqs {
		if seen[r.path] {
			continue
		}
		seen[r.path] = true
		d := Dep{Name: r.path, Ecosystem: "go", Version: r.version, From: "go.mod"}
		srcPath, srcVer := r.path, r.version
		if rp, ok := findRepl(repls, r); ok {
			if isLocalPath(rp.target) {
				dir := filepath.FromSlash(rp.target)
				if !filepath.IsAbs(dir) {
					dir = filepath.Join(root, dir)
				}
				if isDir(dir) {
					d.Source = filepath.Clean(dir)
				}
				deps = append(deps, d)
				continue
			}
			srcPath = rp.target
			if rp.targetVer != "" {
				srcVer = rp.targetVer
				d.Version = rp.targetVer
			}
		}
		d.Source = goSource(root, modcache, srcPath, srcVer)
		deps = append(deps, d)
	}
	return deps
}

var goMajor = regexp.MustCompile(`^v\d+$`)
var goDotMajor = regexp.MustCompile(`^(.+)\.v\d+$`)

func goFinal(modPath string) string {
	parts := strings.Split(modPath, "/")
	last := parts[len(parts)-1]
	if goMajor.MatchString(last) && len(parts) > 1 {
		last = parts[len(parts)-2]
	}
	return last
}

func goFinals(modPath string) []string {
	f := goFinal(modPath)
	out := []string{f}
	if m := goDotMajor.FindStringSubmatch(f); m != nil {
		out = append(out, m[1])
	}
	return out
}
