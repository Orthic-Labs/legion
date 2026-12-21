package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// repoGoChecks are the repository checks settled in process over the frozen files. Each row names
// the July check it replaces: the import graph, decomposition review size, requirement traceability,
// test quality, the git working tree, debt markers, empty files, the Tauri contract and the language
// rules shared by the code rows.
func repoGoChecks() []ToolSpec {
	specs := []ToolSpec{
		{Check: "architecture.core", Name: "legion", Go: repoImportGraph},
		{Check: "legacy.architecture.decomposition", Name: "legion", Go: repoDecomposition},
		{Check: "requirements.traceability", Name: "legion", Go: repoRequirements},
		{Check: "test-quality.core", Name: "legion", Go: repoTestQuality},
		{Check: "legacy.core.repo", Name: "legion", Go: repoStatus},
		{Check: "legacy.quality.debt-markers", Name: "legion", Go: repoDebt},
		{Check: "legacy.quality.negative-space", Name: "legion", Go: repoEmptySources},
		{Check: "legacy.tauri.capabilities", Name: "legion", Go: repoTauriCapabilities},
		{Check: "legacy.tauri.contract-mirror", Name: "legion", Go: repoTauriContract},
		{Check: "code.long-tail", Name: "legion", Go: repoLongTail},
	}
	for _, lang := range repoLangs {
		specs = append(specs, ToolSpec{Check: lang.check, Name: "legion", Go: func(in toolPlanInput) ([]ToolFinding, []string, bool) {
			return repoRunLang(in, lang)
		}})
	}
	return specs
}

const (
	repoCycleListCap   = 10
	repoDecompDefault  = 400
	repoDecompMinimum  = 100
	repoOversizedLines = 1500
	repoTestWindow     = 60
	repoGitTimeout     = 30 * time.Second
)

type repoFile struct{ path, text string }

// repoTexts returns the frozen text files that match, in path order.
func (in toolPlanInput) repoTexts(match func(string) bool) []repoFile {
	paths := slices.Clone(in.Paths)
	sort.Strings(paths)
	var out []repoFile
	for _, p := range paths {
		if !match(p) {
			continue
		}
		if text, ok := in.text(p); ok {
			out = append(out, repoFile{path: p, text: text})
		}
	}
	return out
}

func repoFinding(rule, severity, file string, line int, message string) ToolFinding {
	return newToolFinding("legion", rule, severity, file, line, message)
}

func repoSet(names ...string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}

// repoExt is the lower-case extension without its dot.
func repoExt(p string) string { return strings.TrimPrefix(path.Ext(strings.ToLower(p)), ".") }

