package hooks

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Pure Go failure entry: ports the Go-test path of core/hooks/loop_guard.py
// record() lines 309-330 (error_signature, the go family rehash and _tag). No
// ledger, no persistence, no enforcement, no shell parsing (the caller supplies
// argv through GoCallInput). Anything that is not Go test evidence is refused.
//
// The generic non-Go error_signature and exit|N fallback are also exposed for
// callers that share loop bookkeeping with Go calls.

const (
	loopFamMark   = "~f"
	loopSameBatch = "~same-batch"
)

// Refusals: the call is not a Go test failure entry.
var (
	ErrEntryNotGoTest  = errors.New("loop entry: not exactly one go test in a shell call")
	ErrEntryNoFailure  = errors.New("loop entry: call is not a failure")
	ErrEntryNoEvidence = errors.New("loop entry: no Go test failure evidence")
	ErrEntryUnknown    = errors.New("loop entry: family unknown or empty")
	ErrEntryRefusal    = errors.New("loop entry: output is a hook refusal, not a Go failure")
)

// GenericErrorSignature ports error_signature for non-Go output. It returns
// an empty string when output has no canonical error line; non-zero exit then gets the
// Python-compatible exit|N signature.
func GenericErrorSignature(output string, exitCode *int) string {
	head := output
	if r := []rune(head); len(r) > 20000 {
		head = string(r[:20000])
	}
	head = loopANSI.ReplaceAllString(head, "")
	var lines []string
	for _, ln := range strings.Split(head, "\n") {
		if loopEntErrLine.MatchString(ln) {
			lines = append(lines, loopNorm(ln))
			if len(lines) == 12 {
				break
			}
		}
	}
	if len(lines) == 0 && exitCode != nil && *exitCode != 0 {
		return loopEntSHA("exit|"+strconv.Itoa(*exitCode), 12)
	}
	if len(lines) == 0 {
		return ""
	}
	sort.Strings(lines)
	return loopEntSHA(strings.Join(uniqueStrings(lines), "\n"), 12)
}

func uniqueStrings(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

const (
	loopEntWS  = `[\s\p{Z}]`
	loopEntEnd = `(?:[^\p{L}\p{N}_]|$)`
)

var (
	// ERRLINE with Python's Unicode \s, \w and \b widened for RE2.
	loopEntErrLine = regexp.MustCompile(`(?i)(?:(?:^|[:\]]` + loopEntWS + `*|^E` + loopEntWS + `+)(?:error|fatal|panic|traceback|exception|failed|failure)` + loopEntEnd +
		`|[\p{L}\p{N}_]+(?:Error|Exception):` +
		`|^(?:FAIL|FAILED|ERROR)` + loopEntEnd +
		`|exit (?:code|status) [1-9]` +
		`|command not found|no such file or directory|permission denied|undefined reference|assertion failed|timed out)`)
	loopEntSummary = regexp.MustCompile(`(?i)^` + loopEntWS + `*(?:FAIL|FAILED|ok)` + loopEntEnd)
	loopEntRefusal = regexp.MustCompile(`(?i)(?:^|\n)` + loopEntWS + `*(?:[\p{L}\p{N}_]+:[\p{L}\p{N}_]+ hook error:|\[legion rule\])`)
)

func loopEntSHA(s string, n int) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])[:n]
}

