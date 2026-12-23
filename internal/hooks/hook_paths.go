package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// This file ports the path policy of core/lib/checks.py (path_state, the
// frozen-paths rules, protected globs) and core/lib/lg.py (_glob_match,
// _prefix_match, _is_user_state, _under_git_legion, norm_path real=True).

func hgFoldsCase() bool { return runtime.GOOS == "windows" || runtime.GOOS == "darwin" }

func hgFold(s string) string {
	if hgFoldsCase() {
		return strings.ToLower(s)
	}
	return s
}

var hgFnmatchCache sync.Map

// hgFnmatchRegexp translates a pattern the way Python's fnmatch.translate
// does: * crosses "/", ? is one character, [seq] and [!seq] are sets.
func hgFnmatchRegexp(pat string) *regexp.Regexp {
	if cached, ok := hgFnmatchCache.Load(pat); ok {
		rx, _ := cached.(*regexp.Regexp)
		return rx
	}
	var b strings.Builder
	b.WriteString(`(?s)^`)
	i, n := 0, len(pat)
	for i < n {
		c := pat[i]
		i++
		switch c {
		case '*':
			b.WriteString(`.*`)
		case '?':
			b.WriteString(`.`)
		case '[':
			j := i
			if j < n && pat[j] == '!' {
				j++
			}
			if j < n && pat[j] == ']' {
				j++
			}
			for j < n && pat[j] != ']' {
				j++
			}
			if j >= n {
				b.WriteString(`\[`)
				break
			}
			stuff := pat[i:j]
			i = j + 1
			var set strings.Builder
			set.WriteByte('[')
			if strings.HasPrefix(stuff, "!") {
				set.WriteByte('^')
				stuff = stuff[1:]
			} else if strings.HasPrefix(stuff, "^") {
				set.WriteString(`\^`)
				stuff = stuff[1:]
			}
			for k := 0; k < len(stuff); k++ {
				if stuff[k] == '\\' || stuff[k] == '[' {
					set.WriteByte('\\')
				}
				set.WriteByte(stuff[k])
			}
			set.WriteByte(']')
			b.WriteString(set.String())
		default:
			if c >= 0x80 {
				b.WriteByte(c)
			} else {
				b.WriteString(regexp.QuoteMeta(string(rune(c))))
			}
		}
	}
	b.WriteString(`$`)
	rx, err := regexp.Compile(b.String())
	if err != nil {
		rx = nil
	}
	hgFnmatchCache.Store(pat, rx)
	return rx
}

// hgFnmatchCase is fnmatch.fnmatchcase.
func hgFnmatchCase(name, pat string) bool {
	rx := hgFnmatchRegexp(pat)
	return rx != nil && rx.MatchString(name)
}

// hgGlobMatch is lg._glob_match: a pattern without "/" matches the last
// segment, one with "/" matches the whole path; case-folded on Windows and
// macOS.
func hgGlobMatch(rel, pattern string) bool {
	rel, pattern = hgFold(rel), hgFold(pattern)
	target := rel
	if !strings.Contains(pattern, "/") {
		if i := strings.LastIndexByte(rel, '/'); i >= 0 {
			target = rel[i+1:]
		}
	}
	return hgFnmatchCase(target, pattern)
}

// hgPrefixMatch is lg._prefix_match.
func hgPrefixMatch(rel, prefix string) bool {
	rel, prefix = hgFold(rel), hgFold(prefix)
	return rel == prefix || strings.HasPrefix(rel, prefix+"/")
}

// hgUnder is checks.under.
func hgUnder(path, prefix string) bool {
	prefix = strings.TrimRight(prefix, "/")
	return prefix == "" || prefix == "." || path == prefix || strings.HasPrefix(path, prefix+"/")
}

var hgPolicyPrefixes = []string{".legion/config.json", ".legion/tasks", ".legion/state"}

func hgProtectedPolicy(rel string) bool {
	for _, p := range hgPolicyPrefixes {
		if hgPrefixMatch(rel, p) {
			return true
		}
	}
	return false
}

