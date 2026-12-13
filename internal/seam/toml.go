package seam

import (
	"regexp"
	"strings"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

// This file ports the TOML subset of core/lib/seam.py: toml_lite, _unquote,
// _strip_comment, _cargo_dep_paths. Tables keep their order of appearance,
// as Python dicts do, because the discovery code reads them in that order.

var (
	tomlHeaderRE  = regexp.MustCompile(`^\[\[?\s*(.+?)\s*\]\]?$`)
	tomlSegmentRE = regexp.MustCompile(`"[^"]*"|'[^']*'|[^.\s]+`)
	tomlKeyRE     = regexp.MustCompile(`^([A-Za-z0-9_.\-"']+)\s*=\s*(.*)$`)
	pathValueRE   = regexp.MustCompile(`path\s*=\s*["']([^"']+)["']`)
	workspaceTrue = regexp.MustCompile(`workspace\s*=\s*true`)
)

// depKinds are the dependency table names Cargo reads (DEP_KINDS).
var depKinds = map[string]bool{"dependencies": true, "dev-dependencies": true, "build-dependencies": true}

// tomlTable is one table: its keys in file order and their raw values.
type tomlTable struct {
	keys []string
	vals map[string]string
}

func (t *tomlTable) set(key, value string) {
	if _, ok := t.vals[key]; !ok {
		t.keys = append(t.keys, key)
	}
	t.vals[key] = value
}

// tomlDoc is the result of tomlLite: tables in order of first appearance. The
// root table is named "".
type tomlDoc struct {
	names  []string
	tables map[string]*tomlTable
}

func newTomlDoc() *tomlDoc {
	d := &tomlDoc{tables: map[string]*tomlTable{}}
	d.ensure("")
	return d
}

// ensure returns the named table, creating it (setdefault) when absent.
func (d *tomlDoc) ensure(name string) *tomlTable {
	if t, ok := d.tables[name]; ok {
		return t
	}
	t := &tomlTable{vals: map[string]string{}}
	d.tables[name] = t
	d.names = append(d.names, name)
	return t
}

// has reports whether a table of that name exists (name in parsed).
func (d *tomlDoc) has(name string) bool {
	_, ok := d.tables[name]
	return ok
}

// value returns a raw value of a table, or "" when the table or key is absent.
func (d *tomlDoc) value(table, key string) string {
	t, ok := d.tables[table]
	if !ok {
		return ""
	}
	return t.vals[key]
}

// tomlLite is seam.toml_lite. It reads headers, single-line key = value pairs
// and multi-line values whose brackets span lines. It is not a TOML parser.
func tomlLite(text string) *tomlDoc {
	doc := newTomlDoc()
	cur := ""
	inValue := false
	key := ""
	var buf []string
	depth := 0
	for _, raw := range repoctx.SplitLines(repoctx.NormalizeText(text)) {
		line := stripComment(raw)
		if inValue {
			buf = append(buf, line)
			depth += bracketDepth(line)
			if depth <= 0 {
				doc.ensure(cur).set(key, strings.Join(buf, " "))
				inValue = false
			}
			continue
		}
		s := strings.TrimSpace(line)
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "[") {
			if m := tomlHeaderRE.FindStringSubmatch(s); m != nil {
				cur = headerName(m[1])
				doc.ensure(cur)
			}
			continue
		}
		m := tomlKeyRE.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		k, v := unquote(m[1]), m[2]
		if d := bracketDepth(v); d > 0 {
			key, buf, depth, inValue = k, []string{v}, d, true
		} else {
			doc.ensure(cur).set(k, v)
		}
	}
	if inValue {
		doc.ensure(cur).set(key, strings.Join(buf, " "))
	}
	return doc
}

// headerName joins the unquoted segments of a table header with dots.
func headerName(inner string) string {
	var parts []string
	for _, seg := range tomlSegmentRE.FindAllString(inner, -1) {
		parts = append(parts, unquote(seg))
	}
	return strings.Join(parts, ".")
}

// bracketDepth is the number of open brackets minus closed ones in s.
func bracketDepth(s string) int {
	d := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[', '{':
			d++
		case ']', '}':
			d--
		}
	}
	return d
}

// stripComment is seam._strip_comment: the line up to a # outside quotes.
func stripComment(line string) string {
	var quote byte
	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
		case ch == '#':
			return line[:i]
		}
	}
	return line
}

// unquote is seam._unquote: trims space and removes one pair of matching quotes.
func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && v[0] == v[len(v)-1] && (v[0] == '"' || v[0] == '\'') {
		return v[1 : len(v)-1]
	}
	return v
}

// depPath is one path dependency read from a Cargo table. ws marks a
// [workspace.dependencies] entry.
type depPath struct {
	ws   bool
	name string
	path string
}

// cargoDepPaths is seam._cargo_dep_paths: the path dependencies of a manifest
// and the names of dependencies that inherit from the workspace.
func cargoDepPaths(doc *tomlDoc) ([]depPath, []string) {
	var paths []depPath
	var wsNames []string
	for _, name := range doc.names {
		entries := doc.tables[name]
		parts := strings.Split(name, ".")
		leaf := -1
		for i, p := range parts {
			if depKinds[p] {
				leaf = i
				break
			}
		}
		if leaf < 0 {
			continue
		}
		ws := parts[0] == "workspace" && leaf == 1
		if leaf == len(parts)-1 {
			for _, k := range entries.keys {
				v := entries.vals[k]
				if strings.HasSuffix(k, ".workspace") && strings.TrimSpace(v) == "true" {
					wsNames = append(wsNames, k[:len(k)-len(".workspace")])
					continue
				}
				if strings.HasSuffix(k, ".path") {
					paths = append(paths, depPath{ws: ws, name: k[:len(k)-len(".path")], path: unquote(v)})
					continue
				}
				if m := pathValueRE.FindStringSubmatch(v); m != nil {
					paths = append(paths, depPath{ws: ws, name: k, path: m[1]})
				} else if workspaceTrue.MatchString(v) {
					wsNames = append(wsNames, k)
				}
			}
			continue
		}
		depName := strings.Join(parts[leaf+1:], ".")
		if p, ok := entries.vals["path"]; ok {
			paths = append(paths, depPath{ws: ws, name: depName, path: unquote(p)})
		} else if strings.TrimSpace(entries.vals["workspace"]) == "true" {
			wsNames = append(wsNames, depName)
		}
	}
	return paths, wsNames
}
