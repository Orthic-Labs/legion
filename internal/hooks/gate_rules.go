package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/delivery"
	"github.com/Orthic-Labs/legion/internal/state"
)

// This file ports core/hooks/bash_gate.py's rules (everything except build
// admission and the delivery/push ladder policy, which live elsewhere).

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

// hgCatastrophic are the rules that read the shape of the command line. What a
// command deletes, formats or overwrites is read from its words by
// hgCatastrophicWhy, once the quoting is resolved.
var hgCatastrophic = []hgGateRule{
	{hgRx(`(?i):\(\)\s*\{\s*:\|:&\s*\};:`), "Fork bomb."},
}

var hgHookBypassText = hgRx(`(?i)\bcore\.hooksPath\b`)
var hgHookBypassGit = hgRx(`(?i)\bgit\b[^;&|\n]*\b(config|-c)\b`)
var hgHooksPathCfg = hgRx(`(?i)^core\.hookspath\s*=`)
var hgShortNoVerify = hgRx(`^-[a-zA-Z]*n[a-zA-Z]*$`)

// hgHidden are the rules that read the text of a command. A download piped
// into an interpreter and an interpreter one-liner that deletes files are read
// from the command's words and its inline programs, in hgHiddenExec.
var hgHidden = []hgGateRule{
	{hgRx(`(?is)\bbase64\s+(-d|--decode|-D)\b[^;&]*\|\s*(sudo\s+)?(ba|z|da)?sh\b|\|\s*(ba|z)?sh\s+-c\s+"?\$\(`), "Runs a decoded command, which hides what runs."},
	{hgRx(`(?is)\beval\s+["']?\$\(.*(base64|xxd|openssl)`), "Evaluates decoded text."},
	{hgRx(`(?is)\bxxd\s+-r[^|;]*\|\s*(sudo\s+)?(ba|z)?sh\b`), "Runs a decoded command, which hides what runs."},
	{hgRx(`(?is)\b(iex|Invoke-Expression)\b[^;&\n]*(DownloadString|FromBase64String|Invoke-WebRequest|iwr|irm)`), "Evaluates downloaded or decoded text."},
}

const (
	hgRemoteWhy   = "Pipes a remote script into an interpreter."
	hgOneLinerWhy = "Deletes or moves files through an inline interpreter program."
)

var hgSymlinkText = hgRx(`(?i)\bmklink\b|-ItemType\s+['"]?(SymbolicLink|Junction|HardLink)|\bos\.symlink\b|\bsymlinkSync\b|\bln\s+(-\w*s\w*|--symbolic)\b`)
var hgSymlinkFlag = hgRx(`^-[a-zA-Z]*s[a-zA-Z]*$`)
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
var hgCmdlets = hgSet("set-content", "sc", "add-content", "ac", "out-file", "tee-object", "new-item", "ni", "copy-item", "cpi", "move-item", "mi", "rename-item", "ren", "remove-item", "ri", "clear-content")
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

var hgCommitAll = hgRx(`\bgit\s+commit\b[^;&|]*(\s-[a-zA-Z]*a[a-zA-Z]*\b|\s--all\b|\s--include\b|\s-i\b|\s--\s)`)
var hgAddText = hgRx(`\bgit\s+(add|stage)\b`)

const (
	hgAddNone = iota
	hgAddPaths
	hgAddTracked
	hgAddTree
)

var hgMoveExes = map[string]bool{"cd": true, "chdir": true, "pushd": true, "popd": true, "set-location": true, "sl": true, "push-location": true, "pop-location": true}

