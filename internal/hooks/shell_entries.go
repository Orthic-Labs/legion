package hooks

import (
	"encoding/base64"
	"regexp"
	"strings"
	"unicode/utf16"
)

// ShellEntry is one simple command as core/lib/checks.py parse_shell builds it.
// Text is the executable word (path and exe suffix removed) followed by the
// rebuilt arguments, so quoted data is masked as "". Argv and Words carry the
// unquoted values. Redirs holds redirection targets pulled out of the words.
type ShellEntry struct {
	Text   string
	Exe    string
	Argv   []string
	Redirs []string
	Words  []string
	// Env holds the NAME=value assignments the command runs with: before it,
	// or given to a wrapper such as env.
	Env []string
}

// hgWord is one word of a command. dyn is the text of the command substitutions
// and parameter expansions inside it ("$(command -v legion)", a backtick pair,
// "${X:-legion}"), which value leaves out: a word that is only a substitution
// has an empty value, so what program it names is read from dyn.
type hgWord struct{ rebuilt, value, dyn string }

var (
	hgRedirOnly     = regexp.MustCompile(`^(?:\d*|&)>>?\|?$`)
	hgRedirAttached = regexp.MustCompile(`^(?:\d*|&)>>?\|?(.+)$`)
	hgRedirStart    = regexp.MustCompile(`^(?:\d*|&)>`)
	hgFDDup         = regexp.MustCompile(`^\d*>&\d*-?$`)
	hgAssign        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	hgExeSuffix     = regexp.MustCompile(`(?i)\.(exe|cmd|bat|com)$`)
	hgScriptFlag    = regexp.MustCompile(`^-[a-z]*c$`)
	hgEncoded       = regexp.MustCompile("(?i)\\b(?:powershell|pwsh)(?:\\.exe)?\\b[^|;&\\n]*?\\s-(?:e|ec|enc|encodedcommand)\\s+['\"]?([A-Za-z0-9+/=]+)")
)

var hgWrappers = map[string]bool{"env": true, "time": true, "nohup": true, "command": true, "exec": true, "sudo": true, "nice": true, "xargs": true, "timeout": true, "gtimeout": true, "doas": true, "ionice": true, "setsid": true, "stdbuf": true}
var hgShellWords = map[string]bool{"sh": true, "bash": true, "zsh": true, "cmd": true, "powershell": true, "pwsh": true}
var hgScriptRunners = map[string]bool{"sh": true, "bash": true, "zsh": true}

const hgMaxNest = 3

// hgShellLead are the words of the shell's own syntax that stand before a
// command: what follows is the command. hgShellList are those that stand before
// a list of values, which is data; the commands of a loop follow its do.
var hgShellLead = hgSet("if", "then", "else", "elif", "do", "while", "until", "!")
var hgShellList = hgSet("for", "case", "select")

// hgRedirSource is what may stand before > as part of the redirection: a file
// number, & and an earlier >. Any other word ends there (a.json>b.json).
var hgRedirSource = regexp.MustCompile(`^(?:\d*|&)>*$`)

// hgInputSource is the same for <. hgInput is a word that is an input
// redirection or a here-document's mark, and hgInputOnly one whose file or
// marker is the next word. A command reads that file and does not write it.
var (
	hgInputSource = regexp.MustCompile(`^\d*<*$`)
	hgInput       = regexp.MustCompile(`^\d*<`)
	hgInputOnly   = regexp.MustCompile(`^\d*<<?-?$`)
	hgRedirBoth   = regexp.MustCompile(`^\d*>&$`)
)

// hgWrapperValueFlags are the options of each wrapper that take the next word as
// their value: `nice -n 10 legion` runs legion, not a program called 10.
var hgWrapperValueFlags = map[string]map[string]bool{
	"env":     hgSet("-u", "-C", "-S", "-P", "--unset", "--chdir", "--split-string"),
	"nice":    hgSet("-n", "--adjustment"),
	"timeout": hgSet("-s", "-k", "--signal", "--kill-after"),
	"exec":    hgSet("-a"),
	"time":    hgSet("-f", "-o", "--format", "--output"),
	"sudo":    hgSet("-u", "-g", "-C", "-h", "-p", "-r", "-t", "-D", "-U", "-T", "--user", "--group", "--host", "--prompt", "--role", "--type", "--chdir", "--other-user", "--command-timeout", "--close-from"),
	"doas":    hgSet("-u", "-C"),
	"stdbuf":  hgSet("-i", "-o", "-e", "--input", "--output", "--error"),
	"ionice":  hgSet("-c", "-n", "-p", "-P", "-u"),
	"xargs":   hgSet("-n", "-I", "-L", "-P", "-s", "-d", "-E", "-a", "--max-args", "--max-procs", "--max-lines", "--max-chars", "--delimiter", "--arg-file", "--eof"),
}

