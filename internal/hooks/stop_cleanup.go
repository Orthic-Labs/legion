package hooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

// Port of the cleanup and complexity checks of core/lib/checks.py: _cleanup,
// complexity, _toml_dep_lines and _new_deps, with the constants they read.
// RE2 has no lookahead; COMMENT is matched in two steps (see hgCommentBody).
// Like the other ports in this package, \b, \w and \s are ASCII here and
// Unicode in Python.

type hgDebugRule struct {
	ext     *regexp.Regexp
	rx      *regexp.Regexp
	console bool
}

var (
	hgJSExt   = hgRx(`\.([cm]?[jt]sx?|vue|svelte)$`)
	hgScripty = hgRx(`(?i)(^|/)(scripts?|bin|tools|cli|examples?)(/|$)|cli\.[cm]?[jt]s$|(^|/)logger\.`)

	// hgDebugRules is checks.DEBUG; console marks the rule whose pattern
	// contains "console", which SCRIPTY paths skip.
	hgDebugRules = []hgDebugRule{
		{hgJSExt, hgRx(`\bconsole\.(log|debug|trace|dir|table)\s*\(`), true},
		{hgJSExt, hgRx(`^\s*debugger\s*;?\s*$`), false},
		{hgRx(`\.py$`), hgRx(`\b(i?pdb)\.set_trace\(|^\s*breakpoint\(\s*\)`), false},
		{hgRx(`\.py$`), hgRx(`\bprint\(\s*f?["'](DEBUG|debug|XXX|>>>|HERE|here|!!!)`), false},
		{hgRx(`\.rb$`), hgRx(`\bbinding\.(pry|irb)\b|\bbyebug\b`), false},
		{hgRx(`\.rs$`), hgRx(`\bdbg!\(`), false},
		{hgRx(`\.php$`), hgRx(`\b(var_dump|print_r|dd|dump)\s*\(`), false},
		{hgRx(`\.go$`), hgRx(`\bfmt\.Print(ln|f)?\(\s*"(DEBUG|debug|XXX|HERE)`), false},
		{hgRx(`\.(java|kt)$`), hgRx(`System\.(out|err)\.println\(\s*"(DEBUG|debug|XXX|HERE)|\.printStackTrace\(\)`), false},
	}
	hgEmptyCatch1 = hgRx(`\bcatch\s*(\([^)]*\))?\s*\{\s*\}|\bif\s+err\s*!=\s*nil\s*\{\s*\}|` +
		`\bexcept(\s+[\w.,() ]+?)?(\s+as\s+\w+)?\s*:\s*(pass|\.\.\.)\s*(#.*)?$|` +
		`\brescue\b[^\n]*;\s*end\b|\.catch\(\s*\(\s*\w*\s*\)\s*=>\s*\{\s*\}\s*\)`)
	hgCatchOpen = hgRx(`(\bcatch\s*(\([^)]*\))?\s*\{\s*$|\bexcept(\s+[\w.,() ]+?)?(\s+as\s+\w+)?\s*:\s*(#.*)?$|` +
		`\bif\s+err\s*!=\s*nil\s*\{\s*$)`)
	hgAnyExcept      = hgRx(`\bexcept\s*(:|[^:]*\b(Exception|BaseException)\b)`)
	hgNamedExcept    = hgRx(`^\s*except\s+[^:]+:`)
	hgCatchBodyEmpty = hgRx(`^\s*(\}|pass|\.\.\.)\s*(#.*)?$`)
	hgPlaceholder    = hgRx(`(?i)raise\s+NotImplementedError|throw\s+new\s+Error\(\s*["'` + "`" + `](not implemented|todo|tbd)|` +
		`\btodo!\(|\bunimplemented!\(|panic\(\s*"(todo|not implemented)|` +
		`(TODO|FIXME|XXX|HACK)\b.{0,40}\b(implement|later|stub|placeholder|fake|hardcod|temporary|mock)|` +
		`#\s*(stub|placeholder)\b|//\s*(stub|placeholder)\b`)
	// hgCommentRx is COMMENT without its lookaheads: `//(?!/)` and
	// `#(?![!:\[])` are checked on the text after the marker.
	hgCommentRx = hgRx(`^\s*(//|#|--\s)(.*)$`)
	hgCodeish   = hgRx(`([;{}]\s*$|\w+\([^)]*\)\s*[;:]?\s*$|^\s*(return|import|from|def|function|const|let|var|if|` +
		`for|while|class|await|throw|raise|print|self\.|this\.)\b|\s(=|==|=>|\+=|-=)\s)`)

	hgCodeExt = hgRx(`(?i)\.(py|pyi|js|jsx|ts|tsx|mjs|cjs|go|rs|java|kt|kts|swift|rb|php|cs|c|cc|cpp|h|hpp|m|mm|scala|` +
		`vue|svelte|dart|ex|exs|erl|hs|ml|clj|lua|r|jl|sh|bash|sql)$`)
	hgAbstract = hgRx(`^\s*(?:export\s+)?(?:default\s+)?(?:abstract\s+class|interface|trait|protocol)\s+(\w+)|` +
		`^\s*class\s+(\w+)\s*\([^)]*\b(?:ABC|Protocol|ABCMeta)\b|^\s*type\s+(\w+)\s+interface\b|` +
		`^\s*(?:export\s+)?(?:default\s+)?(?:abstract\s+)?(?:class|struct|object)\s+(\w*(?:Factory|Manager|Provider|` +
		`Adapter|Strategy|Wrapper|Registry|Builder|Orchestrator|Coordinator|Facade|Proxy|Visitor|Mediator)\w*)\b`)
	hgAbstractOK = hgRx(`(Props|State|Options|Config|Params|Args|Response|Request|Data|Type|Event|Error|Exception|` +
		`Test|Spec|Mock|Fixture|Schema|Dto|DTO)$`)
	hgEnvRx = hgRx(`process\.env\.([A-Z_][A-Z0-9_]*)|process\.env\[['"]([A-Z_][A-Z0-9_]*)|` +
		`os\.environ(?:\.get)?\s*[\[(]\s*['"]([A-Z_][A-Z0-9_]*)|os\.getenv\(\s*['"]([A-Z_][A-Z0-9_]*)|` +
		`env::var\(\s*"([A-Z_][A-Z0-9_]*)|os\.Getenv\(\s*"([A-Z_][A-Z0-9_]*)|` +
		`System\.getenv\(\s*"([A-Z_][A-Z0-9_]*)|\bENV\[['"]([A-Z_][A-Z0-9_]*)|import\.meta\.env\.([A-Z_][A-Z0-9_]*)`)

	// hgSystemEnv names what the operating system sets, not a knob of the project.
	hgSystemEnv = hgRx(`^(HOME|HOMEDRIVE|HOMEPATH|USER|USERNAME|USERPROFILE|LOGNAME|APPDATA|LOCALAPPDATA|PROGRAMDATA|` +
		`PROGRAMFILES|SYSTEMROOT|SYSTEMDRIVE|WINDIR|COMSPEC|PATH|PATHEXT|TEMP|TMP|TMPDIR|SHELL|PWD|LANG|TERM|` +
		`HOSTNAME|COMPUTERNAME|XDG_[A-Z_]+)$`)

	hgTomlSection      = hgRx(`^\[+([^\]]+)\]+`)
	hgTomlDepArray     = hgRx(`^(dependencies|requires|optional-dependencies|dev-dependencies)\s*=\s*\[`)
	hgTomlAnyArray     = hgRx(`^[\w.-]+\s*=\s*\[`)
	hgTomlDepName      = hgRx(`^\s*"?([A-Za-z0-9][A-Za-z0-9_.\-]*)`)
	hgRequirementsFile = hgRx(`^(requirements[^/]*\.(txt|in)|constraints[^/]*\.txt)$`)
	hgRequirementName  = hgRx(`^\s*([A-Za-z0-9][A-Za-z0-9_.\-]*)`)
	hgGoModDep         = hgRx(`^\s*(?:require\s+)?([a-z0-9.\-]+\.[a-z]+/\S+)\s+v\d`)
	hgGemfileDep       = hgRx(`^\s*gem\s+['"]([^'"]+)`)
)