// hgAddTargets is checks.add_targets: what the git add commands in a chain
// stage, as paths relative to proj. It reads the parsed entries, so quoting is
// already resolved. Anything it cannot resolve exactly (a whole-tree flag, a
// glob, pathspec magic, a variable, a pathspec file, another work tree, a
// directory change it cannot follow, or an add the parser did not surface)
// widens the scan to the tree.
func hgAddTargets(proj, cwd string, entries []ShellEntry, cmd string) (paths []string, mode int, forced bool) {
	base := proj
	if cwd != "" {
		base = cwd
	}
	// One directory has several spellings: an 8.3 short name on Windows
	// (RUNNER~1), a symlinked parent on macOS (/var -> /private/var). Paths
	// are compared in their real form, or a named file looks outside the
	// checkout and the whole tree is scanned.
	base, real := hgRealpath(base), hgRealpath(proj)
	adds, tracked, moved, followed := 0, false, false, 0
	for i, e := range entries {
		if hgMoveExes[e.Exe] {
			if dir, ok := hgLeadingCd(e, i, cmd, real); ok {
				base = dir
				followed = 1
			} else {
				moved = true
			}
			continue
		}
		parts := hgGitPartsOf(e)
		if parts.sub != "add" && parts.sub != "stage" {
			continue
		}
		adds++
		if moved || len(e.Argv) == 0 || e.Argv[0] != parts.sub {
			return nil, hgAddTree, forced
		}
		named, literal := 0, false
		for _, a := range parts.args {
			if !literal && strings.HasPrefix(a, "-") && a != "-" {
				switch {
				case a == "--":
					literal = true
				case a == "--all" || a == "--no-ignore-removal" || strings.HasPrefix(a, "--pathspec-from-file"):
					return nil, hgAddTree, forced
				case a == "--update":
					tracked = true
					named++
				case a == "--force":
					forced = true
				case strings.HasPrefix(a, "--"):
				case strings.Contains(a, "A"):
					return nil, hgAddTree, forced
				default:
					if strings.Contains(a, "f") {
						forced = true
					}
					if strings.Contains(a, "u") {
						tracked = true
						named++
					}
				}
				continue
			}
			if a == "." || strings.HasPrefix(a, ":") || strings.ContainsAny(a, "*?[$`~") {
				return nil, hgAddTree, forced
			}
			full := a
			if !filepath.IsAbs(full) {
				full = filepath.Join(base, a)
			}
			rel, err := filepath.Rel(real, full)
			if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return nil, hgAddTree, forced
			}
			paths = append(paths, rel)
			named++
		}
		if named == 0 {
			tracked = true
		}
	}
	bare := hgQuoted.ReplaceAllString(cmd, "")
	switch {
	case adds == 0 && len(hgAddText.FindAllString(bare, -1)) == 0:
		return nil, hgAddNone, false
	case adds < len(hgAddText.FindAllString(bare, -1)) || len(hgMoveText.FindAllString(bare, -1)) > followed:
		return nil, hgAddTree, forced
	case tracked && len(paths) > 0:
		return nil, hgAddTree, forced
	case tracked:
		return nil, hgAddTracked, forced
	}
	return paths, hgAddPaths, forced
}

// hgQuoted is a quoted span of a command: a message or a path, never a command word.
var hgQuoted = hgRx(`"(?:[^"\\]|\\.)*"|'[^']*'`)

var hgMoveText = hgRx(`(?i)(^|[\s;&|(){}])(cd|chdir|pushd|popd|set-location)\s`)

var hgCommitValueFlags = map[string]bool{"--message": true, "--file": true, "--author": true, "--date": true, "--template": true, "--reuse-message": true, "--reedit-message": true, "--fixup": true, "--squash": true, "--cleanup": true, "--trailer": true}

// hgCommitTakesTracked reports a git commit that records working-tree content
// the index does not hold yet: -a, --include, --only, or named paths.
func hgCommitTakesTracked(entries []ShellEntry) bool {
	for _, e := range entries {
		parts := hgGitPartsOf(e)
		if parts.sub != "commit" {
			continue
		}
		literal := false
		for i := 0; i < len(parts.args); i++ {
			a := parts.args[i]
			switch {
			case literal:
				return true
			case a == "--":
				literal = true
			case a == "--all" || a == "--include" || a == "--only":
				return true
			case strings.HasPrefix(a, "--"):
				if hgCommitValueFlags[a] {
					i++
				}
			case strings.HasPrefix(a, "-") && len(a) > 1:
				for j, c := range a[1:] {
					if c == 'u' || c == 'S' {
						break
					}
					if c == 'a' || c == 'i' || c == 'o' {
						return true
					}
					if strings.ContainsRune("mFCct", c) {
						if j == len(a)-2 {
							i++
						}
						break
					}
				}
			default:
				return true
			}
		}
	}
	return false
}