func repoSplitLines(text string) []string {
	lines := strings.Split(text, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines
}

// repoLineOf is the 1-based line that holds the byte offset.
func repoLineOf(text string, offset int) int { return strings.Count(text[:offset], "\n") + 1 }

func repoAnyOf(text string, needles []string) bool {
	for _, n := range needles {
		if strings.Contains(text, n) {
			return true
		}
	}
	return false
}

func repoIsDoc(p string) bool {
	switch repoExt(p) {
	case "md", "mdx", "rst", "txt":
		return true
	}
	return false
}

func repoIsTest(p string) bool {
	base := path.Base(p)
	if strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") || strings.HasPrefix(base, "test_") {
		return true
	}
	for _, suffix := range []string{"_test.rs", "_test.py", "_test.go", "_spec.rb", "_spec.py"} {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	for _, part := range strings.Split(p, "/") {
		switch part {
		case "tests", "test", "__tests__", "e2e":
			return true
		}
	}
	return false
}

// repoGenerated are the vendored, generated and migration paths the decomposition review skips.
func repoGenerated(p string) bool {
	return strings.HasPrefix(p, "vendor/") || strings.HasPrefix(p, "qwik/") || strings.HasPrefix(p, "dist/") ||
		strings.HasPrefix(p, "src-tauri/gen/") || strings.HasPrefix(p, "src/generated/") ||
		strings.Contains(p, "/src/generated/") || strings.Contains(p, "/drizzle/")
}

// repoDecompExts are the extensions the decomposition review measures.
var repoDecompExts = repoSet("ts", "tsx", "js", "jsx", "mjs", "cjs", "py", "go", "rs", "java", "rb", "php",
	"c", "cc", "cpp", "h", "hpp", "cs", "swift", "kt", "scala", "sh", "sql")

// repoSourceExts are the source extensions the long-tail, negative-space and test checks read.
var repoSourceExts = repoSet("ts", "tsx", "js", "jsx", "mjs", "cjs", "mts", "cts", "py", "go", "rs", "java",
	"kt", "kts", "rb", "php", "c", "cc", "cpp", "h", "hpp", "cs", "swift", "m", "mm", "scala", "sh", "sql")

// repoCodeRule is one line rule: the id and severity it reports, the pattern, the non-blank line
// that must follow when set, and the message.
type repoCodeRule struct {
	id, severity, next, message string
	re                          *regexp.Regexp
}

type repoCodeLang struct {
	check string
	exts  []string
	rules []repoCodeRule
}

func repoRule(id, severity, pattern, next, message string) repoCodeRule {
	return repoCodeRule{id: id, severity: severity, next: next, message: message, re: regexp.MustCompile(pattern)}
}

// repoCatchRules are the empty-catch rules the JavaScript, .NET and JVM rows share.
func repoCatchRules(more ...repoCodeRule) []repoCodeRule {
	out := []repoCodeRule{
		repoRule("empty-catch", "medium", `\bcatch\b[^{]*\{\s*\}`, "", "Empty catch block swallows the error"),
		repoRule("empty-catch", "medium", `\bcatch\b[^{]*\{\s*$`, "}", "Empty catch block swallows the error"),
	}
	return append(out, more...)
}

// repoLangs is the one table of language rules; each row filters by its language's extensions.
var repoLangs = []repoCodeLang{
	{check: "code.javascript", exts: []string{"js", "jsx", "mjs", "cjs", "ts", "tsx"}, rules: repoCatchRules(
		repoRule("debug-leftover", "low", `^\s*debugger\s*;?\s*$`, "", "debugger statement left in source"),
		repoRule("dynamic-eval", "medium", `(?:^|[^.\w])eval\s*\(`, "", "eval executes dynamic code"),
	)},
	{check: "code.dotnet", exts: []string{"cs"}, rules: repoCatchRules(
		repoRule("debug-leftover", "low", `\bDebugger\.Break\s*\(\s*\)`, "", "Debugger.Break left in source"),
	)},
	{check: "code.jvm", exts: []string{"java", "kt", "kts"}, rules: repoCatchRules(
		repoRule("debug-leftover", "low", `\.printStackTrace\s*\(\s*\)|\bSystem\.(?:out|err)\.print`, "", "Console debug output left in source"),
	)},
	{check: "code.mobile", exts: []string{"swift", "m", "mm"}, rules: []repoCodeRule{
		repoRule("force-try", "medium", `\btry!`, "", "try! crashes on any thrown error"),
		repoRule("force-cast", "low", `\bas!\s`, "", "as! crashes when the cast fails"),
		repoRule("debug-leftover", "low", `\bNSLog\s*\(|\bdebugPrint\s*\(`, "", "Debug logging left in source"),
	}},
	{check: "code.rust", exts: []string{"rs"}, rules: []repoCodeRule{
		repoRule("error-swallowed", "medium", `\.ok\(\)\s*;`, "", "Result discarded with .ok(); the error is silently dropped"),
		repoRule("error-swallowed", "medium", `^\s*let\s+_\s*=\s*[\w:.]+\(.*\)\s*;\s*$`, "", "Result bound to _; the error is silently dropped"),
		repoRule("debug-leftover", "low", `\bdbg!\s*\(`, "", "dbg! macro left in source"),
		repoRule("placeholder-macro", "medium", `\b(?:todo|unimplemented)!\s*\(`, "", "Placeholder macro panics at runtime"),
	}},
}

func repoCommentLine(trimmed string) bool {
	for _, prefix := range []string{"//", "#", "/*", "*", "--"} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

func repoNextLine(lines []string, i int) string {
	for j := i + 1; j < len(lines); j++ {
		if t := strings.TrimSpace(lines[j]); t != "" {
			return t
		}
	}
	return ""
}

// repoRunLang applies one language's rules to its frozen files, skipping comment lines.
func repoRunLang(in toolPlanInput, lang repoCodeLang) ([]ToolFinding, []string, bool) {
	files := in.repoTexts(func(p string) bool { return slices.Contains(lang.exts, repoExt(p)) })
	if len(files) == 0 {
		return nil, nil, false
	}
	var out []ToolFinding
	for _, f := range files {
		lines := repoSplitLines(f.text)
		seen := map[string]bool{}
		for i, line := range lines {
			if repoCommentLine(strings.TrimSpace(line)) {
				continue
			}
			for _, r := range lang.rules {
				key := fmt.Sprintf("%s:%d", r.id, i)
				if seen[key] || !r.re.MatchString(line) || (r.next != "" && repoNextLine(lines, i) != r.next) {
					continue
				}
				seen[key] = true
				out = append(out, repoFinding(r.id, r.severity, f.path, i+1, r.message))
			}
		}
	}
	return out, nil, true
}

// repoLongTail reads the source files no language row covers and reports the oversized ones.
func repoLongTail(in toolPlanInput) ([]ToolFinding, []string, bool) {
	covered := map[string]bool{}
	for _, l := range repoLangs {
		for _, e := range l.exts {
			covered[e] = true
		}
	}
	files := in.repoTexts(func(p string) bool { e := repoExt(p); return repoSourceExts[e] && !covered[e] })
	if len(files) == 0 {
		return nil, nil, false
	}
	var out []ToolFinding
	for _, f := range files {
		if n := len(repoSplitLines(f.text)); n > repoOversizedLines {
			out = append(out, repoFinding("oversized-file", "low", f.path, 1, fmt.Sprintf("file has %d lines (limit %d)", n, repoOversizedLines)))
		}
	}
	return out, nil, true
}

var repoNegativeSpaceExempt = repoSet("__init__.py", "py.typed", ".gitkeep", ".keep", ".gitignore", ".npmignore")

// repoEmptySources reports source files whose text is only whitespace.
func repoEmptySources(in toolPlanInput) ([]ToolFinding, []string, bool) {
	files := in.repoTexts(func(p string) bool {
		return repoSourceExts[repoExt(p)] && !repoNegativeSpaceExempt[path.Base(p)]
	})
	if len(files) == 0 {
		return nil, nil, false
	}
	var out []ToolFinding
	for _, f := range files {
		if strings.TrimSpace(f.text) == "" {
			out = append(out, repoFinding("empty-source-file", "low", f.path, 1, "source file is empty"))
		}
	}
	return out, nil, true
}

var repoDebtRe = regexp.MustCompile(`\b(?:TODO|FIXME|HACK|XXX)\b`)

// repoDebt reports, once per text file, the first debt marker and how many there are.
func repoDebt(in toolPlanInput) ([]ToolFinding, []string, bool) {
	files := in.repoTexts(func(string) bool { return true })
	if len(files) == 0 {
		return nil, nil, false
	}
	var out []ToolFinding
	for _, f := range files {
		hits := repoDebtRe.FindAllStringIndex(f.text, -1)
		if len(hits) == 0 {
			continue
		}
		first := hits[0]
		out = append(out, repoFinding("debt-markers", "low", f.path, repoLineOf(f.text, first[0]),
			fmt.Sprintf("%d debt marker(s); first is %s", len(hits), f.text[first[0]:first[1]])))
	}
	return out, nil, true
}

var repoReqRe = regexp.MustCompile(`\b(?:REQ|FR|NFR|SR|US)-[0-9]{1,5}\b`)

// repoRequirements compares the requirement ids declared in documents with the code and tests that name them.
func repoRequirements(in toolPlanInput) ([]ToolFinding, []string, bool) {
	type site struct {
		file string
		line int
	}
	declared := map[string]site{}
	for _, d := range in.repoTexts(repoIsDoc) {
		for _, m := range repoReqRe.FindAllStringIndex(d.text, -1) {
			id := d.text[m[0]:m[1]]
			if _, ok := declared[id]; !ok {
				declared[id] = site{d.path, repoLineOf(d.text, m[0])}
			}
		}
	}
	if len(declared) == 0 {
		return nil, nil, false
	}
	inCode, inTests := map[string]bool{}, map[string]bool{}
	for _, f := range in.repoTexts(func(p string) bool { return !repoIsDoc(p) }) {
		for _, id := range repoReqRe.FindAllString(f.text, -1) {
			if repoIsTest(f.path) {
				inTests[id] = true
			} else {
				inCode[id] = true
			}
		}
	}
	ids := make([]string, 0, len(declared))
	for id := range declared {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []ToolFinding
	for _, id := range ids {
		at := declared[id]
		var rule, severity, message string
		switch {
		case inCode[id] && inTests[id]:
			continue
		case inCode[id]:
			rule, severity, message = "requirement-untested", "low", id+" is in code and no test names it"
		case inTests[id]:
			rule, severity, message = "requirement-unimplemented", "medium", id+" is named by a test and no code"
		default:
			rule, severity, message = "requirement-missing", "medium", id+" is declared in a document and no code or test names it"
		}
		out = append(out, repoFinding(rule, severity, at.file, at.line, message))
	}
	return out, nil, true
}

var (
	repoFakeRe      = regexp.MustCompile(`assert!\(\s*true\s*\)|assert_eq!\(\s*true\s*,\s*true\s*\)|expect\(\s*true\s*\)\s*\.\s*to(?:Be|Equal|StrictEqual)\(\s*true\s*\)|\bassert\s+True\b|assertTrue\(\s*True\s*\)|assert\.ok\(\s*true\s*\)|assert\.True\(\s*t\s*,\s*true\s*\)`)
	repoTestDeclRe  = regexp.MustCompile(`#\[(?:tokio::)?test\b|\b(?:it|test)\s*\(\s*['"` + "`" + `]|\bdef\s+test_|\bfunc\s+Test[A-Z_]`)
	repoHasAssertRe = regexp.MustCompile(`\bassert|\bexpect\s*\(|\.should\b|\.unwrap\(|\.expect\(|\bpanic!|\bt\.(?:Error|Fatal|Fail)|\bverify`)
	repoWordRe      = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
)

var repoSourceLangs = repoSet("rs", "js", "jsx", "ts", "tsx", "mjs", "cjs", "mts", "cts", "py", "go")

func repoIsSource(p string) bool {
	base := path.Base(p)
	if !repoSourceLangs[repoExt(p)] || repoIsTest(p) || strings.HasSuffix(p, ".d.ts") {
		return false
	}
	switch base {
	case "build.rs", "__init__.py", "conftest.py", "setup.py":
		return false
	}
	return !strings.Contains(base, ".config.") && !strings.HasPrefix(base, "index.")
}

// repoTestSubject is the stem a test file is named after: foo.test.ts, test_foo.py and foo_test.go name foo.
func repoTestSubject(p string) string {
	stem := strings.TrimSuffix(path.Base(p), path.Ext(p))
	for _, suffix := range []string{".test", ".spec", "_test", "_spec"} {
		stem = strings.TrimSuffix(stem, suffix)
	}
	return strings.TrimPrefix(stem, "test_")
}

// repoTestQuality reports constant-truth assertions, test declarations without an assertion, and
// source files that no test names or references.
func repoTestQuality(in toolPlanInput) ([]ToolFinding, []string, bool) {
	tests := in.repoTexts(repoIsTest)
	sources := in.repoTexts(repoIsSource)
	if len(tests) == 0 && len(sources) == 0 {
		return nil, nil, false
	}
	var out []ToolFinding
	subjects, words := map[string]bool{}, map[string]bool{}
	for _, tf := range tests {
		subjects[repoTestSubject(tf.path)] = true
		for _, w := range repoWordRe.FindAllString(tf.text, -1) {
			words[w] = true
		}
		for _, m := range repoFakeRe.FindAllStringIndex(tf.text, -1) {
			out = append(out, repoFinding("fake-assertion", "medium", tf.path, repoLineOf(tf.text, m[0]), "test asserts a constant truth"))
		}
		out = append(out, repoWeakTests(tf)...)
	}
	for _, s := range sources {
		stem := strings.TrimSuffix(path.Base(s.path), path.Ext(s.path))
		if subjects[stem] || words[stem] || (repoExt(s.path) == "rs" && (strings.Contains(s.text, "#[cfg(test)]") || strings.Contains(s.text, "#[test]"))) {
			continue
		}
		out = append(out, repoFinding("untested-source", "low", s.path, 1, "no test file names or references this source file"))
	}
	return out, nil, true
}

// repoWeakTests reports each test declaration whose body, up to the next declaration or a fixed window, asserts nothing.
func repoWeakTests(f repoFile) []ToolFinding {
	lines := repoSplitLines(f.text)
	var decls []int
	for i, line := range lines {
		if repoTestDeclRe.MatchString(line) {
			decls = append(decls, i)
		}
	}
	var out []ToolFinding
	for k, start := range decls {
		end := min(start+repoTestWindow, len(lines))
		if k+1 < len(decls) && decls[k+1] < end {
			end = decls[k+1]
		}
		if !repoHasAssertRe.MatchString(strings.Join(lines[start:end], "\n")) {
			out = append(out, repoFinding("test-without-assertion", "medium", f.path, start+1, "test declares a case but asserts nothing"))
		}
	}
	return out
}

type repoGoModule struct{ path, dir string }

var (
	repoJSImportRe = regexp.MustCompile(`(?m)\b(?:import|export)\s+(?:[^'";]*?\s+from\s+)?['"]([^'"]+)['"]`)
	repoJSCallRe   = regexp.MustCompile(`\b(?:require|import)\(\s*['"]([^'"]+)['"]\s*\)`)
	repoPyFromRe   = regexp.MustCompile(`(?m)^[ \t]*from[ \t]+(\.*)([A-Za-z_][A-Za-z0-9_.]*)?[ \t]+import[ \t]+([^\n#;]+)`)
	repoPyImportRe = regexp.MustCompile(`(?m)^[ \t]*import[ \t]+([^\n#;]+)`)
	repoRustModRe  = regexp.MustCompile(`(?m)^[ \t]*(?:pub(?:\([^)]*\))?[ \t]+)?mod[ \t]+([A-Za-z_][A-Za-z0-9_]*)[ \t]*;`)
	repoGoImportRe = regexp.MustCompile(`^(?:[A-Za-z_.][A-Za-z0-9_.]*\s+)?"([^"]+)"`)
	repoGoModRe    = regexp.MustCompile(`(?m)^module\s+(\S+)`)
)

var repoJSExts = []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"}

func repoIsGraphFile(p string) bool {
	switch repoExt(p) {
	case "ts", "tsx", "js", "jsx", "mjs", "cjs", "py", "rs", "go":
		return true
	}
	return false
}

// repoImportGraph builds the import graph over the frozen source files and reports each strongly
// connected component of more than one file as an import cycle.
func repoImportGraph(in toolPlanInput) ([]ToolFinding, []string, bool) {
	files := in.repoTexts(repoIsGraphFile)
	if len(files) == 0 {
		return nil, nil, false
	}
	nodes := map[string]bool{}
	goDirs := map[string][]string{}
	for _, f := range files {
		nodes[f.path] = true
		if repoExt(f.path) == "go" && !strings.HasSuffix(f.path, "_test.go") {
			goDirs[path.Dir(f.path)] = append(goDirs[path.Dir(f.path)], f.path)
		}
	}
	var mods []repoGoModule
	for _, m := range in.repoTexts(func(p string) bool { return path.Base(p) == "go.mod" }) {
		if mm := repoGoModRe.FindStringSubmatch(m.text); mm != nil {
			mods = append(mods, repoGoModule{path: strings.Trim(mm[1], `"`), dir: path.Dir(m.path)})
		}
	}
	edges := map[string][]string{}
	for _, f := range files {
		for _, t := range repoImportTargets(in, f, mods, goDirs) {
			if nodes[t] && t != f.path {
				edges[f.path] = append(edges[f.path], t)
			}
		}
	}
	sorted := make([]string, 0, len(nodes))
	for n := range nodes {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	var out []ToolFinding
	for _, comp := range repoStronglyConnected(sorted, edges) {
		if len(comp) < 2 {
			continue
		}
		sort.Strings(comp)
		out = append(out, repoFinding("import-cycle", "medium", comp[0], 0, "import cycle among "+repoFileList(comp)))
	}
	return out, nil, true
}

func repoFileList(files []string) string {
	shown, more := files, ""
	if len(files) > repoCycleListCap {
		shown, more = files[:repoCycleListCap], fmt.Sprintf(" and %d more", len(files)-repoCycleListCap)
	}
	return fmt.Sprintf("%d files: %s%s", len(files), strings.Join(shown, ", "), more)
}

// repoImportTargets are the frozen files one file imports, resolved by its language's rules.
func repoImportTargets(in toolPlanInput, f repoFile, mods []repoGoModule, goDirs map[string][]string) []string {
	dir := path.Dir(f.path)
	var out []string
	switch repoExt(f.path) {
	case "ts", "tsx", "js", "jsx", "mjs", "cjs":
		for _, re := range []*regexp.Regexp{repoJSImportRe, repoJSCallRe} {
			for _, m := range re.FindAllStringSubmatch(f.text, -1) {
				if t := repoJSTarget(in, dir, m[1]); t != "" {
					out = append(out, t)
				}
			}
		}
	case "py":
		out = repoPyTargets(in, dir, f.text)
	case "rs":
		for _, m := range repoRustModRe.FindAllStringSubmatch(f.text, -1) {
			for _, c := range []string{path.Join(dir, m[1]+".rs"), path.Join(dir, m[1], "mod.rs")} {
				if in.Has[c] {
					out = append(out, c)
					break
				}
			}
		}
	case "go":
		for _, imp := range repoGoImports(f.text) {
			out = append(out, repoGoTarget(imp, mods, goDirs)...)
		}
	}
	return out
}

func repoJSTarget(in toolPlanInput, dir, spec string) string {
	if !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../") {
		return ""
	}
	base := path.Join(dir, spec)
	cands := []string{base}
	for _, e := range repoJSExts {
		cands = append(cands, base+e)
	}
	for _, e := range repoJSExts {
		cands = append(cands, base+"/index"+e)
	}
	if stem := repoStripJSExt(base); stem != base {
		for _, e := range repoJSExts {
			cands = append(cands, stem+e)
		}
	}
	for _, c := range cands {
		if in.Has[c] {
			return c
		}
	}
	return ""
}

func repoStripJSExt(p string) string {
	for _, e := range []string{".js", ".jsx", ".mjs", ".cjs"} {
		if strings.HasSuffix(p, e) {
			return strings.TrimSuffix(p, e)
		}
	}
	return p
}

// repoPyTargets resolves Python imports within the repository, relative to the file for leading dots and from the root otherwise.
func repoPyTargets(in toolPlanInput, dir, text string) []string {
	var out []string
	for _, m := range repoPyFromRe.FindAllStringSubmatch(text, -1) {
		base := ""
		if len(m[1]) > 0 {
			base = dir
			for i := 1; i < len(m[1]); i++ {
				base = path.Dir(base)
			}
		}
		pkg := base
		if m[2] != "" {
			pkg = path.Join(base, strings.ReplaceAll(m[2], ".", "/"))
			out = append(out, repoPyStem(in, pkg)...)
		} else if in.Has[path.Join(base, "__init__.py")] {
			out = append(out, path.Join(base, "__init__.py"))
		}
		for _, name := range repoPyNames(m[3]) {
			out = append(out, repoPyStem(in, path.Join(pkg, name))...)
		}
	}
	for _, m := range repoPyImportRe.FindAllStringSubmatch(text, -1) {
		for _, part := range strings.Split(m[1], ",") {
			if fields := strings.Fields(part); len(fields) > 0 {
				out = append(out, repoPyStem(in, strings.ReplaceAll(fields[0], ".", "/"))...)
			}
		}
	}
	return out
}

func repoPyNames(list string) []string {
	var out []string
	for _, part := range strings.Split(strings.Trim(list, " ()\t\r"), ",") {
		if fields := strings.Fields(part); len(fields) > 0 {
			out = append(out, fields[0])
		}
	}
	return out
}

// repoPyStem is the module file or package __init__ for a slash path, when the repository holds one.
func repoPyStem(in toolPlanInput, stem string) []string {
	for _, c := range []string{stem + ".py", path.Join(stem, "__init__.py")} {
		if in.Has[c] {
			return []string{c}
		}
	}
	return nil
}

// repoGoImports reads the import paths of a Go file: single imports and import blocks.
func repoGoImports(text string) []string {
	var out []string
	block := false
	for _, line := range repoSplitLines(text) {
		t := strings.TrimSpace(line)
		switch {
		case block:
			if t == ")" {
				block = false
				continue
			}
			if m := repoGoImportRe.FindStringSubmatch(t); m != nil {
				out = append(out, m[1])
			}
		case strings.HasPrefix(t, "import ("):
			block = true
		case strings.HasPrefix(t, "import "):
			if m := repoGoImportRe.FindStringSubmatch(strings.TrimSpace(strings.TrimPrefix(t, "import "))); m != nil {
				out = append(out, m[1])
			}
		}
	}
	return out
}

// repoGoTarget is every non-test Go file of the package an import names, when a frozen go.mod owns the path.
func repoGoTarget(imp string, mods []repoGoModule, goDirs map[string][]string) []string {
	var best *repoGoModule
	for i := range mods {
		m := &mods[i]
		if (imp == m.path || strings.HasPrefix(imp, m.path+"/")) && (best == nil || len(m.path) > len(best.path)) {
			best = m
		}
	}
	if best == nil {
		return nil
	}
	rel := strings.TrimPrefix(strings.TrimPrefix(imp, best.path), "/")
	return goDirs[path.Join(best.dir, rel)]
}

// repoStronglyConnected is Tarjan's algorithm over the nodes, in the order given.
func repoStronglyConnected(nodes []string, edges map[string][]string) [][]string {
	index, low := map[string]int{}, map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var comps [][]string
	next := 0
	var visit func(v string)
	visit = func(v string) {
		index[v], low[v] = next, next
		next++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range edges[v] {
			if _, seen := index[w]; !seen {
				visit(w)
				low[v] = min(low[v], low[w])
			} else if onStack[w] {
				low[v] = min(low[v], index[w])
			}
		}
		if low[v] == index[v] {
			var comp []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				comp = append(comp, w)
				if w == v {
					break
				}
			}
			comps = append(comps, comp)
		}
	}
	for _, v := range nodes {
		if _, seen := index[v]; !seen {
			visit(v)
		}
	}
	return comps
}

// repoDecompLimit is the review trigger: hygiene.decompositionReviewLoc from .agent/config.json when it is an integer of at least 100, else 400.
func repoDecompLimit(in toolPlanInput) int {
	text, ok := in.text(".agent/config.json")
	if !ok {
		return repoDecompDefault
	}
	var cfg struct {
		Hygiene struct {
			Review *int `json:"decompositionReviewLoc"`
		} `json:"hygiene"`
	}
	if json.Unmarshal([]byte(text), &cfg) != nil || cfg.Hygiene.Review == nil || *cfg.Hygiene.Review < repoDecompMinimum {
		return repoDecompDefault
	}
	return *cfg.Hygiene.Review
}

// repoDecomposition reports code files over the review trigger; tests and tooling are low, runtime is medium.
func repoDecomposition(in toolPlanInput) ([]ToolFinding, []string, bool) {
	files := in.repoTexts(func(p string) bool { return repoDecompExts[repoExt(p)] && !repoGenerated(p) })
	if len(files) == 0 {
		return nil, nil, false
	}
	limit := repoDecompLimit(in)
	var out []ToolFinding
	for _, f := range files {
		n := len(repoSplitLines(f.text))
		if n <= limit {
			continue
		}
		class := repoClassify(f.path)
		severity := "medium"
		if class != "runtime" {
			severity = "low"
		}
		out = append(out, repoFinding("decomposition-review", severity, f.path, 1,
			fmt.Sprintf("%d lines is over the %d-line review trigger (%s file)", n, limit, class)))
	}
	return out, nil, true
}

// repoClassify is runtime, test or tooling, by the path rules of the July decomposition check.
func repoClassify(p string) string {
	lower := "/" + strings.ToLower(p)
	base := lower[strings.LastIndex(lower, "/")+1:]
	for _, seg := range []string{"test", "tests", "spec", "specs", "__tests__", "__mocks__", "e2e", "fixture", "fixtures", "__fixtures__", "cypress", "playwright", ".storybook"} {
		if strings.Contains(lower, "/"+seg+"/") {
			return "test"
		}
	}
	for _, s := range []string{".test.", ".spec.", ".stories.", ".bench.", ".e2e.", ".cy."} {
		if strings.Contains(base, s) {
			return "test"
		}
	}
	if strings.HasSuffix(base, "_test.rs") || strings.HasSuffix(base, "_test.py") || strings.HasSuffix(base, "_test.go") ||
		base == "conftest.py" || (strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py")) {
		return "test"
	}
	if strings.Contains(lower, "/.github/") || base == "dockerfile" || base == "makefile" {
		return "tooling"
	}
	for _, s := range []string{".config.js", ".config.ts", ".config.mjs", ".config.cjs", ".setup.js", ".teardown.js"} {
		if strings.HasSuffix(base, s) {
			return "tooling"
		}
	}
	return "runtime"
}

// repoWorkTreeGap is the reason the root is not a git work tree's top, or "" when it is.
func repoWorkTreeGap(ctx context.Context, root string) string {
	top, err := runInventoryGit(ctx, root, "rev-parse", "--show-toplevel")
	if err != nil {
		if strings.Contains(err.Error(), "not a git repository") {
			return "not-a-git-repository"
		}
		return "git-unavailable: " + firstLine([]byte(err.Error()))
	}
	if !repoSameDir(root, strings.TrimSpace(string(top))) {
		return "not-a-git-repository"
	}
	return ""
}

func repoSameDir(a, b string) bool {
	left, err := filepath.Abs(a)
	if err != nil {
		return false
	}
	if left, err = filepath.EvalSymlinks(left); err != nil {
		return false
	}
	right, err := filepath.EvalSymlinks(b)
	if err != nil {
		return false
	}
	return filepath.Clean(left) == filepath.Clean(right)
}

// repoStatus counts the uncommitted paths of the git work tree; a root that is not one is a gap.
func repoStatus(in toolPlanInput) ([]ToolFinding, []string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), repoGitTimeout)
	defer cancel()
	if gap := repoWorkTreeGap(ctx, in.Root); gap != "" {
		return nil, []string{gap}, true
	}
	status, err := runInventoryGit(ctx, in.Root, "status", "--porcelain=v1")
	if err != nil {
		return nil, []string{"git-status-failed: " + firstLine([]byte(err.Error()))}, true
	}
	dirty := 0
	for _, line := range repoSplitLines(string(status)) {
		if strings.TrimSpace(line) != "" {
			dirty++
		}
	}
	if dirty == 0 {
		return nil, nil, true
	}
	return []ToolFinding{repoFinding("uncommitted-changes", "low", "", 0, fmt.Sprintf("%d path(s) have uncommitted changes", dirty))}, nil, true
}