// hgCommentBody is COMMENT.match(t).group(2): the text after the comment
// marker, and whether t is a comment line at all.
func hgCommentBody(t string) (string, bool) {
	m := hgCommentRx.FindStringSubmatch(t)
	if m == nil {
		return "", false
	}
	body := m[2]
	switch {
	case m[1] == "//" && strings.HasPrefix(body, "/"):
		return "", false
	case m[1] == "#" && body != "" && strings.IndexByte("!:[", body[0]) >= 0:
		return "", false
	}
	return body, true
}

// hgCleanup is checks._cleanup: debug output, empty catch blocks, stubs,
// commented-out code and formatting-only changes in a non-test path.
func hgCleanup(path string, added []stopLine, ch hgChange) []string {
	var out []string
	for _, rule := range hgDebugRules {
		if !rule.ext.MatchString(path) {
			continue
		}
		if rule.console && hgJSExt.MatchString(path) && hgScripty.MatchString(path) {
			continue
		}
		for _, l := range added {
			if rule.rx.MatchString(l.text) && !hgCommentLead(l.text) {
				out = append(out, fmt.Sprintf("%s:%d: debug output left in: %s", path, l.no, stopTrim(l.text, 60)))
			}
		}
	}
	var prev *stopLine
	for i := range added {
		l := added[i]
		if hgEmptyCatch1.MatchString(l.text) && !hgExpectedError(l.text) {
			out = append(out, fmt.Sprintf("%s:%d: empty catch/except swallows the error", path, l.no))
		} else if prev != nil && prev.no == l.no-1 && hgCatchOpen.MatchString(prev.text) && !hgExpectedError(prev.text) && hgCatchBodyEmpty.MatchString(l.text) {
			out = append(out, fmt.Sprintf("%s:%d: empty catch/except swallows the error", path, prev.no))
		}
		if hgPlaceholder.MatchString(l.text) {
			out = append(out, fmt.Sprintf("%s:%d: placeholder/stub: %s", path, l.no, stopTrim(l.text, 60)))
		}
		prev = &added[i]
	}
	var run []stopLine
	for _, l := range append(append([]stopLine(nil), added...), stopLine{-9, ""}) {
		body, isComment := hgCommentBody(l.text)
		codeish := isComment && hgCodeish.MatchString(body)
		if codeish && (len(run) == 0 || run[len(run)-1].no == l.no-1) {
			run = append(run, l)
			continue
		}
		if len(run) >= 3 {
			out = append(out, fmt.Sprintf("%s:%d-%d: commented-out code (%d lines)", path, run[0].no, run[len(run)-1].no, len(run)))
		}
		run = nil
		if codeish {
			run = []stopLine{l}
		}
	}
	if ch.wsOnly {
		out = append(out, path+": whitespace/formatting-only change (unrelated churn?)")
	}
	return out
}

