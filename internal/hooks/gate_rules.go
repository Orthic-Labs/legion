package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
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

var hgHooksPathCfg = hgRx(`(?i)^core\.hookspath\s*=`)

var hgSedEdits = hgRx(`^(-[nErsuz]*[iI]|--in-place)`)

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
	"sha256sum", "shasum", "md5sum", "md5", "test", "[", "[[", "echo", "printf", "pwd", "which", "type", "awk", "sort", "cut", "tr",
	"uniq", "column", "bat", "dir", "get-content", "gc", "select-string", "get-childitem", "gci", "get-item", "gi", "test-path",
	"gh", "get-filehash", "findstr", "where", "realpath", "readlink", "basename", "dirname", "true", "false", "cd", "set-location")
var hgGitRead = hgSet("add", "commit", "status", "diff", "log", "show", "ls-files", "blame", "grep", "check-ignore", "cat-file", "rev-parse", "rev-list", "show-ref", "branch", "remote", "fetch", "tag", "describe", "config", "ls-tree", "reflog")
var hgAllArgs = hgSet("tee", "touch", "truncate", "rm", "rmdir", "unlink", "shred", "chmod", "chown", "del", "erase", "rd", "mkdir", "mv", "move",
	"set-content", "sc", "add-content", "ac", "out-file", "tee-object", "new-item", "ni", "move-item", "mi", "rename-item", "ren", "remove-item", "ri", "clear-content")
