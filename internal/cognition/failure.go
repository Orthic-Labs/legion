package cognition

import (
	"regexp"
	"sort"
	"strings"
)

type Signature struct{ Lang, Code, Example string }

type sigRow struct {
	Signature
	re *regexp.Regexp
}

func rx(p string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(p, "¦", `\x60`))
}

var sigRows = []sigRow{
	{Signature{"go", "undefined", "./main.go:12:9: undefined: chi.NewMux"},
		rx(`undefined: (?P<q>[A-Za-z_]\w*)\.(?P<sym>[A-Za-z_]\w*)`)},
	{Signature{"go", "undefined-type", "./main.go:20:4: mux.Foo undefined (type *chi.Mux has no field or method Foo)"},
		rx(`(?P<q>[A-Za-z_]\w*)\.(?P<sym>[A-Za-z_]\w*) undefined \(type (?:\*|\[\])*(?:"(?P<mod>[^"]+)"\.|(?P<tq>[A-Za-z_]\w*)\.)?[^)]*has no field or method`)},
	{Signature{"go", "not-enough-arguments", "./main.go:9:15: not enough arguments in call to chi.Walk"},
		rx(`not enough arguments in call to (?P<q>[A-Za-z_]\w*)\.(?P<sym>[A-Za-z_]\w*)`)},
	{Signature{"go", "too-many-arguments", "./main.go:9:15: too many arguments in call to chi.Walk"},
		rx(`too many arguments in call to (?P<q>[A-Za-z_]\w*)\.(?P<sym>[A-Za-z_]\w*)`)},
	{Signature{"go", "no-required-module", "main.go:4:2: no required module provides package github.com/go-chi/chi/v5/middleware; to add it:"},
		rx(`no required module provides package (?P<mod>[^\s;:]+)`)},
	{Signature{"rust", "E0599", "error[E0599]: no method named `serve` found for struct `axum::Router` in the current scope"},
		rx(`error\[E0599\]: no [a-z ]+? named ¦(?P<sym>[^¦]+)¦ found for [^¦\n]*¦(?P<scan>[^¦\n]*)¦`)},
	{Signature{"rust", "E0432", "error[E0432]: unresolved import `axum::Server`"},
		rx(`error\[E0432\]: unresolved imports? ¦(?P<path>[^¦]+)¦`)},
	{Signature{"rust", "E0433", "error[E0433]: failed to resolve: could not find `Server` in `axum`"},
		rx(`error\[E0433\]: failed to resolve: (?:could not find ¦(?P<sym>[^¦]+)¦ in ¦(?P<mod>[^¦]+)¦|use of (?:undeclared crate or module|unresolved module or unlinked crate) ¦(?P<mod2>[^¦]+)¦)`)},
	{Signature{"rust", "E0425", "error[E0425]: cannot find function `spawn_blocking_x` in crate `tokio`"},
		rx(`error\[E0425\]: cannot find [a-z ]+? ¦(?P<sym>[^¦]+)¦ in (?:crate|module) ¦(?P<mod>[^¦]+)¦`)},
	{Signature{"rust", "E0061", "error[E0061]: this function takes 2 arguments but 1 argument was supplied"},
		rx(`error\[E0061\]: this (?:function|method) takes \d+ arguments? but \d+ arguments? (?:was|were) supplied[^\n]*(?:\n|$)(?P<scan>(?:[^\n]*\n){0,8}[^\n]*)`)},
	{Signature{"typescript", "TS2339", "src/app.ts(4,9): error TS2339: Property 'foo' does not exist on type 'typeof import(\"express\")'."},
		rx(`TS2339: Property '(?P<sym>[^']+)' does not exist on type [^\n]*?import\(["'](?P<mod>[^"']+)["']\)`)},
	{Signature{"typescript", "TS2305", "src/app.ts(1,10): error TS2305: Module '\"express\"' has no exported member 'Foo'."},
		rx(`TS2305: Module '"?(?P<mod>[^'"]+)"?' has no exported member '(?P<sym>[^']+)'`)},
	{Signature{"typescript", "TS2307", "src/app.ts(1,22): error TS2307: Cannot find module 'zod' or its corresponding type declarations."},
		rx(`TS2307: Cannot find module '(?P<mod>[^']+)'`)},
	{Signature{"typescript", "TS2554", "src/app.ts(7,3): error TS2554: Expected 2 arguments, but got 1."},
		rx(`TS2554: Expected \d+(?:-\d+)? arguments?, but got \d+\.(?P<scan>(?:[^\n]*\n){0,10}[^\n]*)`)},
	{Signature{"python", "AttributeError", "AttributeError: module 'requests' has no attribute 'fetch'"},
		rx(`AttributeError: module '(?P<mod>[^']+)' has no attribute '(?P<sym>[^']+)'`)},
	{Signature{"python", "ImportError", "ImportError: cannot import name 'fetch' from 'requests' (/usr/lib/python3/requests/__init__.py)"},
		rx(`ImportError: cannot import name '(?P<sym>[^']+)' from '(?P<mod>[^']+)'`)},
}

