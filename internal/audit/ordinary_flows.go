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
	// Provenance is set on a dependency site: how far its folder is trusted.
	Provenance string
}

type flow struct {
	App     string
	Command string
	Sites   []flowSite
	Deps    []string
	Missing []string
	// Unread says why a dependency function the handler calls has no source site.
	Unread []string
	// Blocked says why the source alone cannot show that the command runs, or what it reaches.
	Blocked []string
}

// noCallerNote is a lead. A command without a literal caller can still be judged.
const noCallerNote = "no literal frontend caller was found"

type flowScan struct {
	flows      map[string]*flow
	unresolved map[string][]string
	packages   map[string]*DependencyPackage
	// dynamic are the places that register commands without naming them in source.
	dynamic []flowSite
}

// FlowRecord lists the sites of one candidate flow that touches a unit and the
// edges that could not be found. It is a lead for the reviewer, never a finding.
type FlowRecord struct {
	// App is the folder of the Tauri app, given only when the repository holds several.
	App     string   `json:"app,omitempty"`
	Command string   `json:"command"`
	Sites   []string `json:"sites"`
	Missing []string `json:"missing,omitempty"`
}

// Counterpart is bounded, cited context from outside a unit. It may be cited as
// evidence and as the place a defect lives, but earns no review credit.
type Counterpart struct {
	Kind          string `json:"kind"`
	Path          string `json:"path"`
	Digest        string `json:"digest"`
	Line          int    `json:"line"`
	Flow          string `json:"flow"`
	Excerpt       string `json:"excerpt"`
	ExcerptDigest string `json:"excerptDigest"`
	// Provenance of a dependency counterpart; neither value names the locked package.
	Provenance string `json:"provenance,omitempty"`
}

var (
	jsFlowExts    = []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".vue", ".svelte"}
	invokeLiteral = regexp.MustCompile("\\binvoke\\s*(?:<[^();]*>)?\\s*\\(\\s*[\"'`]([A-Za-z0-9_]+)[\"'`]")
	invokeAny     = regexp.MustCompile(`\binvoke\s*(?:<[^();]*>)?\s*\(`)
	rustCommand   = regexp.MustCompile(`#\[(?:tauri::)?command\b[^\]]*\]\s*(?:#\[[^\]]*\]\s*)*(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?fn\s+([A-Za-z0-9_]+)`)
	handlerList   = regexp.MustCompile(`\bgenerate_handler!\s*\[`)
	handlerSetup  = regexp.MustCompile(`\.invoke_handler\s*\(`)
	literalList   = regexp.MustCompile(`^\s*(?:tauri::)?generate_handler!`)
	cfgAttribute  = regexp.MustCompile(`#\[cfg\b`)
	rustUse       = regexp.MustCompile(`(?m)^\s*use\s+([a-z_][a-z0-9_]*)::([^;]*);`)
	rustNoise     = regexp.MustCompile(`(?s)//[^\n]*|/\*.*?\*/|#\[[^\]]*\]`)
	qualifiedCall = regexp.MustCompile(`\b((?:[a-z_][a-z0-9_]*::)+)([a-z_][a-z0-9_]*)\s*\(`)
	// Crates every Tauri app uses; following them would only add noise.
	commonCrates = []string{"std", "core", "alloc", "tauri", "serde", "serde_json", "tokio", "log", "anyhow", "thiserror", "chrono", "uuid", "futures", "once_cell", "regex", "url"}
)

var tauriConfigs = []string{"tauri.conf.json", "tauri.conf.json5", "Tauri.toml"}

// noApp marks a file that no Tauri app of a repository with several can be told to own.
const noApp = "\x00"

type appModule struct{ app, name string }

// appRoots lists the folders of the Tauri apps in the repository.
func appRoots(files FrozenFiles) []string {
	var roots []string
	for _, f := range files.Judged() {
		if !slices.Contains(tauriConfigs, path.Base(f.Path)) {
			continue
		}
		dir := path.Dir(f.Path)
		if path.Base(dir) == "src-tauri" {
			dir = path.Dir(dir)
		}
		roots = append(roots, dir)
	}
	slices.Sort(roots)
	return slices.Compact(roots)
}

// appOf returns the app a file belongs to. A repository with one app has one
// name for all its files; with several, the nearest app folder above the file decides.
func appOf(roots []string, p string) string {
	if len(roots) < 2 {
		return ""
	}
	best := noApp
	for _, r := range roots {
		if r == "." && best == noApp || r != "." && strings.HasPrefix(p, r+"/") && (best == noApp || best == "." || len(r) > len(best)) {
			best = r
		}
	}
	return best
}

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

