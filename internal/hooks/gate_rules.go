package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// This file holds the shell rules that protect Legion itself, and nothing else:
// the harness's settings own permission for every other command (C04 22D-1).

const hgGatePrefix = "[legion rule] "

// hgRegexFailures lists patterns that did not compile. The package must never
// panic at init because one pattern is outside RE2; a test asserts this stays
// empty.
var hgRegexFailures []string

func hgRx(pattern string) *regexp.Regexp {
	rx, err := regexp.Compile(pattern)
	if err != nil {
		hgRegexFailures = append(hgRegexFailures, pattern)
		return regexp.MustCompile(`\b\B`)
	}
	return rx
}

type hgGateRule struct {
	rx  *regexp.Regexp
	why string
}

var hgHookBypassText = hgRx(`(?i)\bcore\.hooksPath\b`)
var hgHookBypassGit = hgRx(`(?i)\bgit\b[^;&|\n]*\b(config|-c)\b`)
var hgHooksPathCfg = hgRx(`(?i)^core\.hookspath\s*=`)
var hgShortNoVerify = hgRx(`^-[a-zA-Z]*n[a-zA-Z]*$`)

var hgPolicyRx = hgRx("(?i)(^|[/\\s'\"=~])\\.legion[. ]*(/(state|config\\.json|tasks)\\b|/?$)|\\.git/legion\\b|(^|/)legion/(state|user)\\.db")
var hgTokenSplit = hgRx("[\\s'\"`,;|&()]+")

func hgSet(names ...string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}

var hgReadExes = hgSet("cat", "less", "more", "head", "tail", "ls", "stat", "wc", "jq", "grep", "egrep", "fgrep", "rg", "file", "diff", "cmp",
	"sha256sum", "shasum", "md5sum", "md5", "test", "[", "echo", "printf", "pwd", "which", "type", "awk", "sort", "cut", "tr",
	"uniq", "column", "bat", "dir", "get-content", "gc", "select-string", "get-childitem", "gci", "get-item", "gi", "test-path",
	"get-filehash", "findstr", "where", "realpath", "readlink", "basename", "dirname", "true", "false", "cd", "set-location")
var hgGitRead = hgSet("add", "commit", "status", "diff", "log", "show", "ls-files", "blame", "grep", "check-ignore", "cat-file", "rev-parse", "rev-list", "show-ref", "branch", "remote", "fetch", "tag", "describe", "config", "ls-tree", "reflog")
var hgAllArgs = hgSet("tee", "touch", "truncate", "rm", "rmdir", "unlink", "shred", "chmod", "chown", "del", "erase", "rd", "mkdir", "mv", "move",
	"set-content", "sc", "add-content", "ac", "out-file", "tee-object", "new-item", "ni", "copy-item", "cpi", "move-item", "mi", "rename-item", "ren", "remove-item", "ri", "clear-content")
var hgLastArg = hgSet("cp", "install", "ln", "rsync", "copy", "xcopy", "robocopy", "scp")
var hgInterpreters = hgSet("python", "python3", "py", "node", "deno", "bun", "ruby", "perl", "php", "sh", "bash", "zsh")

var hgNotes = []hgGateRule{
	{hgRx(`(?i)\b(npm|pnpm|yarn)\s+publish\b|\bcargo\s+publish\b|\btwine\s+upload\b|\bgem\s+push\b|\bgh\s+release\s+create\b`), "publishes a release or package, which cannot be undone"},
	{hgRx(`(?i)\bterraform\s+(apply|destroy)\b|\bpulumi\s+(up|destroy)\b|\bkubectl\s+(delete|drain|apply)\b|\bhelm\s+(uninstall|delete|upgrade)\b`), "changes live infrastructure"},
	{hgRx(`(?i)\b(DROP\s+(TABLE|DATABASE|SCHEMA)|TRUNCATE\s+TABLE|DELETE\s+FROM\s+\w+\s*;?\s*("|'|$))`), "runs destructive SQL"},
	{hgRx(`(?i)\bdocker\s+(system|volume)\s+prune\b.*-a|\bdocker\s+volume\s+rm\b`), "deletes docker volumes or images"},
	{hgRx(`(?i)\baws\s+s3\s+(rm|rb)\b.*--recursive|\baws\s+s3\s+sync\b.*--delete|\baws\s+s3\s+rm\b`), "deletes cloud storage objects"},
	{hgRx(`(?i)(^|[;&|]\s*)sudo\b`), "runs with root privileges"},
}

