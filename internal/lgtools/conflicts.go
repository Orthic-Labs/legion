package lgtools

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

const conflictsUsage = `lg-conflicts                                   list conflict blocks: id, file, ours/theirs sizes, first lines
lg-conflicts --classify                        label each block with the decision model (if configured)
lg-conflicts --show c3                         print one block (ours / base / theirs)
lg-conflicts --take c3=ours c4=theirs c5=both  resolve blocks mechanically
`

type conflictEntry struct {
	ID    string
	File  string
	Index int
	Block repoctx.Conflict
}

// conflictBlocks lists every conflict block of every unmerged file, numbered c1, c2, ...
func conflictBlocks(proj string) []conflictEntry {
	var out []conflictEntry
	for _, f := range repoctx.ConflictedFiles(proj) {
		blocks, err := repoctx.ParseConflicts(filepath.Join(proj, f))
		if err != nil {
			continue
		}
		for i, b := range blocks {
			out = append(out, conflictEntry{ID: "c" + strconv.Itoa(len(out)+1), File: f, Index: i, Block: b})
		}
	}
	return out
}

// RunConflicts is bin/lg-conflicts: list, show and resolve merge conflict blocks.
// The --classify label needs the decision model, which is not ported yet, so
// the labels are reported as unavailable and the listing is printed without them.
func RunConflicts(args []string, stdout, stderr io.Writer) int {
	if hasFlag(args, "--help") || hasFlag(args, "-h") {
		fmt.Fprint(stdout, conflictsUsage)
		return 0
	}
	proj, err := repoctx.ProjectRoot()
	if err != nil {
		return fail(stderr, "lg-conflicts", err.Error())
	}
	found := conflictBlocks(proj)
	if len(found) == 0 {
		fmt.Fprintln(stdout, "lg-conflicts: no conflict markers in conflicted files")
		return 0
	}
	by := map[string]conflictEntry{}
	for _, b := range found {
		by[b.ID] = b
	}
	if hasFlag(args, "--show") {
		id, _, err := strFlag(args, "--show")
		if err != nil {
			return fail(stderr, "lg-conflicts", err.Error())
		}
		b, ok := by[id]
		if !ok {
			fmt.Fprintln(stderr, "lg-conflicts: unknown id")
			return 1
		}
		base := b.Block.Base
		if base == "" {
			base = "(not available)"
		}
		fmt.Fprintf(stdout, "### %s %s\n--- ours ---\n%s\n--- base ---\n%s\n--- theirs ---\n%s\n", b.ID, b.File, b.Block.Ours, base, b.Block.Theirs)
		return 0
	}
	if hasFlag(args, "--take") {
		type todo struct {
			entry conflictEntry
			how   string
		}
		var items []todo
		for _, spec := range flagValuesAll(args, "--take") {
			if !strings.Contains(spec, "=") {
				continue
			}
			parts := strings.SplitN(spec, "=", 2)
			if b, ok := by[parts[0]]; ok {
				items = append(items, todo{entry: b, how: parts[1]})
			}
		}
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].entry.File != items[j].entry.File {
				return items[i].entry.File < items[j].entry.File
			}
			return items[i].entry.Index > items[j].entry.Index
		})
		for _, t := range items {
			ok, err := repoctx.ResolveConflict(filepath.Join(proj, t.entry.File), t.entry.Index, t.how)
			if err != nil {
				return fail(stderr, "lg-conflicts", err.Error())
			}
			status := "FAILED"
			if ok {
				status = "resolved " + t.how
			}
			fmt.Fprintf(stdout, "%s %s: %s\n", t.entry.ID, t.entry.File, status)
		}
		left := conflictBlocks(proj)
		suffix := ""
		if len(left) == 0 {
			suffix = " (re-read the files, then `git add` them)"
		}
		fmt.Fprintf(stdout, "remaining blocks: %d%s\n", len(left), suffix)
		return 0
	}
	if hasFlag(args, "--classify") {
		fmt.Fprintln(stderr, "(classification unavailable: the decision model is not ported to Go yet)")
	}
	fileSet := map[string]bool{}
	for _, b := range found {
		fileSet[b.File] = true
	}
	fmt.Fprintf(stdout, "lg-conflicts: %d blocks in %d files\n", len(found), len(fileSet))
	for _, b := range found {
		first := repoctx.RunePrefix(strings.Split(strings.TrimSpace(b.Block.Ours), "\n")[0], 60)
		fmt.Fprintf(stdout, "%s\t%s\tours %dL / theirs %dL\t-\t%s\n", b.ID, b.File,
			strings.Count(b.Block.Ours, "\n")+1, strings.Count(b.Block.Theirs, "\n")+1, first)
	}
	return 0
}

// flagValuesAll returns every argument after flag, as argv[argv.index(flag)+1:].
func flagValuesAll(args []string, flag string) []string {
	i := indexOf(args, flag)
	if i < 0 {
		return nil
	}
	return args[i+1:]
}