// conditionalEntries tells which entries of a handler list carry a cfg attribute.
func conditionalEntries(text string, start int) map[int]bool {
	raw := text[start:min(len(text), start+(64<<10))]
	raw = rustComment.ReplaceAllString(raw, "")
	out, entry := map[int]bool{}, 0
	for i := 0; i < len(raw); i++ {
		switch {
		case raw[i] == ',':
			entry++
		case raw[i] == ']':
			return out
		case raw[i] == '#':
			loc := rustAttribute.FindStringIndex(raw[i:])
			if loc == nil {
				continue
			}
			out[entry] = out[entry] || cfgAttribute.MatchString(raw[i:i+loc[1]])
			i += loc[1] - 1
		}
	}
	return out
}

var (
	rustComment   = regexp.MustCompile(`(?s)//[^\n]*|/\*.*?\*/`)
	rustAttribute = regexp.MustCompile(`^#\[[^\]]*\]`)
)

type handlerCalls struct {
	flow    *flow
	path    string
	callees [][2]string
	// known are the modules the file imports from a crate every app uses.
	known []string
}

// commonImports lists the names a Rust file takes from the crates every app uses.
func commonImports(text string) []string {
	var out []string
	for _, m := range rustUse.FindAllStringSubmatch(text, -1) {
		if slices.Contains(commonCrates, m[1]) {
			out = append(out, rustWord.FindAllString(m[2], -1)...)
		}
	}
	return out
}

var rustWord = regexp.MustCompile(`[a-z_][a-z0-9_]*`)

// conditional reports a cfg attribute on the statement that holds an offset.
func conditional(text string, off int) bool {
	start := strings.LastIndexAny(text[:off], ";{}") + 1
	return cfgAttribute.MatchString(text[start:off])
}

// scanFlows finds literal invoke callers, #[tauri::command] handlers, their
// generate_handler! registration and the module that owns the immediate effect.
// Names are matched within one Tauri app only. It reads only frozen files and,
// for a dependency, only a verified package below the authorized root.
func scanFlows(root string, files FrozenFiles, depRoot string) flowScan {
	scan := flowScan{flows: map[string]*flow{}, unresolved: map[string][]string{}, packages: map[string]*DependencyPackage{}}
	apps := appRoots(files)
	get := func(app, name string) *flow {
		key := app + "\x00" + name
		f := scan.flows[key]
		if f == nil {
			f = &flow{App: app, Command: name}
			scan.flows[key] = f
		}
		return f
	}
	modules := map[appModule][]FrozenFile{}
	for _, f := range files.Judged() {
		if path.Ext(f.Path) == ".rs" {
			key := appModule{appOf(apps, f.Path), moduleName(f.Path)}
			modules[key] = append(modules[key], f)
		}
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
		app := appOf(apps, f.Path)
		unresolved := func(line int, what string) {
			scan.unresolved[f.Path] = append(scan.unresolved[f.Path], fmt.Sprintf("%s:%d %s", f.Path, line, what))
		}
		// add records a site of a named command, or says that its app cannot be told.
		add := func(role, name string, line int) *flow {
			if app == noApp {
				unresolved(line, role+" of "+name+" lies outside every Tauri app of this repository; the link is not resolved")
				return nil
			}
			fl := get(app, name)
			fl.Sites = append(fl.Sites, flowSite{Role: role, Path: f.Path, Line: line, Digest: f.Digest, Excerpt: excerptAround(text, line)})
			return fl
		}
		if isJS {
			literal := map[int]bool{}
			for _, m := range invokeLiteral.FindAllStringSubmatchIndex(text, -1) {
				literal[m[0]] = true
				add("caller", text[m[2]:m[3]], lineAt(text, m[0]))
			}
			for _, m := range invokeAny.FindAllStringIndex(text, -1) {
				line := lineAt(text, m[0])
				if !literal[m[0]] && !strings.Contains(strings.Split(text, "\n")[line-1], "function invoke") {
					unresolved(line, "invoke with a name that is not a literal; the handler is not resolved")
				}
			}
			continue
		}
		for _, m := range rustCommand.FindAllStringSubmatchIndex(text, -1) {
			fl := add("handler", text[m[2]:m[3]], lineAt(text, m[0]))
			if fl == nil {
				continue
			}
			hc := handlerCalls{flow: fl, path: f.Path, known: commonImports(text)}
			if conditional(text, m[0]) || cfgAttribute.MatchString(text[m[0]:m[1]]) {
				fl.Blocked = append(fl.Blocked, fmt.Sprintf("the handler at %s:%d is compiled only under a condition", f.Path, lineAt(text, m[0])))
			}
			for _, c := range qualifiedCall.FindAllStringSubmatch(fnBody(text, m[1]), -1) {
				hc.callees = append(hc.callees, [2]string{strings.TrimSuffix(c[1], "::"), c[2]})
			}
			calls = append(calls, hc)
		}
		for _, m := range handlerSetup.FindAllStringIndex(text, -1) {
			if !literalList.MatchString(text[m[1]:]) {
				line := lineAt(text, m[0])
				scan.dynamic = append(scan.dynamic, flowSite{Role: "registration", Path: f.Path, Line: line, Digest: f.Digest})
				unresolved(line, "invoke_handler without a literal generate_handler![] list; the registered commands are not resolved")
			}
		}
		for _, m := range handlerList.FindAllStringIndex(text, -1) {
			line := lineAt(text, m[0])
			whole, under := conditional(text, m[0]), conditionalEntries(text, m[1])
			for i, name := range strings.Split(listBody(text, m[1]), ",") {
				name = strings.TrimSpace(name)
				entry := i
				if i := strings.LastIndex(name, "::"); i >= 0 {
					name = name[i+2:]
				}
				if name == "" {
					continue
				}
				if fl := add("registration", name, line); fl != nil && (whole || under[entry]) {
					fl.Blocked = append(fl.Blocked, fmt.Sprintf("the registration at %s:%d holds only under a condition", f.Path, line))
				}
			}
		}
	}
	resolver := newDepResolver(root, depRoot)
	for _, hc := range calls {
		for _, callee := range hc.callees {
			scan.followCall(root, resolver, modules, hc, callee[0], callee[1])
		}
	}
	for _, fl := range scan.flows {
		fl.settle()
	}
	return scan
}

