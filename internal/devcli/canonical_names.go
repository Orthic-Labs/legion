package devcli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var canonicalTokens = []string{"seer", "nemesis", "forge", "sentinel", "sorcerer"}
var canonicalActive = regexp.MustCompile(`(?i)\.(cjs|js|json|jsx|md|mjs|py|sh|toml|ts|tsx|ya?ml)$`)

func canonicalOccurrences(s, token string) []int {
	var lines []int
	lower, needle := strings.ToLower(s), strings.ToLower(token)
	for at := 0; ; {
		i := strings.Index(lower[at:], needle)
		if i < 0 {
			break
		}
		i += at
		before := i == 0 || !isASCIIAlphaNum(s[i-1])
		end := i + len(needle)
		after := end >= len(s) || !isASCIIAlphaNum(s[end])
		if before && after {
			lines = append(lines, 1+strings.Count(s[:i], "\n"))
		}
		at = i + 1
		if at >= len(lower) {
			break
		}
	}
	return lines
}

func isASCIIAlphaNum(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func canonicalTracked(root string) ([]string, error) {
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p == "" || canonicalSkipped(p) {
			continue
		}
		files = append(files, filepath.FromSlash(p))
	}
	return files, nil
}

func canonicalSkipped(p string) bool {
	for _, prefix := range []string{".git/", ".agent/", ".audit/", ".cache/", "docs/foundation/", "node_modules/"} {
		if strings.HasPrefix(filepath.ToSlash(p), prefix) {
			return true
		}
	}
	return false
}

// checkCanonicalNames preserves Rust check-canonical-names fail-closed scanning.
func checkCanonicalNames(root string, out, errOut io.Writer) int {
	files, err := canonicalTracked(root)
	if err != nil {
		fmt.Fprintln(errOut, "canonical naming:", err)
		return 1
	}
	issues := 0
	for _, rel := range files {
		slash := filepath.ToSlash(rel)
		data, readErr := os.ReadFile(filepath.Join(root, rel))
		if readErr != nil {
			if canonicalActive.MatchString(slash) {
				fmt.Fprintf(errOut, "%s: active source cannot be read\n", slash)
				issues++
			}
			continue
		}
		text := string(data)
		for _, token := range canonicalTokens {
			lines := canonicalOccurrences(slash, token)
			lines = append(lines, canonicalOccurrences(text, token)...)
			if len(lines) > 0 {
				fmt.Fprintf(errOut, "%s:%d: unclassified legacy token (%s)\n", slash, lines[0], token)
				issues++
			}
		}
	}
	if issues == 0 {
		fmt.Fprintln(out, "canonical naming: PASS")
		return 0
	}
	fmt.Fprintf(errOut, "canonical naming: FAIL (%d issue(s))\n", issues)
	return 1
}
