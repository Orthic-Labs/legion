package hooks

import (
	"regexp"
	"strings"
)

// Port of core/hooks/loop_guard.py lines 30-90 (Go-specific part of
// error_signature). No grouping, hashing, scope or state: it returns the
// ordered Go evidence strings only.

// goSignatureTextCap mirrors text[:20000] in error_signature (characters).
const goSignatureTextCap = 20000

var (
	loopANSI     = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
	loopGoFail   = regexp.MustCompile(`^[\s\p{Z}]*--- FAIL:[\s\p{Z}]+(\S+)`)
	loopGoAssert = regexp.MustCompile(`^[\s\p{Z}]*([\p{L}\p{N}_./\\-]+_test\.go):\p{Nd}+(?::\p{Nd}+)?:[\s\p{Z}]*(.*)$`)
	loopGoBare   = regexp.MustCompile(`^FAIL\b`)
	loopGoResult = regexp.MustCompile(`(?m)^(FAIL|ok)\s+(\S+)\s+(?:[\d.]+s|\(cached\)|\[build failed\])`)

	loopNormHex   = regexp.MustCompile(`0x[0-9a-f]+`)
	loopNormTmp   = regexp.MustCompile(`(/tmp|/var/folders|/private/var)[^\s:'"]*`)
	loopNormSha   = regexp.MustCompile(`\b[0-9a-f]{7,40}\b`)
	loopNormNum   = regexp.MustCompile(`\p{Nd}+(?:\.\p{Nd}+)?`)
	loopNormSpace = regexp.MustCompile(`[\s\p{Z}]+`)
	loopPathSplit = regexp.MustCompile(`[\\/]`)
)

// loopNorm mirrors _norm: lowercase, then mask hex literals, temp paths, hash
// like words and numbers, then collapse whitespace.
func loopNorm(line string) string {
	s := strings.ToLower(strings.TrimSpace(line))
	s = loopNormHex.ReplaceAllString(s, "#")
	s = loopNormTmp.ReplaceAllString(s, "<tmp>")
	s = loopNormSha.ReplaceAllString(s, "#")
	s = loopNormNum.ReplaceAllString(s, "#")
	return loopNormSpace.ReplaceAllString(s, " ")
}

// GoFailureSignatures returns, in order, "go-fail <test>" and
// "go-assert <file>: <normalized text>" evidence (only when the first 20000
// characters hold a "--- FAIL:" or a line starting with FAIL), then
// "go-package <pkg>" for every FAIL package result in the whole output
// (package fallback). Duplicates are kept; it returns nil when nothing matches.
func GoFailureSignatures(output string) []string {
	if output == "" {
		return nil
	}
	head := output
	if r := []rune(output); len(r) > goSignatureTextCap {
		head = string(r[:goSignatureTextCap])
	}
	lines := strings.Split(loopANSI.ReplaceAllString(head, ""), "\n")

	hasGo := false
	for _, ln := range lines {
		if loopGoFail.MatchString(ln) || loopGoBare.MatchString(ln) {
			hasGo = true
			break
		}
	}

	var out []string
	if hasGo {
		for _, ln := range lines {
			if m := loopGoFail.FindStringSubmatch(ln); m != nil {
				out = append(out, "go-fail "+m[1])
				continue
			}
			if m := loopGoAssert.FindStringSubmatch(ln); m != nil {
				parts := loopPathSplit.Split(m[1], -1)
				base := strings.ToLower(parts[len(parts)-1])
				out = append(out, "go-assert "+base+": "+loopNorm(m[2]))
			}
		}
	}

	for _, m := range loopGoResult.FindAllStringSubmatch(loopANSI.ReplaceAllString(output, ""), -1) {
		if m[1] == "FAIL" {
			out = append(out, "go-package "+m[2])
		}
	}
	return out
}