// hgEnvTemplate reports the two file names that hold an example of an env file
// and no secret: .env.example and .env.template, by exact name.
func hgEnvTemplate(rel string) bool {
	base := hgFold(rel)
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	return base == ".env.example" || base == ".env.template"
}

func hgProtectedGlobs(rel string, cfg map[string]any) bool {
	template := hgEnvTemplate(rel)
	for _, pat := range cfgStrings(cfg, "edits.protect") {
		// The wildcard that guards real env files does not reach their templates.
		if template && pat == ".env.*" {
			continue
		}
		if hgGlobMatch(rel, pat) {
			return true
		}
	}
	return false
}

// hgRealpath resolves symbolic links and junctions of the longest existing
// prefix of p and appends the rest, like os.path.realpath without strictness.
func hgRealpath(p string) string {
	p = filepath.Clean(p)
	cur, rest := p, ""
	for hops := 0; hops < 16; {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			if rest == "" {
				return r
			}
			return filepath.Join(r, rest)
		}
		if target, err := os.Readlink(cur); err == nil {
			hops++
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(cur), target)
			}
			if rest != "" {
				target = filepath.Join(target, rest)
				rest = ""
			}
			cur = filepath.Clean(target)
			continue
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		if rest == "" {
			rest = filepath.Base(cur)
		} else {
			rest = filepath.Join(filepath.Base(cur), rest)
		}
		cur = parent
	}
	return p
}

func hgIsUNC(p string) bool {
	return runtime.GOOS == "windows" && strings.HasPrefix(strings.ReplaceAll(p, "\\", "/"), "//")
}

// hgRealRel is lg.norm_path(path, proj, real=True) for a path whose lexical
// form is inside proj. The second result is false when the target resolves
// outside proj through a link.
func hgRealRel(path, proj, lexical string) (string, bool) {
	if hgIsUNC(proj) || hgIsUNC(path) {
		return lexical, true
	}
	target := filepath.Clean(proj)
	if lexical != "." {
		target = filepath.Join(target, filepath.FromSlash(lexical))
	}
	resolved := hgRealpath(target)
	rproj := hgRealpath(proj)
	rel, err := relativeEditPathFor(resolved, rproj, runtime.GOOS)
	if err != nil {
		return "", false
	}
	return rel, true
}

// hgGitCommonDir finds the git common directory without spawning a process.
func hgGitCommonDir(proj string) string {
	dotGit := filepath.Join(proj, ".git")
	info, err := os.Stat(dotGit)
	if err != nil {
		return ""
	}
	if info.IsDir() {
		return dotGit
	}
	raw, err := os.ReadFile(dotGit)
	if err != nil {
		return ""
	}
	text := strings.TrimSpace(string(raw))
	dir, ok := strings.CutPrefix(text, "gitdir:")
	if !ok {
		return ""
	}
	dir = strings.TrimSpace(dir)
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(proj, dir)
	}
	if rawCommon, err := os.ReadFile(filepath.Join(dir, "commondir")); err == nil {
		common := strings.TrimSpace(string(rawCommon))
		if !filepath.IsAbs(common) {
			common = filepath.Join(dir, common)
		}
		return filepath.Clean(common)
	}
	return filepath.Clean(dir)
}

func hgHomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

// hgInsideLexOrReal reports whether path is under root lexically or after
// both are resolved (lg._norm_parts' fallback).
func hgInsideLexOrReal(path, root string) (string, bool) {
	if rel, err := relativeEditPathFor(path, root, runtime.GOOS); err == nil {
		return rel, true
	}
	if hgIsUNC(path) || hgIsUNC(root) {
		return "", false
	}
	// A Windows drive path means nothing here: resolved, it would read as a
	// relative path, which is inside every root.
	if runtime.GOOS != "windows" && hgDriveStart.MatchString(path) {
		return "", false
	}
	if rel, err := relativeEditPathFor(hgRealpath(path), hgRealpath(root), runtime.GOOS); err == nil {
		return rel, true
	}
	return "", false
}