// hgDurationWrappers take the duration as their first operand: `timeout 60 cmd`.
var hgDurationWrappers = map[string]bool{"timeout": true, "gtimeout": true}

// hgSkipWrapper returns the index of the command a wrapper runs, given the index
// of the word after the wrapper: its options, the values of those that take one,
// and its own operand (the duration of timeout) are passed over. split is the
// STRING of `env -S STRING`, a whole command line.
func hgSkipWrapper(name string, words []hgWord, i int) (next int, split string) {
	valued := hgWrapperValueFlags[name]
	if name == "gtimeout" {
		valued = hgWrapperValueFlags["timeout"]
	}
	for i < len(words) && strings.HasPrefix(words[i].value, "-") {
		flag := words[i].value
		i++
		if flag == "--" {
			break
		}
		key, attached := flag, ""
		if k := strings.IndexByte(flag, '='); k > 0 && strings.HasPrefix(flag, "--") {
			key, attached = flag[:k], flag[k+1:]
		}
		switch {
		case name == "env" && (key == "-S" || key == "--split-string"):
			if attached != "" {
				split = attached
			} else if i < len(words) {
				split = words[i].value
				i++
			}
		case name == "env" && strings.HasPrefix(flag, "-S") && len(flag) > 2:
			split = flag[2:]
		case valued[key] && attached == "" && i < len(words):
			i++
		}
	}
	if hgDurationWrappers[name] && i < len(words) {
		i++
	}
	return i, split
}

// hgLegionNamed finds the word legion in the text of a substitution: a path,
// an argument of command -v, which, type or whereis, or an echoed name.
var hgLegionNamed = regexp.MustCompile(`(?i)(^|[^a-z0-9_])legion([^a-z0-9_-]|$)`)

// hgDynamicLegion reports a command word that is computed (a command
// substitution, a backtick pair, a parameter expansion) and whose text names
// legion, so that `$(command -v legion) update --rollback` is read as a call of
// legion. Only a word that is wholly computed counts (a substitution, a backtick
// pair, a ${...}, or a variable called legion): `$HOME/.legion/bin/tool` is a
// path to a program of its own and is left alone.
func hgDynamicLegion(w hgWord, exe string) bool {
	return hgDynamic(w, exe, hgLegionVar, hgLegionNamed)
}

// hgDynamic is hgDynamicLegion for any program: variable is a variable of its
// name, and named finds that name in a substitution's text.
func hgDynamic(w hgWord, exe string, variable, named *regexp.Regexp) bool {
	v := w.value
	whole := exe == "" ||
		strings.HasPrefix(v, "$(") && strings.HasSuffix(v, ")") ||
		strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}") ||
		strings.HasPrefix(v, "`") && strings.HasSuffix(v, "`") && len(v) > 1 ||
		variable.MatchString(v)
	return whole && (variable.MatchString(v) || named.MatchString(w.dyn+" "+v))
}

var (
	hgLegionVar = regexp.MustCompile(`(?i)^\$\{?legion\}?$`)
	hgGitVar    = regexp.MustCompile(`(?i)^\$\{?git(_?(bin|cmd|exe|path))?\}?$`)
	hgGitNamed  = regexp.MustCompile(`(?i)(^|[^a-z0-9_])git([^a-z0-9_-]|$)`)
)

// ParseShellEntries ports checks.parse_shell: heredoc bodies are removed,
// comments dropped, the text split at command separators, wrappers and
// NAME=value words skipped, redirections pulled out, and the payloads of
// sh -c, command substitutions, backticks and encoded PowerShell parsed again
// (three levels at most).
func ParseShellEntries(text string) []ShellEntry { return hgParseShell(text, 0) }

func hgExeName(value string) string {
	value = strings.ReplaceAll(value, "\\", "/")
	if i := strings.LastIndexByte(value, '/'); i >= 0 {
		value = value[i+1:]
	}
	return hgExeSuffix.ReplaceAllString(value, "")
}

func hgUnescapeDouble(body string) string {
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		if body[i] == '\\' && i+1 < len(body) {
			switch body[i+1] {
			case '"', '\\', '$', '`':
				b.WriteByte(body[i+1])
				i++
				continue
			}
		}
		b.WriteByte(body[i])
	}
	return b.String()
}

