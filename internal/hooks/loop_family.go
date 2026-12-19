package hooks

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
)

// Port of core/hooks/loop_guard.py lines 90-250 family computation:
// _command_family, _covers_recovery and the _h hash. Pure functions: no
// signatures, no ledger state, no shell tokenizing (the caller supplies argv).

var (
	loopFamGoTest   = regexp.MustCompile(`(?i)(?:^|[;&\n])\s*(?:go|go\.exe)\s+test(?:\s|$)`)
	loopFamResult   = regexp.MustCompile(`(?m)^(FAIL|ok)\s+(\S+)\s+(?:[\d.]+s|\(cached\)|\[build failed\])`)
	loopFamReadOnly = regexp.MustCompile(`^\s*(cat|bat|less|head|tail|sed\s+-n|awk|grep|rg|ag|ls|tree|find|fd|wc|stat|file|jq|yq|git\s+(show|diff|log|blame|status|grep)|lg-(ctx|hunks|risk|files|stats|hotspots)|legion\s+(ctx|hunks|risk|files|stats|hotspots))\b`)
	loopFamLead     = regexp.MustCompile(`^\s*(?:(?:[A-Za-z_]\w*=\S*|cd\s+\S+)\s*(?:;|&&)\s*)+`)
	loopFamANSI     = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
	loopFamFailLine = regexp.MustCompile(`(?m)^\s*(?:FAIL\b|--- FAIL:)`)
	loopFamAlt      = regexp.MustCompile(`^[\p{L}\p{N}_]+(?:\|[\p{L}\p{N}_]+)+$`)
	loopFamOperator = map[string]bool{"|": true, "||": true, "&": true, "&&": true, ";": true, "2>": true}
)

// FamilyCall is one already-parsed shell call. Callers only pass calls whose
// kind is "shell"; Python returns "" for any other kind.
type FamilyCall struct {
	Command string
	// Words is the shlex(posix, punctuation_chars=";&|", whitespace_split)
	// tokenization of the text after the single `go test` match (see
	// SplitGoTest). Operator tokens may be included; Words stops at the first.
	Words    []string
	WordsErr bool // tokenizing failed (Python ValueError)
	Output   string
	Passed   bool
	IsError  *bool // nil = unknown
	ExitCode *int  // nil = unknown
}

// FamilyResult is the family scope ("" = none) and the per-name recovery
// scopes a passing alternation `-run A|B` also recovers (sorted; Python's set
// order is unspecified).
type FamilyResult struct {
	Scope     string
	Recovered []string
}

// SplitGoTest returns the text before the `go test` match, the text after it
// and the match count, on the stripped command. Callers tokenize rest.
func SplitGoTest(command string) (prefix, rest string, runs int) {
	cmd := strings.TrimSpace(command)
	m := loopFamGoTest.FindAllStringIndex(cmd, -1)
	if len(m) != 1 {
		return "", "", len(m)
	}
	return cmd[:m[0][0]], cmd[m[0][1]:], 1
}

// CoversRecovery reports whether a passing family clears a failed family.
func CoversRecovery(passed, failed string) bool {
	return passed == failed || (strings.HasPrefix(passed, "go") && !strings.Contains(passed, ":") && strings.HasPrefix(failed, passed+":"))
}