// repoTauriUnder is a path under a src-tauri directory.
func repoTauriUnder(p string) bool {
	return strings.HasPrefix(p, "src-tauri/") || strings.Contains(p, "/src-tauri/")
}

func repoTauriPresent(in toolPlanInput) bool {
	for _, p := range in.Paths {
		base := path.Base(p)
		if repoTauriUnder(p) || strings.HasPrefix(base, "tauri.conf.") || base == "Tauri.toml" {
			return true
		}
	}
	return false
}

// repoTauriConfigs are the Tauri configuration and capability files: tauri.conf.*, Tauri.toml and JSON or TOML under src-tauri.
func repoTauriConfigs(in toolPlanInput) []repoFile {
	return in.repoTexts(func(p string) bool {
		base := path.Base(p)
		if strings.HasPrefix(base, "tauri.conf.") || base == "Tauri.toml" {
			return true
		}
		switch repoExt(p) {
		case "json", "json5", "toml":
			return repoTauriUnder(p)
		}
		return false
	})
}

func repoTauriConfigured(in toolPlanInput) bool {
	for _, p := range in.Paths {
		switch path.Base(p) {
		case "tauri.conf.json", "tauri.conf.json5", "Tauri.toml":
			return true
		}
	}
	return false
}

// repoTauriFirst is the first frozen path under src-tauri, the place a repository-level Tauri finding is filed.
func repoTauriFirst(in toolPlanInput) string {
	first := ""
	for _, p := range in.Paths {
		if repoTauriUnder(p) && (first == "" || p < first) {
			first = p
		}
	}
	return first
}

