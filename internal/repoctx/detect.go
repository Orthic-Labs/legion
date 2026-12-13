package repoctx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Command is one verification command (repo.normalize_command output).
type Command struct {
	Name     string
	Cmd      string
	Rung     int
	Compiles bool
}

// VerifyConfig is the part of the repository configuration that command
// detection reads: verify.commands and verify.autodetect. Commands holds the
// raw JSON values of verify.commands; nil means the key is not a list.
type VerifyConfig struct {
	Commands   []any
	Autodetect bool
}

// NormalizeCommand is repo.normalize_command. A string becomes a command named
// cmd<index+1>; an object needs a non-empty "cmd" string. Other values give ok false.
func NormalizeCommand(raw any, index int) (Command, bool) {
	defaultName := "cmd" + itoa(index+1)
	switch c := raw.(type) {
	case string:
		return Command{Name: defaultName, Cmd: c, Rung: 2, Compiles: true}, true
	case map[string]any:
		cmd, ok := c["cmd"].(string)
		if !ok || strings.TrimSpace(cmd) == "" {
			return Command{}, false
		}
		rung := 2
		if v, ok := c["rung"].(float64); ok && v == float64(int(v)) && v >= 0 && v <= 3 {
			rung = int(v)
		}
		compiles := true
		if v, ok := c["compiles"].(bool); ok {
			compiles = v
		}
		name := defaultName
		if n, ok := c["name"].(string); ok && n != "" {
			name = n
		}
		return Command{Name: name, Cmd: cmd, Rung: rung, Compiles: compiles}, true
	}
	return Command{}, false
}

// ConfiguredCommands normalizes verify.commands (repo.configured_commands).
func ConfiguredCommands(raw []any) []Command {
	var out []Command
	for i, c := range raw {
		if cmd, ok := NormalizeCommand(c, i); ok {
			out = append(out, cmd)
		}
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf []byte
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	if neg {
		return "-" + string(buf)
	}
	return string(buf)
}

func pkgRunner(proj string) string {
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(proj, name))
		return err == nil
	}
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

var makeTarget = regexp.MustCompile(`^([A-Za-z0-9_.\-]+)[ \t\r\f\v]*:`)

// makefileTargets returns the targets defined at the start of a line in path
// (repo._makefile_targets). A target followed by "=" is a variable, not a rule.
func makefileTargets(path string) map[string]bool {
	out := map[string]bool{}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(NormalizeText(string(data)), "\n") {
		m := makeTarget.FindStringSubmatchIndex(line)
		if m == nil {
			continue
		}
		if m[1] < len(line) && line[m[1]] == '=' {
			continue
		}
		out[line[m[2]:m[3]]] = true
	}
	return out
}

func fileExists(proj string, names ...string) bool {
	_, err := os.Stat(filepath.Join(append([]string{proj}, names...)...))
	return err == nil
}

func isDir(proj string, name string) bool {
	info, err := os.Stat(filepath.Join(proj, name))
	return err == nil && info.IsDir()
}

func readText(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return NormalizeText(string(data))
}

// DetectEntries is repo.detect_entries. It returns the toolchain label and the
// verification commands, from verify.commands when set, else from the project
// files when verify.autodetect is on.
func DetectEntries(proj string, verify VerifyConfig) (string, []Command) {
	if conf := ConfiguredCommands(verify.Commands); len(conf) > 0 {
		return "configured", conf
	}
	if !verify.Autodetect {
		return "managed (autodetect off; set verify.commands)", nil
	}
	var cmds []Command
	var labels []string
	add := func(name, cmd string, rung int) {
		cmds = append(cmds, Command{Name: name, Cmd: cmd, Rung: rung, Compiles: true})
	}

	mk := map[string]bool{}
	if fileExists(proj, "Makefile") {
		mk = makefileTargets(filepath.Join(proj, "Makefile"))
	}
	for _, t := range []string{"verify", "check", "ci"} {
		if mk[t] {
			return "make", []Command{{Name: t, Cmd: "make -s " + t, Rung: 3, Compiles: true}}
		}
	}

	if fileExists(proj, "package.json") {
		scripts := map[string]any{}
		var pkg struct {
			Scripts map[string]any `json:"scripts"`
		}
		if data, err := os.ReadFile(filepath.Join(proj, "package.json")); err == nil && json.Unmarshal(data, &pkg) == nil && pkg.Scripts != nil {
			scripts = pkg.Scripts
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
		if test, ok := scripts["test"].(string); ok && test != "" && !strings.Contains(test, "no test specified") {
			add("test", run+" test", 2)
		}
		if _, ok := scripts["build"]; ok && len(cmds) == 0 {
			add("build", run+" build", 3)
		}
	}

	if fileExists(proj, "pyproject.toml") || fileExists(proj, "setup.cfg") || fileExists(proj, "pytest.ini") ||
		fileExists(proj, "tox.ini") || fileExists(proj, "setup.py") {
		labels = append(labels, "python")
		pyproject := readText(filepath.Join(proj, "pyproject.toml"))
		if strings.Contains(pyproject, "[tool.ruff") || fileExists(proj, "ruff.toml") || fileExists(proj, ".ruff.toml") {
			add("lint", "ruff check .", 0)
		}
		if strings.Contains(pyproject, "[tool.mypy") || fileExists(proj, "mypy.ini") {
			add("typecheck", "mypy .", 1)
		} else if strings.Contains(pyproject, "[tool.pyright") || fileExists(proj, "pyrightconfig.json") {
			add("typecheck", "pyright", 1)
		}
		if strings.Contains(pyproject, "pytest") || fileExists(proj, "pytest.ini") || isDir(proj, "tests") || isDir(proj, "test") {
			add("test", "python -m pytest -q", 2)
		}
	}

	if fileExists(proj, "Cargo.toml") {
		labels = append(labels, "rust")
		add("check", "cargo check -q --all-targets", 1)
		add("test", "cargo test -q", 2)
	}
	if fileExists(proj, "go.mod") {
		labels = append(labels, "go")
		add("vet", "go vet ./...", 1)
		add("test", "go test ./...", 2)
	}
	if fileExists(proj, "Gemfile") {
		labels = append(labels, "ruby")
		if isDir(proj, "spec") {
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