// hgExpectedError reports a Python except line that names the error it expects;
// skipping that one is a choice, unlike a bare except or except Exception.
func hgExpectedError(line string) bool {
	return hgNamedExcept.MatchString(line) && !hgAnyExcept.MatchString(line)
}

// hgCommentLead is t.lstrip().startswith(("//", "#", "*")).
func hgCommentLead(t string) bool {
	t = strings.TrimLeftFunc(t, unicode.IsSpace)
	return strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "*")
}

// hgTomlDepLines is checks._toml_dep_lines: the 1-based lines of a TOML file
// that sit in a dependency array or table.
func hgTomlDepLines(text string, pyproject bool) map[int]bool {
	out := map[int]bool{}
	section, inArr := "", false
	for i, ln := range strings.Split(text, "\n") {
		no := i + 1
		st := strings.TrimSpace(ln)
		if m := hgTomlSection.FindStringSubmatch(st); m != nil {
			section, inArr = strings.TrimSpace(m[1]), false
			continue
		}
		if hgTomlDepArray.MatchString(st) || (pyproject && hgTomlAnyArray.MatchString(st) && strings.Contains(section, "dependencies")) {
			inArr = !strings.Contains(strings.SplitN(st, "[", 2)[1], "]")
			out[no] = true
			continue
		}
		if inArr {
			out[no] = true
			if strings.Contains(st, "]") {
				inArr = false
			}
			continue
		}
		if strings.Contains(section, "dependencies") || strings.HasSuffix(section, "dev-dependencies") || section == "dependency-groups" {
			out[no] = true
		}
	}
	return out
}

