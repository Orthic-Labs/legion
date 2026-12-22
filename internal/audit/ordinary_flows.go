package audit

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const (
	maxCounterparts    = 8
	counterpartExcerpt = 1500
)

// flowSite is one cited place of a flow: a caller, handler, registration,
// effect owner or dependency implementation. A match is a candidate only.
type flowSite struct {
	Role    string
	Path    string
	Line    int
	Digest  string
	Excerpt string
}

type flow struct {
	Command string
	Sites   []flowSite
	Deps    []string
	Missing []string
}

type flowScan struct {
	flows      map[string]*flow
	unresolved map[string][]string
	packages   map[string]*DependencyPackage
}

// FlowRecord lists the sites of one candidate flow that touches a unit and the
// edges that could not be found. It is a lead for the reviewer, never a finding.
type FlowRecord struct {
	Command string   `json:"command"`
	Sites   []string `json:"sites"`
	Missing []string `json:"missing,omitempty"`
}

// Counterpart is bounded, cited context from outside a unit. It earns no review
// credit; a dependency counterpart may be cited as the place a defect lives.
type Counterpart struct {
	Kind          string `json:"kind"`
	Path          string `json:"path"`
	Digest        string `json:"digest"`
	Line          int    `json:"line"`
	Flow          string `json:"flow"`
	Excerpt       string `json:"excerpt"`
	ExcerptDigest string `json:"excerptDigest"`
}

var (
	jsFlowExts    = []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".vue", ".svelte"}
	invokeLiteral = regexp.MustCompile("\\binvoke\\s*(?:<[^();]*>)?\\s*\\(\\s*[\"'`]([A-Za-z0-9_]+)[\"'`]")
	invokeAny     = regexp.MustCompile(`\binvoke\s*(?:<[^();]*>)?\s*\(`)
	rustCommand   = regexp.MustCompile(`#\[(?:tauri::)?command\b[^\]]*\]\s*(?:#\[[^\]]*\]\s*)*(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?fn\s+([A-Za-z0-9_]+)`)
	handlerList   = regexp.MustCompile(`\bgenerate_handler!\s*\[`)
	rustNoise     = regexp.MustCompile(`(?s)//[^\n]*|/\*.*?\*/|#\[[^\]]*\]`)
	qualifiedCall = regexp.MustCompile(`\b([a-z_][a-z0-9_]*)::([a-z_][a-z0-9_]*)\s*\(`)
	// Crates every Tauri app uses; following them would only add noise.
	commonCrates = []string{"crate", "self", "super", "std", "core", "alloc", "tauri", "serde", "serde_json", "tokio", "log", "anyhow", "thiserror", "chrono", "uuid", "futures", "once_cell", "regex", "url"}
)

func lineAt(text string, off int) int { return strings.Count(text[:off], "\n") + 1 }

func excerptAround(text string, line int) string {
	lines := strings.Split(text, "\n")
	var b strings.Builder
	for i := max(line-3, 1); i <= min(line+8, len(lines)); i++ {
		fmt.Fprintf(&b, "%d: %s\n", i, lines[i-1])
	}
	return clipText(b.String(), counterpartExcerpt)
}

func fnBody(text string, off int) string {
	open := strings.Index(text[off:], "{")
	if open < 0 {
		return ""
	}
	start, depth := off+open, 0
	for i := start; i < len(text) && i < start+8192; i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return text[start : i+1]
			}
		}
	}
	return text[start:min(len(text), start+8192)]
}

// listBody returns the names inside a macro's square brackets. A #[cfg(...)] on
// one entry must not end the list early.
func listBody(text string, start int) string {
	end := min(len(text), start+(64<<10))
	clean := rustNoise.ReplaceAllString(text[start:end], "")
	body, _, _ := strings.Cut(clean, "]")
	return body
}

type handlerCalls struct {
	flow    *flow
	path    string
	callees [][2]string
}

