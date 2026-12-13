package legioncli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/audit"
)

// A retry may only return an existing, authenticated same-child continuation.
// Never recreate a missing ledger: the original calls may already be spent.
func runAuditContinue(args []string, out, errOut io.Writer, jsonOut bool) int {
	parent, requested, instruction, code := continuationArgs(args, errOut)
	if code != 0 {
		return code
	}
	parent, err := filepath.Abs(parent)
	if err == nil {
		parent, err = filepath.EvalSymlinks(parent)
	}
	if err != nil {
		fmt.Fprintln(errOut, "legion audit continue: invalid parent directory")
		return 1
	}
	child, err := continuationChild(parent, requested)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit continue: invalid output path:", err)
		return 2
	}
	if root, err := audit.LockRoot(parent); err != nil || root != parent {
		fmt.Fprintln(errOut, "legion audit continue: expected original accounting root")
		return 1
	}
	lock, err := acquireLifecycleFileLock(filepath.Join(parent, ".next-state.lock"))
	if err != nil {
		fmt.Fprintln(errOut, "legion audit continue: budget lock unavailable")
		return 1
	}
	defer lock.release()
	lineage, err := audit.ValidateContinuationLineage(parent)
	if err != nil || lineage != nil {
		fmt.Fprintln(errOut, "legion audit continue: requires original parent with intact ancestry")
		return 1
	}
	if info, statErr := os.Lstat(child); statErr == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			fmt.Fprintln(errOut, "legion audit continue: output must be a separate directory")
			return 1
		}
		linked, checkErr := audit.ValidateContinuationLineage(child)
		if checkErr != nil || lock.verify() != nil || linked == nil || linked["operatorInstruction"] != instruction || linked["parent"] != parent {
			fmt.Fprintln(errOut, "legion audit continue: existing output is not bound to this resume request")
			return 1
		}
		if _, err := audit.ContinuationPlanningBudget(parent); err != nil {
			fmt.Fprintln(errOut, "legion audit continue: original accounting cannot be authenticated")
			return 1
		}
		if jsonOut {
			return writeJSON(out, linked)
		}
		fmt.Fprintln(out, child)
		return 0
	} else if !os.IsNotExist(statErr) {
		fmt.Fprintln(errOut, "legion audit continue:", statErr)
		return 1
	}
	if _, err := os.Lstat(filepath.Join(parent, "continuation-active.json")); !os.IsNotExist(err) {
		fmt.Fprintln(errOut, "legion audit continue: sibling fork refused")
		return 1
	}
	if hasAcceptedReceipts(filepath.Join(parent, "lens-receipts")) {
		fmt.Fprintln(errOut, "legion audit continue: accepted semantic receipts cannot be rematerialized")
		return 1
	}
	allowance, err := audit.ContinuationPlanningBudget(parent)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit continue: cannot establish budget-overrun authorization:", err)
		return 1
	}
	// Do not publish an owner record or allocate a child until frozen
	// packets can be rematerialized within the remaining author/verifier caps.
	if jsonOut {
		return writeJSONExit(out, map[string]any{"schemaVersion": 1, "kind": "legion-audit-continuation", "parent": parent, "child": child, "status": "incomplete", "complete": false, "modelsStarted": 0, "continuationPlanningBudget": allowance, "gaps": []string{"continuation-dispatch-unavailable"}}, 2)
	}
	fmt.Fprintln(errOut, "legion audit continue: frozen packet dispatch unavailable")
	return 2
}

func continuationArgs(args []string, errOut io.Writer) (parent, child, instruction string, code int) {
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "--") || i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") || seen[args[i]] {
			fmt.Fprintln(errOut, "legion audit continue: expected --run, --out and --operator-instruction values")
			return "", "", "", 2
		}
		seen[args[i]] = true
		v := args[i+1]
		switch args[i] {
		case "--run":
			parent = v
		case "--out":
			child = v
		case "--operator-instruction":
			instruction = v
		default:
			fmt.Fprintf(errOut, "legion audit continue: unsupported option %q\n", args[i])
			return "", "", "", 2
		}
		i++
	}
	if parent == "" || child == "" || strings.TrimSpace(instruction) == "" {
		fmt.Fprintln(errOut, "legion audit continue: --run, --out and explicit --operator-instruction are required")
		return "", "", "", 2
	}
	return parent, child, instruction, 0
}

func continuationChild(parent, requested string) (string, error) {
	if hasParentTraversalCLI(requested) || filepath.Base(requested) == "." || filepath.Base(requested) == string(os.PathSeparator) {
		return "", fmt.Errorf("output must name a directory without parent traversal")
	}
	base, err := filepath.Abs(requested)
	if err != nil {
		return "", err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(base))
	if err != nil {
		return "", err
	}
	base = filepath.Join(dir, filepath.Base(base))
	for _, pair := range [][2]string{{parent, base}, {base, parent}} {
		rel, e := filepath.Rel(pair[0], pair[1])
		if e == nil && filepath.IsLocal(rel) {
			return "", fmt.Errorf("parent and child must be separate directories")
		}
	}
	return base, nil
}

func hasAcceptedReceipts(path string) bool {
	st, err := os.Lstat(path)
	if err != nil {
		return !os.IsNotExist(err)
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return true
	}
	entries, err := os.ReadDir(path)
	return err != nil || len(entries) > 0
}
func hasParentTraversalCLI(path string) bool {
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return true
		}
	}
	return false
}
