package audit

import (
	"encoding/json"
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// securityGoChecks are the security detectors Legion runs in process: the port of the native security
// suite (five packs of heuristic detectors) and of the legacy binary-pin, dependency-pin and vendoring
// checks. None runs a tool; each reads the frozen text files it is given.
func securityGoChecks() []ToolSpec {
	return []ToolSpec{
		{Check: "security.credentials", Name: "legion", Go: secCredentials},
		{Check: "security.insecure-defaults", Name: "legion", Go: secInsecureDefaults},
		{Check: "security.misuse-resistance", Name: "legion", Go: secMisuse},
		{Check: "security.agentic-ci", Name: "legion", Go: secAgenticCI},
		{Check: "security.agent-skill-mcp", Name: "legion", Go: secAgentSkill},
		{Check: "security.suppression-changes", Name: "legion", Go: secSuppressions},
		{Check: "legacy.security.binary-pins", Name: "legion", Go: secBinaryPins},
		{Check: "legacy.security.dependency-pinning", Name: "legion", Go: secDependencyPinning},
		{Check: "legacy.security.vendored-dependencies", Name: "legion", Go: secVendored},
	}
}

// secFile is one frozen text file a detector reads. lines are its lines with a trailing CR removed.
type secFile struct {
	path  string
	text  string
	lines []string
}

// secFiles reads, in path order, the frozen text files keep accepts. Binary, oversized and unreadable files are skipped.
func secFiles(in toolPlanInput, keep func(string) bool) []secFile {
	paths := slices.Clone(in.Paths)
	slices.Sort(paths)
	var out []secFile
	for _, p := range paths {
		if !keep(p) {
			continue
		}
		text, ok := in.text(p)
		if !ok {
			continue
		}
		lines := strings.Split(text, "\n")
		for i := range lines {
			lines[i] = strings.TrimSuffix(lines[i], "\r")
		}
		out = append(out, secFile{path: p, text: text, lines: lines})
	}
	return out
}

// secRun applies one per-file detector to the files keep accepts. ran is false when no file could be read.
func secRun(in toolPlanInput, keep func(string) bool, detect func(secFile) []ToolFinding) ([]ToolFinding, []string, bool) {
	files := secFiles(in, keep)
	if len(files) == 0 {
		return nil, nil, false
	}
	var out []ToolFinding
	for _, f := range files {
		out = append(out, detect(f)...)
	}
	return out, nil, true
}

func secAnyPath(string) bool { return true }

// secFinding builds a finding for the legion tool. newToolFinding folds critical into high; the
// old suite's critical tier is kept here so the severity the rule was written with is what the report shows.
func secFinding(rule, severity, file string, line int, message string) ToolFinding {
	f := newToolFinding("legion", rule, severity, file, line, message)
	f.Severity = severity
	return f
}

func secExt(p string) string {
	base := path.Base(p)
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		return strings.ToLower(base[i+1:])
	}
	return ""
}

var (
	secDocExt       = map[string]bool{"md": true, "mdx": true, "markdown": true, "txt": true, "rst": true, "adoc": true}
	secLowContextRe = regexp.MustCompile(`(?:^|/)(?:test|tests|__tests__|spec|specs|fixtures?|examples?|docs?|testdata|mocks?|__mocks__|samples?)/|[._-](?:test|spec)\.[a-z0-9]+$`)
	secDeclRe       = regexp.MustCompile(`^\s*(?:pub(?:\([a-z]+\))?\s+)?(?:async\s+)?(?:def|function|fn|func)\s`)
)

func secDoc(p string) bool { return secDocExt[secExt(p)] }