// followCall adds the definition of one module::fn call of a handler to its
// flow, or the reason it is not resolved. The first segment of the path decides
// whether the callee is the app's own module or a dependency.
func (s flowScan) followCall(root string, resolver *depResolver, modules map[appModule][]FrozenFile, hc handlerCalls, module, fn string) {
	missing := func(gap string) {
		if gap != "" && !slices.Contains(hc.flow.Missing, gap) {
			hc.flow.Missing = append(hc.flow.Missing, gap)
		}
	}
	segments := strings.Split(module, "::")
	first, last := segments[0], segments[len(segments)-1]
	rooted := slices.Contains([]string{"crate", "self", "super"}, first)
	if rooted || modules[appModule{hc.flow.App, first}] != nil {
		sites, why := localEffect(root, modules[appModule{hc.flow.App, last}], fn)
		hc.flow.Sites = append(hc.flow.Sites, sites...)
		missing(why)
		if len(sites) > 0 || why != "" {
			return
		}
	}
	if slices.Contains(commonCrates, first) || slices.Contains(hc.known, first) {
		return
	}
	blocked := func() {
		if why := "the definition of " + module + "::" + fn + ", which the handler calls, is not resolved"; !slices.Contains(hc.flow.Blocked, why) {
			hc.flow.Blocked = append(hc.flow.Blocked, why)
		}
	}
	if rooted {
		blocked()
		return
	}
	pkg := resolver.resolve(hc.path, first)
	if pkg == nil {
		blocked()
		if sites, _ := localEffect(root, modules[appModule{noApp, last}], fn); len(sites) > 0 {
			missing(module + "::" + fn + " may be the one in " + sites[0].Path + ", which lies outside every Tauri app; the link is not resolved")
		}
		return
	}
	if known := s.packages[pkg.Prefix]; known != nil && !strings.Contains(known.Limitation, pkg.Limitation) {
		known.Limitation += "; " + pkg.Limitation
	} else if known == nil {
		s.packages[pkg.Prefix] = pkg
	}
	hc.flow.Deps = append(hc.flow.Deps, pkg.Prefix)
	if !pkg.Available {
		return
	}
	why := module + "::" + fn + " is called through a submodule of " + pkg.label() + "; its definition is not resolved"
	if len(segments) == 1 {
		var site flowSite
		if site, why = resolver.findFn(pkg, fn); why == "" {
			hc.flow.Sites = append(hc.flow.Sites, site)
			return
		}
	}
	missing(why)
	hc.flow.Unread = append(hc.flow.Unread, why)
}