// hgIsUserState is lg._is_user_state: the user's ~/.legion directory.
func hgIsUserState(path string) bool {
	home := hgHomeDir()
	if home == "" {
		return false
	}
	rel, ok := hgInsideLexOrReal(path, home)
	if !ok {
		return false
	}
	key := hgFold(rel)
	return key == ".legion" || strings.HasPrefix(key, ".legion/")
}

// hgUnderGitLegion is lg._under_git_legion: <git common dir>/legion.
func hgUnderGitLegion(path, proj string) bool {
	common := hgGitCommonDir(proj)
	if common == "" {
		return false
	}
	_, ok := hgInsideLexOrReal(path, filepath.ToSlash(common)+"/legion")
	return ok
}

var hgDriveStart = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

type hgFrozenRule struct {
	Path, Kind, Why string
	Except          []string
}

const (
	hgFrozenList = "frozen-paths.json"
	hgFrozenAuth = "frozen-authorisations.json"
	hgFrozenLock = "frozen-paths.lock"
)

// hgFrozenRecord reports the records at the repository root that say what is
// frozen, what the owner has authorised, and what the frozen files held. They
// are Legion's policy, whether or not the list names them.
func hgFrozenRecord(rel string) bool {
	key := hgFold(rel)
	return key == hgFrozenList || key == hgFrozenAuth || key == hgFrozenLock
}

func hgFrozenJSON(path string) (map[string]any, bool, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false, false
	}
	var data any
	if json.Unmarshal(raw, &data) != nil {
		return nil, true, true
	}
	m, ok := data.(map[string]any)
	if !ok {
		return nil, true, true
	}
	return m, true, false
}

func hgTruthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case float64:
		return t != 0
	case []any:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	}
	return true
}

