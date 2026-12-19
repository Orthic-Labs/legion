package hooks

import (
	"errors"
	"regexp"
	"strings"
)

// ClassificationPolicy supplies the two host-dependent decisions that cannot
// be inferred safely by a failure handler. It is intentionally injectable so
// classification never loads config, reads files, or calls another hook.
type ClassificationPolicy struct {
	// Build reports budget-expensive commands or broker submissions.
	Build func(command string) bool
	// R0Command is configured ladder.R0.cmd. An exact configured command is
	// Class A even when it is not one of the built-in gate spellings.
	R0Command string
	// LadderR0Cmd is an alias retained for callers that expose config names.
	LadderR0Cmd string
	// ProtectedPath reports whether a project-relative path is protected.
	ProtectedPath func(path string) bool
	// LexicalProtectedPath and RealProtectedPath keep path views explicit.
	LexicalProtectedPath func(path string) bool
	RealProtectedPath    func(path string) (string, error)
}

var destructiveOperation = regexp.MustCompile(`(?i)\bgit\s+(push|reset\s+--hard|clean|branch\s+-D|filter-|rebase)\b|\brm\s+-\w*r|Remove-Item\b.*-Recurse|\b(rd|rmdir|del)\s+/s`)
var classAOperation = regexp.MustCompile(`(?i)^gate\s+preflight\b`)
var shellRedirect = regexp.MustCompile(`^(?:\d*|&)>>?\|?`)
var shellFD = regexp.MustCompile(`^\d*>&\d*-?$`)

var shellAssignment = regexp.MustCompile("^[a-zA-Z_][a-zA-Z_0-9]*=")
var shellSuffix = regexp.MustCompile("(?i)[.](exe|cmd|bat|com)$")

func shellBase(v string) string {
	if i := strings.LastIndexAny(v, "/\\"); i >= 0 {
		v = v[i+1:]
	}
	return shellSuffix.ReplaceAllString(v, "")
}

type shellWord struct{ raw, value string }