// scanFlows finds literal invoke callers, #[tauri::command] handlers, their
// generate_handler! registration and the module that owns the immediate effect.
// It reads only frozen files and, for a dependency, only a verified package root.
func scanFlows(root string, files FrozenFiles, depRoot string) flowScan {
	scan := flowScan{flows: map[string]*flow{}, unresolved: map[string][]string{}, packages: map[string]*DependencyPackage{}}
	get := func(name string) *flow {
		f := scan.flows[name]
		if f == nil {
			f = &flow{Command: name}
			scan.flows[name] = f
		}
		return f
	}
	modules := map[string][]FrozenFile{}
	for _, f := range files.Judged() {
		if path.Ext(f.Path) != ".rs" {
			continue
		}
		name := strings.TrimSuffix(path.Base(f.Path), ".rs")
		if name == "mod" {
			name = path.Base(path.Dir(f.Path))
		}
		modules[name] = append(modules[name], f)
	}
	var calls []handlerCalls
	for _, f := range files.Judged() {
		ext := strings.ToLower(path.Ext(f.Path))
		isJS := slices.Contains(jsFlowExts, ext)
		if !isJS && ext != ".rs" {
			continue
		}
		src, err := ReadJudgedSources(root, []FrozenFile{f})
		if err != nil {
			continue
		}
		text := strings.ReplaceAll(string(src[f.Path]), "\r\n", "\n")
		if isJS {
			literal := map[int]bool{}
			for _, m := range invokeLiteral.FindAllStringSubmatchIndex(text, -1) {
				literal[m[0]] = true
				line := lineAt(text, m[0])
				fl := get(text[m[2]:m[3]])
				fl.Sites = append(fl.Sites, flowSite{Role: "caller", Path: f.Path, Line: line, Digest: f.Digest, Excerpt: excerptAround(text, line)})
			}
			for _, m := range invokeAny.FindAllStringIndex(text, -1) {
				line := lineAt(text, m[0])
				if !literal[m[0]] && !strings.Contains(strings.Split(text, "\n")[line-1], "function invoke") {
					scan.unresolved[f.Path] = append(scan.unresolved[f.Path], fmt.Sprintf("%s:%d invoke with a name that is not a literal; the handler is not resolved", f.Path, line))
				}
			}
			continue
		}
		for _, m := range rustCommand.FindAllStringSubmatchIndex(text, -1) {
			line := lineAt(text, m[0])
			fl := get(text[m[2]:m[3]])
			fl.Sites = append(fl.Sites, flowSite{Role: "handler", Path: f.Path, Line: line, Digest: f.Digest, Excerpt: excerptAround(text, line)})
			hc := handlerCalls{flow: fl, path: f.Path}
			for _, c := range qualifiedCall.FindAllStringSubmatch(fnBody(text, m[1]), -1) {
				hc.callees = append(hc.callees, [2]string{c[1], c[2]})
			}
			calls = append(calls, hc)
		}
		for _, m := range handlerList.FindAllStringIndex(text, -1) {
			line := lineAt(text, m[0])
			for _, name := range strings.Split(listBody(text, m[1]), ",") {
				name = strings.TrimSpace(name)
				if i := strings.LastIndex(name, "::"); i >= 0 {
					name = name[i+2:]
				}
				if name != "" {
					fl := get(name)
					fl.Sites = append(fl.Sites, flowSite{Role: "registration", Path: f.Path, Line: line, Digest: f.Digest, Excerpt: excerptAround(text, line)})
				}
			}
		}
	}
	resolver := newDepResolver(root, depRoot)
	for _, hc := range calls {
		for _, callee := range hc.callees {
			mod, fn := callee[0], callee[1]
			if site, ok := localEffect(root, modules[mod], fn); ok {
				hc.flow.Sites = append(hc.flow.Sites, site)
				continue
			}
			if slices.Contains(commonCrates, mod) {
				continue
			}
			pkg := resolver.resolve(hc.path, mod)
			if pkg == nil {
				continue
			}
			scan.packages[pkg.Prefix] = pkg
			hc.flow.Deps = append(hc.flow.Deps, pkg.Prefix)
			if site, ok := resolver.findFn(pkg, fn); ok {
				hc.flow.Sites = append(hc.flow.Sites, site)
			} else if gap := "no implementation of " + mod + "::" + fn + " was found in the source of " + pkg.Name + "@" + pkg.Version; pkg.Available && !slices.Contains(hc.flow.Missing, gap) {
				hc.flow.Missing = append(hc.flow.Missing, gap)
			}
		}
	}
	for _, fl := range scan.flows {
		fl.settle()
	}
	return scan
}