var hgPythonStyleSuffix = hgRx(`\.(py|cmd|exe)$`)

type hgGitParts struct {
	ok      bool
	sub     string
	args    []string
	configs []string
}

// hgGitPartsOf is bash_gate._git_parts.
func hgGitPartsOf(e ShellEntry) hgGitParts {
	if e.Exe != "git" {
		return hgGitParts{}
	}
	argv := e.Argv
	var configs []string
	i := 0
	for i < len(argv) && strings.HasPrefix(argv[i], "-") {
		flag := argv[i]
		switch flag {
		case "-C", "--git-dir", "--work-tree", "--namespace", "--exec-path":
			i += 2
			continue
		case "-c":
			if i+1 < len(argv) {
				configs = append(configs, argv[i+1])
				i += 2
				continue
			}
		}
		i++
	}
	if i >= len(argv) {
		return hgGitParts{ok: true, configs: configs}
	}
	return hgGitParts{ok: true, sub: argv[i], args: argv[i+1:], configs: configs}
}

// hgLegionTools are the tools that run as `legion <tool>`: each was a program of
// its own, lg-<tool>, before Legion shipped as one executable. The gate keeps
// both forms under one set of rules, so a call through the new name is held to
// the same owner-only limits as a call through the old.
var hgLegionTools = hgSet("hook", "guard", "task", "verify", "ctx", "decide", "doctor", "files", "hunks", "risk", "ci", "squeeze", "stats", "orders", "handoff",
	"council", "route", "seo", "research", "apple", "install", "host", "foundation", "conflicts", "hotspots", "mobile-build", "brand-identity", "skill-evidence", "verify-skills", "designer")

// hgLegionTool reads a call of the one executable, `legion <tool> ...` or
// `<path>/bin/legion <tool> ...`, and returns the tool's old program name
// (guard is lg-guard) with the arguments after the tool, so one set of rules
// covers both forms. The first word that is not a flag names the tool; a word
// that is no tool, as in `legion update`, returns nothing. The match is
// deliberately wide: a flag put before the tool name does not hide it.
func hgLegionTool(e ShellEntry) (string, []string) {
	if e.Exe != "legion" {
		return "", nil
	}
	return hgToolOfWords(e.Argv)
}

func hgToolOfWords(argv []string) (string, []string) {
	for i, word := range argv {
		if strings.HasPrefix(word, "-") {
			continue
		}
		if name := strings.ToLower(word); hgLegionTools[name] {
			return "lg-" + name, argv[i+1:]
		}
		break
	}
	return "", nil
}

// hgLegionCore are the commands of the one executable that are no old tool:
// legion setup and legion update register, replace and remove Legion itself.
var hgLegionCore = hgSet("setup", "update")

// hgCoreOfWords names setup or update when it is the first word that is no
// flag. The tool name is legion-setup or legion-update: no program of an
// earlier release carried either name.
func hgCoreOfWords(argv []string) (string, []string) {
	for i, word := range argv {
		if strings.HasPrefix(word, "-") {
			continue
		}
		if name := strings.ToLower(word); hgLegionCore[name] {
			return "legion-" + name, argv[i+1:]
		}
		break
	}
	return "", nil
}

// hgGoRunLegion reads a `go run` of the legion command's package as a call of
// legion: the program built from source is the same program, so its arguments
// meet the same rules. The package is the first word after run that names
// cmd/legion by path or by import path (a version suffix, a trailing slash or
// main.go may follow), or the current directory, which is how it is run from
// inside cmd/legion. Words before it are go's own flags and their values.
func hgGoRunLegion(e ShellEntry) ([]string, bool) {
	if e.Exe != "go" {
		return nil, false
	}
	run := -1
	for i, w := range e.Argv {
		if strings.ToLower(w) == "run" {
			run = i
			break
		}
	}
	if run < 0 {
		return nil, false
	}
	for i := run + 1; i < len(e.Argv); i++ {
		if hgLegionPackage(e.Argv[i]) {
			return e.Argv[i+1:], true
		}
	}
	return nil, false
}

func hgLegionPackage(word string) bool {
	w := strings.ReplaceAll(strings.ToLower(word), "\\", "/")
	if k := strings.IndexByte(w, '@'); k >= 0 {
		w = w[:k]
	}
	w = strings.TrimSuffix(w, "/main.go")
	w = strings.TrimRight(w, "/")
	return w == "." || w == "cmd/legion" || strings.HasSuffix(w, "/cmd/legion")
}

