// Package repoctx ports the repository helpers of core/lib/repo.py and the git,
// state-directory and text helpers of core/lib/lg.py and core/lib/store.py that
// the lg-* repository CLIs use.
package repoctx

import (
	"regexp"
	"runtime"
	"strings"
)

// StateDir is the per-repository state directory (repo.STATE_DIR).
const StateDir = ".legion"

// CodeExt matches the code, config and build file names of lg.py's _CODE_EXT.
var CodeExt = regexp.MustCompile(`(?i)\.(py|pyi|js|jsx|ts|tsx|mjs|cjs|go|rs|java|kt|kts|swift|rb|php|cs|c|cc|cpp|h|hpp|m|mm|scala|` +
	`sql|sh|bash|zsh|vue|svelte|dart|ex|exs|erl|hs|ml|clj|lua|r|jl|tf|proto|graphql|` +
	`json|ya?ml|toml|ini|cfg|gradle|cmake|mk)$|(^|/)(Makefile|Dockerfile|Justfile)$`)

// Slash converts backslashes to forward slashes (repo.slash).
func Slash(path string) string {
	return strings.ReplaceAll(path, `\`, "/")
}

// NormalizeText applies Python text-mode universal newlines: CRLF and a lone CR
// both become LF. Python's text-mode reads and subprocess captures do this.
func NormalizeText(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// WriteText returns text encoded the way a Python text-mode write stores it on
// this platform: LF becomes CRLF on Windows and stays LF elsewhere.
func WriteText(text string) []byte {
	if runtime.GOOS == "windows" {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	return []byte(text)
}

// SplitLines mirrors Python's str.splitlines for the newline-separated output
// of git and of the files these tools read: "" gives no lines and a trailing
// newline does not add an empty line.
func SplitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// RuneLen returns the number of characters (code points), as Python len() does.
func RuneLen(s string) int {
	return len([]rune(s))
}

// RunePrefix returns the first n characters of s, as Python s[:n] does.
func RunePrefix(s string, n int) string {
	r := []rune(s)
	if n < 0 {
		n = 0
	}
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// runeSliceFrom returns s[start:] with Python slice clamping for any int start.
func runeSliceFrom(r []rune, start int) []rune {
	if start < 0 {
		start += len(r)
		if start < 0 {
			start = 0
		}
	}
	if start > len(r) {
		start = len(r)
	}
	return r[start:]
}

// runeSliceTo returns s[:end] with Python slice clamping for any int end.
func runeSliceTo(r []rune, end int) []rune {
	if end < 0 {
		end += len(r)
		if end < 0 {
			end = 0
		}
	}
	if end > len(r) {
		end = len(r)
	}
	return r[:end]
}

// floorDiv divides like Python's // operator (rounds toward negative infinity).
func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// Dirname returns the slash-separated directory part of p, or "" when p has no
// separator (os.path.dirname for the forward-slash paths git prints).
func Dirname(p string) string {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return ""
	}
	return p[:i]
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