func localEffect(root string, candidates []FrozenFile, fn string) (flowSite, bool) {
	decl := regexp.MustCompile(`(?m)^\s*(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?fn\s+` + regexp.QuoteMeta(fn) + `\b`)
	for _, f := range candidates {
		src, err := ReadJudgedSources(root, []FrozenFile{f})
		if err != nil {
			continue
		}
		text := strings.ReplaceAll(string(src[f.Path]), "\r\n", "\n")
		if loc := decl.FindStringIndex(text); loc != nil {
			line := lineAt(text, loc[0])
			return flowSite{Role: "effect", Path: f.Path, Line: line, Digest: f.Digest, Excerpt: excerptAround(text, line)}, true
		}
	}
	return flowSite{}, false
}

var roleRank = map[string]int{"caller": 0, "registration": 1, "handler": 2, "effect": 3, "dependency": 4}

// settle orders the sites, drops repeats and names the edges that are missing.
func (fl *flow) settle() {
	sort.SliceStable(fl.Sites, func(i, j int) bool {
		a, b := fl.Sites[i], fl.Sites[j]
		if roleRank[a.Role] != roleRank[b.Role] {
			return roleRank[a.Role] < roleRank[b.Role]
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	fl.Sites = slices.CompactFunc(fl.Sites, func(a, b flowSite) bool { return a.Role == b.Role && a.Path == b.Path && a.Line == b.Line })
	slices.Sort(fl.Deps)
	fl.Deps = slices.Compact(fl.Deps)
	counts := map[string]int{}
	for _, s := range fl.Sites {
		counts[s.Role]++
	}
	switch {
	case counts["caller"] > 0 && counts["handler"] == 0:
		fl.Missing = append(fl.Missing, "no #[tauri::command] function named "+fl.Command+" was found for the caller")
	case counts["handler"] > 0 && counts["registration"] == 0:
		fl.Missing = append(fl.Missing, "the handler is not listed in any generate_handler![]")
	case counts["registration"] > 0 && counts["handler"] == 0:
		fl.Missing = append(fl.Missing, "the registered name has no #[tauri::command] function")
	}
	if counts["handler"] > 0 && counts["caller"] == 0 {
		fl.Missing = append(fl.Missing, "no literal frontend caller was found")
	}
}

// groups decides which files are packed together. A flow's callers, handler and
// effect form one group, and flows that share a file join only while the group
// still fits one unit. The file that registers every command never joins two
// flows, or a whole app would become one group.
func (s flowScan) groups(limits ReviewLimits, sizeOf func(string) (int64, error)) (map[string]int, error) {
	type group struct {
		files []string
		bytes int64
	}
	of := map[string]*group{}
	fits := func(g group) bool { return len(g.files) <= limits.Files && g.bytes <= limits.Bytes }
	place := func(g group) {
		for _, p := range g.files {
			of[p] = &g
		}
	}
	names := make([]string, 0, len(s.flows))
	for name := range s.flows {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		var loose group
		var held []*group
		for _, site := range s.flows[name].Sites {
			switch g := of[site.Path]; {
			case site.Role == "dependency" || site.Role == "registration" || slices.Contains(loose.files, site.Path):
			case g != nil:
				if !slices.Contains(held, g) {
					held = append(held, g)
				}
			default:
				size, err := sizeOf(site.Path)
				if err != nil {
					return nil, err
				}
				loose.files, loose.bytes = append(loose.files, site.Path), loose.bytes+size
			}
		}
		merged := loose
		merged.files = slices.Clone(loose.files)
		for _, g := range held {
			merged.files, merged.bytes = append(merged.files, g.files...), merged.bytes+g.bytes
		}
		if fits(merged) {
			place(merged)
			continue
		}
		// The whole flow does not fit with what it shares. Its own files stay together, beside a shared group with room.
		if len(loose.files) == 0 {
			continue
		}
		joined := false
		for _, g := range held {
			next := group{append(slices.Clone(g.files), loose.files...), g.bytes + loose.bytes}
			if fits(next) {
				place(next)
				joined = true
				break
			}
		}
		if !joined && fits(loose) {
			place(loose)
		}
	}
	// A registration file joins the first of its flows that has room.
	for _, name := range names {
		sites := s.flows[name].Sites
		at := slices.IndexFunc(sites, func(x flowSite) bool { return x.Role != "registration" && of[x.Path] != nil })
		if at < 0 {
			continue
		}
		for _, site := range sites {
			if site.Role != "registration" || of[site.Path] != nil {
				continue
			}
			size, err := sizeOf(site.Path)
			if err != nil {
				return nil, err
			}
			g := of[sites[at].Path]
			if next := (group{append(slices.Clone(g.files), site.Path), g.bytes + size}); fits(next) {
				place(next)
			}
		}
	}
	paths := make([]string, 0, len(of))
	for p := range of {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	ids, out := map[*group]int{}, map[string]int{}
	for _, p := range paths {
		g := of[p]
		if len(g.files) < 2 {
			continue
		}
		if ids[g] == 0 {
			ids[g] = len(ids) + 1
		}
		out[p] = ids[g]
	}
	return out, nil
}

// clusterFlows keeps the files of one flow next to each other, at the position of the first.
func clusterFlows(paths []string, groupOf map[string]int) []string {
	if len(groupOf) == 0 {
		return paths
	}
	members := map[int][]string{}
	for _, p := range paths {
		if g, ok := groupOf[p]; ok {
			members[g] = append(members[g], p)
		}
	}
	out := make([]string, 0, len(paths))
	placed := map[int]bool{}
	for _, p := range paths {
		g, ok := groupOf[p]
		if !ok {
			out = append(out, p)
			continue
		}
		if !placed[g] {
			placed[g] = true
			out = append(out, members[g]...)
		}
	}
	return out
}

// context lists the flows that touch a unit, the cited counterparts outside it
// and the limits of the evidence. The counterparts are bounded and earn no credit.
func (s flowScan) context(unitFiles []string) (records []FlowRecord, cps []Counterpart, omitted int, limits []string) {
	in := map[string]bool{}
	for _, p := range unitFiles {
		in[p] = true
		limits = append(limits, s.unresolved[p]...)
	}
	names := make([]string, 0, len(s.flows))
	for name := range s.flows {
		names = append(names, name)
	}
	sort.Strings(names)
	seen := map[string]bool{}
	for _, name := range names {
		fl := s.flows[name]
		touched := false
		for _, site := range fl.Sites {
			touched = touched || in[site.Path]
		}
		if !touched {
			continue
		}
		rec := FlowRecord{Command: name, Missing: fl.Missing}
		for _, site := range fl.Sites {
			rec.Sites = append(rec.Sites, fmt.Sprintf("%s %s:%d", site.Role, site.Path, site.Line))
		}
		records = append(records, rec)
		for _, prefix := range fl.Deps {
			if pkg := s.packages[prefix]; pkg != nil && !pkg.Available {
				limits = append(limits, "dependency "+pkg.Name+"@"+pkg.Version+": "+pkg.Limitation)
			}
		}
		for _, site := range fl.Sites {
			key := site.Path + ":" + strconv.Itoa(site.Line)
			if in[site.Path] || seen[key] {
				continue
			}
			seen[key] = true
			if len(cps) >= maxCounterparts {
				omitted++
				continue
			}
			cps = append(cps, Counterpart{Kind: site.Role, Path: site.Path, Digest: site.Digest, Line: site.Line, Flow: name, Excerpt: site.Excerpt, ExcerptDigest: bytesDigest([]byte(site.Excerpt))})
		}
	}
	slices.Sort(limits)
	return records, cps, omitted, slices.Compact(limits)
}
