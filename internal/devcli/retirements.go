package devcli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/gatetools"
)

const retirementBaseline = "c1d80c9d"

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

var (
	retirementEntries = gatetools.RetirementEntries
	retirementGlob    = gatetools.RetirementGlob
	retirementCovered = gatetools.RetirementCovered
)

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
	// Every deletion, a rename's old path included. Telling a rename from a
	// deletion makes git compare file contents, so only paths without a row
	// are asked about, and only in the commits that removed them.
	log, ok := retirementGit(root, "log", "--no-renames", "--diff-filter=D", "--name-only", "--format=", rangeArg)
	if !ok {
		fmt.Fprintf(errOut, "check-retirements: git log %s failed\n", rangeArg)
		return 1
	}
	deleted := retirementDeletedPaths(log, func(p string) bool { _, e := os.Stat(filepath.Join(root, filepath.FromSlash(p))); return e == nil })
	all, err := gatetools.RetirementRows(root)
	if err != nil {
		fmt.Fprintln(errOut, "check-retirements: cannot read ledger:", err)
		return 1
	}
	var missing []string
	for _, p := range deleted {
		if !retirementCovered(p, all) {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		if missing, ok = retirementNotRenamed(root, rangeArg, missing); !ok {
			fmt.Fprintf(errOut, "check-retirements: git log %s failed\n", rangeArg)
			return 1
		}
	}
	if len(missing) == 0 {
		fmt.Fprintf(out, "retirements ok: %d deleted or renamed path(s) since %s accounted for in docs/provenance/retirements.md\n", len(deleted), retirementBaseline)
		return 0
	}
	for _, p := range missing {
		fmt.Fprintf(errOut, "%s: deleted since %s with no ledger row\n", p, retirementBaseline)
	}
	fmt.Fprintf(errOut, "\ncheck-retirements failed: %d deleted path(s) lack a ledger row\n", len(missing))
	return 1
}

// retirementNotRenamed keeps the paths that some commit deleted and did not rename.
func retirementNotRenamed(root, rangeArg string, paths []string) ([]string, bool) {
	removed, ok := retirementGit(root, "log", "--no-renames", "--diff-filter=D", "--name-only", "--format=commit %H", rangeArg)
	if !ok {
		return nil, false
	}
	asked := map[string]bool{}
	for _, p := range paths {
		asked[p] = true
	}
	var commits []string
	commit := ""
	for _, line := range strings.Split(removed, "\n") {
		if id, is := strings.CutPrefix(line, "commit "); is {
			commit = id
		} else if asked[strings.TrimSpace(line)] && commit != "" {
			commits, commit = append(commits, commit), ""
		}
	}
	deleted := map[string]bool{}
	for len(commits) > 0 {
		n := min(len(commits), 200)
		out, ok := retirementGit(root, append([]string{"log", "--no-walk", "-M", "--diff-filter=D", "--name-only", "--format="}, commits[:n]...)...)
		if !ok {
			return nil, false
		}
		for _, line := range strings.Split(out, "\n") {
			deleted[strings.TrimSpace(line)] = true
		}
		commits = commits[n:]
	}
	var left []string
	for _, p := range paths {
		if deleted[p] {
			left = append(left, p)
		}
	}
	return left, true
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
