package audit

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode/utf8"
)

type Go struct {
	Modules           []string `json:"go_modules"`
	Workspaces        []string `json:"go_workspaces"`
	Sources           []string `json:"go_sources"`
	NestedModules     []string `json:"nested_modules"`
	StandaloneModules []string `json:"standalone_modules"`
}

type React struct {
	JSXTSX    []string `json:"jsx_tsx"`
	Confirmed []string `json:"confirmed"`
}

type Stacks struct {
	Python     []string `json:"python"`
	JavaScript []string `json:"javascript"`
	TypeScript []string `json:"typescript"`
	Node       []string `json:"node"`
	React      React    `json:"react"`
	Tauri      []string `json:"tauri"`
	Rust       []string `json:"rust"`
	SQL        []string `json:"sql"`
	Workflows  []string `json:"workflows"`
}

type Flags struct {
	Vendor      []string `json:"vendor"`
	Fixtures    []string `json:"fixtures"`
	Hidden      []string `json:"hidden"`
	Nonportable []string `json:"nonportable"`
}

type Scope struct {
	Total        int      `json:"total"`
	Classified   int      `json:"classified"`
	Unclassified []string `json:"unclassified"`
	Go           Go       `json:"go"`
	Stacks       Stacks   `json:"stacks"`
	Flags        Flags    `json:"flags"`
}

func Classify(paths []string) (Scope, error) {
	if len(paths) == 0 {
		return Scope{}, errors.New("audit: no paths to classify")
	}
	s := Scope{Total: len(paths)}
	lists := s.lists()
	for _, l := range lists {
		*l = make([]string, 0)
	}
	seen := make(map[string]struct{}, len(paths))
	for i, p := range paths {
		if err := validate(p); err != nil {
			return Scope{}, fmt.Errorf("audit: path %d %q: %w", i, p, err)
		}
		if _, dup := seen[p]; dup {
			return Scope{}, fmt.Errorf("audit: path %d %q: duplicate", i, p)
		}
		seen[p] = struct{}{}
		if s.place(p) {
			s.Classified++
		} else {
			s.Unclassified = append(s.Unclassified, p)
		}
		s.flag(p)
	}
	s.splitModules()
	for _, l := range lists {
		sort.Strings(*l)
	}
	return s, nil
}

func (s *Scope) lists() []*[]string {
	return []*[]string{
		&s.Unclassified,
		&s.Go.Modules, &s.Go.Workspaces, &s.Go.Sources, &s.Go.NestedModules, &s.Go.StandaloneModules,
		&s.Stacks.Python, &s.Stacks.JavaScript, &s.Stacks.TypeScript, &s.Stacks.Node,
		&s.Stacks.React.JSXTSX, &s.Stacks.React.Confirmed,
		&s.Stacks.Tauri, &s.Stacks.Rust, &s.Stacks.SQL, &s.Stacks.Workflows,
		&s.Flags.Vendor, &s.Flags.Fixtures, &s.Flags.Hidden, &s.Flags.Nonportable,
	}
}

func (s *Scope) splitModules() {
	dirs := make(map[string]struct{}, len(s.Go.Modules))
	for _, m := range s.Go.Modules {
		dirs[path.Dir(m)] = struct{}{}
	}
	for _, m := range s.Go.Modules {
		dir := path.Dir(m)
		if dir == "." {
			continue
		}
		if hasModuleAncestor(dirs, dir) {
			s.Go.NestedModules = append(s.Go.NestedModules, m)
		} else {
			s.Go.StandaloneModules = append(s.Go.StandaloneModules, m)
		}
	}
}

func hasModuleAncestor(dirs map[string]struct{}, dir string) bool {
	for dir != "." {
		dir = path.Dir(dir)
		if _, ok := dirs[dir]; ok {
			return true
		}
	}
	return false
}

func validate(p string) error {
	switch {
	case p == "":
		return errors.New("empty path")
	case !utf8.ValidString(p):
		return errors.New("not valid UTF-8")
	case strings.IndexByte(p, 0) >= 0:
		return errors.New("NUL byte")
	case strings.HasPrefix(p, "/"):
		return errors.New("absolute path")
	}
	if p == "." || p == ".." || strings.HasPrefix(p, "../") {
		return errors.New("root or escaping path")
	}
	if path.Clean(p) != p {
		return errors.New("unclean path")
	}
	return nil
}

