package cognition

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type npmLockEntry struct {
	Version string `json:"version"`
}

type npmLock struct {
	Packages     map[string]npmLockEntry `json:"packages"`
	Dependencies map[string]npmLockEntry `json:"dependencies"`
}

func (l npmLock) version(name string) string {
	if e, ok := l.Packages["node_modules/"+name]; ok && e.Version != "" {
		return e.Version
	}
	return l.Dependencies[name].Version
}

var npmName = regexp.MustCompile(`(?i)^(@[a-z0-9_.-]+/)?[a-z0-9_.-]+$`)

func npmInstalled(root, name string) (string, string) {
	if !npmName.MatchString(name) || strings.Contains(name, "..") {
		return "", ""
	}
	nm := filepath.Join(root, "node_modules")
	real, err := filepath.EvalSymlinks(filepath.Join(nm, filepath.FromSlash(name)))
	if err != nil {
		return "", ""
	}
	allowed, err := filepath.EvalSymlinks(nm)
	if err != nil {
		return "", ""
	}
	if real != allowed && !strings.HasPrefix(real, allowed+string(os.PathSeparator)) {
		return "", ""
	}
	if !isDir(real) {
		return "", ""
	}
	version := ""
	if data, ok := readCapped(filepath.Join(real, "package.json")); ok {
		var pj struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(data, &pj) == nil {
			version = pj.Version
		}
	}
	return real, version
}

func Refresh(root string, d Dep) Dep {
	if d.Ecosystem != "npm" {
		return d
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	src, installed := npmInstalled(root, d.Name)
	d.Source, d.Installed = src, ""
	if d.Version != "" && installed != "" && installed != d.Version {
		d.Installed = installed
	}
	return d
}

func npmDeps(root string) []Dep {
	data, ok := readCapped(filepath.Join(root, "package.json"))
	if !ok {
		return nil
	}
	var pj struct {
		Dependencies         map[string]json.RawMessage `json:"dependencies"`
		DevDependencies      map[string]json.RawMessage `json:"devDependencies"`
		PeerDependencies     map[string]json.RawMessage `json:"peerDependencies"`
		OptionalDependencies map[string]json.RawMessage `json:"optionalDependencies"`
	}
	if json.Unmarshal(data, &pj) != nil {
		return nil
	}
	names := map[string]bool{}
	for _, m := range []map[string]json.RawMessage{pj.Dependencies, pj.DevDependencies, pj.PeerDependencies, pj.OptionalDependencies} {
		for n := range m {
			names[n] = true
		}
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)

	var lock *npmLock
	if ld, ok := readCapped(filepath.Join(root, "package-lock.json")); ok {
		var l npmLock
		if json.Unmarshal(ld, &l) == nil {
			lock = &l
		}
	}
	var pnpm map[string]string
	pnpmLoaded := false

	var deps []Dep
	for _, name := range sorted {
		d := Dep{Name: name, Ecosystem: "npm"}
		if lock != nil {
			if v := lock.version(name); v != "" {
				d.Version, d.From = v, "package-lock.json"
			}
		}
		if d.Version == "" {
			if !pnpmLoaded {
				pnpmLoaded = true
				if pd, ok := readCapped(filepath.Join(root, "pnpm-lock.yaml")); ok {
					pnpm = parsePnpm(string(pd))
				}
			}
			if v := pnpm[name]; v != "" {
				d.Version, d.From = v, "pnpm-lock.yaml"
			}
		}
		src, iv := npmInstalled(root, name)
		d.Source = src
		if d.Version != "" && iv != "" && iv != d.Version {
			d.Installed = iv
		}
		deps = append(deps, d)
	}
	return deps
}

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

func splitYAMLKV(t string) (string, string, bool) {
	if t == "" {
		return "", "", false
	}
	if t[0] == '\'' || t[0] == '"' {
		end := strings.IndexByte(t[1:], t[0])
		if end < 0 {
			return "", "", false
		}
		rest := t[end+2:]
		if !strings.HasPrefix(rest, ":") {
			return "", "", false
		}
		return t[1 : end+1], strings.TrimSpace(rest[1:]), true
	}
	i := strings.IndexByte(t, ':')
	if i < 0 {
		return "", "", false
	}
	return t[:i], strings.TrimSpace(t[i+1:]), true
}

var leadingDigit = regexp.MustCompile(`^\d`)

func cleanPnpmVersion(v string) string {
	v = unquote(v)
	if i := strings.IndexByte(v, '('); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, '_'); i >= 0 {
		v = v[:i]
	}
	if !leadingDigit.MatchString(v) {
		return ""
	}
	return v
}

func parsePnpm(data string) map[string]string {
	res := map[string]string{}
	lines := strings.Split(data, "\n")
	start, end, base := 0, len(lines), 0
	for i, l := range lines {
		if strings.TrimRight(l, " \r") != "importers:" {
			continue
		}
		found := false
		for j := i + 1; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if t == "" {
				continue
			}
			ind := indentOf(lines[j])
			if ind == 0 {
				break
			}
			if ind == 2 && (t == ".:" || t == "'.':" || t == `".":`) {
				found = true
				start, base = j+1, 4
				end = len(lines)
				for k := j + 1; k < len(lines); k++ {
					if strings.TrimSpace(lines[k]) != "" && indentOf(lines[k]) <= 2 {
						end = k
						break
					}
				}
				break
			}
		}
		if !found {
			return res
		}
		break
	}
	section := false
	for k := start; k < end; k++ {
		l := strings.TrimRight(lines[k], "\r ")
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		ind := indentOf(l)
		if ind == base {
			section = t == "dependencies:" || t == "devDependencies:" || t == "optionalDependencies:"
			continue
		}
		if !section || ind != base+2 {
			continue
		}
		key, val, ok := splitYAMLKV(t)
		if !ok {
			continue
		}
		if val != "" {
			res[key] = cleanPnpmVersion(val)
			continue
		}
		for m := k + 1; m < end; m++ {
			cl := strings.TrimRight(lines[m], "\r ")
			ct := strings.TrimSpace(cl)
			if ct == "" {
				continue
			}
			if indentOf(cl) <= base+2 {
				break
			}
			if strings.HasPrefix(ct, "version:") {
				res[key] = cleanPnpmVersion(ct[len("version:"):])
				break
			}
		}
	}
	return res
}