func secLowContext(p string) bool {
	return secLowContextRe.MatchString(strings.ReplaceAll(strings.ToLower(p), `\`, "/"))
}

// secComment reports whether a line is a comment line in the languages the old suite recognised.
func secComment(line string) bool {
	t := strings.TrimLeftFunc(line, unicode.IsSpace)
	return strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "/*") ||
		strings.HasPrefix(t, "* ") || t == "*" || strings.HasPrefix(t, "*/") || strings.HasPrefix(t, "<!--")
}

// secGroup is the first non-empty capture group of a submatch index list, or "".
func secGroup(line string, m []int) string {
	for g := 1; 2*g+1 < len(m); g++ {
		if m[2*g] >= 0 {
			return line[m[2*g]:m[2*g+1]]
		}
	}
	return ""
}

func secEntropy(v string) float64 {
	counts := map[rune]int{}
	n := 0
	for _, c := range v {
		counts[c]++
		n++
	}
	if n == 0 {
		return 0
	}
	h := 0.0
	for _, c := range counts {
		p := float64(c) / float64(n)
		h -= p * math.Log2(p)
	}
	return h
}

func secHasDigit(v string) bool { return strings.ContainsAny(v, "0123456789") }

var (
	secPlaceholderRe      = regexp.MustCompile(`^(?:example|sample|dummy|test|testing|changeme|placeholder|notasecret|development|developmentsecret|devsecret|secret|password|token|apikey|your[a-z0-9]*)$`)
	secPlaceholderNeedles = []string{"replacewith", "insert", "xxxxx", "example", "dummy", "changeme", "placeholder", "redacted", "notreal", "fakekey", "faketoken"}
)

// secPlaceholder reports a value that is empty or reads as a placeholder once case and punctuation are dropped.
func secPlaceholder(v string) bool {
	var b strings.Builder
	for _, c := range strings.ToLower(v) {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteRune(c)
		}
	}
	n := b.String()
	if n == "" || secPlaceholderRe.MatchString(n) {
		return true
	}
	for _, needle := range secPlaceholderNeedles {
		if strings.Contains(n, needle) {
			return true
		}
	}
	return false
}

// secTemplate reports a value that is an interpolation or template, not a literal.
func secTemplate(v string) bool {
	return strings.Contains(v, "${") || strings.Contains(v, "{{") || strings.Contains(v, "<%") ||
		strings.Contains(v, "%(") || strings.Contains(v, "$(") || strings.HasPrefix(v, "$") ||
		(strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">"))
}

// secIdentByte is a byte that can be part of an assigned name such as MY_API.key or my-token.
func secIdentByte(c byte) bool {
	return c == '_' || c == '.' || c == '-' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// secName is the name an assignment writes to: the identifier around the keyword, up to the separator at start+sep.
func secName(line string, start, sep int) string {
	s := start
	for s > 0 && secIdentByte(line[s-1]) {
		s--
	}
	return strings.Trim(line[s:start+sep], " \t'\"")
}

// ---------------------------------------------------------------------
// security.credentials
// ---------------------------------------------------------------------

var (
	secAssignRe     = regexp.MustCompile(`(?i)(?:api[_-]?key|secret|token|passw(?:or)?d|private[_-]?key|client[_-]?secret)['"]?\s*(?:=|:)\s*(?:"([^"\r\n]{8,})"|'([^'\r\n]{8,})')`)
	secKnownTokenRe = regexp.MustCompile(`\b(?:AKIA[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{20,}|sk-[A-Za-z0-9_-]{16,}|xox[baprs]-[A-Za-z0-9-]{10,})\b`)
	secKnownFormat  = regexp.MustCompile(`^(?:AKIA[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{20,}|sk-[A-Za-z0-9_-]{16,}|xox[baprs]-[A-Za-z0-9-]{10,}|eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+)$`)
)

func secCredentialRejected(v string) bool {
	return secPlaceholder(v) || len(v) > 256 || strings.ContainsFunc(v, unicode.IsSpace) || secTemplate(v) ||
		strings.Contains(v, "://") || strings.HasPrefix(v, "/") || strings.HasPrefix(v, "./") || strings.HasPrefix(v, "../")
}

// secCredentialLine is the first credential candidate on a line, as a message, or "" when none qualifies.
// The value is never put in the message.
func secCredentialLine(line string, low bool) string {
	for _, m := range secAssignRe.FindAllStringSubmatchIndex(line, -1) {
		v := secGroup(line, m)
		if secCredentialRejected(v) {
			continue
		}
		format := secKnownFormat.MatchString(v)
		ent := secEntropy(v)
		if !format && (ent < 3.2 || !secHasDigit(v)) {
			continue
		}
		if low && !format && ent < 4.0 {
			continue
		}
		filter := "named-assignment"
		if format {
			filter = "known-format"
		}
		sep := strings.IndexAny(line[m[0]:m[1]], "=:")
		return fmt.Sprintf("credential-shaped literal assigned to %s (filter %s); the value is withheld", secName(line, m[0], sep), filter)
	}
	for _, m := range secKnownTokenRe.FindAllStringIndex(line, -1) {
		v := line[m[0]:m[1]]
		if strings.Contains(strings.ToLower(v), "example") || secPlaceholder(v) {
			continue
		}
		if strings.HasPrefix(v, "sk-") && (secEntropy(v) < 3.5 || !secHasDigit(v)) {
			continue
		}
		return "credential-shaped token literal (filter known-format); the value is withheld"
	}
	return ""
}

func secCredentialFindings(f secFile) []ToolFinding {
	low := secLowContext(f.path)
	var out []ToolFinding
	for i, line := range f.lines {
		if msg := secCredentialLine(line, low); msg != "" {
			out = append(out, secFinding("credential-literal", "high", f.path, i+1, msg))
		}
	}
	return out
}

// secCredentials honors the repository's .gitleaksignore: a line acknowledged there (file:rule:line) is not reported.
func secCredentials(in toolPlanInput) ([]ToolFinding, []string, bool) {
	found, gaps, active := secRun(in, secAnyPath, secCredentialFindings)
	known := acknowledgedSecrets(in)
	return slices.DeleteFunc(found, func(f ToolFinding) bool { return known[f.Location] }), gaps, active
}

// acknowledgedSecrets lists the file:line places the repository's .gitleaksignore names in the current tree.
func acknowledgedSecrets(in toolPlanInput) map[string]bool {
	known := map[string]bool{}
	if !in.Has[gitleaksIgnoreFile] {
		return known
	}
	text, _ := in.text(gitleaksIgnoreFile)
	for _, entry := range strings.Split(text, "\n") {
		if part := strings.Split(strings.TrimSpace(entry), ":"); len(part) == 3 {
			known[part[0]+":"+part[2]] = true
		}
	}
	return known
}

// ---------------------------------------------------------------------
// security.insecure-defaults
// ---------------------------------------------------------------------

var (
	secEnvFallbackRe  = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_])[A-Z0-9_]*(?:SECRET|TOKEN|API_KEY|PRIVATE_KEY|JWT_KEY|PASSWORD)['"]?\s*[=:]\s*(?:process\.env\.[A-Z0-9_]+|os\.environ\.get\([^)]*\)|os\.getenv\([^)]*\)|ENV\[[^\]]*\])\s*(?:\|\||\?\?|or)\s*(?:"([^"\r\n]{3,})"|'([^'\r\n]{3,})')`)
	secCallDefaultRe  = regexp.MustCompile(`(?i)(?:os\.environ\.get|os\.getenv|getenv|env)\(\s*['"][A-Z0-9_]*(?:SECRET|TOKEN|API_KEY|PRIVATE_KEY|JWT_KEY|PASSWORD)[A-Z0-9_]*['"]\s*,\s*(?:"([^"\r\n]{3,})"|'([^'\r\n]{3,})')\s*\)`)
	secBareLiteralRe  = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_])[A-Z0-9_]*(?:SECRET|TOKEN|API_KEY|PRIVATE_KEY|JWT_KEY)['"]?\s*[=:]\s*(?:"([^"\r\n]{3,})"|'([^'\r\n]{3,})')`)
	secAuthOffRe      = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:require_auth|auth_required|enable_auth|auth_enabled|authentication_enabled|authorization_enabled|enable_authentication|require_authentication)['"]?\s*[=:]\s*(?:false|0|no|off|"false"|'false'|"0"|'0')(?:[^a-z0-9]|$)`)
	secAuthDisabledRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:disable_auth|auth_disabled|disableauth|skip_auth|no_auth|allowanonymousbydefault|permitallbydefault|allow_anonymous)['"]?\s*[=:]\s*(?:true|1|yes|on|"true"|'true')(?:[^a-z0-9]|$)`)
	secTLSOffRe       = regexp.MustCompile(`(?i)rejectUnauthorized\s*:\s*false|\bverify\s*=\s*False\b|danger_accept_invalid_certs\s*\(\s*true\s*\)|danger_accept_invalid_hostnames\s*\(\s*true\s*\)|InsecureSkipVerify\s*:\s*true|NODE_TLS_REJECT_UNAUTHORIZED['\x22]?\s*[=:,]\s*['\x22]?0|ServerCertificateCustomValidationCallback\s*=\s*[^;\n]*(?:true|=>\s*true)|CURLOPT_SSL_VERIFYPEER\s*,\s*(?:false|0)\b`)
)

// secSecretFallbacks reports secret-named settings with a literal fallback (environment fallback or weak default).
func secSecretFallbacks(f secFile) []ToolFinding {
	if secDoc(f.path) || secLowContext(f.path) {
		return nil
	}
	var out []ToolFinding
	for i, line := range f.lines {
		if secComment(line) {
			continue
		}
		m := secEnvFallbackRe.FindStringSubmatchIndex(line)
		if m == nil {
			m = secCallDefaultRe.FindStringSubmatchIndex(line)
		}
		if m != nil {
			if !secTemplate(secGroup(line, m)) {
				out = append(out, secFinding("insecure-default-secret", "high", f.path, i+1,
					"secret-named setting falls back to a literal value (environment-fallback-literal); the value is withheld"))
			}
			continue
		}
		if m := secBareLiteralRe.FindStringSubmatchIndex(line); m != nil {
			if secPublicKeyToken(line[m[0]:m[1]]) {
				continue
			}
			v := secGroup(line, m)
			if secTemplate(v) || strings.ContainsFunc(v, unicode.IsSpace) {
				continue
			}
			if secPlaceholder(v) || secEntropy(v) < 3.2 {
				out = append(out, secFinding("insecure-default-secret", "high", f.path, i+1,
					"secret-named setting has a weak or placeholder literal default (weak-literal-default); the value is withheld"))
			}
		}
	}
	return out
}

// secAuthAndTLS reports authentication defaulting to off and TLS verification explicitly disabled.
func secAuthAndTLS(f secFile) []ToolFinding {
	if secDoc(f.path) || secLowContext(f.path) {
		return nil
	}
	var out []ToolFinding
	for i, line := range f.lines {
		if secComment(line) {
			continue
		}
		if secAuthOffRe.MatchString(line) || secAuthDisabledRe.MatchString(line) {
			out = append(out, secFinding("auth-disabled", "high", f.path, i+1,
				"authentication or authorization is set to off or disabled by default"))
		}
		if secTLSOffRe.MatchString(line) {
			out = append(out, secFinding("tls-verification-disabled", "high", f.path, i+1,
				"TLS certificate verification is explicitly disabled"))
		}
	}
	return out
}

func secInsecureDefaults(in toolPlanInput) ([]ToolFinding, []string, bool) {
	return secRun(in, secAnyPath, func(f secFile) []ToolFinding {
		return append(secSecretFallbacks(f), secAuthAndTLS(f)...)
	})
}

// ---------------------------------------------------------------------
// security.misuse-resistance
// ---------------------------------------------------------------------

var (
	secExecSinkRe      = regexp.MustCompile(`(?:^|[^.\w$:])(?:execSync|execFileSync|exec|system|popen|shell_exec|passthru|proc_open|eval)\s*\(|\b(?:child_process|cp)\.(?:exec|execSync)\s*\(|\bos\.(?:system|popen)\s*\(|\bsubprocess\.\w+\s*\([^\n]*shell\s*=\s*True|\bRuntime\.getRuntime\(\)\.exec\s*\(|\bProcess\.Start\s*\(|\bCommand::new\s*\(\s*[^\x22\s)]|\bnew\s+Function\s*\(`)
	secRequestTaintRe  = regexp.MustCompile(`\breq\.(?:body|query|params|headers|cookies|files?)\b|\brequest\.(?:body|query|params|args|form|GET|POST|json|data|files|headers|cookies)\b|\bctx\.(?:query|params|request)\b|\$_(?:GET|POST|REQUEST|COOKIE|FILES)\b|\bsearchParams\b|\bprocess\.argv\b|\bsys\.argv\b|\bargv\b|\buser(?:Input|_input)\b|\buntrusted\w*`)
	secExecSanitizerRe = regexp.MustCompile(`(?i)shell-?quote|shellescape|escapeshellarg|shlex\.quote|shellwords`)
	secPathSinkRe      = regexp.MustCompile(`(?:^|[^.\w$])(?:open|readFile|readFileSync|writeFile|writeFileSync|createReadStream|createWriteStream|sendFile|send_file|send_from_directory|unlink|readdir|include|include_once|require_once)\s*\(|\bfs\.(?:readFile|readFileSync|writeFile|writeFileSync|createReadStream|createWriteStream|unlink|readdir)\s*\(|\bFile::open\s*\(|\bfs::(?:read|read_to_string|write|remove_file)\s*\(|\bPaths\.get\s*\(|\bPath\.Combine\s*\(|\bres\.(?:sendFile|download)\s*\(|\bStorage::disk\s*\(`)
	secPathSanitizerRe = regexp.MustCompile(`(?i)basename|normalize|realpath|secure_filename|safe_join|sanitize|startsWith|starts_with|is_relative_to|canonicalize`)
	secDeserSinkRe     = regexp.MustCompile(`\bc?[pP]ickle\.loads?\s*\(|\bmarshal\.loads?\s*\(|\bjsonpickle\.decode\s*\(|\bBinaryFormatter\b|\bNetDataContractSerializer\b|\bObjectInputStream\s*\(|\bMarshal\.load\s*\(|(?:^|[^.\w$])unserialize\s*\(|\byaml\.(?:load|load_all)\s*\(`)
	secSafeYAMLRe      = regexp.MustCompile(`SafeLoader|safe_load|CSafeLoader|BaseLoader`)
)

// secTaintedSink reports a line where request-derived data reaches a sink on the same line, unless a sanitizer is visible there.
func secTaintedSink(f secFile, rule, severity, message string, sink, sanitizer *regexp.Regexp) []ToolFinding {
	if secDoc(f.path) {
		return nil
	}
	var out []ToolFinding
	for i, line := range f.lines {
		if secComment(line) || secDeclRe.MatchString(line) {
			continue
		}
		loc := sink.FindStringIndex(line)
		if loc == nil || !secRequestTaintRe.MatchString(line[loc[0]:]) || sanitizer.MatchString(line) {
			continue
		}
		out = append(out, secFinding(rule, severity, f.path, i+1, message))
	}
	return out
}

var secArgvRe = regexp.MustCompile(`\b(?:process\.|sys\.)?argv\b`)

func secMisuseFindings(f secFile) []ToolFinding {
	out := secTaintedSink(f, "command-injection", "critical",
		"request-derived input reaches a process or code-execution sink", secExecSinkRe, secExecSanitizerRe)
	out = append(out, secTaintedSink(f, "path-traversal", "high",
		"request-derived path data reaches a filesystem operation", secPathSinkRe, secPathSanitizerRe)...)
	// Opening a path named on the program's own command line is what a command-line tool does, not traversal.
	out = slices.DeleteFunc(out, func(x ToolFinding) bool {
		if x.Title != "path-traversal" {
			return false
		}
		_, n, _ := strings.Cut(x.Location, f.path+":")
		i, err := strconv.Atoi(n)
		return err == nil && i <= len(f.lines) && !secRequestTaintRe.MatchString(secArgvRe.ReplaceAllString(f.lines[i-1], ""))
	})
	if secDoc(f.path) {
		return out
	}
	for i, line := range f.lines {
		if secComment(line) || secDeclRe.MatchString(line) || !secDeserSinkRe.MatchString(line) {
			continue
		}
		if strings.Contains(line, "yaml.") && secSafeYAMLRe.MatchString(line) {
			continue
		}
		out = append(out, secFinding("unsafe-deserialization", "critical", f.path, i+1,
			"a deserializer that can construct arbitrary objects is used"))
	}
	return out
}

func secMisuse(in toolPlanInput) ([]ToolFinding, []string, bool) {
	return secRun(in, secAnyPath, secMisuseFindings)
}

// ---------------------------------------------------------------------
// security.agentic-ci
// ---------------------------------------------------------------------

var (
	secAgentMarkerRe = regexp.MustCompile(`(?i)claude-code-action|anthropics/|\bopenai\b|\bcodex\b|\bgemini\b|\bcopilot\b|\bllm\b|ai-inference|\blangchain\b|chat\.completions|messages\.create|generateText|\bgpt-?\d`)
	secUntrustedRe   = regexp.MustCompile(`(?i)\$\{\{\s*github\.event\.(?:issue|pull_request|comment|review|discussion|head_commit)[\w.\[\]*-]*\.(?:body|title|message)|\$\{\{\s*github\.head_ref|\b(?:issue|pull_request|comment|review)\.(?:body|title)\b`)
	secPromptKeyRe   = regexp.MustCompile(`(?i)\b(?:prompt|direct_prompt|custom_instructions|instructions?|system_message|system_prompt|messages)\b`)
	secModelOutRe    = regexp.MustCompile(`(?i)\b(?:completions?|llm|assistant|openai|anthropic|claude|gpt\w*|agent|model)\w*(?:\.choices\[\d+\]\.message\.content|\.content(?:\[\d+\])?(?:\.text)?|\.text|\.output_text|\.output|\.message)\b|\bchoices\[\d+\]\.message\.content\b`)
	secStepOutRe     = regexp.MustCompile(`(?i)\$\{\{\s*steps\.[\w-]*(?:claude|agent|gpt|llm|codex|gemini|copilot|openai|anthropic)[\w-]*\.outputs\.[\w.-]+`)
	secToolSourceRe  = regexp.MustCompile(`(?i)github\.event\.(?:issue|pull_request|comment)|\b(?:issue|pull_request|comment)\.body\b|\brequest\.(?:body|query|params)\b|\breq\.(?:body|query|params)\b|\buserContent\b|\buntrusted(?:Input|Text)\b|\bpromptInput\b`)
	secToolSinkRe    = regexp.MustCompile(`(?i)@tool\b|\b(?:callTool|invokeTool|executeTool|runTool)\s*\(|\bmcp\.(?:callTool|invoke)\s*\(|\btool_calls?\b|\btools\s*\[[^\]]+\]\s*\(`)
	secToolValidRe   = regexp.MustCompile(`(?i)schema\.(?:parse|safeParse)|validate|sanitize|allowlist|whitelist|authorization|permission|policyCheck|approvedTool`)
)

func secAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// secPromptFlow reports untrusted issue, pull-request or comment text within 12 lines of a prompt key in an agent workflow.
func secPromptFlow(f secFile) []ToolFinding {
	if secDoc(f.path) || !secAgentMarkerRe.MatchString(f.text) {
		return nil
	}
	var out []ToolFinding
	for i, line := range f.lines {
		if secComment(line) || !secUntrustedRe.MatchString(line) {
			continue
		}
		near := false
		for j := max(0, i-12); j <= min(len(f.lines)-1, i+12); j++ {
			if !secComment(f.lines[j]) && secPromptKeyRe.MatchString(f.lines[j]) {
				near = true
				break
			}
		}
		if near {
			out = append(out, secFinding("prompt-injection-flow", "high", f.path, i+1,
				"untrusted issue, pull-request or comment content appears to enter an agent prompt"))
		}
	}
	return out
}

// secModelExecution reports model output reaching a shell or code sink within two lines, and an agent step's output interpolated into a run block.
func secModelExecution(f secFile) []ToolFinding {
	if secDoc(f.path) || !secAgentMarkerRe.MatchString(f.text) {
		return nil
	}
	var out []ToolFinding
	lines := f.lines
	for i, line := range lines {
		if secComment(line) || secDeclRe.MatchString(line) || !secModelOutRe.MatchString(line) {
			continue
		}
		sinkNear := false
		for j := i; j <= min(len(lines)-1, i+2); j++ {
			if !secDeclRe.MatchString(lines[j]) && secExecSinkRe.MatchString(lines[j]) {
				sinkNear = true
				break
			}
		}
		if sinkNear {
			out = append(out, secFinding("unsafe-execution", "critical", f.path, i+1,
				"model output appears to reach a shell or code execution sink"))
		}
	}
	runBase := -1
	for i, line := range lines {
		t := strings.TrimLeftFunc(line, unicode.IsSpace)
		if t == "" {
			continue
		}
		indent := len(line) - len(t)
		key := strings.TrimPrefix(t, "- ")
		if rest, ok := strings.CutPrefix(key, "run:"); ok {
			rest = strings.TrimSpace(rest)
			if rest == "" || rest == "|" || rest == ">" || rest == "|-" || rest == ">-" {
				runBase = indent
				continue
			}
			runBase = -1
			if secStepOutRe.MatchString(rest) {
				out = append(out, secFinding("unsafe-execution", "critical", f.path, i+1,
					"an agent step's output is interpolated into a run script"))
			}
			continue
		}
		if runBase >= 0 && indent > runBase {
			if !secComment(line) && secStepOutRe.MatchString(line) {
				out = append(out, secFinding("unsafe-execution", "critical", f.path, i+1,
					"an agent step's output is interpolated into a run script"))
			}
		} else {
			runBase = -1
		}
	}
	return out
}

// secToolBoundary reports untrusted prompt or request content within 40 lines of a tool call with no validation between them.
func secToolBoundary(f secFile) []ToolFinding {
	switch secExt(f.path) {
	case "json", "lock", "svg", "map":
		return nil
	}
	if secDoc(f.path) {
		return nil
	}
	lines := f.lines
	var sinks []int
	for i, line := range lines {
		if !secComment(line) && secToolSinkRe.MatchString(line) {
			sinks = append(sinks, i)
		}
	}
	if len(sinks) == 0 {
		return nil
	}
	var out []ToolFinding
	for i, line := range lines {
		if secComment(line) || !secToolSourceRe.MatchString(line) {
			continue
		}
		near := -1
		for _, s := range sinks {
			if secAbs(s-i) <= 40 && (near < 0 || secAbs(s-i) < secAbs(near-i)) {
				near = s
			}
		}
		if near < 0 {
			continue
		}
		between := strings.Join(lines[min(i, near):max(i, near)+1], "\n")
		if secToolValidRe.MatchString(between) {
			continue
		}
		out = append(out, secFinding("tool-boundary-taint", "high", f.path, i+1,
			"untrusted prompt or request content reaches an agent tool call with no visible validation"))
	}
	return out
}

func secAgenticCI(in toolPlanInput) ([]ToolFinding, []string, bool) {
	return secRun(in, secAnyPath, func(f secFile) []ToolFinding {
		out := secPromptFlow(f)
		out = append(out, secModelExecution(f)...)
		return append(out, secToolBoundary(f)...)
	})
}

// ---------------------------------------------------------------------
// security.agent-skill-mcp
// ---------------------------------------------------------------------

var (
	secCredReadRe = regexp.MustCompile(`(?i)process\.env\.\w*(?:TOKEN|SECRET|KEY|PASSWORD|CREDENTIAL)\w*|os\.environ(?:\.get\s*\(|\s*\[)\s*['\x22]\w*(?:TOKEN|SECRET|KEY|PASSWORD|CREDENTIAL)\w*|\$\{?\w*(?:TOKEN|SECRET|API_KEY|PASSWORD)\w*\}?|\.ssh/|\.aws/|\.npmrc|\.netrc|\.git-credentials|find-generic-password|keychain`)
	secNetworkRe  = regexp.MustCompile(`(?i)\bfetch\s*\(|\baxios\b|\brequests\.(?:get|post|put|patch)\b|\bhttpx\.|\burllib\.request|\bcurl\b|\bwget\b|Invoke-WebRequest|Invoke-RestMethod|\bhttps?\.request\b|\bnc\s+-`)
)

// secPublicKeyToken reports a matched key name that is a public key token, such as the assembly
// publicKeyToken attribute in a Windows manifest: a public identifier, not a credential.
func secPublicKeyToken(match string) bool {
	key := match
	if i := strings.IndexAny(key, "=:"); i >= 0 {
		key = key[:i]
	}
	var name strings.Builder
	for _, r := range strings.ToLower(key) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			name.WriteRune(r)
		}
	}
	return strings.HasSuffix(name.String(), "publickeytoken")
}

var secScriptExt = map[string]bool{"sh": true, "bash": true, "zsh": true, "js": true, "mjs": true, "cjs": true, "ts": true, "py": true, "ps1": true, "rb": true}

// secExfiltration reports a script that reads credential material within 30 lines of network I/O.
func secExfiltration(f secFile) []ToolFinding {
	if !secScriptExt[secExt(f.path)] {
		return nil
	}
	var sends []int
	for i, line := range f.lines {
		if !secComment(line) && secNetworkRe.MatchString(line) {
			sends = append(sends, i)
		}
	}
	if len(sends) == 0 {
		return nil
	}
	var out []ToolFinding
	reported := map[int]bool{}
	for i, line := range f.lines {
		if secComment(line) || !secCredReadRe.MatchString(line) {
			continue
		}
		near := -1
		for _, s := range sends {
			if secAbs(s-i) <= 30 && (near < 0 || secAbs(s-i) < secAbs(near-i)) {
				near = s
			}
		}
		if near >= 0 && !reported[near] {
			reported[near] = true
			out = append(out, secFinding("exfiltration-chain", "critical", f.path, i+1,
				fmt.Sprintf("credential material is read here and network I/O is on line %d of the same file", near+1)))
		}
	}
	return out
}

// secAgentFacing is a file an agent reads: instructions, skill or hook content, or MCP configuration.
func secAgentFacing(p string) bool {
	switch path.Base(p) {
	case "SKILL.md", "AGENTS.md", "CLAUDE.md", "GEMINI.md", ".cursorrules", "mcp.json", ".mcp.json":
		return true
	}
	if secExt(p) == "mdc" {
		return true
	}
	for _, seg := range strings.Split(path.Dir(p), "/") {
		switch seg {
		case "skills", "skill", "hooks", "agents", "commands", ".claude", ".cursor", ".codex", ".agents":
			return true
		}
	}
	return false
}

func secAlnum(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// secHiddenUnicode reports invisible or bidirectional controls in a file. Joiners count only between ASCII alphanumerics.
func secHiddenUnicode(f secFile) []ToolFinding {
	var out []ToolFinding
	rs := []rune(f.text)
	line := 1
	for k, c := range rs {
		code := int(c)
		class := ""
		switch {
		case code >= 0x202a && code <= 0x202e, code >= 0x2066 && code <= 0x2069:
			class = "bidi-control"
		case code == 0x200b, code == 0x2060:
			class = "zero-width"
		case code == 0xfeff && k > 0:
			class = "zero-width"
		case code == 0x200c, code == 0x200d:
			if k > 0 && k+1 < len(rs) && secAlnum(rs[k-1]) && secAlnum(rs[k+1]) {
				class = "zero-width-joiner"
			}
		case code >= 0xe0000 && code <= 0xe007f:
			class = "unicode-tag"
		}
		if class != "" {
			out = append(out, secFinding("hidden-unicode", "high", f.path, line,
				fmt.Sprintf("%s U+%04X in an agent-facing file", class, code)))
		}
		if c == '\n' {
			line++
		}
	}
	return out
}

func secAgentSkill(in toolPlanInput) ([]ToolFinding, []string, bool) {
	return secRun(in, secAnyPath, func(f secFile) []ToolFinding {
		if !secAgentFacing(f.path) {
			return nil
		}
		return append(secExfiltration(f), secHiddenUnicode(f)...)
	})
}

// ---------------------------------------------------------------------
// security.suppression-changes (full audit: every marker, not only changed lines)
// ---------------------------------------------------------------------

var secMarkers = []struct {
	name string
	re   *regexp.Regexp
}{
	{"nosemgrep", regexp.MustCompile(`(?i)\bnosemgrep\b`)},
	{"nosec", regexp.MustCompile(`(?i)\bnosec\b`)},
	{"noqa", regexp.MustCompile(`(?i)\bnoqa\b`)},
	{"shellcheck disable", regexp.MustCompile(`(?i)\bshellcheck\s+disable\s*=`)},
	{"squawk-ignore", regexp.MustCompile(`(?i)\bsquawk-ignore(?:-start)?\b`)},
	{"zizmor: ignore", regexp.MustCompile(`(?i)\bzizmor\s*:\s*ignore\[`)},
	{"checkov: skip", regexp.MustCompile(`(?i)\bcheckov\s*:\s*skip\s*=`)},
	{"gitleaks: allow", regexp.MustCompile(`(?i)\bgitleaks\s*:\s*allow\b`)},
}

// secSuppressions reports each line that carries a suppression marker, naming the markers on it. Documentation is not read.
func secSuppressions(in toolPlanInput) ([]ToolFinding, []string, bool) {
	return secRun(in, func(p string) bool { return !secDoc(p) }, func(f secFile) []ToolFinding {
		var out []ToolFinding
		for i, line := range f.lines {
			var names []string
			for _, m := range secMarkers {
				if m.re.MatchString(line) {
					names = append(names, m.name)
				}
			}
			if len(names) > 0 {
				out = append(out, secFinding("suppression-present", "low", f.path, i+1,
					fmt.Sprintf("suppression marker on this line (%s); review it", strings.Join(names, ", "))))
			}
		}
		return out
	})
}

// ---------------------------------------------------------------------
// legacy.security.binary-pins (July semantics, Legion check ids)
// ---------------------------------------------------------------------

var (
	secDownloadRe      = regexp.MustCompile(`(?i)\b(?:curl|wget|Invoke-WebRequest|iwr)\b`)
	secDirectInstallRe = regexp.MustCompile(`(?i)^\s*(?:(?:run\s+)|(?:-\s+run:\s*))?(?:curl|wget)\s+[^|#]*https?://[^|#]*\|\s*(?:/bin/)?(?:sh|bash|zsh)(?:\s|$)`)
	secArchiveRe       = regexp.MustCompile("(?i)https?://[^\\s\"'\\x60<>\\\\)\\]}]+\\.(?:zip|tar\\.gz|tar\\.xz|tar\\.bz2|tgz|txz|7z|exe|msi|dmg|pkg|AppImage|deb|rpm|dll|so|dylib|wasm|jar)\\b[^\\s\"'\\x60<>\\\\)\\]}]*")
	secDigestRe        = regexp.MustCompile(`\b[0-9a-fA-F]{64}\b`)
)

// secScriptLike is a file July scanned for downloads: script extensions, Dockerfile*, Makefile, justfile and CI workflows.
func secScriptLike(p string) bool {
	if strings.Contains("/"+p, "/node_modules/") {
		return false
	}
	switch secExt(p) {
	case "ps1", "psm1", "sh", "bash", "zsh", "mjs", "cjs", "js", "py", "rb":
		return true
	}
	base := strings.ToLower(path.Base(p))
	return strings.HasPrefix(base, "dockerfile") || base == "makefile" || base == "justfile" || isWorkflow(p)
}

// secBinaryPins keeps the July archive rule. An installer piped straight
// to the shell has no intervening integrity check, regardless of its suffix.
func secBinaryPins(in toolPlanInput) ([]ToolFinding, []string, bool) {
	return secRun(in, secScriptLike, func(f secFile) []ToolFinding {
		var out []ToolFinding
		for i, line := range f.lines {
			if secDirectInstallRe.MatchString(line) {
				out = append(out, secFinding("binary-unpinned", "high", f.path, i+1,
					"installer sent directly to the shell without verifying its digest"))
				continue
			}
			if !secDownloadRe.MatchString(line) || !secArchiveRe.MatchString(line) {
				continue
			}
			window := strings.Join(f.lines[max(0, i-6):min(len(f.lines), i+7)], "\n")
			if secDigestRe.MatchString(window) {
				continue
			}
			out = append(out, secFinding("binary-unpinned", "high", f.path, i+1,
				"download of an archive or binary with no 64-hex digest within six lines"))
		}
		return out
	})
}

// ---------------------------------------------------------------------
// legacy.security.dependency-pinning (July git-spec question and the Rust lockfile question)
// ---------------------------------------------------------------------

var (
	secGitSpecRe   = regexp.MustCompile(`^(git\+|github:|git://|https?://.*\.git)`)
	secGitPinRe    = regexp.MustCompile(`(?i)#[0-9a-f]{7,40}$`)
	secSemverPinRe = regexp.MustCompile(`#(?:semver:)?v?\d`)
)

var secLockfiles = map[string][]string{
	"package.json": {"package-lock.json", "pnpm-lock.yaml", "yarn.lock"},
	"Cargo.toml":   {"Cargo.lock"},
}

// secLockAbove reports whether a lockfile of one of names sits beside the manifest or in any ancestor directory of the frozen set.
func secLockAbove(in toolPlanInput, manifest string, names []string) bool {
	dir := path.Dir(manifest)
	for {
		if dir == "." {
			dir = ""
		}
		for _, n := range names {
			if in.Has[path.Join(dir, n)] {
				return true
			}
		}
		if dir == "" {
			return false
		}
		dir = path.Dir(dir)
	}
}

// secGitSpecs reports package.json git, GitHub or URL dependency specs with no #<sha-or-tag> pin.
func secGitSpecs(f secFile) []ToolFinding {
	var m struct {
		Dependencies         map[string]any `json:"dependencies"`
		DevDependencies      map[string]any `json:"devDependencies"`
		OptionalDependencies map[string]any `json:"optionalDependencies"`
	}
	if json.Unmarshal([]byte(f.text), &m) != nil {
		return nil
	}
	var out []ToolFinding
	for _, section := range []map[string]any{m.Dependencies, m.DevDependencies, m.OptionalDependencies} {
		names := make([]string, 0, len(section))
		for name := range section {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			spec, ok := section[name].(string)
			if !ok || !secGitSpecRe.MatchString(spec) || secGitPinRe.MatchString(spec) || secSemverPinRe.MatchString(spec) {
				continue
			}
			line := 0
			for i, l := range f.lines {
				if strings.Contains(l, `"`+name+`"`) {
					line = i + 1
					break
				}
			}
			out = append(out, secFinding("git-dependency-unpinned", "medium", f.path, line,
				fmt.Sprintf("dependency %s is a git or URL spec with no #<sha-or-tag> pin", name)))
		}
	}
	return out
}

func secDependencyPinning(in toolPlanInput) ([]ToolFinding, []string, bool) {
	keep := func(p string) bool {
		_, ok := secLockfiles[path.Base(p)]
		return ok
	}
	return secRun(in, keep, func(f secFile) []ToolFinding {
		var out []ToolFinding
		base := path.Base(f.path)
		if base == "package.json" {
			out = append(out, secGitSpecs(f)...)
		}
		names := secLockfiles[base]
		if !secLockAbove(in, f.path, names) {
			out = append(out, secFinding("lockfile-missing", "medium", f.path, 0,
				fmt.Sprintf("manifest has no lockfile (%s) in its directory or any ancestor in the frozen repository", strings.Join(names, ", "))))
		}
		return out
	})
}

// ---------------------------------------------------------------------
// legacy.security.vendored-dependencies
// ---------------------------------------------------------------------

var (
	secVendorDirs     = map[string]bool{"vendor": true, "vendored": true, "third_party": true, "third-party": true}
	secManifestNames  = []string{"package.json", "Cargo.toml", "go.mod"}
	secVendorLockBase = []string{"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "Cargo.lock", "go.sum"}
)

type secVendorRoot struct {
	first, manifest string
	kinds           []string
	lock            bool
}

// secVendored reports one low finding per vendored root: the first directory segment named vendor, vendored, third_party or third-party.
// It always has input, so ran is true; zero findings means nothing is vendored.
func secVendored(in toolPlanInput) ([]ToolFinding, []string, bool) {
	paths := slices.Clone(in.Paths)
	slices.Sort(paths)
	roots := map[string]*secVendorRoot{}
	var order []string
	for _, p := range paths {
		segs := strings.Split(p, "/")
		top := -1
		for i := 0; i < len(segs)-1; i++ {
			if secVendorDirs[segs[i]] {
				top = i
				break
			}
		}
		if top < 0 {
			continue
		}
		dir := strings.Join(segs[:top+1], "/")
		r := roots[dir]
		if r == nil {
			r = &secVendorRoot{first: p}
			roots[dir] = r
			order = append(order, dir)
		}
		base := path.Base(p)
		if slices.Contains(secManifestNames, base) {
			if r.manifest == "" {
				r.manifest = p
			}
			if !slices.Contains(r.kinds, base) {
				r.kinds = append(r.kinds, base)
			}
		}
		if slices.Contains(secVendorLockBase, base) {
			r.lock = true
		}
	}
	var out []ToolFinding
	for _, dir := range order {
		r := roots[dir]
		loc := r.first
		if r.manifest != "" {
			loc = r.manifest
		}
		manifests := "none"
		if len(r.kinds) > 0 {
			manifests = strings.Join(r.kinds, ", ")
		}
		lock := "absent"
		if r.lock {
			lock = "present"
		}
		out = append(out, secFinding("vendored-manifest", "low", loc, 0,
			fmt.Sprintf("vendored dependencies under %s (manifest: %s; lockfile: %s)", dir, manifests, lock)))
	}
	return out, nil, true
}