type repoCmdSite struct {
	name, file string
	line       int
}

var (
	repoInvokeRe     = regexp.MustCompile(`invoke\(['"]([^'"\n]*)['"]`)
	repoFrontendExts = repoSet("js", "jsx", "ts", "tsx", "mjs", "cjs", "mts", "cts", "vue", "svelte", "astro", "html")
	repoTauriFnRe    = regexp.MustCompile(`#\[tauri::command[^\]]*\][\s\S]*?\bfn\s+([A-Za-z_][A-Za-z0-9_]*)`)
	repoTauriBroad   = []string{"shell:allow-execute", "shell:allow-spawn", "fs:allow-write", "fs:allow-remove"}
	repoTauriScoped  = []string{"windows", "webviews", "platforms"}
)

// repoUnmatchedInvokes are the first frontend invoke sites whose command no Tauri command function names, in name order.
func repoUnmatchedInvokes(in toolPlanInput) []repoCmdSite {
	first := map[string]repoCmdSite{}
	backend := map[string]bool{}
	// Invoke calls come from frontend code only, so prose in Markdown is not a contract.
	for _, f := range in.repoTexts(func(p string) bool { return repoFrontendExts[repoExt(p)] }) {
		for _, m := range repoInvokeRe.FindAllStringSubmatchIndex(f.text, -1) {
			name := strings.TrimSpace(f.text[m[2]:m[3]])
			if _, ok := first[name]; name != "" && !ok {
				first[name] = repoCmdSite{name: name, file: f.path, line: repoLineOf(f.text, m[0])}
			}
		}
	}
	for _, f := range in.repoTexts(func(p string) bool { return repoExt(p) == "rs" }) {
		for _, m := range repoTauriFnRe.FindAllStringSubmatch(f.text, -1) {
			backend[m[1]] = true
		}
	}
	var out []repoCmdSite
	for name, site := range first {
		if !backend[name] {
			out = append(out, site)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// repoTauriCapabilities reports broad capabilities without window scope and a missing Tauri config. Unmatched invokes are reported by repoTauriContract.
func repoTauriCapabilities(in toolPlanInput) ([]ToolFinding, []string, bool) {
	if !repoTauriPresent(in) {
		return nil, nil, false
	}
	var out []ToolFinding
	for _, c := range repoTauriConfigs(in) {
		if repoAnyOf(c.text, repoTauriBroad) && !repoAnyOf(c.text, repoTauriScoped) {
			out = append(out, repoFinding("broad-capability", "medium", c.path, 1, "powerful Tauri capability is not visibly platform or window scoped"))
		}
	}
	if !repoTauriConfigured(in) {
		out = append(out, repoFinding("config-missing", "high", repoTauriFirst(in), 0, "Tauri source is present but no supported configuration file is visible"))
	}
	return out, nil, true
}

// repoTauriContract reports frontend contract commands with no backend command and broad permissions in Tauri configuration.
func repoTauriContract(in toolPlanInput) ([]ToolFinding, []string, bool) {
	if !repoTauriPresent(in) {
		return nil, nil, false
	}
	var out []ToolFinding
	for _, s := range repoUnmatchedInvokes(in) {
		out = append(out, repoFinding("contract-missing", "high", s.file, s.line, "frontend contract has no backend command: "+s.name))
	}
	for _, c := range repoTauriConfigs(in) {
		if strings.Contains(c.text, "allow-all") {
			out = append(out, repoFinding("broad-permission", "medium", c.path, 1, "Tauri configuration grants a broad permission"))
		}
	}
	return out, nil, true
}
