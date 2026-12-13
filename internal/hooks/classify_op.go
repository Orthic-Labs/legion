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
var classAOperation = regexp.MustCompile(`(?i)^(rightkit-host-gate|gate\s+run)\b[^\n]*--to[ =]check\b`)

func shellEntries(command string) []string {
	var entries []string
	var b strings.Builder
	quote := rune(0)
	flush := func() {
		if s := strings.TrimSpace(b.String()); s != "" {
			entries = append(entries, s)
		}
		b.Reset()
	}
	for _, r := range command {
		if quote != 0 {
			b.WriteRune(r)
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			b.WriteRune(r)
			continue
		}
		if r == ';' || r == '\n' || r == '|' || r == '&' {
			flush()
			continue
		}
		b.WriteRune(r)
	}
	flush()
	return entries
}

func commandCandidates(command string) []string {
	entries := shellEntries(command)
	// Build policies match the executable command, not launcher wrappers. Keep
	// the complete suffix so flags and operands remain part of the evidence.
	for i, entry := range entries {
		entries[i] = executableCommand(entry)
	}
	for _, entry := range append([]string(nil), entries...) {
		fields := strings.Fields(entry)
		if len(fields) < 2 {
			continue
		}
		exe := strings.ToLower(fields[0])
		if strings.HasSuffix(exe, "bash") || strings.HasSuffix(exe, "sh") || strings.HasSuffix(exe, "zsh") || strings.HasSuffix(exe, "powershell") || strings.HasSuffix(exe, "pwsh") || strings.HasSuffix(exe, "cmd") {
			for i := 1; i+1 < len(fields); i++ {
				if fields[i] == "-c" || fields[i] == "-command" || fields[i] == "/c" || fields[i] == "/k" {
					inner := strings.Join(fields[i+1:], " ")
					if len(inner) >= 2 && (inner[0] == '\'' || inner[0] == '"') && inner[0] == inner[len(inner)-1] {
						inner = inner[1 : len(inner)-1]
					}
					for _, nested := range shellEntries(inner) {
						entries = append(entries, executableCommand(nested))
					}
					break
				}
			}
		}
	}
	return entries
}

func executableCommand(entry string) string {
	fields := strings.Fields(entry)
	i := 0
	for i < len(fields) {
		if strings.Contains(fields[i], "=") && !strings.HasPrefix(fields[i], "=") {
			i++
			continue
		}
		name := strings.ToLower(fields[i])
		base := name
		if at := strings.LastIndexAny(base, `/\\`); at >= 0 {
			base = base[at+1:]
		}
		if base != "env" && base != "time" && base != "nohup" && base != "command" && base != "exec" && base != "sudo" && base != "nice" && base != "xargs" {
			break
		}
		i++
		for i < len(fields) && strings.HasPrefix(fields[i], "-") {
			i++
		}
	}
	if i >= len(fields) {
		return strings.TrimSpace(entry)
	}
	needle := fields[i]
	start := strings.Index(entry, needle)
	if start < 0 {
		return strings.Join(fields[i:], " ")
	}
	return strings.TrimSpace(entry[start:])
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
		if containsOperation(entries, destructiveOperation) || destructiveOperation.MatchString(command) {
			return OpDestructive, nil
		}
		if policy.Build != nil {
			for _, candidate := range append(entries, command) {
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
// in redirection order. A here-string (<<<) does not start a document.
var hookHeredoc = regexp.MustCompile(`<<-?\s*(?:'([^']+)'|"([^"]+)"|([A-Za-z_]\w*))`)

func stripHookHeredocs(text string) string {
	if !strings.Contains(text, "<<") {
		return text
	}
	lines := strings.Split(text, "\n")
	var out []string
	for i := 0; i < len(lines); {
		line := lines[i]
		out = append(out, line)
		i++
		for _, m := range hookHeredoc.FindAllStringSubmatchIndex(line, -1) {
			if m[0] > 0 && line[m[0]-1] == '<' {
				continue
			}
			var word string
			for j := 2; j < len(m); j += 2 {
				if m[j] >= 0 {
					word = line[m[j]:m[j+1]]
					break
				}
			}
			for i < len(lines) && strings.TrimSpace(lines[i]) != word {
				i++
			}
			i++
		}
	}
	return strings.Join(out, "\n")
}