// hgNewDeps is checks._new_deps: the packages a requirements file, go.mod or
// Gemfile gained.
func hgNewDeps(path string, ch hgChange) []string {
	base := filepath.Base(path)
	var names []string
	switch {
	case hgRequirementsFile.MatchString(base):
		for _, l := range ch.added {
			trimmed := strings.TrimSpace(l.text)
			if m := hgRequirementName.FindStringSubmatch(l.text); m != nil && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "-") {
				names = append(names, m[1])
			}
		}
	case base == "go.mod":
		for _, l := range ch.added {
			if m := hgGoModDep.FindStringSubmatch(l.text); m != nil {
				names = append(names, m[1])
			}
		}
	case base == "Gemfile":
		for _, l := range ch.added {
			if m := hgGemfileDep.FindStringSubmatch(l.text); m != nil {
				names = append(names, m[1])
			}
		}
	}
	return names
}

// hgJSONObjectKeys returns the keys of a JSON object in document order, as
// Python's dict keeps them; nil when raw is not an object.
func hgJSONObjectKeys(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	var keys []string
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		key, isKey := tok.(string)
		if err != nil || !isKey {
			return keys
		}
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			return keys
		}
	}
	return keys
}

// hgPackageJSONDeps is the package.json branch of checks.complexity: names
// added to a dependency section since before_text. Any parse or read failure
// reports nothing, as the Python does.
func hgPackageJSONDeps(proj, path string, ch hgChange) []string {
	beforeText := ch.beforeText
	if beforeText == "" {
		beforeText = "{}"
	}
	var before, after map[string]json.RawMessage
	if json.Unmarshal([]byte(beforeText), &before) != nil || before == nil {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(proj, filepath.FromSlash(path)))
	if err != nil || json.Unmarshal(raw, &after) != nil || after == nil {
		return nil
	}
	var deps []string
	for _, sec := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"} {
		had := map[string]bool{}
		for _, k := range hgJSONObjectKeys(before[sec]) {
			had[k] = true
		}
		for _, k := range hgJSONObjectKeys(after[sec]) {
			if !had[k] {
				deps = append(deps, k)
			}
		}
	}
	return deps
}

// hgPathChange is one entry of the changes dict that analyze passes to
// complexity, in the order the paths were touched.
type hgPathChange struct {
	path string
	ch   hgChange
}

