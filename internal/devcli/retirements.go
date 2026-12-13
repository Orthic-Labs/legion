package devcli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const retirementBaseline = "c1d80c9d"

var retirementGlobChars = regexp.MustCompile(`[\\.^$+?(){}|]`)

func retirementSurface(path string) bool {
	path = filepath.ToSlash(path)
	if strings.HasPrefix(path, "skills/manifests/") {
		return false
	}
	for _, p := range []string{"skills/", "library/", "scripts/", "hooks/", "doctrine/", "docs/agent-rules"} {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	matched, _ := regexp.MatchString(`^engine/bins/[^/]+/src/commands/`, path)
	return matched
}

func retirementDeletedPaths(log string, exists func(string) bool) []string {
	seen := map[string]bool{}
	for _, line := range strings.Split(log, "\n") {
		p := strings.TrimSpace(line)
		if p != "" && retirementSurface(p) && !exists(p) {
			seen[p] = true
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func retirementEntries(text string) []string {
	var out []string
	scan := bufio.NewScanner(strings.NewReader(text))
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cell := strings.Split(line, "|")[1]
		for {
			start := strings.IndexByte(cell, '`')
			if start < 0 {
				break
			}
			cell = cell[start+1:]
			end := strings.IndexByte(cell, '`')
			if end < 0 {
				break
			}
			entry := strings.TrimPrefix(strings.TrimSpace(cell[:end]), "./")
			if entry != "" {
				out = append(out, entry)
			}
			cell = cell[end+1:]
		}
	}
	return out
}

func retirementGlob(pattern, path string) bool {
	var b strings.Builder
	b.WriteByte('^')
	for i := 0; i < len(pattern); {
		if pattern[i] == '*' {
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				b.WriteString(".*")
				i += 2
			} else {
				b.WriteString("[^/]*")
				i++
			}
			continue
		}
		c := string(pattern[i])
		if retirementGlobChars.MatchString(c) {
			b.WriteByte('\\')
		}
		b.WriteString(c)
		i++
	}
	b.WriteString(`(?:/.*)?$`)
	r, err := regexp.Compile(b.String())
	return err == nil && r.MatchString(path)
}

func retirementCovered(path string, entries []string) bool {
	for _, e := range entries {
		if strings.Contains(e, "*") {
			if retirementGlob(e, path) {
				return true
			}
			continue
		}
		e = strings.TrimRight(e, "/")
		if path == e || strings.HasPrefix(path, e+"/") {
			return true
		}
	}
	return false
}

func retirementGit(root string, args ...string) (string, bool) {
	args = append([]string{"-c", "core.quotepath=off"}, args...)
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	b, err := cmd.Output()
	return string(b), err == nil
}

// CheckRetirements implements retained check-retirements behavior. It returns
// 0 for success or a labelled local skip, 1 for an unaccounted deletion.
func CheckRetirements(root string, out, errOut io.Writer) int {
	shallow, ok := retirementGit(root, "rev-parse", "--is-shallow-repository")
	if !ok || strings.TrimSpace(shallow) == "true" {
		if os.Getenv("GITHUB_ACTIONS") == "true" {
			fmt.Fprintln(errOut, "check-retirements: cannot verify in CI (shallow clone or not a git checkout)")
			return 1
		}
		fmt.Fprintln(out, "check-retirements: SKIPPED (shallow clone or not a git checkout). Not verified.")
		return 0
	}
	if _, ok = retirementGit(root, "cat-file", "-e", retirementBaseline+"^{commit}"); !ok {
		return retirementRetirementSkip(root, out, errOut)
	}
	if _, ok = retirementGit(root, "merge-base", "--is-ancestor", retirementBaseline, "HEAD"); !ok {
		return retirementRetirementSkip(root, out, errOut)
	}
	rangeArg := retirementBaseline + "..HEAD"
	log, ok := retirementGit(root, "log", "-M", "--diff-filter=D", "--name-only", "--format=", rangeArg)
	if !ok {
		fmt.Fprintf(errOut, "check-retirements: git log %s failed\n", rangeArg)
		return 1
	}
	deleted := retirementDeletedPaths(log, func(p string) bool { _, e := os.Stat(filepath.Join(root, filepath.FromSlash(p))); return e == nil })
	entries, err := os.ReadFile(filepath.Join(root, "docs/provenance/retirements.md"))
	if err != nil {
		fmt.Fprintln(errOut, "check-retirements: cannot read ledger:", err)
		return 1
	}
	all := retirementEntries(string(entries))
	frags, _ := filepath.Glob(filepath.Join(root, "docs/provenance/retirements.d", "*.md"))
	sort.Strings(frags)
	for _, f := range frags {
		if b, e := os.ReadFile(f); e == nil {
			all = append(all, retirementEntries(string(b))...)
		}
	}
	var missing []string
	for _, p := range deleted {
		if !retirementCovered(p, all) {
			missing = append(missing, p)
		}
	}
	if len(missing) == 0 {
		fmt.Fprintf(out, "retirements ok: %d deleted path(s) since %s accounted for in docs/provenance/retirements.md\n", len(deleted), retirementBaseline)
		return 0
	}
	for _, p := range missing {
		fmt.Fprintf(errOut, "%s: deleted since %s with no ledger row\n", p, retirementBaseline)
	}
	fmt.Fprintf(errOut, "\ncheck-retirements failed: %d deleted path(s) lack a ledger row\n", len(missing))
	return 1
}

func retirementRetirementSkip(root string, out, errOut io.Writer) int {
	reason := "baseline " + retirementBaseline + " is not an ancestor of HEAD"
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		fmt.Fprintln(errOut, "check-retirements: cannot verify in CI ("+reason+")")
		return 1
	}
	fmt.Fprintf(out, "check-retirements: SKIPPED (%s). Not verified.\n", reason)
	return 0
}