// hgHereString is the word a here-string (<<<) hands to a command, with the
// words of that command read so far.
type hgHereString struct {
	value string
	cmd   []hgWord
}

// hgLexed is what hgLex reads from one command text. bare is the text with the
// data taken out (quoted spans become "", comments and here-string operands are
// dropped) and the syntax kept: separators, operators, and the commands inside
// substitutions, which are kept inline with their own data masked.
type hgLexed struct {
	cmds   [][]hgWord
	nested []string
	bare   string
	here   []hgHereString
}

// hgSplitWords ports checks.split_words byte for byte. Every delimiter is
// ASCII, so scanning bytes preserves multi-byte text unchanged.
func hgSplitWords(text string) (cmds [][]hgWord, nested []string) {
	l := hgLex(text)
	return l.cmds, l.nested
}

// hgInnerBare is the bare text of a substitution payload.
func hgInnerBare(inner string) string { return hgLex(stripHookHeredocs(inner)).bare }

// A drive-qualified cd is a Windows path even when the command is
// inspected on another host. Its separators are not POSIX escapes.
func hgDriveCD(words []hgWord, prefix string) bool {
	if len(words) != 1 || !strings.EqualFold(words[0].value, "cd") || len(prefix) < 2 || prefix[1] != ':' {
		return false
	}
	drive := prefix[0]
	return (drive >= 'a' && drive <= 'z' || drive >= 'A' && drive <= 'Z') &&
		(len(prefix) == 2 || prefix[2] == '\\' || prefix[2] == '/')
}

