package hooks

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Install detection reads a command as an executable, a subcommand and a
// target, never as a substring. An attempt records the target it installed;
// only a later read-back of that same target, in the same repository,
// session and turn, satisfies it. Ports core/hooks/progress.py.

const (
	installAttemptReason = "Recorded: an install command ran this turn; no read-back of the installed version is recorded."
	installWarning       = "The message says installed; no read-back is recorded."
	installFallbackS     = 600
	installFlatCap       = 600
)

var (
	installTargetDirs = []string{"/applications/", "program files", "appdata", ".local/bin", "/usr/local/bin", ".cargo/bin"}
	installCopiers    = hgSet("cp", "mv", "ditto", "rsync", "install", "copy", "xcopy", "robocopy", "copy-item", "move-item")
	// Commands that only look at text, so a version or install word in their
	// arguments is data, never a read-back.
	installLookers = hgSet("grep", "egrep", "fgrep", "rg", "ag", "ack", "cat", "head", "tail", "less", "more", "sed", "awk",
		"find", "fd", "ls", "echo", "printf", "man", "which", "type", "wc", "sort", "diff", "tee", "select-string", "get-content")
	installHashers   = hgSet("shasum", "sha256sum", "sha512sum", "sha1sum", "b3sum", "md5sum", "md5", "get-filehash")
	installHedges    = hgSet("will", "ll", "not", "if", "once", "after", "before", "until", "no", "nothing", "never", "without")
	installSentence  = regexp.MustCompile(`[.!?;]`)
	installWord      = regexp.MustCompile(`[\p{L}\p{N}]+`)
	installRustRight = regexp.MustCompile(`(?m)^rustright-result (\{.*\})\s*$`)
)

type installData struct {
	Session string   `json:"session"`
	Turn    int64    `json:"turn"`
	Repo    string   `json:"repo"`
	Tokens  []string `json:"tokens,omitempty"`
	Flat    string   `json:"flat,omitempty"`
}

// installFailed reports whether the shell run did not succeed.
func installFailed(t *Tool) bool {
	if t.Failure || t.Interrupted || (t.IsError != nil && *t.IsError) {
		return true
	}
	if t.ExitCode != nil && *t.ExitCode != 0 {
		return true
	}
	if t.Output != nil && strings.Contains(*t.Output, "rustright-result") {
		for _, m := range installRustRight.FindAllStringSubmatch(*t.Output, -1) {
			var obj map[string]any
			if json.Unmarshal([]byte(m[1]), &obj) != nil {
				continue
			}
			if v, ok := obj["code"].(float64); ok && v != 0 {
				return true
			}
			if v, ok := obj["exit"].(float64); ok && v != 0 {
				return true
			}
			if s, ok := obj["signal"].(string); ok && s != "" {
				return true
			}
		}
	}
	return false
}

func installNonFlags(args []string) []string {
	var out []string
	for _, a := range args {
		if a != "" && !strings.HasPrefix(a, "-") {
			out = append(out, a)
		}
	}
	return out
}

// installBase is the lowercase file name of a path, without a package or
// binary extension.
func installBase(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	p = strings.TrimRight(p, "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		p = p[i+1:]
	}
	p = strings.ToLower(p)
	for _, ext := range []string{".app", ".apk", ".aab", ".pkg", ".msi", ".exe", ".dmg", ".zip", ".cmd", ".bat"} {
		p = strings.TrimSuffix(p, ext)
	}
	return p
}

// installFlagValue returns the value of -flag or --flag, as "-flag v" or
// "--flag=v".
func installFlagValue(args []string, names ...string) string {
	for i, a := range args {
		for _, n := range names {
			if a == n && i+1 < len(args) {
				return args[i+1]
			}
			if strings.HasPrefix(a, n+"=") {
				return strings.TrimPrefix(a, n+"=")
			}
		}
	}
	return ""
}

func installPackageName(dir string) string {
	f, err := os.Open(filepath.Join(dir, "Cargo.toml"))
	if err != nil {
		return ""
	}
	defer f.Close()
	in := false
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if strings.HasPrefix(line, "[") {
			in = line == "[package]"
			continue
		}
		if in && strings.HasPrefix(line, "name") {
			if _, v, ok := strings.Cut(line, "="); ok {
				return strings.ToLower(strings.Trim(strings.TrimSpace(v), "\"'"))
			}
		}
	}
	return ""
}

var cargoValueFlags = hgSet("--path", "--git", "--bin", "--example", "--root", "--version", "--vers", "--features", "-F", "--target",
	"--branch", "--tag", "--rev", "-j", "--jobs", "--index", "--registry", "--profile", "--target-dir", "--config", "--manifest-path")