// hgComplexity is checks.complexity.
func hgComplexity(changes []hgPathChange, justify string, maxNewFiles int, proj string) []string {
	var items, deps, envs, abstractions, newSrc []string
	for _, pc := range changes {
		path, ch := pc.path, pc.ch
		if ch.deleted {
			continue
		}
		base := filepath.Base(path)
		isTest := hgTestPath.MatchString(path)
		switch base {
		case "package.json":
			deps = append(deps, hgPackageJSONDeps(proj, path, ch)...)
		case "pyproject.toml", "Cargo.toml":
			text := ""
			if raw, err := os.ReadFile(filepath.Join(proj, filepath.FromSlash(path))); err == nil {
				text = string(raw)
			}
			lines := hgTomlDepLines(text, base == "pyproject.toml")
			for _, l := range ch.added {
				if !lines[l.no] {
					continue
				}
				if m := hgTomlDepName.FindStringSubmatch(l.text); m != nil && m[1] != "dependencies" && m[1] != "requires" && m[1] != "optional-dependencies" {
					deps = append(deps, m[1])
				}
			}
		default:
			deps = append(deps, hgNewDeps(path, ch)...)
		}
		if isTest || !hgCodeExt.MatchString(path) {
			continue
		}
		removed := strings.Join(ch.removed, "\n") + "\n" + ch.beforeText
		for _, l := range ch.added {
			for _, m := range hgEnvRx.FindAllStringSubmatch(l.text, -1) {
				name := hgFirstGroup(m)
				if !hgSystemEnv.MatchString(name) && !strings.Contains(removed, name) && !hgIn(envs, name) {
					envs = append(envs, name)
				}
			}
			if m := hgAbstract.FindStringSubmatch(l.text); m != nil {
				name := hgFirstGroup(m)
				if !hgAbstractOK.MatchString(name) && !strings.Contains(removed, name) {
					abstractions = append(abstractions, fmt.Sprintf("%s (%s)", name, path))
				}
			}
		}
		if ch.isNew {
			newSrc = append(newSrc, path)
		}
	}
	var keptDeps, keptEnvs, keptAbstractions []string
	for _, d := range deps {
		if !hgIn(keptDeps, d) && !strings.Contains(justify, d) {
			keptDeps = append(keptDeps, d)
		}
	}
	for _, e := range envs {
		if !strings.Contains(justify, e) {
			keptEnvs = append(keptEnvs, e)
		}
	}
	for _, a := range abstractions {
		if !strings.Contains(justify, strings.SplitN(a, " ", 2)[0]) {
			keptAbstractions = append(keptAbstractions, a)
		}
	}
	if len(keptDeps) > 0 {
		items = append(items, "new dependencies: "+strings.Join(keptDeps, ", "))
	}
	if len(keptAbstractions) > 0 {
		items = append(items, "new abstraction layers: "+strings.Join(hgHead(keptAbstractions, 6), ", "))
	}
	if len(keptEnvs) > 0 {
		items = append(items, "new environment/config knobs: "+strings.Join(hgHead(keptEnvs, 8), ", "))
	}
	var unjustified []string
	for _, p := range newSrc {
		if !hgMentioned(p, justify) {
			unjustified = append(unjustified, p)
		}
	}
	if len(unjustified) > maxNewFiles {
		items = append(items, fmt.Sprintf("%d new source files: %s", len(unjustified), strings.Join(hgHead(unjustified, 6), ", ")))
	}
	return items
}

// hgFirstGroup is next(g for g in m.groups() if g).
func hgFirstGroup(m []string) string {
	for _, g := range m[1:] {
		if g != "" {
			return g
		}
	}
	return ""
}

func hgHead(items []string, n int) []string {
	if len(items) > n {
		return items[:n]
	}
	return items
}

// stopTaskJustify is `json.dumps(task)` of checks.analyze: the active task's
// columns and decoded criteria and scope as text that justify is searched in.
// It is empty without a task. Go has no `state` column here, and non-ASCII is
// written as is where Python escapes it.
func stopTaskJustify(task *lifecycle.Task) string {
	if task == nil {
		return ""
	}
	criteria, _ := json.Marshal(task.Criteria)
	scope, _ := json.Marshal(task.Scope)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(map[string]any{
		"id": task.ID, "title": task.Title, "status": task.Status, "active": task.Active, "implicit": task.Implicit,
		"criteria_json": string(criteria), "criteria_digest": task.CriteriaDigest, "scope_json": string(scope),
		"depth": task.Depth, "created_at": task.CreatedAt, "closed_at": task.ClosedAt, "closed_state": task.ClosedState,
		"criteria": task.Criteria, "scope": task.Scope,
	}) != nil {
		return ""
	}
	return strings.TrimRight(buf.String(), "\n")
}