func hgLex(text string) hgLexed {
	var cmds [][]hgWord
	var nested []string
	var bare strings.Builder
	var here []hgHereString
	n := len(text)
	var words []hgWord
	var rebuilt, value, dyn strings.Builder
	in, skip := false, false
	// emit writes data-free text; the operand of a here-string is not written.
	emit := func(s string) {
		if !skip {
			bare.WriteString(s)
		}
	}
	endWord := func() {
		if in {
			if skip {
				here = append(here, hgHereString{value.String(), append([]hgWord(nil), words...)})
				skip = false
			} else {
				words = append(words, hgWord{rebuilt.String(), value.String(), dyn.String()})
			}
		}
		rebuilt.Reset()
		value.Reset()
		dyn.Reset()
		in = false
	}
	endCmd := func() {
		endWord()
		if len(words) > 0 {
			cmds = append(cmds, append([]hgWord(nil), words...))
		}
		words = nil
	}
	i := 0
	for i < n {
		c := text[i]
		if in && (c == '>' && rebuilt.String() != "=" || c == '&' && i+1 < n && text[i+1] == '>') && !hgRedirSource.MatchString(rebuilt.String()) {
			endWord()
		}
		if in && c == '<' && !hgInputSource.MatchString(rebuilt.String()) {
			endWord()
		}
		switch {
		case c == '|' && in && text[i-1] == '>' && hgRedirSource.MatchString(rebuilt.String()):
			emit("|") // >| writes over a file, whatever noclobber says
			rebuilt.WriteByte(c)
			value.WriteByte(c)
		case c == ' ' || c == '\t' || c == '\r':
			endWord()
			emit(" ")
		case c == '\\' && hgDriveCD(words, value.String()):
			emit("\\")
			rebuilt.WriteByte(c)
			value.WriteByte(c)
			in = true
		case c == '\\' && i+1 < n:
			rebuilt.WriteString(text[i : i+2])
			value.WriteByte(text[i+1])
			emit(text[i : i+2])
			in = true
			i++
		case c == '\'':
			j := n
			if k := strings.IndexByte(text[i+1:], '\''); k >= 0 {
				j = i + 1 + k
			}
			emit(`""`)
			rebuilt.WriteString(`""`)
			value.WriteString(text[i+1 : j])
			in = true
			i = j
		case c == '"':
			j := i + 1
			for j < n && text[j] != '"' {
				switch {
				case text[j] == '\\':
					j += 2
				case text[j] == '$' && j+1 < n && text[j+1] == '(':
					// A quote inside $(...) belongs to the substitution, not
					// to this string.
					j = matchingShell(text, j+1, '(', ')') + 1
				default:
					j++
				}
			}
			end := j
			if end > n {
				end = n
			}
			body := text[i+1 : end]
			var subs strings.Builder
			for p := 0; p+1 < len(body); p++ {
				if body[p] == '$' && body[p+1] == '(' {
					k := matchingShell(body, p+1, '(', ')')
					nested = append(nested, body[p+2:k])
					dyn.WriteString(body[p+2:k] + " ")
					subs.WriteString("$(" + hgInnerBare(body[p+2:k]) + ")")
					// The payload is parsed again as a whole; what is inside it is its own.
					p = k
				}
			}
			// A backtick pair inside double quotes substitutes too, unless it is
			// escaped; the payload was never parsed, so a command in it went unseen.
			for p := 0; p < len(body); p++ {
				switch {
				case body[p] == '\\':
					p++
				case body[p] == '`':
					k := len(body)
					for q := p + 1; q < len(body); q++ {
						if body[q] == '\\' {
							q++
						} else if body[q] == '`' {
							k = q
							break
						}
					}
					nested = append(nested, body[p+1:k])
					dyn.WriteString(body[p+1:k] + " ")
					subs.WriteString("`" + hgInnerBare(body[p+1:k]) + "`")
					p = k
				}
			}
			if skip {
				// A here-string operand is data, but a substitution in it runs.
				bare.WriteString(" " + subs.String() + " ")
			} else {
				emit(`"` + subs.String() + `"`)
			}
			rebuilt.WriteString(`""`)
			value.WriteString(hgUnescapeDouble(body))
			in = true
			i = end
		case c == '$' && i+1 < n && text[i+1] == '\'':
			j := i + 2
			for j < n && text[j] != '\'' {
				if text[j] == '\\' {
					j += 2
				} else {
					j++
				}
			}
			if j > n {
				j = n
			}
			emit(`""`)
			rebuilt.WriteString(`""`)
			value.WriteString(text[i+2 : j])
			in = true
			i = j
		case c == '$' && i+1 < n && text[i+1] == '(':
			k := matchingShell(text, i+1, '(', ')')
			nested = append(nested, text[i+2:k])
			dyn.WriteString(text[i+2:k] + " ")
			bare.WriteString("$(" + hgInnerBare(text[i+2:k]) + ")")
			rebuilt.WriteString(`""`)
			in = true
			i = k
		case c == '$' && i+1 < n && text[i+1] == '{':
			k := matchingShell(text, i+1, '{', '}')
			end := k + 1
			if end > n {
				end = n
			}
			emit(text[i:end])
			rebuilt.WriteString(text[i:end])
			value.WriteString(text[i:end])
			in = true
			i = k
		case c == '`':
			k := n
			if p := strings.IndexByte(text[i+1:], '`'); p >= 0 {
				k = i + 1 + p
			}
			nested = append(nested, text[i+1:k])
			dyn.WriteString(text[i+1:k] + " ")
			bare.WriteString("`" + hgInnerBare(text[i+1:k]) + "`")
			rebuilt.WriteString(`""`)
			in = true
			i = k
		case c == '#' && !in:
			for i < n && text[i] != '\n' {
				i++
			}
			continue
		case strings.HasPrefix(text[i:], "<<<"):
			endWord()
			skip = true
			i += 2
		case c == '&' && ((i > 0 && text[i-1] == '>') || (i+1 < n && text[i+1] == '>')):
			emit("&")
			rebuilt.WriteByte(c)
			value.WriteByte(c)
			in = true
		case c == ';' || c == '&' || c == '|' || c == '\n' || c == '(' || c == ')' || c == '{' || c == '}':
			endCmd()
			bare.WriteByte(c)
		default:
			if !skip {
				bare.WriteByte(c)
			}
			rebuilt.WriteByte(c)
			value.WriteByte(c)
			in = true
		}
		i++
	}
	endCmd()
	return hgLexed{cmds: cmds, nested: nested, bare: bare.String(), here: here}
}

func hgPullRedirects(words []hgWord) (kept []hgWord, targets []string) {
	i := 0
	for i < len(words) {
		w := words[i]
		if hgInput.MatchString(w.rebuilt) {
			i++
			if hgInputOnly.MatchString(w.rebuilt) && i < len(words) && !hgRedirStart.MatchString(words[i].rebuilt) && !hgInput.MatchString(words[i].rebuilt) {
				i++
			}
			continue
		}
		if hgRedirBoth.MatchString(w.rebuilt) && i+1 < len(words) {
			targets = append(targets, words[i+1].value)
			i += 2
			continue
		}
		if hgFDDup.MatchString(w.rebuilt) {
			i++
			continue
		}
		if hgRedirOnly.MatchString(w.rebuilt) {
			if i+1 < len(words) {
				targets = append(targets, words[i+1].value)
				i += 2
				continue
			}
			i++
			continue
		}
		if strings.Contains(w.rebuilt, ">") && !strings.HasPrefix(w.value, "=") && hgRedirStart.MatchString(w.value) {
			if m := hgRedirAttached.FindStringSubmatch(w.value); m != nil {
				targets = append(targets, strings.TrimPrefix(m[1], "&"))
				i++
				continue
			}
		}
		kept = append(kept, w)
		i++
	}
	return kept, targets
}

