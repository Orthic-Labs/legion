package audit

// JS/Node tool version parsing and version-gap classification.
//
// Ported from engine/crates/legion-audit/src/native_providers/code/
// javascript_native.rs (parse_version_output, version_gaps, the version half of
// validate_pin) and javascript_sdk.rs (pnpm_exact_re). Pure functions only: no
// process, no file read, no policy beyond what those sources state. An
// unrecognised probe is a gap, never a pass.

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// JSNativeProviderID prefixes every gap, as PROVIDER_ID does in the Rust source.
const JSNativeProviderID = "code.javascript.native"

// jsVersionLineLimit is the number of leading output lines searched (Rust: take(4)).
const jsVersionLineLimit = 4

// JSLinter is the executable id of a pinned native linter (Rust Linter::tool_id).
type JSLinter string

const (
	JSLinterOxlint JSLinter = "oxlint"
	JSLinterBiome  JSLinter = "biome"
)

// Known reports whether the linter is one of the two the Rust enum admits.
func (l JSLinter) Known() bool { return l == JSLinterOxlint || l == JSLinterBiome }

// Rust: \b(\d+\.\d+\.\d+)\b. RE2 \b and \d are ASCII-only, while the Rust regex
// crate is Unicode-aware: \d is Nd and \b uses \w (Alphabetic, M, Nd, Pc,
// Join_Control). jsFindVersion reproduces that with an explicit scanner.
//
// Rust: ^pnpm@(\d+\.\d+\.\d+)$ with no multiline flag; $ is end of text. \p{Nd}
// is the Unicode \d.
var jsPnpmExactRe = regexp.MustCompile(`^pnpm@(\p{Nd}+\.\p{Nd}+\.\p{Nd}+)$`)

// jsIsWordRune is the Rust regex Unicode \w set.
func jsIsWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) ||
		unicode.Is(unicode.Other_Alphabetic, r) || unicode.IsMark(r) ||
		unicode.Is(unicode.Nd, r) || unicode.Is(unicode.Pc, r) ||
		unicode.Is(unicode.Join_Control, r)
}

func jsIsDigitRune(r rune) bool { return unicode.Is(unicode.Nd, r) }

// jsFindVersion returns the leftmost match of \b(\d+\.\d+\.\d+)\b with Unicode
// semantics. A start needs a word boundary before it; each digit run is maximal
// because a shorter run would leave a word/word position, which is no boundary.
// A failed candidate never consumes later starts, so overlapping later matches
// are still found.
func jsFindVersion(line string) (string, bool) {
	runes := []rune(line)
	n := len(runes)
	word := func(i int) bool { return i >= 0 && i < n && jsIsWordRune(runes[i]) }
	boundary := func(i int) bool { return word(i-1) != word(i) }
	run := func(i int) int {
		j := i
		for j < n && jsIsDigitRune(runes[j]) {
			j++
		}
		return j
	}
	for start := 0; start < n; start++ {
		if !jsIsDigitRune(runes[start]) || !boundary(start) {
			continue
		}
		i := run(start)
		ok := true
		for part := 0; part < 2 && ok; part++ {
			if i >= n || runes[i] != '.' || i+1 >= n || !jsIsDigitRune(runes[i+1]) {
				ok = false
				break
			}
			i = run(i + 1)
		}
		if ok && boundary(i) {
			return string(runes[start:i]), true
		}
	}
	return "", false
}

func jsGap(kind string) string { return JSNativeProviderID + ":" + kind }

// ParseJSToolVersionOutput returns the first x.y.z found in the first four
// lines of `--version` output. Non-UTF-8 or unrecognised output yields
// ("", false), which callers must treat as a version gap, not a pass.
// Note `v1.2.3` does not match (no word boundary before the digit), exactly as
// in the Rust source.
func ParseJSToolVersionOutput(output []byte) (string, bool) {
	if !utf8.Valid(output) {
		return "", false
	}
	lines := strings.Split(string(output), "\n")
	if len(lines) > jsVersionLineLimit {
		lines = lines[:jsVersionLineLimit]
	}
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r") // Rust str::lines strips one trailing \r
		if found, ok := jsFindVersion(line); ok {
			return found, true
		}
	}
	return "", false
}

// JSVersionGaps classifies a version probe against the pinned version:
// equal strings -> no gaps; different -> "<tool>-version-mismatch:<probed>";
// no probe -> "<tool>-version-unproven". Comparison is exact (no trimming).
// A linter outside the Rust enum is a Go-only guard and returns
// "linter-unknown" rather than a silent pass.
func JSVersionGaps(probed string, probedOK bool, linter JSLinter, pinVersion string) []string {
	if !linter.Known() {
		return []string{jsGap("linter-unknown")}
	}
	tool := string(linter)
	switch {
	case probedOK && probed == pinVersion:
		return nil
	case probedOK:
		return []string{jsGap(fmt.Sprintf("%s-version-mismatch:%s", tool, probed))}
	default:
		return []string{jsGap(tool + "-version-unproven")}
	}
}

// JSPinVersionGaps is the version half of validate_pin: a blank (after trim)
// pinned version is "<tool>-version-unpinned". The distribution-digest half is
// not ported here.
func JSPinVersionGaps(linter JSLinter, pinVersion string) []string {
	if !linter.Known() {
		return []string{jsGap("linter-unknown")}
	}
	if strings.TrimSpace(pinVersion) == "" {
		return []string{jsGap(string(linter) + "-version-unpinned")}
	}
	return nil
}

// ParseJSPnpmPackageManager returns the exact version of a `packageManager`
// field of the form `pnpm@x.y.z`. Ranges, suffixes (e.g. `+sha512.`), other
// managers and surrounding whitespace are rejected; the caller names the gap
// (Rust: javascript-package-manager-unproven:<dir>).
func ParseJSPnpmPackageManager(packageManager string) (string, bool) {
	found := jsPnpmExactRe.FindStringSubmatch(packageManager)
	if found == nil {
		return "", false
	}
	return found[1], true
}