// hgLegionWords gives the arguments after the legion word of a call of legion,
// whether it is the installed program or the one `go run` builds.
func hgLegionWords(e ShellEntry) ([]string, bool) {
	if e.Exe == "legion" {
		return e.Argv, true
	}
	return hgGoRunLegion(e)
}

// hgToolLabel names a tool the way the call spelled it: legion guard for a call
// of the one executable, lg-guard for the program of an earlier release.
func hgToolLabel(e ShellEntry, tool string) string {
	if strings.HasPrefix(tool, "legion-") {
		return "legion " + strings.TrimPrefix(tool, "legion-")
	}
	if _, ok := hgLegionWords(e); ok {
		return "legion " + strings.TrimPrefix(tool, "lg-")
	}
	return tool
}

func hgLgTool(e ShellEntry) (string, []string) {
	if argv, ok := hgLegionWords(e); ok {
		if tool, args := hgToolOfWords(argv); tool != "" {
			return tool, args
		}
		return hgCoreOfWords(argv)
	}
	if strings.HasPrefix(e.Exe, "lg-") {
		return e.Exe, e.Argv
	}
	if hgInterpreters[e.Exe] {
		for i, word := range e.Argv {
			if strings.HasPrefix(word, "-") {
				continue
			}
			base := strings.ReplaceAll(word, "\\", "/")
			if k := strings.LastIndexByte(base, '/'); k >= 0 {
				base = base[k+1:]
			}
			base = hgPythonStyleSuffix.ReplaceAllString(base, "")
			if strings.HasPrefix(base, "lg-") {
				return base, e.Argv[i+1:]
			}
			break
		}
	}
	return "", nil
}

// hgCoreFlag reads one word as a Go flag: -name, --name and either form with
// =value give name. A word that is no flag gives "".
func hgCoreFlag(word string) string {
	if !strings.HasPrefix(word, "-") {
		return ""
	}
	name := strings.TrimLeft(word, "-")
	if k := strings.IndexByte(name, '='); k >= 0 {
		name = name[:k]
	}
	return name
}

// hgLoosenCore holds legion setup and legion update to the owner where they
// remove or replace Legion or its host registration. It returns the command to
// name in the denial, or "". Reading stays open: setup status, check, preview,
// capabilities and any setup operation without --confirm, and an update without
// --rollback, only read or install the published release. Any value of
// --confirm counts for setup, so --confirm=false is held too. The CLI drops --json
// wherever it stands, so the words here do the same.
func hgLoosenCore(tool string, words []string) string {
	var kept []string
	for _, w := range words {
		if w != "--json" {
			kept = append(kept, w)
		}
	}
	has := func(flag string) bool {
		for _, w := range kept {
			if hgCoreFlag(w) == flag {
				return true
			}
		}
		return false
	}
	switch tool {
	case "legion-setup":
		for _, w := range kept {
			if w == "uninstall" || w == "remove" {
				return "legion setup " + w
			}
		}
		for _, flag := range []string{"rollback", "confirm"} {
			if has(flag) {
				return "legion setup --" + flag
			}
		}
	case "legion-update":
		if has("rollback") {
			return "legion update --rollback"
		}
	}
	return ""
}