var hgClassARx = hgRx(`^gate\s+preflight\b`)

var hgPythonStyleSuffix = hgRx(`\.(py|cmd|exe)$`)

func hgGateOut(decision, reason, code, contextText string) HookResult {
	r := HookResult{Decision: decision, Context: contextText}
	if reason != "" {
		r.Reason = hgGatePrefix + reason
	}
	r.Code = code
	return r
}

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

// hgEntryWrites is bash_gate._entry_writes: a redirect or a writing command.
func hgEntryWrites(e ShellEntry) bool {
	return len(e.Redirs) > 0 || hgArgsWrite(e)
}

func hgPolicyHit(token, proj string, cfg map[string]any) bool {
	t := strings.ReplaceAll(token, "\\", "/")
	if !strings.Contains(strings.ToLower(t), "legion") {
		return false
	}
	if hgPolicyRx.MatchString(t) {
		return true
	}
	state, _ := hgPathState(t, proj, cfg)
	return state == "policy" || state == "escape"
}

// hgProtectedWrite is bash_gate._protected_write. frozenRel is non-empty when
// the write hits a frozen path.
func hgProtectedWrite(entries []ShellEntry, proj string, cfg map[string]any) (hit bool, frozenRel string) {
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
				return true, ""
			}
		}
		for _, t := range hgWriteTargets(e) {
			if t == "" || strings.HasPrefix(t, "-") {
				continue
			}
			state, rel := hgPathState(strings.ReplaceAll(t, "\\", "/"), proj, cfg)
			switch state {
			case "policy", "protected", "escape":
				return true, ""
			case "frozen":
				return true, rel
			}
		}
	}
	return false, ""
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

// hgHiddenExec reads the executable text of a command (view) for code that
// hides what runs. A download piped into an interpreter is refused when the
// interpreter takes its program from that pipe; when it has a program of its
// own the pipe is data, and the program is read for what it does with it.
func hgHiddenExec(view hgExecText, entries []ShellEntry) string {
	inline := false
	for _, text := range view.shell {
		program, data := hgRemotePipe(text)
		if program {
			return hgRemoteWhy
		}
		inline = inline || data
	}
	for _, text := range view.shell {
		for _, r := range hgHidden {
			if r.rx.MatchString(text) {
				return r.why
			}
		}
	}
	if inline {
		// The interpreter has a program of its own, but if that program reads
		// the pipe as code (source /dev/stdin, "$(cat)") the download runs.
		for _, e := range entries {
			if (e.Exe == "source" || e.Exe == ".") && hgStdinIsProgram(e.Exe, e.Argv) {
				return hgRemoteWhy
			}
		}
		for _, text := range view.shell {
			if hgSubStdin.MatchString(text) {
				return hgRemoteWhy
			}
		}
		for _, p := range view.progs {
			if hgSubStdin.MatchString(p.text) {
				return hgRemoteWhy
			}
		}
	}
	for _, p := range view.progs {
		if inline && !p.stdin && hgStdinExec.MatchString(p.text) {
			return hgRemoteWhy
		}
		if hgProgDestructive(p) {
			return hgOneLinerWhy
		}
	}
	for _, text := range view.shell {
		if hgUndecodableEncoded(text) {
			return "An encoded command that cannot be decoded hides what runs."
		}
	}
	for _, e := range entries {
		if hgUndecodableCommand(e) {
			return "An encoded command that cannot be decoded hides what runs."
		}
	}
	return ""
}