func installCargoTokens(root string, args []string) []string {
	var tokens []string
	var path string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case strings.HasPrefix(a, "--"):
			name, val, hasVal := strings.Cut(a, "=")
			if cargoValueFlags[name] {
				if !hasVal && i+1 < len(args) {
					i++
					val = args[i]
				}
				switch name {
				case "--path":
					path = val
				case "--bin", "--example":
					tokens = append(tokens, strings.ToLower(val))
				}
			}
		case strings.HasPrefix(a, "-"):
			if cargoValueFlags[a] && i+1 < len(args) {
				i++
			}
		default:
			name, _, _ := strings.Cut(a, "@")
			tokens = append(tokens, strings.ToLower(name))
		}
	}
	if path != "" {
		dir := path
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
		if name := installPackageName(dir); name != "" {
			tokens = append(tokens, name)
		} else if b := installBase(abs(dir)); b != "" && b != "." {
			tokens = append(tokens, b)
		}
	}
	return tokens
}

func abs(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

func installDestIsTarget(dest string) bool {
	flat := strings.ToLower(strings.ReplaceAll(dest, "\\", "/"))
	for _, t := range installTargetDirs {
		if strings.Contains(flat, t) {
			return true
		}
	}
	return false
}

// installAttempt classifies one parsed command as an install and returns the
// names a read-back must mention. It returns false for anything that only
// mentions an install.
func installAttempt(e ShellEntry, root string) ([]string, bool) {
	args := e.Argv
	switch e.Exe {
	case "installer":
		for _, a := range args {
			switch strings.ToLower(a) {
			case "-pkginfo", "-dominfo", "-volinfo", "-query", "-help":
				return nil, false
			}
		}
		if pkg := installFlagValue(args, "-pkg", "-package"); pkg != "" {
			return []string{installBase(pkg)}, true
		}
	case "msiexec":
		for i, a := range args {
			if l := strings.ToLower(a); (l == "/i" || l == "/package" || l == "-i") && i+1 < len(args) {
				return []string{installBase(args[i+1])}, true
			}
		}
	case "right-ctl":
		nf := installNonFlags(args)
		if len(nf) > 0 {
			switch strings.ToLower(nf[0]) {
			case "install", "update", "upgrade", "setup":
				var tokens []string
				for _, a := range nf[1:] {
					tokens = append(tokens, installBase(a))
				}
				if len(tokens) == 0 {
					tokens = []string{"right-ctl"}
				}
				return tokens, true
			}
		}
	case "cargo":
		for len(args) > 0 && strings.HasPrefix(args[0], "+") {
			args = args[1:]
		}
		nf := installNonFlags(args)
		if len(nf) > 0 && strings.ToLower(nf[0]) == "install" {
			start := 0
			for i, a := range args {
				if a == nf[0] {
					start = i + 1
					break
				}
			}
			if tokens := installCargoTokens(root, args[start:]); len(tokens) > 0 {
				return tokens, true
			}
		}
	case "adb":
		rest := args
		for len(rest) > 1 && (rest[0] == "-s" || rest[0] == "-t" || rest[0] == "-H" || rest[0] == "-P") {
			rest = rest[2:]
		}
		nf := installNonFlags(rest)
		if len(nf) >= 2 && strings.ToLower(nf[0]) == "install" {
			return []string{installBase(nf[len(nf)-1])}, true
		}
	case "xcrun":
		nf := installNonFlags(args)
		if len(nf) >= 3 && strings.ToLower(nf[0]) == "simctl" && strings.ToLower(nf[1]) == "install" {
			return []string{installBase(nf[len(nf)-1])}, true
		}
	default:
		if installCopiers[e.Exe] {
			nf := installNonFlags(args)
			if len(nf) >= 2 && installDestIsTarget(nf[len(nf)-1]) {
				var tokens []string
				for _, s := range nf[:len(nf)-1] {
					tokens = append(tokens, installBase(s))
				}
				if d := nf[len(nf)-1]; !strings.HasSuffix(d, "/") && !strings.HasSuffix(d, "\\") {
					tokens = append(tokens, installBase(d))
				}
				return tokens, true
			}
		}
	}
	return nil, false
}

// installReadback classifies one parsed command as a read of an installed
// version or checksum and returns the text a target must appear in.
func installReadback(e ShellEntry) (string, bool) {
	if e.Exe == "" || installLookers[e.Exe] {
		return "", false
	}
	words := e.Words
	if len(words) == 0 {
		words = append([]string{e.Exe}, e.Argv...)
	}
	flat := strings.ToLower(strings.ReplaceAll(strings.Join(words, " "), "\\", "/"))
	ok := installHashers[e.Exe]
	if !ok {
		for _, a := range e.Argv {
			switch a {
			case "--version", "-version", "-V", "version":
				ok = true
			}
		}
	}
	if !ok {
		switch e.Exe {
		case "codesign":
			for _, a := range e.Argv {
				if strings.HasPrefix(a, "-d") || a == "--display" || a == "--verify" || a == "-v" {
					ok = true
				}
			}
		case "spctl", "mdls", "plutil":
			ok = len(e.Argv) > 0
		case "defaults":
			nf := installNonFlags(e.Argv)
			ok = len(nf) > 0 && nf[0] == "read"
		case "pkgutil":
			ok = strings.Contains(flat, "--pkg-info") || strings.Contains(flat, "--pkgs")
		case "right-ctl":
			nf := installNonFlags(e.Argv)
			ok = len(nf) > 0 && (nf[0] == "status" || nf[0] == "list" || nf[0] == "version")
		}
	}
	if !ok {
		return "", false
	}
	if len(flat) > installFlatCap {
		flat = flat[:installFlatCap]
	}
	return flat, true
}

func installMentions(flat string, tokens []string) bool {
	for _, t := range tokens {
		if t == "" {
			continue
		}
		if regexp.MustCompile(`(^|[^\p{L}\p{N}])` + regexp.QuoteMeta(t) + `($|[^\p{L}\p{N}])`).MatchString(flat) {
			return true
		}
	}
	return false
}

func installSessionOf(env Envelope) string {
	if env.Session == "" {
		return "default"
	}
	return env.Session
}

// installTurn is the newest turn of the session and its start, or 0 and a
// ten-minute window when no turn row exists.
func installTurn(ctx context.Context, db *sql.DB, session string) (turn, since int64) {
	var ts int64
	if err := db.QueryRowContext(ctx, "SELECT turn, ts FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1", session).Scan(&turn, &ts); err != nil {
		return 0, time.Now().Unix() - installFallbackS
	}
	return turn, 0
}

func installRecord(ctx context.Context, db *sql.DB, env Envelope, e ShellEntry) {
	turn, _ := installTurn(ctx, db, installSessionOf(env))
	base := installData{Session: installSessionOf(env), Turn: turn, Repo: env.ProjectRoot}
	if tokens, ok := installAttempt(e, env.ProjectRoot); ok {
		base.Tokens = tokens
		_ = liveEmit(ctx, db, env, "install_attempt", base)
		return
	}
	if flat, ok := installReadback(e); ok {
		base.Flat = flat
		_ = liveEmit(ctx, db, env, "install_readback", base)
	}
}

func liveProgressPost(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	if env.Tool == nil || env.Tool.Kind != "shell" || env.Tool.Command == nil || db == nil {
		return HookResult{}, nil
	}
	if installFailed(env.Tool) {
		return HookResult{}, nil
	}
	for _, e := range ParseShellEntries(*env.Tool.Command) {
		installRecord(ctx, db, env, e)
	}
	return HookResult{}, nil
}

func installSays(message string) bool {
	fenced := false
	for _, line := range strings.Split(strings.ToLower(message), "\n") {
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "```") {
			fenced = !fenced
		}
		if fenced {
			continue
		}
		for _, sentence := range installSentence.Split(line, -1) {
			words := installWord.FindAllString(sentence, -1)
			has, hedged := false, strings.Contains(sentence, "n't")
			for _, w := range words {
				has = has || w == "installed"
				hedged = hedged || installHedges[w]
			}
			if has && !hedged {
				return true
			}
		}
	}
	return false
}