func hgIn(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// hgLoosen is bash_gate._loosen: guard-loosening commands only the owner runs.
func hgLoosen(entries []ShellEntry) string {
	for _, e := range entries {
		tool, args := hgLgTool(e)
		if tool == "" {
			continue
		}
		words := make([]string, len(args))
		for i, a := range args {
			words[i] = strings.ToLower(a)
		}
		sub := ""
		for _, w := range words {
			if !strings.HasPrefix(w, "-") {
				sub = w
				break
			}
		}
		switch tool {
		case "lg-guard":
			if sub == "config" {
				idx := -1
				for i, w := range words {
					if w == "config" {
						idx = i
						break
					}
				}
				if idx >= 0 && idx+1 < len(words) && words[idx+1] == "show" {
					continue
				}
			}
			switch sub {
			case "unfreeze", "approve", "config", "signer", "reset-failures":
				return hgToolLabel(e, tool) + " " + sub
			case "careful", "plan", "lane":
				if hgIn(words, "off") {
					return hgToolLabel(e, tool) + " " + sub + " off"
				}
			}
		case "legion-setup", "legion-update":
			if why := hgLoosenCore(tool, words); why != "" {
				return why
			}
		case "lg-task":
			switch sub {
			case "amend", "confirm", "off":
				return hgToolLabel(e, tool) + " " + sub
			case "close":
				if hgIn(words, "--force") {
					return hgToolLabel(e, tool) + " close --force"
				}
			case "new":
				if hgIn(words, "--replace") {
					return hgToolLabel(e, tool) + " new --replace"
				}
			}
		case "lg-install":
			// Go reads -rollback, --rollback and either with =value as the same
			// flag, so any of them is held, as --confirm=false is.
			flagged := false
			for _, w := range words {
				if name := hgCoreFlag(w); name == "rollback" || name == "uninstall" {
					flagged = true
					break
				}
			}
			if sub == "rollback" || sub == "uninstall" || flagged {
				name := sub
				if name == "" {
					name = "rollback"
				}
				return hgToolLabel(e, tool) + " " + name
			}
		}
	}
	return ""
}

func hgSedInPlace(argv []string) bool {
	for _, a := range argv {
		if a == "-i" || strings.HasPrefix(a, "-i") || a == "--in-place" {
			return true
		}
	}
	return false
}

func hgPlainArgs(argv []string) []string {
	var out []string
	for _, a := range argv {
		if !strings.HasPrefix(a, "-") {
			out = append(out, a)
		}
	}
	return out
}

// hgWriteTargets is bash_gate._write_targets.
func hgWriteTargets(e ShellEntry) []string {
	out := append([]string(nil), e.Redirs...)
	plain := hgPlainArgs(e.Argv)
	switch {
	case hgAllArgs[e.Exe]:
		out = append(out, plain...)
	case hgLastArg[e.Exe] && len(plain) > 0:
		out = append(out, plain[len(plain)-1])
	case e.Exe == "sed" && hgSedInPlace(e.Argv):
		out = append(out, plain...)
	case e.Exe == "dd":
		for _, a := range e.Argv {
			if strings.HasPrefix(a, "of=") {
				out = append(out, a[3:])
			}
		}
	case e.Exe == "git":
		if g := hgGitPartsOf(e); g.ok {
			switch g.sub {
			case "checkout", "restore", "mv", "rm", "apply":
				out = append(out, g.args...)
			}
		}
	}
	return out
}

// hgArgsWrite reports whether the command can write through its own
// arguments. A redirect does not change that: it makes the redirect target a
// write destination, never the command's other arguments.
func hgArgsWrite(e ShellEntry) bool {
	if strings.HasPrefix(e.Exe, "lg-") {
		return false
	}
	if tool, _ := hgLegionTool(e); tool != "" {
		return false
	}
	switch e.Exe {
	case "sqlite3":
		// A bounded read-only inspection reads; anything else writes, or can.
		return !hgSqliteReadOnly(e.Argv)
	case "git":
		if g := hgGitPartsOf(e); g.ok && hgGitRead[g.sub] {
			return false
		}
		return true
	case "sed":
		return hgSedInPlace(e.Argv)
	case "find":
		for _, a := range e.Argv {
			switch a {
			case "-delete", "-exec", "-fprint", "-fprintf", "-ok":
				return true
			}
		}
		return false
	}
	return !hgReadExes[e.Exe]
}

func hgPolicyHit(token, proj string, cfg map[string]any) bool {
	t := strings.ReplaceAll(token, "\\", "/")
	if !strings.Contains(strings.ToLower(t), "legion") {
		return false
	}
	if hgPolicyRx.MatchString(t) {
		return true
	}
	return hgOwnState(t, proj, cfg)
}

// hgOwnState reports whether a path is Legion's own state or policy, also when
// a link in the project leads to it from outside.
func hgOwnState(path, proj string, cfg map[string]any) bool {
	state, _ := hgPathState(path, proj, cfg)
	if state != "escape" {
		return state == "policy"
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(proj, path)
	}
	real := filepath.ToSlash(hgRealpath(path))
	return hgIsUserState(real) || hgUnderGitLegion(real, proj)
}

// hgProtectedWrite reports whether a command writes Legion's own state or
// policy. Every other file a command writes is the host's to protect (22D-1);
// the edit guard keeps its wider list for edits.
func hgProtectedWrite(entries []ShellEntry, proj string, cfg map[string]any) bool {
	for _, e := range entries {
		var tokens []string
		argsWrite := hgArgsWrite(e)
		if argsWrite {
			if len(e.Words) > 1 {
				tokens = append(tokens, e.Words[1:]...)
			}
		}
		tokens = append(tokens, e.Redirs...)
		if argsWrite {
			for _, t := range hgTokenSplit.Split(e.Text, -1) {
				if strings.Contains(t, "\\") {
					tokens = append(tokens, t)
				}
			}
		}
		for _, t := range tokens {
			if hgPolicyHit(t, proj, cfg) {
				return true
			}
		}
		for _, t := range hgWriteTargets(e) {
			if t == "" || strings.HasPrefix(t, "-") {
				continue
			}
			if hgOwnState(strings.ReplaceAll(t, "\\", "/"), proj, cfg) {
				return true
			}
		}
	}
	return false
}

var hgHookBypassSplit = hgRx(`[;&|\n` + "`" + `)]|\$\(`)

// hgGitConfigGetReadOnly reports whether git-config arguments are strictly a
// read-only --get lookup.
func hgGitConfigGetReadOnly(args []string) bool {
	hasGet := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if !strings.HasPrefix(a, "-") {
			continue
		}
		switch a {
		case "--get":
			hasGet = true
		case "--file", "-f", "--blob", "--type", "--default":
			if i+1 >= len(args) {
				return false
			}
			i++
		case "--local", "--global", "--system", "--worktree",
			"--path", "--bool", "--int", "--bool-or-int", "--bool-or-str",
			"--null", "-z", "--show-origin", "--show-scope", "--name-only",
			"--fixed-value", "--includes", "--no-includes":
		default:
			if strings.HasPrefix(a, "--file=") || strings.HasPrefix(a, "--blob=") ||
				strings.HasPrefix(a, "--type=") || strings.HasPrefix(a, "--default=") {
				continue
			}
			return false
		}
	}
	return hasGet
}