// GoErrorSignature ports error_signature for Go test output: sha1 (12 hex) of
// the sorted unique evidence plus up to 12 other error lines. scope is the
// worktree fingerprint (Python passes it as `scope`). ok is false when no Go
// evidence exists.
func GoErrorSignature(output, scope string) (sig string, ok bool) {
	evidence := GoFailureSignatures(output)
	if len(evidence) == 0 {
		return "", false
	}
	packages, other := 0, 0
	for _, e := range evidence {
		if strings.HasPrefix(e, "go-package ") {
			packages++
		} else {
			other++
		}
	}
	head := output
	if r := []rune(output); len(r) > goSignatureTextCap {
		head = string(r[:goSignatureTextCap])
	}
	norm := append([]string(nil), evidence...)
	n := 0
	for _, ln := range strings.Split(loopANSI.ReplaceAllString(head, ""), "\n") {
		if !loopEntErrLine.MatchString(ln) || loopEntSummary.MatchString(ln) || loopGoFail.MatchString(ln) {
			continue
		}
		if n == 12 {
			break
		}
		n++
		norm = append(norm, loopNorm(ln))
	}
	if scope != "" && packages > 0 && other == 0 {
		norm = append(norm, "work "+scope)
	}
	uniq := map[string]bool{}
	var list []string
	for _, s := range norm {
		if !uniq[s] {
			uniq[s] = true
			list = append(list, s)
		}
	}
	sort.Strings(list)
	return loopEntSHA(strings.Join(list, "\n"), 12), true
}

// ParseErrSig ports _parse_sig: <base>[~f<family>][~same-batch].
func ParseErrSig(s string) (base, family string, sameBatch bool) {
	if strings.HasSuffix(s, loopSameBatch) {
		sameBatch = true
		s = strings.TrimSuffix(s, loopSameBatch)
	}
	base, family, _ = strings.Cut(s, loopFamMark)
	return
}

// TagErrSig ports _tag.
func TagErrSig(base, family string, sameBatch bool) string {
	s := base
	if family != "" {
		s += loopFamMark + family
	}
	if sameBatch {
		s += loopSameBatch
	}
	return s
}

// GoFailureEntry is the loop_calls evidence of one Go test failure.
type GoFailureEntry struct {
	Base       string // 12-hex error_signature, rehashed with the family for go scopes
	RawBase    string // error_signature before the family rehash
	Family     FamilyResult
	ErrSig     string   // tagged signature (Base~f<scope>[~same-batch])
	SameBatch  bool     // Base already failed earlier in this batch
	Scope      string   // worktree fingerprint the signature was built with
	ResultHash string   // _h(text[:4000] + "|" + fingerprint)
	Evidence   []string // ordered Go evidence strings
}

// BuildGoFailureEntry derives the entry for one call. fingerprint is the
// worktree fingerprint; priorSigs are the tagged signatures of failures still
// open earlier in the same batch. It refuses (with an Err* value) anything that
// is not a Go test failure with evidence and a known, non-empty family.
func BuildGoFailureEntry(in GoCallInput, fingerprint string, priorSigs []string) (GoFailureEntry, error) {
	var zero GoFailureEntry
	if loopEntRefusal.MatchString(in.Call.Output) {
		return zero, ErrEntryRefusal
	}
	in.Passed = false // Python computes the family with passed = not base
	ev := AnalyzeGoCall(in)
	if !ev.GoTest {
		return zero, ErrEntryNotGoTest
	}
	if !ev.Failure {
		return zero, ErrEntryNoFailure
	}
	raw, ok := GoErrorSignature(in.Call.Output, fingerprint)
	if !ok || len(ev.Signatures) == 0 {
		return zero, ErrEntryNoEvidence
	}
	if !ev.FamilyKnown || ev.Family.Scope == "" {
		return zero, ErrEntryUnknown
	}
	base := raw
	if strings.HasPrefix(ev.Family.Scope, "go") {
		base = loopHash([]string{raw, ev.Family.Scope})
	}
	same := false
	for _, p := range priorSigs {
		if b, _, _ := ParseErrSig(p); b == base {
			same = true
			break
		}
	}
	text := in.Call.Output
	if r := []rune(text); len(r) > 4000 {
		text = string(r[:4000])
	}
	return GoFailureEntry{
		Base:       base,
		RawBase:    raw,
		Family:     ev.Family,
		ErrSig:     TagErrSig(base, ev.Family.Scope, same),
		SameBatch:  same,
		Scope:      fingerprint,
		ResultHash: loopHash(text + "|" + fingerprint),
		Evidence:   ev.Signatures,
	}, nil
}