func Signatures() []Signature {
	out := make([]Signature, len(sigRows))
	for i, r := range sigRows {
		out[i] = r.Signature
	}
	return out
}

type hit struct {
	row *sigRow
	pos int
	m   []string
}

func (h hit) group(name string) string {
	i := h.row.re.SubexpIndex(name)
	if i < 0 || i >= len(h.m) {
		return ""
	}
	return h.m[i]
}

func scanSignatures(output string) []hit {
	if len(output) > maxText {
		output = output[:maxText]
	}
	var hits []hit
	for i := range sigRows {
		row := &sigRows[i]
		for _, loc := range row.re.FindAllStringSubmatchIndex(output, 32) {
			m := make([]string, len(loc)/2)
			for g := range m {
				if loc[2*g] >= 0 {
					m[g] = output[loc[2*g]:loc[2*g+1]]
				}
			}
			hits = append(hits, hit{row: row, pos: loc[0], m: m})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].pos < hits[b].pos })
	return hits
}

var rsPath = regexp.MustCompile(`\b[A-Za-z_]\w*(?:::\w+)+`)
var tsNodeModules = regexp.MustCompile(`node_modules/((?:@[^/\s]+/)?[^/\s]+)/`)
var tsArgument = regexp.MustCompile(`An argument for '([^']+)'`)

func (ix Index) Failure(output string) (Dep, string, bool) {
	for _, h := range scanSignatures(output) {
		var d Dep
		var sym string
		var ok bool
		switch h.row.Lang {
		case "go":
			d, sym, ok = ix.resolveGo(h)
		case "rust":
			d, sym, ok = ix.resolveRust(h)
		case "typescript":
			d, sym, ok = ix.resolveTS(h)
		}
		if ok {
			return d, sym, true
		}
	}
	return Dep{}, "", false
}

func (ix Index) resolveGo(h hit) (Dep, string, bool) {
	q, sym := h.group("q"), h.group("sym")
	symbol := q + "." + sym
	if h.row.Code == "no-required-module" {
		mod := h.group("mod")
		if i, ok := ix.goIndexByPath(mod); ok {
			return ix.Deps[i], mod, true
		}
		return Dep{}, "", false
	}
	if mod := h.group("mod"); mod != "" {
		if i, ok := ix.goIndexByPath(mod); ok {
			return ix.Deps[i], symbol, true
		}
	}
	for _, name := range []string{"tq", "q"} {
		if v := h.group(name); v != "" {
			if i, ok := ix.goIndexByQualifier(v); ok {
				return ix.Deps[i], symbol, true
			}
		}
	}
	return Dep{}, "", false
}

func (ix Index) resolveRust(h hit) (Dep, string, bool) {
	var paths []string
	for _, g := range []string{"path", "mod", "mod2"} {
		if v := h.group(g); v != "" {
			paths = append(paths, v)
		}
	}
	if sc := h.group("scan"); sc != "" {
		paths = append(paths, rsPath.FindAllString(sc, -1)...)
	}
	for _, p := range paths {
		seg := p
		if i := strings.Index(p, "::"); i >= 0 {
			seg = p[:i]
		}
		i, ok := ix.crateIndex(seg)
		if !ok {
			continue
		}
		symbol := p
		if sym := h.group("sym"); sym != "" {
			symbol = sym
			if mod := h.group("mod"); mod != "" {
				symbol = mod + "::" + sym
			}
		}
		return ix.Deps[i], symbol, true
	}
	return Dep{}, "", false
}

func (ix Index) resolveTS(h hit) (Dep, string, bool) {
	mod := h.group("mod")
	pkg := jsPkgName(mod)
	if sc := h.group("scan"); sc != "" {
		if m := tsNodeModules.FindStringSubmatch(sc); m != nil {
			pkg = m[1]
		}
		if m := tsArgument.FindStringSubmatch(sc); m != nil {
			mod = m[1]
		}
	}
	i, ok := ix.npmIndex(pkg)
	if !ok {
		return Dep{}, "", false
	}
	symbol := h.group("sym")
	if symbol == "" {
		symbol = mod
	}
	if symbol == "" {
		symbol = h.row.Code
	}
	return ix.Deps[i], symbol, true
}