// hgHookBypassTextReadOnly reports whether every git reference to
// core.hooksPath inside text is a read-only `git config --get` lookup.
func hgHookBypassTextReadOnly(text string) bool {
	matched := false
	for _, seg := range hgHookBypassSplit.Split(text, -1) {
		if !hgHookBypassText.MatchString(seg) || !hgHookBypassGit.MatchString(seg) {
			continue
		}
		matched = true
		segEntries := hgParseShell(seg, 0)
		foundGitConfig := false
		for _, e := range segEntries {
			g := hgGitPartsOf(e)
			if !g.ok {
				continue
			}
			for _, c := range g.configs {
				if hgHooksPathCfg.MatchString(c) {
					return false
				}
			}
			if g.sub == "config" {
				foundGitConfig = true
				if !hgGitConfigGetReadOnly(g.args) {
					return false
				}
			}
		}
		if !foundGitConfig {
			return false
		}
	}
	return matched
}

// hgHookBypass is bash_gate._hook_bypass.
func hgHookBypass(entries []ShellEntry, view hgExecText) string {
	if view.husky {
		return "Hook bypass."
	}
	for _, text := range view.shell {
		if hgHookBypassText.MatchString(text) && hgHookBypassGit.MatchString(text) && !hgHookBypassTextReadOnly(text) {
			return "Hook bypass."
		}
	}
	for _, e := range entries {
		g := hgGitPartsOf(e)
		if !g.ok {
			continue
		}
		for _, c := range g.configs {
			if hgHooksPathCfg.MatchString(c) {
				return "Changes the hooks path for one command."
			}
		}
		if g.sub == "config" && !hgGitConfigGetReadOnly(g.args) {
			for _, a := range g.args {
				if strings.ToLower(a) == "core.hookspath" {
					return "Changes the hooks path."
				}
			}
		}
		switch g.sub {
		case "commit", "push", "merge", "am", "rebase", "cherry-pick":
			if hgIn(g.args, "--no-verify") {
				return "Skips the git hooks."
			}
			if g.sub == "commit" {
				skip := false
				for _, a := range g.args {
					if skip {
						skip = false
						continue
					}
					switch a {
					case "-m", "-F", "-C", "-c", "-t", "--message", "--file", "--author", "--date", "--reuse-message", "--reedit-message":
						skip = true
						continue
					}
					if hgShortNoVerify.MatchString(a) {
						return "Skips the git hooks."
					}
				}
			}
		}
	}
	return ""
}

// ---- git helpers ----------------------------------------------------------

func hgNoteContext(text string) string {
	var notes []string
	for _, n := range hgNotes {
		if n.rx.MatchString(text) {
			notes = append(notes, n.why)
		}
	}
	if len(notes) == 0 {
		return ""
	}
	if len(notes) > 2 {
		notes = notes[:2]
	}
	return "legion: this command " + strings.Join(notes, " and ") + "; the harness's own permission decides."
}