func liveProgressStop(ctx context.Context, db *sql.DB, env Envelope) (StopResult, error) {
	if db == nil {
		return StopResult{Kind: "progress"}, nil
	}
	session := installSessionOf(env)
	turn, since := installTurn(ctx, db, session)
	rows, err := db.QueryContext(ctx, "SELECT id, kind, data_json FROM events WHERE kind IN ('install_attempt','install_readback') AND session = ? AND ts >= ? ORDER BY id", session, since)
	if err != nil {
		return StopResult{Kind: "progress"}, nil
	}
	defer rows.Close()
	type attempt struct {
		id     int64
		tokens []string
	}
	type readback struct {
		id   int64
		flat string
	}
	var attempts []attempt
	var readbacks []readback
	for rows.Next() {
		var id int64
		var kind, raw string
		if rows.Scan(&id, &kind, &raw) != nil {
			continue
		}
		var d installData
		if json.Unmarshal([]byte(raw), &d) != nil || d.Session != session || d.Turn != turn {
			continue
		}
		if d.Repo != "" && env.ProjectRoot != "" && d.Repo != env.ProjectRoot {
			continue
		}
		if kind == "install_attempt" {
			attempts = append(attempts, attempt{id, d.Tokens})
		} else {
			readbacks = append(readbacks, readback{id, d.Flat})
		}
	}
	for _, a := range attempts {
		done := false
		for _, r := range readbacks {
			if r.id > a.id && installMentions(r.flat, a.tokens) {
				done = true
				break
			}
		}
		if !done {
			return StopResult{Reopen: true, Reason: installAttemptReason, Kind: "progress"}, nil
		}
	}
	if env.FinalMessage != nil && len(readbacks) == 0 && installSays(*env.FinalMessage) {
		return StopResult{Kind: "progress", Reason: installWarning}, nil
	}
	return StopResult{Kind: "progress"}, nil
}
