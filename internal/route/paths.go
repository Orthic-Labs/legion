package route

import (
	"regexp"
	"sort"
	"strings"
)

// Config is the part of the repository configuration the router reads:
// depth.critical_paths and verify.ignore. A nil slice means the key is not a list.
type Config struct {
	CriticalPaths []string
	VerifyIgnore  []string
}

// defaultCritical is classify.DEFAULT_CRITICAL.
var defaultCritical = []string{
	"**/migrations/**", "**/auth/**", "**/signing/**", "**/entitlements/**", "**/*.entitlements",
	"**/payments/**", "**/billing/**",
}

var (
	packageRoots  = []string{"packages", "crates", "apps", "libs", "engine", "services", "modules", "plugins"}
	codeDirs      = []string{"src", "lib", "libs", "tests", "test", "core", "app", "apps", "packages", "crates", "engine", "cmd", "internal", "pkg", "scripts", "bin", ".github"}
	pathCleanTrim = "`'\"()[]{}<>,;:"
	globCache     = map[string]*regexp.Regexp{}
)

// slashPath is classify._slash.
func slashPath(path string) string {
	return strings.ReplaceAll(path, `\`, "/")
}

// globRegex is classify._glob_regex: "**/", "/**" at the end, "**", "*" and "?"
// only, every other character literal. It returns nil when the result does not compile.
func globRegex(pattern string) *regexp.Regexp {
	if rx, ok := globCache[pattern]; ok {
		return rx
	}
	pat := []rune(slashPath(pattern))
	var b strings.Builder
	for i := 0; i < len(pat); {
		c := pat[i]
		switch {
		case c == '*' && i+3 <= len(pat) && string(pat[i:i+3]) == "**/":
			b.WriteString("(?:.*/)?")
			i += 3
			continue
		case c == '*' && i+2 <= len(pat) && string(pat[i:i+2]) == "**":
			b.WriteString(".*")
			i += 2
			continue
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
		i++
	}
	text := b.String()
	if strings.HasSuffix(text, "/.*") {
		text = text[:len(text)-3] + "(?:/.*)?"
	}
	rx, err := regexp.Compile("(?i)^" + text + `\z`)
	if err != nil {
		rx = nil
	}
	globCache[pattern] = rx
	return rx
}

// cleanPath is classify._clean_path: slashes, surrounding punctuation, a drive
// letter, leading "./" and leading "/" removed.
func cleanPath(path string) string {
	p := strings.Trim(strings.TrimSpace(slashPath(path)), pathCleanTrim)
	if len(p) >= 3 && isASCIILetter(p[0]) && p[1] == ':' && p[2] == '/' {
		p = p[2:]
	}
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	return strings.TrimLeft(p, "/")
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isCriticalPath reports whether a path matches a critical-path glob (classify._is_critical_path).
func isCriticalPath(path string, cfg Config) bool {
	p := cleanPath(path)
	if p == "" {
		return false
	}
	for _, glob := range criticalGlobs(cfg) {
		if rx := globRegex(glob); rx != nil && rx.MatchString(p) {
			return true
		}
	}
	return false
}

func criticalGlobs(cfg Config) []string {
	if cfg.CriticalPaths != nil {
		return cfg.CriticalPaths
	}
	return defaultCritical
}

func isCodePath(path string) bool {
	return codeExt.MatchString(slashPath(path))
}

// isDocPath is classify._is_doc: a documentation name, or a verify.ignore glob.
func isDocPath(path string, cfg Config) bool {
	p := slashPath(path)
	if docPath.MatchString(p) {
		return true
	}
	if cfg.VerifyIgnore == nil {
		return false
	}
	for _, pat := range cfg.VerifyIgnore {
		if !strings.Contains(pat, "/") {
			pat = "**/" + pat
		}
		if rx := globRegex(pat); rx != nil && rx.MatchString(cleanPath(p)) {
			return true
		}
	}
	return false
}

// packageOf is classify._package_of.
func packageOf(path string) string {
	parts := strings.Split(cleanPath(path), "/")
	if len(parts) == 1 {
		return "."
	}
	if contains(packageRoots, parts[0]) && len(parts) > 2 {
		if parts[0] == "engine" && (parts[1] == "crates" || parts[1] == "bins") && len(parts) > 3 {
			return strings.Join(parts[:3], "/")
		}
		return strings.Join(parts[:2], "/")
	}
	return parts[0]
}

// DepthAtEdit is classify.depth_at_edit: the risk of one edited path.
func DepthAtEdit(path string, cfg Config) string {
	if isCriticalPath(path, cfg) {
		return "L3"
	}
	if isDocPath(path, cfg) || !isCodePath(path) {
		return "L0"
	}
	return "L1"
}

// depthNumbers is classify._depth_numbers over the shipped rules.
func depthNumbers(r Rules) map[string]int {
	depth := map[string]int{"l0_max_files": 1, "l0_max_changed_lines": 19, "l2_min_packages": 2, "l3_min_packages": 3}
	for key := range depth {
		if v, ok := r.Depth[key]; ok {
			depth[key] = v
		}
	}
	return depth
}

// DepthFromDiff is classify.depth_from_diff: the risk of a change set.
func DepthFromDiff(paths []string, changedLines int, packages []string, newDependency, publicAPI bool, cfg Config) string {
	rules, err := DefaultRules()
	if err != nil {
		rules = Rules{}
	}
	numbers := depthNumbers(rules)
	var names []string
	for _, p := range paths {
		if p != "" {
			names = append(names, cleanPath(p))
		}
	}
	if len(names) == 0 {
		return "L0"
	}
	for _, p := range names {
		if isCriticalPath(p, cfg) {
			return "L3"
		}
	}
	distinct := map[string]bool{}
	for _, p := range packages {
		distinct[p] = true
	}
	count := len(distinct)
	if count >= numbers["l3_min_packages"] {
		return "L3"
	}
	if count >= numbers["l2_min_packages"] || newDependency || publicAPI {
		return "L2"
	}
	allDocOrNonCode := true
	for _, p := range names {
		if !(isDocPath(p, cfg) || !isCodePath(p)) {
			allDocOrNonCode = false
			break
		}
	}
	if len(names) <= numbers["l0_max_files"] && changedLines <= numbers["l0_max_changed_lines"] && allDocOrNonCode {
		return "L0"
	}
	return "L1"
}

// Signals is classify.depth_signals: the packages, manifest and public-API facts of a path list.
type Signals struct {
	Packages      []string
	NewDependency bool
	PublicAPI     bool
}

// DepthSignals is classify.depth_signals.
func DepthSignals(paths []string) Signals {
	var names []string
	for _, p := range paths {
		if p != "" {
			names = append(names, cleanPath(p))
		}
	}
	distinct := map[string]bool{}
	var sig Signals
	for _, p := range names {
		if !docPath.MatchString(p) {
			distinct[packageOf(p)] = true
		}
		if manifestRE.MatchString(p) {
			sig.NewDependency = true
		}
		if publicAPI.MatchString(p) {
			sig.PublicAPI = true
		}
	}
	for pkg := range distinct {
		sig.Packages = append(sig.Packages, pkg)
	}
	sort.Strings(sig.Packages)
	return sig
}
