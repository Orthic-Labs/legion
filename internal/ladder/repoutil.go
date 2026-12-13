package ladder

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/Orthic-Labs/legion/internal/state"
)

// Ported from core/lib/repo.py: glob matching, the ignore list and command
// detection.

// DefaultIgnore are the paths verification ignores unless verify.ignore says otherwise.
var DefaultIgnore = []string{
	"*.md", "*.rst", "docs/**", "LICENSE*", "CHANGELOG*", ".coverage", ".coverage.*", "*.log",
	"node_modules/**", "dist/**", "build/**", "target/**", "coverage/**", "**/__pycache__/**", "*.pyc",
}

var globCache sync.Map

func globRegexp(pat string) *regexp.Regexp {
	if cached, ok := globCache.Load(pat); ok {
		rx, _ := cached.(*regexp.Regexp)
		return rx
	}
	var out strings.Builder
	for i := 0; i < len(pat); {
		c := pat[i]
		switch {
		case strings.HasPrefix(pat[i:], "**/"):
			out.WriteString("(?:.*/)?")
			i += 3
		case strings.HasPrefix(pat[i:], "/**") && i+3 == len(pat):
			out.WriteString("(?:/.*)?")
			i += 3
		case strings.HasPrefix(pat[i:], "**"):
			out.WriteString(".*")
			i += 2
		case c == '*':
			out.WriteString("[^/]*")
			i++
		case c == '?':
			out.WriteString("[^/]")
			i++
		case c == '[' && i+2 <= len(pat) && strings.Contains(pat[i+2:], "]"):
			j := i + 2 + strings.Index(pat[i+2:], "]")
			out.WriteString(pat[i : j+1])
			i = j + 1
		default:
			_, size := utf8.DecodeRuneInString(pat[i:])
			out.WriteString(regexp.QuoteMeta(pat[i : i+size]))
			i += size
		}
	}
	rx, err := regexp.Compile("(?s)^" + out.String() + "$")
	if err != nil {
		rx = nil
	}
	globCache.Store(pat, rx)
	return rx
}

// GlobMatch matches a slash path against a repo glob: ** crosses directories,
// * and ? do not, and a pattern without a slash also matches the base name.
func GlobMatch(path, pat string) bool {
	p, pat := Slash(path), Slash(pat)
	rx := globRegexp(pat)
	if rx == nil {
		return false
	}
	if rx.MatchString(p) {
		return true
	}
	if !strings.Contains(pat, "/") {
		return rx.MatchString(baseName(p))
	}
	return false
}

// Ignored reports whether path matches any pattern.
func Ignored(path string, patterns []string) bool {
	for _, pat := range patterns {
		if GlobMatch(path, pat) {
			return true
		}
	}
	return false
}

// IgnoreList is the verify.ignore list, or DefaultIgnore when unset.
func IgnoreList(cfg map[string]any) []string {
	if list, ok := state.AsStrings(G(cfg, "verify.ignore", nil)); ok {
		return list
	}
	return append([]string(nil), DefaultIgnore...)
}

func normalizeCommand(c any, index int) (Entry, bool) {
	switch t := c.(type) {
	case string:
		return Entry{Name: "cmd" + itoa(index+1), Cmd: t, Rung: 2, Compiles: true}, true
	case map[string]any:
		cmd, ok := t["cmd"].(string)
		if !ok || strings.TrimSpace(cmd) == "" {
			return Entry{}, false
		}
		rung := 2
		if _, isBool := t["rung"].(bool); !isBool {
			if n, isInt := state.AsInt(t["rung"]); isInt && n >= 0 && n <= 3 {
				rung = int(n)
			}
		}
		compiles := true
		if b, isBool := t["compiles"].(bool); isBool {
			compiles = b
		}
		name, _ := t["name"].(string)
		if name == "" {
			name = "cmd" + itoa(index+1)
		}
		return Entry{Name: name, Cmd: cmd, Rung: rung, Compiles: compiles}, true
	}
	return Entry{}, false
}

func itoa(n int) string { return strconv.Itoa(n) }

// ConfiguredCommands are the usable verify.commands entries.
func ConfiguredCommands(cfg map[string]any) []Entry {
	list, _ := G(cfg, "verify.commands", nil).([]any)
	var out []Entry
	for i, c := range list {
		if e, ok := normalizeCommand(c, i); ok {
			out = append(out, e)
		}
	}
	return out
}

func pkgRunner(proj string) string {
	exists := func(name string) bool { _, err := os.Stat(filepath.Join(proj, name)); return err == nil }
	switch {
	case exists("pnpm-lock.yaml"):
		return "pnpm -s"
	case exists("yarn.lock"):
		return "yarn -s"
	case exists("bun.lockb") || exists("bun.lock"):
		return "bun run"
	}
	return "npm run -s"
}

// makefileTargets lists targets declared at line start, skipping ":=".
func makefileTargets(path string) map[string]bool {
	out := map[string]bool{}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(strings.ToValidUTF8(string(raw), "�"), "\n") {
		if m := makeTarget.FindStringSubmatchIndex(line); m != nil {
			end := m[1]
			if end < len(line) && line[end] == '=' {
				continue
			}
			out[line[m[2]:m[3]]] = true
		}
	}
	return out
}

