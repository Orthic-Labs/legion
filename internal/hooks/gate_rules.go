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

var hgCatastrophic = []hgGateRule{
	{hgRx(`(?i)\brm\s+(-\w*\s+)*-\w*[rR]\w*\s+(-\w+\s+)*(--no-preserve-root\s+)?(/|/\*|~|~/|\$HOME|\$\{HOME\}|/(etc|usr|var|bin|boot|lib|opt|home|Users))(\s|$|/\s|/\*)`),
		"Recursive delete of the filesystem root, home or a system directory."},
	{hgRx(`(?i)\bmkfs(\.\w+)?\b|\bdd\s+[^|;]*\bof=/dev/(sd|nvme|disk|hd)`), "Writes to a raw disk device."},
	{hgRx(`(?i):\(\)\s*\{\s*:\|:&\s*\};:`), "Fork bomb."},
	{hgRx(`(?i)\bchmod\s+(-\w+\s+)*-R\s+0?777\s+/(\s|$)`), "Makes the whole filesystem world-writable."},
	{hgRx(`(?i)>\s*/dev/(sd|nvme|disk)\w*`), "Overwrites a disk device."},
	{hgRx(`(?i)\b(Format-Volume|Clear-Disk|diskpart)\b|(^|[;&|]\s*)format\s+[A-Za-z]:`), "Formats or wipes a disk."},
	{hgRx(`(?i)\b(Remove-Item|ri|rm|del|erase)\b[^;&|\n]*-Recurse[^;&|\n]*\s['"]?([A-Za-z]:[\\/]?|[\\/]|~[\\/]?|\$HOME|\$env:(USERPROFILE|SystemRoot|windir))['"]?(\s|$)`),
		"Recursive delete of a drive root, the home directory or a system directory."},
	{hgRx(`(?i)\b(rd|rmdir)\s+/s\b[^;&|\n]*\s['"]?[A-Za-z]:[\\/]?['"]?(\s|$)`), "Recursive delete of a drive root."},
}

var hgHookBypassText = hgRx(`(?i)\bHUSKY\s*=\s*0\b|\bcore\.hooksPath\b`)
var hgHookBypassGit = hgRx(`(?i)\bgit\b[^;&|\n]*\b(config|-c)\b`)
var hgHooksPathCfg = hgRx(`(?i)^core\.hookspath\s*=`)
var hgShortNoVerify = hgRx(`^-[a-zA-Z]*n[a-zA-Z]*$`)

var hgHidden = []hgGateRule{
	{hgRx(`(?is)\b(curl|wget|iwr|irm|Invoke-WebRequest|Invoke-RestMethod)\b[^|;\n]*\|\s*(sudo\s+)?((ba|z|da|k)?sh|python3?|node|perl|ruby|iex|Invoke-Expression|pwsh|powershell)\b`), "Pipes a remote script into an interpreter."},
	{hgRx(`(?is)\bbase64\s+(-d|--decode|-D)\b[^;&]*\|\s*(sudo\s+)?(ba|z|da)?sh\b|\|\s*(ba|z)?sh\s+-c\s+"?\$\(`), "Runs a decoded command, which hides what runs."},
	{hgRx(`(?is)\beval\s+["']?\$\(.*(base64|xxd|openssl)`), "Evaluates decoded text."},
	{hgRx(`(?is)\bxxd\s+-r[^|;]*\|\s*(sudo\s+)?(ba|z)?sh\b`), "Runs a decoded command, which hides what runs."},
	{hgRx(`(?is)\b(iex|Invoke-Expression)\b[^;&\n]*(DownloadString|FromBase64String|Invoke-WebRequest|iwr|irm)`), "Evaluates downloaded or decoded text."},
	{hgRx(`(?is)\b(python3?|node|deno|bun|ruby|perl|php)\b[^|;&]*\s(-c|-e|--eval|-r)\s.*(rmtree|os\.remove|os\.unlink|\.unlink\(|unlinkSync|rmSync|rmdirSync|\bfs\.rm\b|rm_rf|FileUtils\.rm|File\.delete|shutil\.move|os\.rename|truncate|DROP\s+TABLE)`), "Deletes or moves files through an interpreter one-liner."},
}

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
var hgSafeRm = hgSet("node_modules", "dist", "build", "out", ".cache", "cache", "target", "__pycache__", "coverage", ".next", ".nuxt", ".turbo",
	".parcel-cache", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".tox", ".venv", "venv", "tmp", ".tmp", ".gradle", ".dart_tool",
	".svelte-kit", "storybook-static", ".expo", "logs")