func shellParse(text string, depth int) (entries, nested []string) {
	var words []shellWord
	var raw, value strings.Builder
	inWord, skipNext := false, false
	flushWord := func() {
		if !inWord {
			return
		}
		if !skipNext {
			words = append(words, shellWord{raw.String(), value.String()})
		}
		raw.Reset()
		value.Reset()
		inWord, skipNext = false, false
	}
	flushCommand := func() {
		flushWord()
		if cmd := executableWords(words); len(cmd) > 0 {
			parts := []string{shellBase(cmd[0].raw)}
			for _, arg := range cmd[1:] {
				parts = append(parts, arg.raw)
			}
			entries = append(entries, strings.Join(parts, " "))
			base := strings.ToLower(shellBase(cmd[0].value))
			script := base == "sh" || base == "bash" || base == "zsh" || base == "dash" || base == "ksh"
			if depth < 3 && (script || base == "pwsh" || base == "powershell" || base == "cmd") {
				for i := 1; i+1 < len(cmd); i++ {
					flag := strings.ToLower(cmd[i].value)
					if flag == "-c" || flag == "-command" || flag == "/c" || flag == "/k" || (script && strings.HasPrefix(flag, "-") && strings.HasSuffix(flag, "c")) {
						child, _ := shellParse(stripHookHeredocs(cmd[i+1].value), depth+1)
						entries = append(entries, child...)
						break
					}
				}
			}
		}
		words = nil
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		if strings.HasPrefix(text[i:], "<<<") {
			flushWord()
			skipNext = true
			i += 2
			continue
		}
		if c == '&' && (i > 0 && text[i-1] == '>' || i+1 < len(text) && text[i+1] == '>') {
			inWord = true
			raw.WriteByte(c)
			value.WriteByte(c)
			continue
		}
		switch c {
		case ' ', '\t', '\r':
			flushWord()
		case '\n', ';', '|', '&', '(', ')', '{', '}':
			flushCommand()
		case '#':
			if !inWord {
				for i < len(text) && text[i] != '\n' {
					i++
				}
				i--
				continue
			}
			raw.WriteByte(c)
			value.WriteByte(c)
		case '\\':
			inWord = true
			raw.WriteByte(c)
			if i+1 < len(text) {
				i++
				raw.WriteByte(text[i])
				value.WriteByte(text[i])
			}
		case '\'':
			inWord = true
			raw.WriteString(`""`)
			i++
			for i < len(text) && text[i] != '\'' {
				value.WriteByte(text[i])
				i++
			}
		case '"':
			inWord = true
			raw.WriteString(`""`)
			i++
			bodyStart := i
			for i < len(text) && text[i] != '"' {
				if text[i] == '\\' && i+1 < len(text) {
					i++
					value.WriteByte(text[i])
					i++
					continue
				}
				value.WriteByte(text[i])
				i++
			}
			body := text[bodyStart:i]
			for j := 0; j+1 < len(body); j++ {
				if body[j] == '$' && body[j+1] == '(' {
					end := matchingShell(body, j+1, '(', ')')
					nested = append(nested, body[j+2:end])
					if depth < 3 {
						inner, more := shellParse(body[j+2:end], depth+1)
						entries = append(entries, inner...)
						nested = append(nested, more...)
					}
					j = end
				}
			}
		case '$':
			inWord = true
			// checks.split_words retains the payload for sh -c but masks
			// the original token when matching executable build words.
			if i+1 < len(text) && text[i+1] == '\'' {
				raw.WriteString("\"\"")
				i += 2
				for i < len(text) && text[i] != '\'' {
					if text[i] == '\\' && i+1 < len(text) {
						value.WriteByte(text[i])
						i++
					}
					value.WriteByte(text[i])
					i++
				}
				continue
			}
			if i+1 < len(text) && text[i+1] == '{' {
				raw.WriteByte(c)
				end := matchingShell(text, i+1, '{', '}')
				if end == len(text) {
					end--
				}
				raw.WriteString(text[i+1 : end+1])
				value.WriteString(text[i : end+1])
				i = end
			} else if i+1 < len(text) && text[i+1] == '(' {
				start := i + 2
				end := matchingShell(text, i+1, '(', ')')
				nested = append(nested, text[start:end])
				raw.WriteString("\"\"")
				if depth < 3 {
					inner, more := shellParse(text[start:end], depth+1)
					entries = append(entries, inner...)
					nested = append(nested, more...)
				}
				i = end
			} else {
				raw.WriteByte(c)
				value.WriteByte(c)
			}
		case '`':
			start := i + 1
			end := strings.IndexByte(text[start:], '`')
			if end < 0 {
				end = len(text) - start
			}
			end += start
			nested = append(nested, text[start:end])
			if depth < 3 {
				inner, more := shellParse(text[start:end], depth+1)
				entries = append(entries, inner...)
				nested = append(nested, more...)
			}
			inWord = true
			raw.WriteString("\"\"")
			i = end
		default:
			inWord = true
			raw.WriteByte(c)
			value.WriteByte(c)
			if c == '<' && i+2 < len(text) && text[i+1] == '<' && text[i+2] == '<' {
				skipNext = true
			}
		}
	}
	flushCommand()
	return entries, nested
}