// ComputeFamily ports _command_family.
func ComputeFamily(c FamilyCall) FamilyResult {
	cmd := strings.TrimSpace(c.Command)
	if cmd == "" || loopFamReadOnly.MatchString(loopFamLead.ReplaceAllString(cmd, "")) {
		return FamilyResult{}
	}
	clean := loopFamANSI.ReplaceAllString(c.Output, "")
	if c.Passed && ((c.IsError != nil && *c.IsError) || (c.ExitCode != nil && *c.ExitCode != 0) || loopFamFailLine.MatchString(clean)) {
		return FamilyResult{}
	}
	explicit := (c.ExitCode != nil && *c.ExitCode == 0) || (c.IsError != nil && !*c.IsError)
	chained := loopFamChained(cmd)
	prefix, _, runs := SplitGoTest(cmd)
	fallback := func() FamilyResult {
		if c.Passed {
			return FamilyResult{}
		}
		return FamilyResult{Scope: "cmd" + loopHash(cmd)}
	}
	if runs == 1 {
		var words []string
		if c.WordsErr {
			return fallback()
		}
		for _, w := range c.Words {
			if loopFamOperator[w] {
				break
			}
			words = append(words, w)
		}
		filters := map[string]string{}
		targets := []string{}
		for i := 0; i < len(words); i++ {
			word := words[i]
			name, value, eq := strings.Cut(word, "=")
			flag := ""
			if strings.HasPrefix(name, "-") {
				flag = strings.TrimLeft(name, "-")
			}
			switch flag {
			case "run", "skip", "bench", "list", "tags", "count", "timeout":
				if !eq {
					if i+1 >= len(words) {
						return fallback()
					}
					i++
					value = words[i]
				}
				if flag != "count" && flag != "timeout" {
					filters[flag] = value
				}
			case "short", "race", "failfast":
				if eq {
					filters[flag] = value
				} else {
					filters[flag] = "true"
				}
			default:
				targets = append(targets, word)
			}
		}
		_, hasList := filters["list"]
		if c.Passed && (strings.Contains(clean, "[no tests to run]") || hasList) {
			return FamilyResult{}
		}
		want := "FAIL"
		if c.Passed {
			want = "ok"
		}
		seen := map[string]bool{}
		packages := []string{}
		for _, m := range loopFamResult.FindAllStringSubmatch(clean, -1) {
			if m[1] == want && !seen[m[2]] {
				seen[m[2]] = true
				packages = append(packages, m[2])
			}
		}
		sort.Strings(packages)
		if len(packages) == 0 && c.Passed && (!explicit || chained) {
			return FamilyResult{}
		}
		selection := filters["run"]
		delete(filters, "run")
		var first any = []any{prefix, targets}
		if len(packages) > 0 {
			first = packages
		}
		pkg := "go" + loopHash([]any{first, filters})
		if selection == "" {
			return FamilyResult{Scope: pkg}
		}
		res := FamilyResult{Scope: pkg + ":" + loopHash(selection)}
		if c.Passed && loopFamAlt.MatchString(selection) {
			uniq := map[string]bool{}
			for _, n := range strings.Split(selection, "|") {
				uniq[pkg+":"+loopHash(n)] = true
			}
			for k := range uniq {
				res.Recovered = append(res.Recovered, k)
			}
			sort.Strings(res.Recovered)
		}
		return res
	}
	if c.Passed && (!explicit || chained) {
		return FamilyResult{}
	}
	return FamilyResult{Scope: "cmd" + loopHash(cmd)}
}

func loopFamChained(cmd string) bool {
	return strings.ContainsAny(loopFamLead.ReplaceAllString(cmd, ""), "|;&\n")
}

// loopHash ports _h: sha1(json.dumps(v, sort_keys=True))[:10]. Supported
// values: string, []string, []any, map[string]string.
func loopHash(v any) string {
	sum := sha1.Sum([]byte(loopPyJSON(v)))
	return hex.EncodeToString(sum[:])[:10]
}

func loopPyJSON(v any) string {
	switch t := v.(type) {
	case string:
		return loopPyString(t)
	case []string:
		parts := make([]string, len(t))
		for i, s := range t {
			parts[i] = loopPyString(s)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []any:
		parts := make([]string, len(t))
		for i, s := range t {
			parts[i] = loopPyJSON(s)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]string:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = loopPyString(k) + ": " + loopPyString(t[k])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	panic(fmt.Sprintf("loopPyJSON: unsupported %T", v))
}

// loopPyString matches json.dumps(ensure_ascii=True) for one string.
func loopPyString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r >= ' ' && r <= '~':
			b.WriteRune(r)
		case r > 0xFFFF:
			r1, r2 := utf16.EncodeRune(r)
			fmt.Fprintf(&b, `\u%04x\u%04x`, r1, r2)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