var hgRmExes = hgSet("rm", "rmdir", "rd", "del", "erase", "remove-item", "ri")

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
	adds, tracked, moved, followed := 0, false, false, 0
	for i, e := range entries {
		if hgMoveExes[e.Exe] {
			if i == 0 && e.Exe == "cd" && len(e.Argv) == 1 && filepath.IsAbs(e.Argv[0]) && !strings.ContainsAny(e.Argv[0], "$`*?[~") && strings.HasPrefix(strings.TrimSpace(cmd), "cd ") {
				base = filepath.Clean(e.Argv[0])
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
			rel, err := filepath.Rel(proj, full)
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

var hgXargsRm = hgRx(`\bxargs\b[^|;&]*\brm\b`)
var hgClassARx = hgRx(`^(rightkit-host-gate|gate\s+run)\b[^\n]*--to[ =]check\b`)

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

func hgLgTool(e ShellEntry) (string, []string) {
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
				return "lg-guard " + sub
			case "careful", "plan":
				if hgIn(words, "off") {
					return "lg-guard " + sub + " off"
				}
			}
		case "lg-task":
			switch sub {
			case "amend", "confirm", "off":
				return "lg-task " + sub
			case "close":
				if hgIn(words, "--force") {
					return "lg-task close --force"
				}
			case "new":
				if hgIn(words, "--replace") {
					return "lg-task new --replace"
				}
			}
		case "lg-install":
			if sub == "rollback" || sub == "uninstall" || hgIn(words, "--rollback") || hgIn(words, "--uninstall") {
				name := sub
				if name == "" {
					name = "rollback"
				}
				return "lg-install " + name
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
	switch e.Exe {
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

// hgHookBypass is bash_gate._hook_bypass.
func hgHookBypass(entries []ShellEntry, text string) string {
	if m := hgHookBypassText.FindString(text); m != "" {
		if strings.HasPrefix(strings.ToUpper(m), "HUSKY") || hgHookBypassGit.MatchString(text) {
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
		if g.sub == "config" {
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

func hgHiddenExec(text string) string {
	for _, r := range hgHidden {
		if r.rx.MatchString(text) {
			return r.why
		}
	}
	if hgUndecodableEncoded(text) {
		return "An encoded command that cannot be decoded hides what runs."
	}
	return ""
}

func hgSymlink(entries []ShellEntry, text string) bool {
	for _, e := range entries {
		if e.Exe == "ln" {
			for _, a := range e.Argv {
				if a == "--symbolic" || hgSymlinkFlag.MatchString(a) {
					return true
				}
			}
		}
		if e.Exe == "mklink" {
			return true
		}
	}
	return hgSymlinkText.MatchString(text)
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

// hgTreeStatus is checks.tree_status: tracked and untracked changes outside
// .legion.
func hgTreeStatus(ctx context.Context, proj string) (tracked, untracked []string) {
	out := hgGit(ctx, proj, 8*time.Second, "status", "--porcelain", "--untracked-files=all")
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimRight(ln, "\r")
		if len(ln) < 4 {
			continue
		}
		code, p := ln[:2], ln[3:]
		if i := strings.Index(p, " -> "); i >= 0 {
			p = p[i+4:]
		}
		p = strings.Trim(strings.TrimSpace(p), `"`)
		if strings.HasPrefix(p, ".legion/") || p == ".legion" {
			continue
		}
		if code == "??" {
			untracked = append(untracked, p)
		} else {
			tracked = append(tracked, p)
		}
	}
	return tracked, untracked
}

// hgBranchUnpushed is checks.branch_unpushed.
func hgBranchUnpushed(ctx context.Context, proj, branch string) bool {
	if strings.TrimSpace(hgGit(ctx, proj, 5*time.Second, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)) == "" {
		return false
	}
	return len(strings.Fields(hgGit(ctx, proj, 8*time.Second, "rev-list", "refs/heads/"+branch, "--not", "--remotes"))) > 0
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

func hgSafeTarget(t string) bool {
	t2 := strings.TrimRight(strings.ReplaceAll(t, "\\", "/"), "/")
	base := t2
	if i := strings.LastIndexByte(t2, '/'); i >= 0 {
		base = t2[i+1:]
	}
	return hgSafeRm[base] || strings.HasPrefix(t2, "/tmp/") || strings.HasPrefix(t2, "$TMPDIR") || strings.HasPrefix(t2, "${TMPDIR") ||
		strings.Contains(t2, "/tmp/") || strings.HasSuffix(base, ".log") || strings.HasSuffix(base, ".tmp") || strings.HasSuffix(base, ".pyc") ||
		strings.HasPrefix(base, "tmp")
}

var (
	hgForceFlag   = hgRx(`^-[a-zA-Z]*f`)
	hgDryRunShort = hgRx(`^-[a-zA-Z]*n`)
	hgDriveFlag   = hgRx(`^/[A-Za-z]$`)
	hgDeleteForce = hgRx(`^-[a-zA-Z]*D`)
)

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
	for _, c := range hgCatastrophic {
		if c.rx.MatchString(text) {
			return hgGateDeny(ctx, db, env, c.why+" Blocked by policy; ask the owner to run it themselves if it is truly intended.", "destructive", ""), true
		}
	}
	if why := hgHookBypass(entries, text); why != "" {
		return hgGateDeny(ctx, db, env, why+" Fix the hook failure instead of bypassing the hook.", "hook_bypass", ""), true
	}
	if why := hgHiddenExec(text); why != "" {
		return hgGateDeny(ctx, db, env, why+" Do not hide the command in an encoding, a pipe or a one-liner; write the plain command.", "hidden_exec", ""), true
	}
	if hgSymlink(entries, text) {
		return hgGateDeny(ctx, db, env, "Symbolic links, junctions and hard links are not allowed in this workspace.", "symlink", ""), true
	}
	if loosening := hgLoosen(entries); loosening != "" {
		return hgGateDeny(ctx, db, env, "`"+loosening+"` loosens a guard or approves a blocked call. Only the owner does that: from their own terminal, or through the enrolled signer (rule changes).", "loosen", ""), true
	}
	if hit, frozenRel := hgProtectedWrite(entries, proj, cfg); hit {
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
		if err != nil || !rx.MatchString(text) {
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
	if result, denied := hgDeliveryAndPushRules(ctx, db, env, proj, cfg, entries); denied {
		return result, true
	}
	if owner == "legion" {
		if problem := hgGoQAProblem(entries); problem != "" {
			return hgGateDeny(ctx, db, env, problem, "build_admission", ""), true
		}
	}
	return HookResult{}, false
}
