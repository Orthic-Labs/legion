package hooks

import (
	"crypto/sha1"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode"
)

// Port of refusal_signature in core/hooks/loop_guard.py (lines 24 and 208-215).
// Pure classification: no ledger, no state, no recovery handling.

// refusalWindow mirrors text[m.start():m.start() + 4000] (characters).
const refusalWindow = 4000

// refusalWS is Python's Unicode \s: ASCII whitespace, the file/group/record/unit
// separators, NEL and every Z category character.
const refusalWS = `\t\n\v\f\r \x1c-\x1f\x85\p{Z}`

var (
	// REFUSAL = (^|\n)\s*(\w+:\w+ hook error:|\[legion rule\]), case-insensitive.
	// Python \w is Unicode alphanumerics plus underscore.
	refusalPattern = regexp.MustCompile(`(?i)(^|\n)[` + refusalWS + `]*([\p{L}\p{N}_]+:[\p{L}\p{N}_]+ hook error:|\[legion rule\])`)
	refusalSpace   = regexp.MustCompile(`[` + refusalWS + `]+`)
)

func refusalIsSpace(r rune) bool {
	return unicode.Is(unicode.Z, r) || (r >= 9 && r <= 13) || (r >= 0x1c && r <= 0x1f) || r == 0x85
}

// refusalLower mirrors str.lower for the one case Go's simple mapping differs
// on without context (U+0130 lowers to "i" + combining dot above in Python).
func refusalLower(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "İ", "i̇"))
}

// RefusalSignature returns "refusal-" plus the first ten hex digits of the
// SHA-1 of the normalized refusal reason, and true, when text holds a hook
// refusal marker. The reason is the first line starting with "why:" within the
// 4000 characters from the marker (ANSI removed), else the first line there.
// Distinct reason text yields distinct signatures; marker, hook name and the
// lines after the reason do not matter. It returns "", false otherwise.
func RefusalSignature(text string) (string, bool) {
	loc := refusalPattern.FindStringIndex(text)
	if loc == nil {
		return "", false
	}
	window := text[loc[0]:]
	if r := []rune(window); len(r) > refusalWindow {
		window = string(r[:refusalWindow])
	}
	window = strings.TrimFunc(loopANSI.ReplaceAllString(window, ""), refusalIsSpace)
	rest := strings.Split(window, "\n")
	why := rest[0]
	for _, ln := range rest {
		if strings.HasPrefix(refusalLower(strings.TrimFunc(ln, refusalIsSpace)), "why:") {
			why = ln
			break
		}
	}
	s := refusalSpace.ReplaceAllString(refusalLower(strings.TrimFunc(why, refusalIsSpace)), " ")
	sum := sha1.Sum([]byte(s))
	return "refusal-" + hex.EncodeToString(sum[:])[:10], true
}