var makeTarget = regexp.MustCompile(`^([A-Za-z0-9_.-]+)\s*:`)

func firstOf(targets map[string]bool, names ...string) string {
	for _, n := range names {
		if targets[n] {
			return n
		}
	}
	return ""
}

// DetectEntries returns the commands verification runs: the configured ones,
// or (with verify.autodetect) the ones the repository layout suggests.
func DetectEntries(proj string, cfg map[string]any) (string, []Entry) {
	if conf := ConfiguredCommands(cfg); len(conf) > 0 {
		return "configured", conf
	}
	if auto, _ := G(cfg, "verify.autodetect", false).(bool); !auto {
		return "managed (autodetect off; set verify.commands)", nil
	}
	join := func(p ...string) string { return filepath.Join(append([]string{proj}, p...)...) }
	exists := func(p ...string) bool { _, err := os.Stat(join(p...)); return err == nil }
	isDir := func(p ...string) bool { info, err := os.Stat(join(p...)); return err == nil && info.IsDir() }
	var cmds []Entry
	var labels []string
	add := func(name, cmd string, rung int) {
		cmds = append(cmds, Entry{Name: name, Cmd: cmd, Rung: rung, Compiles: true})
	}

	mk := map[string]bool{}
	if exists("Makefile") {
		mk = makefileTargets(join("Makefile"))
	}
	if t := firstOf(mk, "verify", "check", "ci"); t != "" {
		return "make", []Entry{{Name: t, Cmd: "make -s " + t, Rung: 3, Compiles: true}}
	}

	if exists("package.json") {
		scripts := map[string]any{}
		if raw, err := os.ReadFile(join("package.json")); err == nil {
			if obj, ok := jsonObject(string(raw)); ok {
				if s, ok := obj["scripts"].(map[string]any); ok {
					scripts = s
				}
			}
		}
		run := pkgRunner(proj)
		labels = append(labels, "node("+strings.Fields(run)[0]+")")
		for _, name := range []string{"typecheck", "type-check", "tsc", "check-types"} {
			if _, ok := scripts[name]; ok {
				add("typecheck", run+" "+name, 1)
				break
			}
		}
		if _, ok := scripts["lint"]; ok {
			add("lint", run+" lint", 0)
		}
		if test, _ := scripts["test"].(string); test != "" && !strings.Contains(test, "no test specified") {
			add("test", run+" test", 2)
		}
		if _, ok := scripts["build"]; ok && len(cmds) == 0 {
			add("build", run+" build", 3)
		}
	}

	if exists("pyproject.toml") || exists("setup.cfg") || exists("pytest.ini") || exists("tox.ini") || exists("setup.py") {
		labels = append(labels, "python")
		pyproject := ""
		if raw, err := os.ReadFile(join("pyproject.toml")); err == nil {
			pyproject = string(raw)
		}
		if strings.Contains(pyproject, "[tool.ruff") || exists("ruff.toml") || exists(".ruff.toml") {
			add("lint", "ruff check .", 0)
		}
		if strings.Contains(pyproject, "[tool.mypy") || exists("mypy.ini") {
			add("typecheck", "mypy .", 1)
		} else if strings.Contains(pyproject, "[tool.pyright") || exists("pyrightconfig.json") {
			add("typecheck", "pyright", 1)
		}
		if strings.Contains(pyproject, "pytest") || exists("pytest.ini") || isDir("tests") || isDir("test") {
			add("test", "python -m pytest -q", 2)
		}
	}

	if exists("Cargo.toml") {
		labels = append(labels, "rust")
		add("check", "cargo check -q --all-targets", 1)
		add("test", "cargo test -q", 2)
	}
	if exists("go.mod") {
		labels = append(labels, "go")
		add("vet", "go vet ./...", 1)
		add("test", "go test ./...", 2)
	}
	if exists("Gemfile") {
		labels = append(labels, "ruby")
		if isDir("spec") {
			add("test", "bundle exec rspec", 2)
		}
	}
	if len(cmds) == 0 && (mk["test"] || mk["lint"]) {
		labels = append(labels, "make")
		for _, t := range []struct {
			name string
			rung int
		}{{"lint", 0}, {"test", 2}} {
			if mk[t.name] {
				add(t.name, "make -s "+t.name, t.rung)
			}
		}
	}
	label := strings.Join(labels, "+")
	if label == "" {
		label = "unknown"
	}
	return label, cmds
}

// CriteriaEntries are the acceptance criteria that carry a command, as R2
// entries named by the criterion id.
func CriteriaEntries(criteria []map[string]any) []Entry {
	var out []Entry
	for _, c := range criteria {
		if cmd, _ := c["cmd"].(string); cmd != "" {
			id, _ := c["id"].(string)
			out = append(out, Entry{Name: id, Cmd: cmd, Rung: 2, Compiles: true, Criterion: true})
		}
	}
	return out
}