func hgSymlink(entries []ShellEntry, view hgExecText) bool {
	for _, e := range entries {
		if e.Exe == "ln" {
			for _, a := range e.Argv {
				if a == "--symbolic" || hgSymlinkFlag.MatchString(a) {
					return true
				}
			}
		}
		if e.Exe == "mklink" || hgLinkCommand(e) {
			return true
		}
	}
	for _, text := range view.shell {
		if hgSymlinkText.MatchString(text) {
			return true
		}
	}
	for _, p := range view.progs {
		if hgSymlinkProg.MatchString(hgStripLiterals(p.lang, p.text)) {
			return true
		}
	}
	return false
}

// hgPushTarget is checks.push_target.
type hgPushTarget struct {
	del, force, lease, tags bool
	src, remote             string
	refspecs                []string
}

func hgPushTargetOf(e ShellEntry) hgPushTarget {
	argv := e.Argv
	i := 0
	for i < len(argv) && argv[i] != "push" {
		switch argv[i] {
		case "-C", "-c", "--git-dir", "--work-tree", "--namespace":
			i++
		}
		i++
	}
	var args []string
	if i+1 <= len(argv) {
		args = argv[min(i+1, len(argv)):]
	}
	var flags, pos []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
		} else {
			pos = append(pos, a)
		}
	}
	t := hgPushTarget{}
	t.del = hgIn(flags, "--delete") || hgIn(flags, "-d")
	if !t.del {
		for k := 1; k < len(pos); k++ {
			if strings.HasPrefix(pos[k], ":") {
				t.del = true
			}
		}
	}
	force := hgIn(flags, "--force") || hgIn(flags, "-f")
	for _, p := range pos {
		if strings.HasPrefix(p, "+") {
			force = true
		}
	}
	for _, f := range flags {
		if strings.HasPrefix(f, "--force-with-lease") {
			t.lease = true
		}
	}
	t.force = force && !t.lease
	if len(pos) > 1 {
		t.refspecs = pos[1:]
	}
	for _, spec := range t.refspecs {
		s := strings.TrimLeft(spec, "+")
		t.src = strings.SplitN(s, ":", 2)[0]
		break
	}
	t.tags = hgIn(flags, "--tags")
	if len(pos) > 0 {
		t.remote = pos[0]
	}
	return t
}

func hgProtectedBranchPush(t hgPushTarget, branch string, protected []string) bool {
	if !t.force {
		return false
	}
	var names []string
	for _, spec := range t.refspecs {
		parts := strings.Split(strings.TrimLeft(spec, "+"), ":")
		names = append(names, parts[len(parts)-1])
	}
	if len(names) == 0 {
		names = []string{branch}
	}
	for _, n := range names {
		if hgIn(protected, n) {
			return true
		}
	}
	return false
}

// ---- git helpers ----------------------------------------------------------