var hgLockfile = hgRx(`(^|/)(package-lock\.json|pnpm-lock\.yaml|yarn\.lock|Cargo\.lock|poetry\.lock|uv\.lock|go\.sum|Gemfile\.lock|composer\.lock|bun\.lockb?)$`)
var hgTestPath = hgRx(`(?i)(^|/)(tests?|__tests__|specs?|testing)(/|$)|(^|/)test_[^/]+\.py$|_test\.(py|go|rb|exs?)$|\.(test|spec)\.[cm]?[jt]sx?$|_spec\.rb$|(^|/)[A-Z]\w*Tests?\.(java|kt|cs|swift)$|(^|/)conftest\.py$`)

// hgMentioned is checks._mentioned.
func hgMentioned(path, text string) bool {
	if strings.Contains(text, path) {
		return true
	}
	base := path
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		base = path[i+1:]
	}
	stem := base
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		stem = base[:i]
	}
	if len(base) >= 5 && strings.Contains(text, base) {
		return true
	}
	if len(stem) >= 6 {
		return hgRx(`\b` + regexp.QuoteMeta(stem) + `\b`).MatchString(text)
	}
	return false
}

// hgInTaskScope is checks._in_scope.
func hgInTaskScope(path string, scope []string) bool {
	for _, g := range scope {
		if hgFnmatchCase(hgFold(path), hgFold(g)) || hgFnmatchCase(hgFold(path), hgFold(strings.TrimRight(g, "/")+"/**")) ||
			strings.HasPrefix(path, strings.TrimRight(strings.TrimRight(g, "*"), "/")+"/") {
			return true
		}
	}
	return false
}

// hgGuardValue reads one row of the guards table.
func hgGuardValue(ctx context.Context, db *sql.DB, key string) string {
	if db == nil {
		return ""
	}
	var value string
	if err := db.QueryRowContext(ctx, "SELECT value FROM guards WHERE key = ?", key).Scan(&value); err != nil {
		return ""
	}
	return value
}

// hgGateLog is bash_gate._log: one "gate" event per decision. It is fail-soft.
func hgGateLog(ctx context.Context, db *sql.DB, env Envelope, decision, code string) {
	if db == nil {
		return
	}
	cmd := ""
	if env.Tool != nil && env.Tool.Command != nil {
		cmd = *env.Tool.Command
	}
	if r := []rune(cmd); len(r) > 200 {
		cmd = string(r[:200])
	}
	payload, err := json.Marshal(map[string]string{"decision": decision, "code": code, "cmd": cmd})
	if err != nil {
		return
	}
	_, _ = db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, 'gate', ?, ?, NULL, ?)", time.Now().Unix(), env.Session, env.Host, string(payload))
}

func hgGateDeny(ctx context.Context, db *sql.DB, env Envelope, reason, code string) HookResult {
	hgGateLog(ctx, db, env, "deny", code)
	return HookResult{Decision: "deny", Reason: hgGatePrefix + reason, Code: code}
}

// hgRunGateRules refuses the shell commands that act on Legion itself: one that
// skips its git hooks, loosens its policy, or writes its state or its policy.
// handled is false for every other command (C04 22D-1).
func hgRunGateRules(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any, entries []ShellEntry, text string) (result HookResult, handled bool) {
	proj := env.ProjectRoot
	if proj == "" {
		proj = env.Cwd
	}
	// The rules read what the command executes, not the data it carries. Code
	// handed to another shell is part of it.
	view := hgExecView(text, entries)
	code := append(append([]ShellEntry(nil), entries...), view.entries...)
	if why := hgHookBypass(code, view); why != "" {
		return hgGateDeny(ctx, db, env, why+" Fix the hook failure instead of bypassing the hook.", "hook_bypass"), true
	}
	if loosening := hgLoosen(code); loosening != "" {
		return hgGateDeny(ctx, db, env, "`"+loosening+"` loosens a guard or approves a blocked call. Only the owner does that: from their own terminal, or through the enrolled signer (rule changes).", "loosen"), true
	}
	if hgProtectedWrite(code, proj, cfg) {
		return hgGateDeny(ctx, db, env, "This command writes Legion's own state or policy. Only Legion's tools write the state; ask the owner to change policy.", "protected"), true
	}
	return HookResult{}, false
}
