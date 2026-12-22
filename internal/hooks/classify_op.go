package hooks

import (
	"errors"
	"regexp"
	"strings"
)

// ClassificationPolicy supplies the host-dependent decision that cannot be
// inferred safely by a failure handler. It is intentionally injectable so
// classification never loads config, reads files, or calls another hook.
type ClassificationPolicy struct {
	// ProtectedPath reports whether a project-relative path is protected.
	ProtectedPath func(path string) bool
	// LexicalProtectedPath and RealProtectedPath keep path views explicit.
	LexicalProtectedPath func(path string) bool
	RealProtectedPath    func(path string) (string, error)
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

// ClassifyOperation determines an operation only for failure fallback. Only an
// edit can be refused there, so everything else, a shell command included, is
// read. Missing evidence about an edit is an error.
func ClassifyOperation(env Envelope, projectRoot string, policy ClassificationPolicy) (OperationClass, error) {
	event := env.Event
	if event == "" {
		event = env.Hook
	}
	if event == "stop" {
		return OpClaim, nil
	}
	if env.Tool == nil {
		return OpRead, nil
	}
	kind := strings.ToLower(env.Tool.Kind)
	if kind == "" {
		kind = ToolKind(env.Tool.Name)
	}
	switch kind {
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
