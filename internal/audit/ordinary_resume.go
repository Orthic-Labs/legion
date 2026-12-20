package audit

import (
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
	if err != nil || root != priorRoot || filepath.Clean(run) == filepath.Clean(previous) {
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
	if !slices.Equal(old.Standards, next.Standards) {
		return 0, nil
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
	for _, l := range old.Lenses {
		priorLenses[l.ID] = l
	}
	units := map[string]ReviewUnit{}
	for _, u := range next.Units {
		units[u.ID] = u
	}
	index := map[string]ReviewUnit{}
	for _, l := range next.Lenses {
		before, ok := priorLenses[l.ID]
		if !ok || before.Contract != l.Contract || !slices.Equal(before.Questions, l.Questions) {
			continue
		}
		for _, id := range l.Units {
			u := units[id]
			index[l.ID+"\x00"+unitDigest("", u.Files, digests)] = u
		}
	}
	count := 0
	for _, rec := range records {
		if err := checkRecordAgainstPlan(rec, &old); err != nil {
			return count, err
		}
		if len(rec.Rejected) > 0 || rec.PacketDigest != unitDigest(rec.Unit, rec.Files, digests) {
			continue
		}
		u, ok := index[rec.Lens+"\x00"+unitDigest("", rec.Files, digests)]
		if !ok || !slices.Equal(rec.Files, u.Files) {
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
		if err := validateRecordedFindings(rec, src); err != nil {
			return count, err
		}
		rec.ResumedFrom = filepath.Base(previous) + "/" + rec.Unit
		rec.Unit, rec.PacketDigest = u.ID, u.Digest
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

func validateRecordedFindings(rec ReviewRecord, src map[string][]byte) error {
	seen := map[string]bool{}
	for _, f := range rec.Findings {
		a := ReasoningAnchor{Path: f.Path, Line: f.Line, Text: f.Quote}
		if f.ID == "" || seen[f.ID] || !severityWords[f.Severity] || strings.TrimSpace(f.Title) == "" || strings.TrimSpace(f.Claim) == "" || !slices.Contains(rec.Files, f.Path) {
			return fmt.Errorf("invalid recorded finding in %s/%s", rec.Lens, rec.Unit)
		}
		seen[f.ID] = true
		if err := ValidateReasoningFinding(ReasoningLensFinding{ID: f.ID, Anchor: a, Evidence: f.Evidence}, src); err != nil {
			return fmt.Errorf("invalid recorded finding %s: %w", f.ID, err)
		}
	}
	return nil
}

type unitBoundaries struct{ first, last map[string]bool }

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
	if err != nil || root != priorRoot || filepath.Clean(run) == filepath.Clean(previous) {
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
		b := unitBoundaries{map[string]bool{}, map[string]bool{}}
		for _, id := range l.Units {
			paths := units[id]
			if len(paths) == 0 {
				return nil, fmt.Errorf("missing previous unit %s", id)
			}
			b.first[paths[0]], b.last[paths[len(paths)-1]] = true, true
		}
		boundaries[l.ID] = b
	}
	return boundaries, nil
}