func hgStringsOf(v any) []string {
	items, _ := v.([]any)
	var out []string
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func hgRuleCovers(rule map[string]any, rel string) bool {
	pattern, ok := rule["path"].(string)
	if !ok || !hgGlobMatch(rel, pattern) {
		return false
	}
	for _, g := range hgStringsOf(rule["except"]) {
		if hgGlobMatch(rel, g) {
			return false
		}
	}
	return true
}

// hgFrozenFor is checks.frozen_rule. An unreadable list freezes only itself.
func hgFrozenFor(rel, proj string) (hgFrozenRule, bool) {
	if proj == "" || rel == "" {
		return hgFrozenRule{}, false
	}
	data, found, invalid := hgFrozenJSON(filepath.Join(proj, hgFrozenList))
	if !found {
		return hgFrozenRule{}, false
	}
	if invalid {
		if rel == hgFrozenList {
			return hgFrozenRule{Path: hgFrozenList, Kind: "policy", Why: "the frozen list does not parse"}, true
		}
		return hgFrozenRule{}, false
	}
	items, _ := data["frozen"].([]any)
	for _, item := range items {
		rule, ok := item.(map[string]any)
		if ok && hgRuleCovers(rule, rel) {
			out := hgFrozenRule{Except: hgStringsOf(rule["except"])}
			out.Path, _ = rule["path"].(string)
			out.Kind, _ = rule["kind"].(string)
			out.Why, _ = rule["why"].(string)
			return out, true
		}
	}
	return hgFrozenRule{}, false
}

// hgFrozenAuthorised is checks.frozen_authorisation: an owner authorisation
// that covers rel and has not passed its last day (UTC, YYYY-MM-DD).
func hgFrozenAuthorised(rel, proj string, today string) bool {
	if proj == "" {
		return false
	}
	data, found, invalid := hgFrozenJSON(filepath.Join(proj, hgFrozenAuth))
	if !found || invalid || len(data) == 0 {
		return false
	}
	if today == "" {
		today = time.Now().UTC().Format("2006-01-02")
	}
	items, _ := data["authorisations"].([]any)
	for _, item := range items {
		auth, ok := item.(map[string]any)
		if !ok {
			continue
		}
		complete := true
		for _, key := range []string{"paths", "by", "words", "where", "until"} {
			if !hgTruthy(auth[key]) {
				complete = false
			}
		}
		if !complete {
			continue
		}
		paths, isList := auth["paths"].([]any)
		if !isList || fmt.Sprint(auth["until"]) < today {
			continue
		}
		for _, p := range paths {
			if s, ok := p.(string); ok && hgGlobMatch(rel, s) {
				return true
			}
		}
	}
	return false
}

// hgFrozenReason is checks.frozen_reason.
func hgFrozenReason(rel, proj string) string {
	rule, _ := hgFrozenFor(rel, proj)
	why := rule.Why
	if why == "" {
		why = "it is on the frozen list"
	}
	if rule.Kind == "generated" {
		return fmt.Sprintf("`%s` is frozen: %s. Change its source and run `legion-dev generate-adapters`; never edit it by hand.", rel, why)
	}
	return fmt.Sprintf("`%s` is frozen: %s. It changes, or is renamed or replaced, only under the owner's authorisation recorded in `%s` (the paths, his words, where he said them, the last day it holds); the guard checks that record itself.", rel, why, hgFrozenAuth)
}

// hgPathState ports checks.path_state. The state is one of "policy",
// "protected", "frozen", "escape", "external" or "" (an ordinary path inside
// the repository); rel is the repository-relative text when there is one.
func hgPathState(path, proj string, cfg map[string]any) (state, rel string) {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		if home := hgHomeDir(); home != "" {
			path = home + path[1:]
		}
	}
	if strings.TrimSpace(proj) == "" {
		// Without a project root nothing is "inside" it; never guess one.
		return "external", ""
	}
	lexical, err := relativeEditPathFor(path, proj, runtime.GOOS)
	external := err != nil
	real, realOK := "", false
	if !external {
		real, realOK = hgRealRel(path, proj, lexical)
		if !realOK {
			return "escape", ""
		}
	}
	candidates := []string{}
	if !external {
		candidates = append(candidates, lexical, real)
	}
	for _, r := range candidates {
		if hgProtectedPolicy(r) {
			return "policy", r
		}
		if hgProtectedGlobs(r, cfg) {
			return "protected", r
		}
		authorised := hgFrozenAuthorised(r, proj, "")
		if _, frozen := hgFrozenFor(r, proj); frozen && !authorised {
			return "frozen", r
		}
		// An authorisation cannot open the file that holds the authorisations.
		if hgFrozenRecord(r) && (!authorised || hgFold(r) == hgFrozenAuth) {
			return "policy", r
		}
	}
	anchored := path
	if !(strings.HasPrefix(path, "/") || strings.HasPrefix(path, "\\") || hgDriveStart.MatchString(path)) {
		anchored = strings.TrimRight(filepath.ToSlash(proj), "/") + "/" + path
	}
	if hgIsUserState(anchored) || hgUnderGitLegion(anchored, proj) {
		return "policy", path
	}
	if external {
		native := filepath.FromSlash(hgSlash(anchored))
		if filepath.IsAbs(native) {
			resolved := filepath.ToSlash(hgRealpath(native))
			if hgIsUserState(resolved) || hgUnderGitLegion(resolved, proj) {
				return "policy", path
			}
			realProj := filepath.ToSlash(hgRealpath(filepath.FromSlash(hgSlash(proj))))
			if rel, err := relativeEditPathFor(resolved, realProj, runtime.GOOS); err == nil && rel != "." {
				if hgProtectedPolicy(rel) {
					return "policy", rel
				}
				if hgProtectedGlobs(rel, cfg) {
					return "protected", rel
				}
				authorised := hgFrozenAuthorised(rel, proj, "")
				if _, frozen := hgFrozenFor(rel, proj); frozen && !authorised {
					return "frozen", rel
				}
				if hgFrozenRecord(rel) && (!authorised || hgFold(rel) == hgFrozenAuth) {
					return "policy", rel
				}
			}
		}
		return "external", ""
	}
	return "", lexical
}
