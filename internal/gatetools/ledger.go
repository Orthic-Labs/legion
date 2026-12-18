package gatetools

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// LedgerLast is the path prefix whose delete rows may be deferred.
const LedgerLast = "engine/bins/legion-hook/"

// LedgerHeader is the exact header of the migration ledger.
const LedgerHeader = "path,status,lane,action,dest,source,note"

// LedgerHook is the pre-commit hook text printed by --print-hook.
const LedgerHook = `#!/bin/sh
root="$(git rev-parse --show-toplevel)"
if [ -z "$LEGION_LANE" ]; then
  echo "legion ledger: set LEGION_LANE to the lane this commit belongs to (L00-L14 or INT)" >&2
  exit 1
fi
dev="${LEGION_DEV:-legion-dev}"
command -v "$dev" >/dev/null 2>&1 || {
  echo "legion ledger: $dev not found. Put legion-dev on PATH or set LEGION_DEV to it; gate build stores it, and 'gate stored . --commit HEAD' names the folder" >&2
  exit 1
}
cd "$root" && exec "$dev" check-ledger --staged --lane "$LEGION_LANE"
`

// LedgerRow is one row of docs/legion-1.0/MIGRATION-LEDGER.csv.
type LedgerRow struct {
	Path, Status, Lane, Action, Dest, Source, Note string
}

// LedgerPath is the ledger file under repo.
func LedgerPath(repo string) string {
	return filepath.Join(repo, "docs", "legion-1.0", "MIGRATION-LEDGER.csv")
}

// LoadLedger reads the migration ledger.
func LoadLedger(repo string) ([]LedgerRow, error) {
	f, err := os.Open(LedgerPath(repo))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	recs, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, nil
	}
	index := map[string]int{}
	for i, h := range recs[0] {
		index[strings.TrimPrefix(h, "\xef\xbb\xbf")] = i
	}
	get := func(rec []string, name string) string {
		if i, ok := index[name]; ok && i < len(rec) {
			return rec[i]
		}
		return ""
	}
	rows := make([]LedgerRow, 0, len(recs)-1)
	for _, rec := range recs[1:] {
		rows = append(rows, LedgerRow{
			Path: get(rec, "path"), Status: get(rec, "status"), Lane: get(rec, "lane"),
			Action: get(rec, "action"), Dest: get(rec, "dest"), Source: get(rec, "source"), Note: get(rec, "note"),
		})
	}
	return rows, nil
}

// LedgerOwned returns the paths a lane may add, remove and change.
func LedgerOwned(rows []LedgerRow, lane string) (add, remove, change map[string]bool) {
	add, remove, change = map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		if r.Lane != lane {
			continue
		}
		switch r.Action {
		case "create", "generate":
			add[r.Path] = true
			change[r.Path] = true
		case "edit":
			change[r.Path] = true
		case "delete":
			remove[r.Path] = true
		case "move":
			remove[r.Path] = true
			add[r.Dest] = true
			change[r.Dest] = true
		}
	}
	return add, remove, change
}

// LedgerChange is one git name-status entry.
type LedgerChange struct{ Status, Path string }

// LedgerCheckLane checks a set of changes against a lane's rows.
func LedgerCheckLane(rows []LedgerRow, lane string, items []LedgerChange) []string {
	add, remove, change := LedgerOwned(rows, lane)
	var errs []string
	for _, it := range items {
		kind := ""
		if it.Status != "" {
			kind = it.Status[:1]
		}
		switch {
		case kind == "A" && !add[it.Path]:
			errs = append(errs, fmt.Sprintf("%s may not add %s", lane, it.Path))
		case kind == "D" && !remove[it.Path]:
			errs = append(errs, fmt.Sprintf("%s may not delete %s", lane, it.Path))
		case (kind == "M" || kind == "T") && !change[it.Path]:
			errs = append(errs, fmt.Sprintf("%s may not edit %s", lane, it.Path))
		case kind != "A" && kind != "D" && kind != "M" && kind != "T":
			errs = append(errs, fmt.Sprintf("unexpected change %s %s", it.Status, it.Path))
		}
	}
	return errs
}