func hgParseShell(text string, depth int) []ShellEntry {
	var entries []ShellEntry
	cmds, nested := hgSplitWords(stripHookHeredocs(text))
	for _, all := range cmds {
		words, redirs := hgPullRedirects(all)
		i := 0
		for i < len(words) {
			name := strings.ToLower(hgExeName(words[i].value))
			if hgAssign.MatchString(words[i].rebuilt) || hgShellLead[words[i].rebuilt] {
				i++
			} else if hgShellList[words[i].rebuilt] || i+1 < len(words) && strings.HasPrefix(words[i].rebuilt, "$") && words[i+1].rebuilt == "in" {
				i = len(words)
			} else if hgWrappers[name] {
				var split string
				i, split = hgSkipWrapper(name, words, i+1)
				if split != "" && depth < hgMaxNest {
					// env -S STRING runs STRING as a command line.
					entries = append(entries, hgParseShell(split, depth+1)...)
				}
			} else {
				break
			}
		}
		if i >= len(words) {
			if len(redirs) > 0 {
				entries = append(entries, ShellEntry{Redirs: redirs})
			}
			continue
		}
		exe := hgExeName(words[i].value)
		rest := words[i+1:]
		first := strings.ReplaceAll(words[i].rebuilt, "\\", "/")
		if k := strings.LastIndexByte(first, '/'); k >= 0 {
			first = first[k+1:]
		}
		if hgDynamicLegion(words[i], exe) {
			// $(command -v legion), `which legion`, "${LEGION:-legion}": the word is
			// computed, and what it computes is legion.
			exe, first = "legion", "legion"
		} else if hgDynamic(words[i], exe, hgGitVar, hgGitNamed) {
			exe, first = "git", "git"
		}
		parts := []string{hgExeSuffix.ReplaceAllString(first, "")}
		argv := make([]string, 0, len(rest))
		for _, w := range rest {
			parts = append(parts, w.rebuilt)
			argv = append(argv, w.value)
		}
		wordValues := make([]string, 0, len(words)-i)
		for _, w := range words[i:] {
			wordValues = append(wordValues, w.value)
		}
		lower := strings.ToLower(exe)
		var assigns []string
		for _, w := range words[:i] {
			if hgAssign.MatchString(w.rebuilt) {
				assigns = append(assigns, w.value)
			}
		}
		entries = append(entries, ShellEntry{Text: strings.Join(parts, " "), Exe: lower, Argv: argv, Redirs: redirs, Words: wordValues, Env: assigns})
		if hgShellWords[lower] && depth < hgMaxNest {
			for j := 0; j+1 < len(rest); j++ {
				flag := strings.ToLower(rest[j].value)
				if flag == "-c" || flag == "-command" || flag == "/c" || flag == "/k" || (hgScriptRunners[lower] && hgScriptFlag.MatchString(flag)) {
					entries = append(entries, hgParseShell(rest[j+1].value, depth+1)...)
					break
				}
			}
		}
	}
	if depth < hgMaxNest {
		for _, inner := range nested {
			entries = append(entries, hgParseShell(inner, depth+1)...)
		}
		for _, m := range hgEncoded.FindAllStringSubmatch(text, -1) {
			if decoded, ok := hgDecodeEncoded(m[1]); ok && decoded != "" {
				entries = append(entries, hgParseShell(decoded, depth+1)...)
			}
		}
	}
	return entries
}

// hgDecodeEncoded ports checks.decode_encoded: base64 of UTF-16LE text.
func hgDecodeEncoded(blob string) (string, bool) {
	raw, err := base64.StdEncoding.DecodeString(blob)
	if err != nil || len(raw)%2 != 0 {
		return "", false
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	for i := 0; i < len(units); i++ {
		u := units[i]
		switch {
		case u >= 0xD800 && u < 0xDC00:
			if i+1 >= len(units) || units[i+1] < 0xDC00 || units[i+1] > 0xDFFF {
				return "", false
			}
			i++
		case u >= 0xDC00 && u <= 0xDFFF:
			return "", false
		}
	}
	return string(utf16.Decode(units)), true
}
