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
}

type hgWord struct{ rebuilt, value string }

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

var hgWrappers = map[string]bool{"env": true, "time": true, "nohup": true, "command": true, "exec": true, "sudo": true, "nice": true, "xargs": true}
var hgShellWords = map[string]bool{"sh": true, "bash": true, "zsh": true, "cmd": true, "powershell": true, "pwsh": true}
var hgScriptRunners = map[string]bool{"sh": true, "bash": true, "zsh": true}

const hgMaxNest = 3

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

// hgSplitWords ports checks.split_words byte for byte. Every delimiter is
// ASCII, so scanning bytes preserves multi-byte text unchanged.
func hgSplitWords(text string) (cmds [][]hgWord, nested []string) {
	n := len(text)
	var words []hgWord
	var rebuilt, value strings.Builder
	in, skip := false, false
	endWord := func() {
		if in {
			if skip {
				skip = false
			} else {
				words = append(words, hgWord{rebuilt.String(), value.String()})
			}
		}
		rebuilt.Reset()
		value.Reset()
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
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			endWord()
		case c == '\\' && i+1 < n:
			rebuilt.WriteString(text[i : i+2])
			value.WriteByte(text[i+1])
			in = true
			i++
		case c == '\'':
			j := n
			if k := strings.IndexByte(text[i+1:], '\''); k >= 0 {
				j = i + 1 + k
			}
			rebuilt.WriteString(`""`)
			value.WriteString(text[i+1 : j])
			in = true
			i = j
		case c == '"':
			j := i + 1
			for j < n && text[j] != '"' {
				if text[j] == '\\' {
					j += 2
				} else {
					j++
				}
			}
			end := j
			if end > n {
				end = n
			}
			body := text[i+1 : end]
			for p := 0; p+1 < len(body); p++ {
				if body[p] == '$' && body[p+1] == '(' {
					k := matchingShell(body, p+1, '(', ')')
					nested = append(nested, body[p+2:k])
				}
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
			rebuilt.WriteString(`""`)
			value.WriteString(text[i+2 : j])
			in = true
			i = j
		case c == '$' && i+1 < n && text[i+1] == '(':
			k := matchingShell(text, i+1, '(', ')')
			nested = append(nested, text[i+2:k])
			rebuilt.WriteString(`""`)
			in = true
			i = k
		case c == '$' && i+1 < n && text[i+1] == '{':
			k := matchingShell(text, i+1, '{', '}')
			end := k + 1
			if end > n {
				end = n
			}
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
			rebuilt.WriteByte(c)
			value.WriteByte(c)
			in = true
		case c == ';' || c == '&' || c == '|' || c == '\n' || c == '(' || c == ')' || c == '{' || c == '}':
			endCmd()
		default:
			rebuilt.WriteByte(c)
			value.WriteByte(c)
			in = true
		}
		i++
	}
	endCmd()
	return cmds, nested
}

func hgPullRedirects(words []hgWord) (kept []hgWord, targets []string) {
	i := 0
	for i < len(words) {
		w := words[i]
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
				targets = append(targets, m[1])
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
			name := hgExeName(words[i].value)
			if hgAssign.MatchString(words[i].rebuilt) {
				i++
			} else if hgWrappers[name] {
				i++
				for i < len(words) && strings.HasPrefix(words[i].value, "-") {
					i++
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
		entries = append(entries, ShellEntry{Text: strings.Join(parts, " "), Exe: lower, Argv: argv, Redirs: redirs, Words: wordValues})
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

// hgUndecodableEncoded ports checks.undecodable_encoded.
func hgUndecodableEncoded(text string) bool {
	for _, m := range hgEncoded.FindAllStringSubmatch(text, -1) {
		if _, ok := hgDecodeEncoded(m[1]); !ok {
			return true
		}
	}
	return false
}