func matchingShell(text string, open int, opener, closer byte) int {
	depth := 0
	for i := open; i < len(text); i++ {
		if text[i] == opener {
			depth++
		}
		if text[i] == closer {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(text)
}

func executableWords(words []shellWord) []shellWord {
	var kept []shellWord
	for i := 0; i < len(words); i++ {
		if shellFD.MatchString(words[i].raw) {
			continue
		}
		if shellRedirect.MatchString(words[i].raw) {
			if shellRedirect.FindString(words[i].raw) == words[i].raw && i+1 < len(words) {
				i++
			}
			continue
		}
		kept = append(kept, words[i])
	}
	i := 0
	for i < len(kept) {
		if shellAssignment.MatchString(kept[i].raw) {
			i++
			continue
		}
		base := strings.ToLower(shellBase(kept[i].value))
		if base != "env" && base != "time" && base != "nohup" && base != "command" && base != "exec" && base != "sudo" && base != "nice" && base != "xargs" {
			break
		}
		i++
		for i < len(kept) && strings.HasPrefix(kept[i].value, "-") {
			i++
		}
	}
	return kept[i:]
}

func commandCandidates(command string) []string {
	entries, _ := shellParse(command, 0)
	return entries
}

func containsOperation(entries []string, rx *regexp.Regexp) bool {
	for _, entry := range entries {
		if rx.MatchString(strings.TrimSpace(entry)) {
			return true
		}
	}
	return false
}

func isClassA(command string, policy ClassificationPolicy, entries []string) bool {
	if containsOperation(entries, classAOperation) {
		return true
	}
	r0 := policy.R0Command
	if r0 == "" {
		r0 = policy.LadderR0Cmd
	}
	if r0 == "" {
		return false
	}
	r0 = strings.TrimSpace(r0)
	for _, entry := range entries {
		if strings.TrimSpace(entry) == r0 {
			return true
		}
	}
	return strings.TrimSpace(command) == r0
}

func protectedPath(policy ClassificationPolicy, path string) bool {
	if policy.LexicalProtectedPath != nil && policy.LexicalProtectedPath(path) {
		return true
	}
	if policy.ProtectedPath != nil && policy.ProtectedPath(path) {
		return true
	}
	if policy.RealProtectedPath != nil {
		if real, err := policy.RealProtectedPath(path); err == nil && real != "" {
			if policy.LexicalProtectedPath != nil && policy.LexicalProtectedPath(real) {
				return true
			}
			if policy.ProtectedPath != nil && policy.ProtectedPath(real) {
				return true
			}
		} else if err != nil {
			return true
		}
	}
	return false
}

// ClassifyOperation determines an operation only for failure fallback. Missing
// evidence is an error: callers must not turn an unknown operation into read.
func ClassifyOperation(env Envelope, projectRoot string, policy ClassificationPolicy) (OperationClass, error) {
	event := env.Event
	if event == "" {
		event = env.Hook
	}
	if event == "stop" {
		return OpClaim, nil
	}
	if env.Tool == nil {
		return "", errors.New("hooks: operation evidence is missing: tool")
	}
	kind := strings.ToLower(env.Tool.Kind)
	if kind == "" {
		kind = ToolKind(env.Tool.Name)
	}
	switch kind {
	case "shell":
		if env.Tool.Command == nil || strings.TrimSpace(*env.Tool.Command) == "" {
			return "", errors.New("hooks: operation evidence is missing: shell command")
		}
		command := stripHookHeredocs(*env.Tool.Command)
		entries := commandCandidates(command)
		// Destructive always wins, including commands hidden in wrappers/chains.
		if destructiveOperation.MatchString(*env.Tool.Command) || containsOperation(entries, destructiveOperation) {
			return OpDestructive, nil
		}
		if policy.Build != nil {
			for _, candidate := range entries {
				if policy.Build(candidate) {
					return OpBuild, nil
				}
			}
		}
		if isClassA(command, policy, entries) {
			return OpClassA, nil
		}
		if policy.Build == nil {
			return "", errors.New("hooks: operation evidence is missing: build policy")
		}
		return OpRead, nil
	case "edit", "write", "patch":
		if policy.ProtectedPath == nil && policy.LexicalProtectedPath == nil && policy.RealProtectedPath == nil {
			return "", errors.New("hooks: operation evidence is missing: protected-path policy")
		}
		paths, err := NormalizedEditPaths(env, projectRoot)
		if err != nil {
			// A malformed edit is unsafe to treat as ordinary editing.
			return OpProtectedEdit, nil
		}
		if len(paths) == 0 {
			if scratchOnlyEdit(env) {
				return OpEdit, nil
			}
			return "", errors.New("hooks: operation evidence is missing: edit path")
		}
		for _, path := range paths {
			if protectedPath(policy, path) {
				return OpProtectedEdit, nil
			}
		}
		return OpEdit, nil
	default:
		return OpRead, nil
	}
}

// ClassifyOp is the short compatibility name used by hook callers.
func ClassifyOp(env Envelope, projectRoot string, policy ClassificationPolicy) (OperationClass, error) {
	return ClassifyOperation(env, projectRoot, policy)
}

// Match checks.strip_heredocs. Keep the command line and drop data bodies
// in redirection order. A here-string (<<<) does not start a document, and
// neither does a << inside a quoted span or a comment.
var hookHeredoc = regexp.MustCompile(`<<-?\s*(?:'([^']+)'|"([^"]+)"|([A-Za-z_]\w*))`)

// hgHeredoc is one document: the command line that opened it, where its
// operator stands in that line, and its body. quoted is set when the end marker
// was quoted: the shell then leaves the body as it is, and when it is not, the
// body is expanded, so a command substitution in it runs.
type hgHeredoc struct {
	line   string
	pos    int
	body   string
	quoted bool
}

// hgDataAt reports whether byte pos of a line is inside a quoted span or after
// a comment mark, where a << is text and not an operator. A command
// substitution inside double quotes is code again: the here-document of
// "$(cat <<EOF" is a document. The line is read from its start; a quote that
// opened on an earlier line is not known.
func hgDataAt(line string, pos int) bool {
	stack := []byte{'c'}
	for i := 0; i < pos && i < len(line); i++ {
		c := line[i]
		switch {
		case c == '\\':
			i++
		case stack[len(stack)-1] == 'd':
			switch {
			case c == '"':
				stack = stack[:len(stack)-1]
			case c == '$' && i+1 < len(line) && line[i+1] == '(':
				stack = append(stack, 'c')
				i++
			}
		case c == '\'':
			k := strings.IndexByte(line[i+1:], '\'')
			if k < 0 || i+1+k >= pos {
				return true
			}
			i += k + 1
		case c == '"':
			stack = append(stack, 'd')
		case c == '$' && i+1 < len(line) && line[i+1] == '(':
			stack = append(stack, 'c')
			i++
		case c == ')' && len(stack) > 1:
			stack = stack[:len(stack)-1]
		case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t' || line[i-1] == ';'):
			return true
		}
	}
	return stack[len(stack)-1] == 'd'
}

func stripHookHeredocs(text string) string {
	out, _ := hgSplitHeredocs(text)
	return out
}

// hgSplitHeredocs is stripHookHeredocs that also returns the documents it took
// out, so a body that an interpreter runs can still be read.
func hgSplitHeredocs(text string) (string, []hgHeredoc) {
	if !strings.Contains(text, "<<") {
		return text, nil
	}
	lines := strings.Split(text, "\n")
	var out []string
	var docs []hgHeredoc
	for i := 0; i < len(lines); {
		line := lines[i]
		out = append(out, line)
		i++
		for _, m := range hookHeredoc.FindAllStringSubmatchIndex(line, -1) {
			if m[0] > 0 && line[m[0]-1] == '<' {
				continue
			}
			if hgDataAt(line, m[0]) {
				continue
			}
			var word string
			quoted := false
			for j := 2; j < len(m); j += 2 {
				if m[j] >= 0 {
					word = line[m[j]:m[j+1]]
					quoted = j < 6
					break
				}
			}
			start := min(i, len(lines))
			for i < len(lines) && strings.TrimSpace(lines[i]) != word {
				i++
			}
			docs = append(docs, hgHeredoc{line: line, pos: m[0], body: strings.Join(lines[start:min(i, len(lines))], "\n"), quoted: quoted})
			i++
		}
	}
	return strings.Join(out, "\n"), docs
}