func (s *Scope) place(p string) bool {
	hit := false
	add := func(dst *[]string) {
		*dst = append(*dst, p)
		hit = true
	}
	base := path.Base(p)
	lower := strings.ToLower(base)
	ext := strings.ToLower(path.Ext(base))

	switch {
	case base == "go.mod":
		add(&s.Go.Modules)
	case base == "go.work":
		add(&s.Go.Workspaces)
	case ext == ".go":
		add(&s.Go.Sources)
	}

	switch {
	case ext == ".py", ext == ".pyi",
		lower == "pyproject.toml", lower == "setup.py", lower == "setup.cfg", lower == "pipfile",
		strings.HasPrefix(lower, "requirements") && ext == ".txt":
		add(&s.Stacks.Python)
	}

	switch ext {
	case ".js", ".mjs", ".cjs", ".jsx":
		add(&s.Stacks.JavaScript)
	case ".ts", ".mts", ".cts", ".tsx":
		add(&s.Stacks.TypeScript)
	}
	if strings.HasPrefix(lower, "tsconfig") && ext == ".json" {
		add(&s.Stacks.TypeScript)
	}
	if ext == ".jsx" || ext == ".tsx" {
		add(&s.Stacks.React.JSXTSX)
	}

	switch lower {
	case "package.json", "package-lock.json", "pnpm-lock.yaml", "pnpm-workspace.yaml", "yarn.lock", ".npmrc", ".nvmrc":
		add(&s.Stacks.Node)
	case "cargo.toml", "cargo.lock", "rust-toolchain", "rust-toolchain.toml":
		add(&s.Stacks.Rust)
	}
	if ext == ".rs" {
		add(&s.Stacks.Rust)
	}

	if tauriConfig(lower) ||
		((ext == ".json" || ext == ".json5" || ext == ".toml") && strings.Contains("/"+path.Dir(p)+"/", "/src-tauri/") && path.Base(path.Dir(p)) == "capabilities") {
		add(&s.Stacks.Tauri)
	}

	if ext == ".sql" || strings.HasPrefix(lower, "drizzle.config.") {
		add(&s.Stacks.SQL)
	}

	if (ext == ".yml" || ext == ".yaml") && path.Base(path.Dir(p)) == "workflows" && path.Base(path.Dir(path.Dir(p))) == ".github" {
		add(&s.Stacks.Workflows)
	}
	return hit
}

func tauriConfig(lower string) bool {
	switch lower {
	case "tauri.conf.json", "tauri.conf.json5", "tauri.toml":
		return true
	}
	if !strings.HasPrefix(lower, "tauri.") {
		return false
	}
	return strings.HasSuffix(lower, ".conf.json") || strings.HasSuffix(lower, ".conf.json5") || strings.HasSuffix(lower, ".toml")
}

func nonportable(p string) bool {
	for _, r := range p {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`\:<>"|?*`, r) {
			return true
		}
	}
	for _, seg := range strings.Split(p, "/") {
		if strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") || reservedDevice(seg) {
			return true
		}
	}
	return false
}

func reservedDevice(seg string) bool {
	stem := strings.ToUpper(seg)
	if i := strings.IndexByte(stem, '.'); i >= 0 {
		stem = stem[:i]
	}
	switch stem {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	return len(stem) == 4 && (stem[:3] == "COM" || stem[:3] == "LPT") && stem[3] >= '1' && stem[3] <= '9'
}

func (s *Scope) flag(p string) {
	if nonportable(p) {
		s.Flags.Nonportable = append(s.Flags.Nonportable, p)
	}
	segs := strings.Split(p, "/")
	var vendor, fixture, hidden bool
	for _, seg := range segs {
		switch seg {
		case "vendor", "node_modules":
			vendor = true
		case "fixtures", "fixture", "testdata", "__fixtures__":
			fixture = true
		}
		if strings.HasPrefix(seg, ".") {
			hidden = true
		}
	}
	if vendor {
		s.Flags.Vendor = append(s.Flags.Vendor, p)
	}
	if fixture {
		s.Flags.Fixtures = append(s.Flags.Fixtures, p)
	}
	if hidden {
		s.Flags.Hidden = append(s.Flags.Hidden, p)
	}
}
