package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ResumeReviews copies only exact file sets with equal source hashes, standards
// and review contracts. Group challenges are always fresh. Nonmatching packets
// remain outstanding. An interrupted resume is safe to repeat.
func ResumeReviews(run, previous string) (int, error) {
	root, err := OrdinaryRoot(run)
	if err != nil {
		return 0, err
	}
	priorRoot, err := OrdinaryRoot(previous)
	if err != nil || !sameReviewRepository(root, priorRoot) || filepath.Clean(run) == filepath.Clean(previous) {
		return 0, errors.New("resume needs a different run of this repository")
	}
	old, err := ReadReviewPlan(previous)
	if err != nil {
		return 0, err
	}
	next, err := ReadReviewPlan(run)
	if err != nil {
		return 0, err
	}
	if !slices.Equal(old.Standards, next.Standards) || !slices.Equal(old.Context, next.Context) {
		return 0, nil
	}
	if old.GuidanceVersion != next.GuidanceVersion {
		return 0, errors.New("the previous run was frozen before lens guidance was packaged in its present form, so its reviews lack the guides or obligations of this one and cannot be reused")
	}
	records, err := ReadReviewRecords(previous)
	if err != nil {
		return 0, err
	}
	frozen, err := ReadFrozenFiles(run)
	if err != nil {
		return 0, err
	}
	byPath := map[string]FrozenFile{}
	digests := map[string]string{}
	for _, f := range frozen.Files {
		byPath[f.Path] = f
		digests[f.Path] = f.Digest
	}
	priorLenses := map[string]ReviewLens{}
	if err := next.checkContext(root, byPath); err != nil {
		return 0, err
	}
	for _, l := range old.Lenses {
		priorLenses[l.ID] = l
	}
	units := map[string]ReviewUnit{}
	oldUnits := map[string]ReviewUnit{}
	for _, u := range old.Units {
		oldUnits[u.ID] = u
	}
	for _, u := range next.Units {
		units[u.ID] = u
	}
	index := map[string]ReviewUnit{}
	oldGuides := map[string]string{}
	for _, l := range old.Lenses {
		for _, id := range l.Units {
			oldGuides[l.ID+"\x00"+unitDigest("", oldUnits[id].Files, digests)] = old.invocationRef(l.ID, id).GuideDigest
		}
	}
	nextLenses := map[string]ReviewLens{}
	for _, l := range next.Lenses {
		nextLenses[l.ID] = l
		before, ok := priorLenses[l.ID]
		if !ok || before.Contract != l.Contract || !slices.Equal(before.Questions, l.Questions) {
			continue
		}
		for _, id := range l.Units {
			u := units[id]
			key := l.ID + "\x00" + unitDigest("", u.Files, digests)
			if oldGuides[key] != next.invocationRef(l.ID, id).GuideDigest {
				continue
			}
			index[key] = u
		}
	}
	count := 0
	for _, rec := range records {
		if err := checkRecordAgainstPlan(rec, &old); err != nil {
			return count, err
		}
		if len(rec.Rejected) > 0 || rec.PacketDigest != next.packetDigest(rec.Unit, rec.Files, digests) {
			continue
		}
		u, ok := index[rec.Lens+"\x00"+unitDigest("", rec.Files, digests)]
		if !ok || !slices.Equal(rec.Files, u.Files) {
			continue
		}
		if err := old.checkPacket(previous, oldUnits[rec.Unit], digests); err != nil {
			return count, err
		}
		if _, err := old.checkInvocation(previous, priorLenses[rec.Lens], oldUnits[rec.Unit]); err != nil {
			return count, err
		}
		if err := next.checkPacket(run, u, digests); err != nil {
			return count, err
		}
		inv, err := next.checkInvocation(run, nextLenses[rec.Lens], u)
		if err != nil {
			return count, err
		}
		// An obligation left open is asked again, never carried over.
		if obligationsOpen(inv, rec.Obligations) {
			continue
		}
		dir := filepath.Join(run, "reviews", rec.Lens)
		if _, err := os.Lstat(filepath.Join(dir, u.ID+".json")); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return count, err
		}
		input := make([]FrozenFile, 0, len(rec.Files))
		for _, p := range rec.Files {
			input = append(input, byPath[p])
		}
		src, err := ReadJudgedSources(root, input)
		if err != nil {
			return count, err
		}
		cited, err := next.recordCounterparts(run, root, byPath, rec.Lens, u.ID)
		if err != nil {
			return count, err
		}
		for name, raw := range cited {
			src[name] = raw
		}
		if err := validateRecordedFindings(rec, src); err != nil {
			return count, err
		}
		// Every file these answers rest on has the same bytes in both runs.
		for i := range rec.Obligations {
			if rec.Obligations[i].SnapshotSHA != "" && rec.Obligations[i].SnapshotSHA != old.FilesDigest {
				return count, fmt.Errorf("an obligation answer in %s/%s names another snapshot", rec.Lens, rec.Unit)
			}
			if rec.Obligations[i].SnapshotSHA != "" {
				rec.Obligations[i].SnapshotSHA = next.FilesDigest
			}
		}
		receipts, err := toolReceipts(run)
		if err != nil {
			return count, err
		}
		if refused := checkObligationAnswers(inv, rec.Obligations, src, receipts, acceptedIDs(rec.Findings)); len(refused) > 0 {
			continue
		}
		rec.ResumedFrom = filepath.Base(previous) + "/" + rec.Unit
		rec.Unit, rec.PacketDigest, rec.InvocationDigest = u.ID, u.Digest, next.invocationRef(rec.Lens, u.ID).Digest
		b, err := json.MarshalIndent(rec, "", "  ")
		if err != nil {
			return count, err
		}
		if err := writeReviewFile(run, "reviews/"+rec.Lens+"/"+u.ID+".json", append(b, '\n')); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// validateRecordedFindings re-checks stored findings against src, which holds
// the unit's files and the counterparts its invocation froze.
func validateRecordedFindings(rec ReviewRecord, src map[string][]byte) error {
	seen := map[string]bool{}
	for _, f := range rec.Findings {
		a := ReasoningAnchor{Path: f.Path, Line: f.Line, Text: f.Quote}
		if f.ID == "" || seen[f.ID] || !severityWords[f.Severity] || strings.TrimSpace(f.Title) == "" || strings.TrimSpace(f.Claim) == "" ||
			(rec.Lens == "reasoning.correctness" && strings.TrimSpace(f.Reproduction) == "") {
			return fmt.Errorf("invalid recorded finding in %s/%s", rec.Lens, rec.Unit)
		}
		seen[f.ID] = true
		if err := validateReviewLocations(ReasoningLensFinding{ID: f.ID, Anchor: a, Evidence: f.Evidence}, f.Locations, src); err != nil {
			return fmt.Errorf("invalid recorded finding %s: %w", f.ID, err)
		}
	}
	return nil
}

type unitBoundaries [][]string

// An insertion, deletion or size change must not repack every later unit.
// Prior boundaries affect grouping only. ResumeReviews still proves matching
// bytes, contract, questions, standards and membership for each reused result.
func resumeBoundaries(run, previous string) (map[string]unitBoundaries, error) {
	if previous == "" {
		return nil, nil
	}
	root, err := OrdinaryRoot(run)
	if err != nil {
		return nil, err
	}
	priorRoot, err := OrdinaryRoot(previous)
	if err != nil || !sameReviewRepository(root, priorRoot) || filepath.Clean(run) == filepath.Clean(previous) {
		return nil, errors.New("resume needs a different run of this repository")
	}
	old, err := ReadReviewPlan(previous)
	if err != nil {
		return nil, err
	}
	units := map[string][]string{}
	for _, u := range old.Units {
		units[u.ID] = u.Files
	}
	boundaries := map[string]unitBoundaries{}
	for _, l := range old.Lenses {
		var b unitBoundaries
		for _, id := range l.Units {
			paths := units[id]
			if len(paths) == 0 {
				return nil, fmt.Errorf("missing previous unit %s", id)
			}
			b = append(b, paths)
		}
		boundaries[l.ID] = b
	}
	return boundaries, nil
}

// Keep new paths in a separate batch even if they sort in the middle of an
// earlier unit. Intersect with the new lens first, including restricted runs.
func (previous unitBoundaries) batches(paths []string, scope map[string]bool) [][]string {
	remaining := map[string]bool{}
	for _, p := range paths {
		if scope[p] {
			remaining[p] = true
		}
	}
	var batches [][]string
	for _, batch := range previous {
		var kept []string
		for _, p := range batch {
			if remaining[p] {
				kept = append(kept, p)
				delete(remaining, p)
			}
		}
		if len(kept) > 0 {
			batches = append(batches, kept)
		}
	}
	var added []string
	for _, p := range paths {
		if remaining[p] {
			added = append(added, p)
		}
	}
	if len(added) > 0 {
		batches = append(batches, added)
	}
	return batches
}

// Linked worktrees can share a prior review. A remote URL, matching file names
// or a common parent repository alone do not establish that relationship.
func sameReviewRepository(a, b string) bool {
	if a == b {
		return true
	}
	identity := func(root string) os.FileInfo {
		out, err := runInventoryGit(context.Background(), root, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
		if err != nil {
			return nil
		}
		lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n"), "\n")
		if len(lines) != 2 || !filepath.IsAbs(lines[0]) || !filepath.IsAbs(lines[1]) {
			return nil
		}
		want, err := os.Stat(root)
		if err != nil {
			return nil
		}
		top, err := os.Stat(lines[0])
		if err != nil || !os.SameFile(top, want) {
			return nil
		}
		common, err := os.Stat(lines[1])
		if err != nil || !common.IsDir() {
			return nil
		}
		return common
	}
	left, right := identity(a), identity(b)
	return left != nil && right != nil && os.SameFile(left, right)
}