// LedgerCheckFinal compares the ledger with the file set of the final tree.
func LedgerCheckFinal(rows []LedgerRow, tree map[string]bool, deferLast bool) []string {
	expected := map[string]bool{}
	var errs []string
	for _, r := range rows {
		p, a := r.Path, r.Action
		late := deferLast && strings.HasPrefix(p, LedgerLast) && a == "delete"
		switch {
		case a == "keep" || a == "edit" || a == "create" || a == "generate" || late:
			expected[p] = true
			if !tree[p] {
				errs = append(errs, fmt.Sprintf("missing (%s): %s", a, p))
			}
		case a == "delete":
			if tree[p] {
				errs = append(errs, fmt.Sprintf("still present (delete): %s", p))
			}
		case a == "move":
			expected[r.Dest] = true
			if tree[p] {
				errs = append(errs, fmt.Sprintf("source still present (move): %s", p))
			}
			if !tree[r.Dest] {
				errs = append(errs, fmt.Sprintf("destination missing (move): %s", r.Dest))
			}
		}
	}
	var extra []string
	for p := range tree {
		if !expected[p] {
			extra = append(extra, p)
		}
	}
	sort.Strings(extra)
	for _, p := range extra {
		errs = append(errs, "outside the ledger: "+p)
	}
	return errs
}

func ledgerGitChanges(repo string, args ...string) ([]LedgerChange, error) {
	full := append(append([]string{}, args...), "--name-status", "--no-renames", "-z")
	out, err := Git(repo, full...)
	if err != nil {
		return nil, err
	}
	parts := SplitNUL(out)
	var items []LedgerChange
	for i := 0; i+1 < len(parts); i += 2 {
		items = append(items, LedgerChange{Status: parts[i], Path: parts[i+1]})
	}
	return items, nil
}

// LedgerTree lists the paths of a commit's tree.
func LedgerTree(repo, head string) (map[string]bool, error) {
	out, err := Git(repo, "ls-tree", "-r", "-z", "--name-only", head)
	if err != nil {
		return nil, err
	}
	tree := map[string]bool{}
	for _, p := range SplitNUL(out) {
		tree[p] = true
	}
	return tree, nil
}

// CheckLedger is `legion-dev check-ledger`, the port of contracts/tools/check_ledger.py.
func CheckLedger(repo string, args []string, out, errOut io.Writer) int {
	lane, head, base := "", "HEAD", ""
	laneSet := false
	staged, final, deferHook, printHook := false, false, false, false
	for i := 0; i < len(args); i++ {
		flag := args[i]
		value := func() (string, bool) {
			if i+1 >= len(args) {
				return "", false
			}
			i++
			return args[i], true
		}
		ok := true
		switch flag {
		case "--lane":
			lane, ok = value()
			laneSet = ok
		case "--head":
			head, ok = value()
		case "--base":
			base, ok = value()
		case "--staged":
			staged = true
		case "--final":
			final = true
		case "--defer-hook-delete":
			deferHook = true
		case "--print-hook":
			printHook = true
		default:
			fmt.Fprintf(errOut, "check-ledger: unrecognized arguments: %s\n", flag)
			return 2
		}
		if !ok {
			fmt.Fprintf(errOut, "check-ledger: %s expects an argument\n", flag)
			return 2
		}
	}
	if printHook {
		fmt.Fprint(out, LedgerHook)
		return 0
	}
	rows, err := LoadLedger(repo)
	if err != nil {
		fmt.Fprintf(errOut, "check-ledger: %v\n", err)
		return 1
	}
	lanes := map[string]bool{}
	for _, r := range rows {
		lanes[r.Lane] = true
	}
	if base != "" {
		if _, err := Git(repo, "merge-base", "--is-ancestor", base, head); err != nil {
			fmt.Fprintf(errOut, "%s is not an ancestor of %s\n", base, head)
			return 1
		}
	}
	var errs []string
	if final {
		tree, err := LedgerTree(repo, head)
		if err != nil {
			fmt.Fprintf(errOut, "check-ledger: %v\n", err)
			return 1
		}
		errs = LedgerCheckFinal(rows, tree, deferHook)
	} else {
		if !laneSet || !lanes[lane] {
			name := "None"
			if laneSet {
				name = lane
			}
			fmt.Fprintf(errOut, "unknown lane: %s\n", name)
			return 1
		}
		var items []LedgerChange
		var gerr error
		if staged {
			items, gerr = ledgerGitChanges(repo, "diff", "--cached")
		} else {
			items, gerr = ledgerGitChanges(repo, "diff-tree", "--no-commit-id", "-r", head)
		}
		if gerr != nil {
			fmt.Fprintf(errOut, "check-ledger: %v\n", gerr)
			return 1
		}
		if len(items) == 0 {
			fmt.Fprintln(errOut, "nothing to check")
			return 1
		}
		errs = LedgerCheckLane(rows, lane, items)
	}
	if len(errs) > 0 {
		shown := errs
		if len(shown) > 60 {
			shown = shown[:60]
		}
		fmt.Fprintf(errOut, "%s\n%d ledger error(s)\n", strings.Join(shown, "\n"), len(errs))
		return 1
	}
	fmt.Fprintln(out, "ledger ok")
	return 0
}