// localEffect returns every definition of fn when one file holds them, such as
// one per platform. Definitions in several files are ambiguous, so none is chosen.
func localEffect(root string, candidates []FrozenFile, fn string) ([]flowSite, string) {
	decl := regexp.MustCompile(`(?m)^\s*(?:pub(?:\([^)]*\))?\s+)?(?:(?:async|const|unsafe)\s+)*fn\s+` + regexp.QuoteMeta(fn) + `\b`)
	var sites []flowSite
	for _, f := range candidates {
		src, err := ReadJudgedSources(root, []FrozenFile{f})
		if err != nil {
			continue
		}
		text := strings.ReplaceAll(string(src[f.Path]), "\r\n", "\n")
		for _, loc := range decl.FindAllStringIndex(text, -1) {
			line := lineAt(text, loc[1])
			sites = append(sites, flowSite{Role: "effect", Path: f.Path, Line: line, Digest: f.Digest, Excerpt: excerptAround(text, line)})
		}
	}
	for _, site := range sites {
		if site.Path != sites[0].Path {
			return nil, moduleName(site.Path) + "::" + fn + " is defined in both " + sites[0].Path + " and " + site.Path + "; the one this path calls is not resolved"
		}
	}
	return sites, ""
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
	if counts["handler"] > 1 {
		fl.Missing = append(fl.Missing, fmt.Sprintf("%d #[tauri::command] functions are named %s; the one a caller reaches is not resolved", counts["handler"], fl.Command))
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
		fl.Missing = append(fl.Missing, noCallerNote)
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
// and the limits of the evidence. The counterparts are bounded and earn no
// credit. Withheld names each dependency call of a handler the unit holds, as a
// judged file or as a counterpart, whose source is not among them. It also names
// a handler beyond the limit, unless it is one of lensFiles, which the lens reads
// in its other units.
func (s flowScan) context(unitFiles []string, lensFiles ...string) (records []FlowRecord, cps []Counterpart, omitted int, limits, withheld []string) {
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
	seen, held := map[string]bool{}, map[string]bool{}
	for _, name := range names {
		fl := s.flows[name]
		touched, handled := false, false
		for _, site := range fl.Sites {
			touched = touched || in[site.Path]
			handled = handled || in[site.Path] && site.Role == "handler"
		}
		if !touched {
			continue
		}
		rec := FlowRecord{App: fl.App, Command: fl.Command, Missing: fl.Missing}
		for _, site := range fl.Sites {
			entry := fmt.Sprintf("%s %s:%d", site.Role, site.Path, site.Line)
			if site.Provenance != "" {
				entry += " [" + site.Provenance + "]"
			}
			rec.Sites = append(rec.Sites, entry)
		}
		records = append(records, rec)
		owed := slices.Clone(fl.Unread)
		for _, prefix := range fl.Deps {
			pkg := s.packages[prefix]
			switch {
			case pkg == nil:
			case !pkg.Available:
				gap := "dependency " + pkg.label() + ": " + pkg.Limitation
				limits = append(limits, gap)
				owed = append(owed, gap)
			default:
				limits = append(limits, "dependency "+pkg.label()+": inspected local source, not shown to be the locked package; "+provenanceNote(pkg.Provenance))
			}
		}
		for _, site := range fl.Sites {
			key := site.Path + ":" + strconv.Itoa(site.Line)
			if in[site.Path] {
				continue
			}
			if !seen[key] {
				seen[key] = true
				if len(cps) < maxCounterparts {
					held[key] = true
					cps = append(cps, Counterpart{Kind: site.Role, Path: site.Path, Digest: site.Digest, Line: site.Line, Flow: fl.Command, Excerpt: site.Excerpt, ExcerptDigest: bytesDigest([]byte(site.Excerpt)), Provenance: site.Provenance})
				} else {
					omitted++
				}
			}
			switch {
			case held[key]:
				handled = handled || site.Role == "handler"
			case site.Role == "dependency":
				owed = append(owed, fmt.Sprintf("%s is beyond the limit of %d counterparts", key, maxCounterparts))
			case site.Role == "handler" && !slices.Contains(lensFiles, site.Path):
				withheld = append(withheld, fmt.Sprintf("handler %s is beyond the limit of %d counterparts", key, maxCounterparts))
			case site.Role == "effect" && !slices.Contains(lensFiles, site.Path):
				withheld = append(withheld, fmt.Sprintf("effect %s is beyond the limit of %d counterparts", key, maxCounterparts))
			}
		}
		if handled {
			withheld = append(withheld, owed...)
		}
	}
	slices.Sort(limits)
	slices.Sort(withheld)
	return records, cps, omitted, slices.Compact(limits), slices.Compact(withheld)
}