func hgGit(ctx context.Context, dir string, timeout time.Duration, args ...string) string {
	if dir == "" {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if out, ok := state.RepoFact(ctx, dir, args); ok {
		return out
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func hgIsRecursive(e ShellEntry) bool {
	argv := make([]string, len(e.Argv))
	for i, a := range e.Argv {
		argv[i] = strings.ToLower(a)
	}
	switch e.Exe {
	case "rm":
		rx := hgRx(`^-[a-z]*r[a-z]*$`)
		for _, a := range argv {
			if rx.MatchString(a) || a == "--recursive" {
				return true
			}
		}
	case "rd", "rmdir", "del", "erase":
		return hgIn(argv, "/s")
	case "remove-item", "ri":
		return hgIn(argv, "-recurse") || hgIn(argv, "-r")
	}
	return false
}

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

// hgSecretInDiff is checks.secret_in_diff.
func hgSecretInDiff(diff string) (name, sample string, found bool) {
	return delivery.SecretInDiff(diff)
}

// hgStagedSecret is checks.staged_secret.
func hgStagedSecret(ctx context.Context, proj, cwd string, entries []ShellEntry, cmd string) (string, string, bool) {
	diff := hgGit(ctx, proj, 8*time.Second, "diff", "--cached", "-U0", "--no-color")
	paths, mode, forced := hgAddTargets(proj, cwd, entries, cmd)
	if hgCommitAll.MatchString(cmd) || hgCommitTakesTracked(entries) || mode == hgAddTracked || mode == hgAddTree {
		diff += hgGit(ctx, proj, 8*time.Second, "diff", "-U0", "--no-color")
	} else if mode == hgAddPaths {
		diff += hgGit(ctx, proj, 8*time.Second, append([]string{"diff", "-U0", "--no-color", "--"}, paths...)...)
	}
	if mode == hgAddTree || mode == hgAddPaths {
		others := []string{"ls-files", "-z", "--others"}
		if !forced || mode == hgAddTree {
			others = append(others, "--exclude-standard")
		}
		if mode == hgAddPaths {
			others = append(append(others, "--"), paths...)
		}
		files := strings.Split(hgGit(ctx, proj, 8*time.Second, others...), "\x00")
		if len(files) > 200 {
			files = files[:200]
		}
		for _, f := range files {
			if f == "" {
				continue
			}
			p := filepath.Join(proj, f)
			info, err := os.Stat(p)
			if err != nil || info.Size() >= 200000 {
				continue
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			lines := strings.Split(string(raw), "\n")
			for i := range lines {
				lines[i] = "+" + lines[i]
			}
			diff += "\n" + strings.Join(lines, "\n")
		}
	}
	return hgSecretInDiff(diff)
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

// hgStagedScopeProblem is checks.staged_scope_problem.
func hgStagedScopeProblem(ctx context.Context, db *sql.DB, proj string, cfg map[string]any, cmd string) (reason, code string) {
	if !cfgBool(cfg, "checks.drift", true) {
		return "", ""
	}
	fz := hgGuardValue(ctx, db, "freeze")
	planPath, planText := "", ""
	if p := hgGuardValue(ctx, db, "plan"); p != "" {
		planPath = p
		full := p
		if !filepath.IsAbs(p) {
			full = filepath.Join(proj, p)
		}
		if raw, err := os.ReadFile(full); err == nil {
			planText = string(raw)
		}
	}
	var scope []string
	if db != nil {
		var scopeJSON string
		if err := db.QueryRowContext(ctx, "SELECT scope_json FROM tasks WHERE active = 1 LIMIT 1").Scan(&scopeJSON); err == nil {
			var parsed []any
			if json.Unmarshal([]byte(scopeJSON), &parsed) == nil {
				for _, g := range parsed {
					if s, ok := g.(string); ok {
						scope = append(scope, s)
					}
				}
			}
		}
	}
	if fz == "" && planText == "" && len(scope) == 0 {
		return "", ""
	}
	names := strings.Split(hgGit(ctx, proj, 8*time.Second, "diff", "--cached", "--name-only"), "\n")
	if hgCommitAll.MatchString(cmd) {
		names = append(names, strings.Split(hgGit(ctx, proj, 8*time.Second, "diff", "--name-only"), "\n")...)
	}
	seen := map[string]bool{}
	var sorted []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n != "" && !seen[n] {
			seen[n] = true
			sorted = append(sorted, n)
		}
	}
	sort.Strings(sorted)
	var outside []string
	for _, p := range sorted {
		switch {
		case strings.HasPrefix(p, ".legion/"):
			continue
		case fz != "" && !(p == fz || strings.HasPrefix(p, strings.TrimRight(fz, "/")+"/")):
			outside = append(outside, p)
		case hgTestPath.MatchString(p) || hgLockfile.MatchString(p):
			continue
		case planText != "" && !hgMentioned(p, planText):
			outside = append(outside, p)
		case planText == "" && len(scope) > 0 && !hgInTaskScope(p, scope):
			outside = append(outside, p)
		}
	}
	if len(outside) == 0 {
		return "", ""
	}
	shown := strings.Join(outside[:min(6, len(outside))], ", ")
	if len(outside) > 6 {
		shown += fmt.Sprintf(" and %d more", len(outside)-6)
	}
	where := "the active task scope"
	if planPath != "" {
		where = planPath
	}
	if fz != "" {
		for _, o := range outside {
			if !(o == fz || strings.HasPrefix(o, strings.TrimRight(fz, "/")+"/")) {
				where = fmt.Sprintf("the freeze on `%s/`", strings.TrimRight(fz, "/"))
				break
			}
		}
	}
	return fmt.Sprintf("This commit stages files outside %s: %s. Commit only the related change: unstage the rest with git restore --staged, or ask the owner to widen the scope.", where, shown), "scope"
}

// hgRawOwner is checks.raw_owner.
func hgRawOwner(cfg map[string]any) string {
	owner := cfgString(cfg, "gate.raw_build_owner")
	if owner != "" && owner != "auto" {
		return owner
	}
	home := hgHomeDir()
	if home == "" {
		return "legion"
	}
	for _, name := range []string{filepath.Join(".claude", "settings.json"), filepath.Join(".codex", "hooks.json")} {
		if raw, err := os.ReadFile(filepath.Join(home, name)); err == nil && strings.Contains(string(raw), "build-control-policy") {
			return "build-control-policy"
		}
	}
	return "legion"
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

func hgGateDeny(ctx context.Context, db *sql.DB, env Envelope, reason, code, why string) HookResult {
	hgGateLog(ctx, db, env, "deny", code)
	if why != "" {
		reason += " " + why
	}
	return hgGateOut("deny", reason, code, "")
}

// hgRunGateRules runs bash_gate.handle's rules in their original order, up to
// and including the checks that need no ladder state. handled is false when
// no rule decided and the caller continues with build admission.
func hgRunGateRules(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any, entries []ShellEntry, text string) (result HookResult, handled bool) {
	proj := env.ProjectRoot
	if proj == "" {
		proj = env.Cwd
	}
	// One read of the command decides the blocking rules: what it executes, not
	// the data it carries. Code handed to an interpreter is part of it.
	view := hgExecView(text, entries)
	code := append(append([]ShellEntry(nil), entries...), view.entries...)
	if why := hgDestructiveWhy(code, view); why != "" {
		return hgGateDeny(ctx, db, env, why+" Blocked by policy; ask the owner to run it themselves if it is truly intended.", "destructive", ""), true
	}
	if why := hgHookBypass(code, view); why != "" {
		return hgGateDeny(ctx, db, env, why+" Fix the hook failure instead of bypassing the hook.", "hook_bypass", ""), true
	}
	if why := hgHiddenExec(view, code); why != "" {
		return hgGateDeny(ctx, db, env, why+" Do not hide the command in an encoding, a pipe or a one-liner; write the plain command.", "hidden_exec", ""), true
	}
	if hgSymlink(code, view) {
		return hgGateDeny(ctx, db, env, "Symbolic links, junctions and hard links are not allowed in this workspace.", "symlink", ""), true
	}
	if loosening := hgLoosen(code); loosening != "" {
		return hgGateDeny(ctx, db, env, "`"+loosening+"` loosens a guard or approves a blocked call. Only the owner does that: from their own terminal, or through the enrolled signer (rule changes).", "loosen", ""), true
	}
	if hit, frozenRel := hgProtectedWrite(code, proj, cfg); hit {
		if frozenRel != "" {
			return hgGateDeny(ctx, db, env, hgFrozenReason(frozenRel, proj), "frozen_path", ""), true
		}
		return hgGateDeny(ctx, db, env, "This command writes Legion's own state, policy or a protected file. Only Legion's tools write the state; ask the owner to change policy.", "protected", ""), true
	}
	owner := hgRawOwner(cfg)
	for _, item := range cfgList(cfg, "gate.rules") {
		rule, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if o, _ := rule["owner"].(string); o == "build" && owner == "build-control-policy" {
			continue
		}
		match, _ := rule["match"].(string)
		if match == "" {
			continue
		}
		rx, err := regexp.Compile(match)
		if err != nil || !hgMatchesCode(rx, view) {
			continue
		}
		decision := "ask"
		if d, _ := rule["decision"].(string); d == "deny" {
			decision = "deny"
		}
		reason, _ := rule["reason"].(string)
		if reason == "" {
			reason = fmt.Sprintf("Matches the repository rule `%s`.", match)
		}
		hgGateLog(ctx, db, env, decision, "gate_rule")
		return hgGateOut(decision, reason, "gate_rule", ""), true
	}
	hasPush := false
	for _, e := range entries {
		if g := hgGitPartsOf(e); g.ok && g.sub == "push" {
			hasPush = true
		}
	}
	if hasPush {
		branch := strings.TrimSpace(hgGit(ctx, proj, 5*time.Second, "rev-parse", "--abbrev-ref", "HEAD"))
		protected := cfgStrings(cfg, "gate.protected_branches")
		for _, e := range entries {
			if g := hgGitPartsOf(e); g.ok && g.sub == "push" {
				t := hgPushTargetOf(e)
				if hgProtectedBranchPush(t, branch, protected) {
					return hgGateDeny(ctx, db, env, fmt.Sprintf("Force push to a protected branch (%s). Push a feature branch and open a pull request instead.", strings.Join(protected, ", ")), "protected_branch", ""), true
				}
			}
		}
	}
	hasCommit := false
	for _, e := range entries {
		if g := hgGitPartsOf(e); g.ok && g.sub == "commit" {
			hasCommit = true
			break
		}
	}
	if hasCommit && cfgBool(cfg, "gate.secret_scan_on_commit", true) {
		if name, sample, found := hgStagedSecret(ctx, hgCommitCheckout(ctx, proj, env.Cwd, entries), env.Cwd, entries, text); found {
			return hgGateDeny(ctx, db, env, fmt.Sprintf("This commit would include a likely %s (%s). Remove it, move it to an environment variable or secret store, and ignore the file.", name, sample), "secret_scan", ""), true
		}
	}
	if hasCommit {
		if reason, code := hgStagedScopeProblem(ctx, db, proj, cfg, text); reason != "" {
			return hgGateDeny(ctx, db, env, reason, code, ""), true
		}
	}
	pushResult, denied := hgDeliveryAndPushRules(ctx, db, env, proj, cfg, entries)
	if denied {
		return pushResult, true
	}
	if owner == "legion" {
		if problem := hgGoQAProblem(entries); problem != "" {
			return hgGateDeny(ctx, db, env, problem, "build_admission", ""), true
		}
	}
	// Not handled: pushResult carries only a warning for a push that went out unchecked.
	return pushResult, false
}

// hgLeadingCd is the directory a command's leading `cd <absolute dir>` moves
// to, in its real form. A `~` inside a name is a Windows 8.3 short name
// (C:/Users/RUNNER~1): it is trusted only once it resolves to an existing
// directory inside the checkout. Any other dynamic word is not followed.
func hgLeadingCd(e ShellEntry, i int, cmd, realProj string) (string, bool) {
	if i != 0 || e.Exe != "cd" || len(e.Argv) != 1 || !strings.HasPrefix(strings.TrimSpace(cmd), "cd ") {
		return "", false
	}
	dir := e.Argv[0]
	if !filepath.IsAbs(dir) || strings.ContainsAny(dir, "$`*?[") {
		return "", false
	}
	if !strings.Contains(dir, "~") {
		return hgRealpath(dir), true
	}
	r, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", false
	}
	if info, err := os.Stat(r); err != nil || !info.IsDir() {
		return "", false
	}
	rel, err := filepath.Rel(realProj, r)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return r, true
}