var hgLastArg = hgSet("cp", "install", "ln", "rsync", "copy", "xcopy", "robocopy", "scp", "copy-item", "cpi")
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
		case "-c", "--config-env":
			if i+1 < len(argv) {
				configs = append(configs, argv[i+1])
				i += 2
				continue
			}
		}
		if setting, ok := strings.CutPrefix(flag, "--config-env="); ok {
			configs = append(configs, setting)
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
	"council", "route", "seo", "research", "apple", "install", "host", "foundation", "conflicts", "hotspots", "mobile-build", "brand-identity", "skill-evidence", "verify-skills", "designer", "telemetry")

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
		if hgSedEdits.MatchString(a) {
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

// hgTargetFlags name the destination of a copy or a move. -t does, alone or at
// the end of a cluster (-vt), for the commands of hgShortTarget; to rsync and
// scp it is something else.
var (
	hgTargetFlags = hgSet("--target-directory", "-destination")
	hgShortTarget = hgSet("cp", "mv", "ln", "install")
	hgTargetShort = hgRx(`^-[a-zA-Z]*t$`)
	hgScriptEdit  = hgRx(`^-[pnlwae0]*i`)
)

// hgOutputFlags name a file a command writes, for commands whose other
// arguments are not files they write.
var hgOutputFlags = map[string]map[string]bool{
	"curl": hgSet("-o", "--output"), "wget": hgSet("-O", "--output-document", "-o", "--output-file"),
	"sort": hgSet("-o", "--output"), "gh": hgSet("-O", "--output", "-D", "--dir"),
	"invoke-webrequest": hgSet("-outfile"), "iwr": hgSet("-outfile"),
}

// hgFlagValues are the values of the flags in names: the next word, or what
// follows = in the same word. PowerShell's names ignore case.
func hgFlagValues(argv []string, names map[string]bool) []string {
	var out []string
	for i, a := range argv {
		name, value, joined := strings.Cut(a, "=")
		if !names[name] && !names[strings.ToLower(name)] {
			continue
		}
		if joined {
			out = append(out, value)
		} else if i+1 < len(argv) {
			out = append(out, argv[i+1])
		}
	}
	return out
}

// hgCopyTargets are the files a copy or a move writes: its destination, and
// each source's name in it, since the destination may be a folder.
func hgCopyTargets(e ShellEntry, plain []string) []string {
	if e.Exe == "install" {
		plain = hgDropValues(e.Argv, hgSet("-m", "-o", "-g", "--mode", "--owner", "--group"))
	}
	dests, sources := hgFlagValues(e.Argv, hgTargetFlags), plain
	for i := 0; hgShortTarget[e.Exe] && i+1 < len(e.Argv); i++ {
		if hgTargetShort.MatchString(e.Argv[i]) {
			dests = append(dests, e.Argv[i+1])
		}
	}
	if len(dests) == 0 && len(plain) > 0 {
		dests, sources = plain[len(plain)-1:], plain[:len(plain)-1]
	}
	out := append([]string(nil), dests...)
	for _, dest := range dests {
		for _, source := range sources {
			source = strings.TrimRight(hgSlash(source), "/")
			out = append(out, strings.TrimRight(hgSlash(dest), "/")+"/"+source[strings.LastIndexByte(source, '/')+1:])
		}
	}
	return out
}

// hgDropValues is hgPlainArgs without the values of the flags in valued.
func hgDropValues(argv []string, valued map[string]bool) []string {
	var out []string
	for i := 0; i < len(argv); i++ {
		if valued[argv[i]] {
			i++
		} else if !strings.HasPrefix(argv[i], "-") {
			out = append(out, argv[i])
		}
	}
	return out
}

// hgWriteTargets are the files a known command writes, by its own arguments
// and its redirections. A program Legion does not know is not in it.
func hgWriteTargets(e ShellEntry) []string {
	out := append([]string(nil), e.Redirs...)
	plain := hgPlainArgs(e.Argv)
	switch {
	case hgAllArgs[e.Exe]:
		out = append(out, plain...)
		if e.Exe == "mv" || e.Exe == "move" || e.Exe == "move-item" || e.Exe == "mi" {
			out = append(out, hgCopyTargets(e, plain)...)
		}
	case hgLastArg[e.Exe]:
		out = append(out, hgCopyTargets(e, plain)...)
	case e.Exe == "sed" && hgSedInPlace(e.Argv), (e.Exe == "perl" || e.Exe == "ruby") && slices.ContainsFunc(e.Argv, hgScriptEdit.MatchString):
		out = append(out, plain...)
	case e.Exe == "find" && hgArgsWrite(e):
		out = append(out, plain...)
	case hgOutputFlags[e.Exe] != nil:
		out = append(out, hgFlagValues(e.Argv, hgOutputFlags[e.Exe])...)
	case e.Exe == "dd":
		for _, a := range e.Argv {
			if strings.HasPrefix(a, "of=") {
				out = append(out, a[3:])
			}
		}
	case e.Exe == "git":
		if g := hgGitPartsOf(e); g.ok {
			switch g.sub {
			case "checkout", "restore", "mv", "rm", "apply", "clean", "stash":
				out = append(out, hgDropValues(g.args, hgSet("-m", "--message"))...)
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
		for i, a := range e.Argv {
			switch a {
			case "-delete", "-fprint", "-fprintf":
				return true
			case "-exec", "-execdir", "-ok", "-okdir":
				if i+1 >= len(e.Argv) || !hgReadExes[strings.ToLower(hgExeName(e.Argv[i+1]))] {
					return true
				}
			}
		}
		return false
	}
	return !hgReadExes[e.Exe]
}

// hgPolicyHit reports a word that names Legion's state or policy as a path. A
// word that is prose, JSON or a web address is data: the same name in it
// decides nothing.
func hgPolicyHit(word string, dirs []string, proj string, cfg map[string]any) bool {
	w := strings.ReplaceAll(word, "\\", "/")
	if !strings.Contains(strings.ToLower(w), "legion") || strings.Contains(w, "://") {
		return false
	}
	rooted := strings.HasPrefix(w, "/") || strings.HasPrefix(w, "~") || hgDriveStart.MatchString(w)
	if (rooted || !strings.ContainsAny(w, " \t\"'(){}[];,")) && !strings.Contains(w, "\n") && hgPolicyRx.MatchString(w) {
		return true
	}
	return hgOwnState(w, dirs, proj, cfg)
}

// hgOwnState reports whether a path is Legion's own state or policy, also when
// a link in the project leads to it from outside. A relative path is read from
// each of dirs, the folders the command may stand in.
func hgOwnState(path string, dirs []string, proj string, cfg map[string]any) bool {
	if home := hgHomeDir(); home != "" && (path == "~" || strings.HasPrefix(path, "~/")) {
		path = filepath.ToSlash(home) + path[1:]
	}
	if hgIsAbsSlash(path) || strings.HasPrefix(path, "~") {
		dirs = []string{""}
	}
	for _, dir := range dirs {
		p := path
		if dir != "" {
			p = filepath.ToSlash(filepath.Join(dir, filepath.FromSlash(path)))
		}
		state, rel := hgPathState(p, proj, cfg)
		switch state {
		case "policy":
			return true
		case "protected":
			// All of .git is protected on edits; Legion's part of it is its state.
			if hgIsUserState(p) || hgUnderGitLegion(p, proj) {
				return true
			}
		case "frozen":
			if hgFrozenRecord(rel) {
				return true
			}
		case "escape":
			real := filepath.ToSlash(hgRealpath(p))
			if hgIsUserState(real) || hgUnderGitLegion(real, proj) {
				return true
			}
		}
	}
	return false
}

// hgTextFlags take a text for a reader or a name to leave out, never a path the
// command writes.
var hgTextFlags = hgSet("--body", "--title", "--notes", "--message", "--subject", "--description", "--comment", "--reason", "--prompt",
	"--exclude", "--exclude-dir", "--ignore", "--ignore-path")

// hgPathWords are the arguments that may name a path: not the value of a text
// flag, and not the program an interpreter is given. A shell's program is read
// as commands of its own (gate_exec.go). A program in another language is not
// read in any form, inline, in a document or in a file: Legion protects its
// state from commands, and does not police programs.
func hgPathWords(e ShellEntry) []string {
	lang, program, inline := hgInlineProgram(e)
	var out []string
	for i, w := range e.Argv {
		if i > 0 && (hgTextFlags[e.Argv[i-1]] || e.Exe == "git" && e.Argv[i-1] == "-m") {
			continue
		}
		if name, _, joined := strings.Cut(w, "="); joined && hgTextFlags[name] {
			continue
		}
		if inline && hgTakesRest(lang) && hgInlineFlag(lang, w) {
			break
		}
		if inline && w == program {
			continue
		}
		out = append(out, w)
	}
	return out
}

var hgChangesDir = hgSet("cd", "chdir", "pushd", "set-location", "sl")

// hgProtectedWrite reports whether a command writes Legion's own state or
// policy. Every other file a command writes is the host's to protect (22D-1);
// the edit guard keeps its wider list for edits.
func hgProtectedWrite(entries []ShellEntry, proj, cwd string, cfg map[string]any) bool {
	if proj == "" {
		proj = cwd
	}
	start := []string{proj}
	if cwd != "" && cwd != proj && filepath.IsAbs(filepath.FromSlash(cwd)) {
		start = append(start, cwd)
	}
	dirs := start
	at := func(from []string, to string) []string {
		out := append([]string(nil), start...)
		for _, dir := range from {
			if hgIsAbsSlash(to) {
				dir = to
			} else {
				dir = filepath.Join(dir, filepath.FromSlash(hgSlash(to)))
			}
			if !hgIn(out, dir) && len(out) < 8 {
				out = append(out, dir)
			}
		}
		return out
	}
	for _, e := range entries {
		if hgChangesDir[e.Exe] {
			if plain := hgPlainArgs(e.Argv); len(plain) == 1 {
				dirs = at(dirs, plain[0])
			}
		}
		here := dirs
		if e.Exe == "git" {
			for i := 0; i+1 < len(e.Argv) && strings.HasPrefix(e.Argv[i], "-"); i++ {
				if e.Argv[i] == "-C" {
					here = at(here, e.Argv[i+1])
				}
				if e.Argv[i] == "-C" || e.Argv[i] == "-c" {
					i++
				}
			}
		}
		words := append([]string(nil), e.Redirs...)
		if hgArgsWrite(e) {
			words = append(words, hgPathWords(e)...)
			for _, t := range hgTokenSplit.Split(e.Text, -1) {
				if strings.Contains(t, "\\") {
					words = append(words, t)
				}
			}
		}
		for _, w := range words {
			if hgPolicyHit(w, here, proj, cfg) {
				return true
			}
		}
		for _, w := range hgWriteTargets(e) {
			if w != "" && !strings.HasPrefix(w, "-") && hgOwnState(hgSlash(w), here, proj, cfg) {
				return true
			}
		}
	}
	return false
}

var (
	hgConfigWrites = hgSet("--add", "--unset", "--unset-all", "--replace-all", "--rename-section", "--remove-section", "--edit", "-e")
	hgConfigReads  = hgSet("--get", "--get-all", "--get-regexp", "--get-urlmatch", "--list", "-l")
	hgConfigVerbs  = map[string]bool{"get": true, "list": true, "set": false, "unset": false, "edit": false, "rename-section": false, "remove-section": false}
)

// hgGitConfigReads reports whether git config only reads: it lists, gets, or
// names a setting without a value for it.
func hgGitConfigReads(args []string) bool {
	reads := false
	for _, a := range args {
		if hgConfigWrites[a] {
			return false
		}
		reads = reads || hgConfigReads[a]
	}
	plain := hgDropValues(args, hgSet("--file", "-f", "--blob", "--type", "--default", "--comment", "--value"))
	if len(plain) > 0 {
		if verb, known := hgConfigVerbs[plain[0]]; known {
			return verb
		}
	}
	return reads || len(plain) <= 1
}

// hgNoVerify is how one git subcommand spells --no-verify: the shortest prefix
// git takes for it (git refuses a shorter one as ambiguous), the short option if
// it has one, and the options whose value is the next word. attached lists the
// short options that take a value only in the same word, so -u leaves the next
// word an option of its own. Checked against git 2.54.
type hgNoVerify struct {
	prefix, short, attached string
	valued                  map[string]bool
}

var hgNoVerifyOf = map[string]hgNoVerify{
	"commit": {prefix: "--no-veri", short: "n", attached: "uS", valued: hgSet("-m", "-F", "-C", "-c", "-t", "-U", "--message", "--file", "--author", "--date",
		"--reuse-message", "--reedit-message", "--template", "--trailer", "--fixup", "--squash", "--cleanup", "--unified", "--inter-hunk-context", "--pathspec-from-file")},
	"push": {prefix: "--no-veri", valued: hgSet("-o", "--push-option", "--repo", "--receive-pack", "--exec", "--recurse-submodules")},
	// merge also has --no-verify-signatures, so only the whole word is the option.
	"merge":       {prefix: "--no-verify", attached: "S", valued: hgSet("-m", "-F", "-s", "-X", "--message", "--file", "--strategy", "--strategy-option", "--into-name", "--cleanup")},
	"am":          {prefix: "--no-v", short: "n", attached: "S", valued: hgSet("-C", "-p", "--whitespace", "--directory", "--exclude", "--include", "--patch-format", "--quoted-cr", "--empty")},
	"rebase":      {prefix: "--no-veri", attached: "Sr", valued: hgSet("-C", "-s", "-X", "-x", "--exec", "--onto", "--whitespace", "--strategy", "--strategy-option", "--empty", "--trailer")},
	"cherry-pick": {prefix: "--no-verify", attached: "S", valued: hgSet("-m", "-X", "--mainline", "--strategy", "--strategy-option", "--cleanup", "--empty")},
}

// hgSkipsHooks reports whether the arguments of a git subcommand carry
// --no-verify where git reads an option: not in a value, and not after --.
func hgSkipsHooks(sub string, args []string) bool {
	o, ok := hgNoVerifyOf[sub]
	if !ok {
		return false
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return false
		case strings.HasPrefix(a, "--"):
			if strings.HasPrefix("--no-verify", a) && strings.HasPrefix(a, o.prefix) {
				return true
			}
			if o.valued[a] {
				i++
			}
		case strings.HasPrefix(a, "-"):
			// A cluster: letters up to the one that takes a value.
			for j := 1; j < len(a); j++ {
				letter := a[j : j+1]
				if letter == o.short {
					return true
				}
				if o.valued["-"+letter] {
					if j == len(a)-1 {
						i++
					}
					break
				}
				if strings.Contains(o.attached, letter) {
					break
				}
			}
		}
	}
	return false
}

// hgHookBypass is bash_gate._hook_bypass.
func hgHookBypass(entries []ShellEntry, view hgExecText) string {
	if view.husky {
		return "Hook bypass."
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
		if g.sub == "config" && !hgGitConfigReads(g.args) {
			for _, a := range g.args {
				if strings.ToLower(a) == "core.hookspath" {
					return "Changes the hooks path."
				}
			}
		}
		if hgSkipsHooks(g.sub, g.args) {
			return "Skips the git hooks."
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
	if hgProtectedWrite(code, env.ProjectRoot, env.Cwd, cfg) {
		return hgGateDeny(ctx, db, env, "This command writes Legion's own state or policy. Only Legion's tools write the state; ask the owner to change policy.", "protected"), true
	}
	return HookResult{}, false
}
