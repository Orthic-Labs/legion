package audit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const groupingFile = "grouping/decisions.json"

// A host can recognize equivalent causes across independent lenses. A shared
// filename, line number or quote alone is never enough to merge two findings.
type causeMerge struct {
	Digests []string `json:"digests"`
	Cause   string   `json:"cause"`
	Reason  string   `json:"reason"`
}

type causeDecisions struct {
	SchemaVersion int          `json:"schemaVersion"`
	Kind          string       `json:"kind"`
	FilesDigest   string       `json:"filesDigest"`
	Reviewer      string       `json:"reviewer"`
	Merges        []causeMerge `json:"merges"`
}

// applyCauses keeps every original member. An unaffected group keeps its ID
// and digest. A merged group occupies the first slot and needs a new challenge.
func applyCauses(base []FindingGroup, filesDigest string, raw []byte) ([]FindingGroup, error) {
	var doc causeDecisions
	if err := decodeDecisions(raw, &doc); err != nil {
		return nil, fmt.Errorf("invalid cause decisions: %w", err)
	}
	if doc.SchemaVersion != 1 || doc.Kind != "legion-audit-grouping" || doc.FilesDigest != filesDigest || strings.TrimSpace(doc.Reviewer) == "" || len(doc.Merges) == 0 {
		return nil, errors.New("expected reviewed cause merges for this frozen file list")
	}
	pos := make(map[string]int, len(base))
	for i, g := range base {
		pos[g.Digest] = i
	}
	seen := map[int]bool{}
	merged := map[int]FindingGroup{}
	for _, m := range doc.Merges {
		if len(m.Digests) < 2 || strings.TrimSpace(m.Cause) == "" || strings.TrimSpace(m.Reason) == "" {
			return nil, errors.New("each merge needs two or more group digests, a cause and a reason")
		}
		var ids []int
		for _, d := range m.Digests {
			i, ok := pos[d]
			if !ok || seen[i] {
				return nil, errors.New("unknown, changed or repeated group in cause decisions")
			}
			seen[i] = true
			ids = append(ids, i)
		}
		slices.Sort(ids)
		first := base[ids[0]]
		g := FindingGroup{ID: first.ID, Path: first.Path, Cause: strings.TrimSpace(m.Cause), MergeReason: strings.TrimSpace(m.Reason), Severity: first.Severity}
		for _, i := range ids {
			member := base[i]
			if member.Path != g.Path {
				return nil, errors.New("a cause merge cannot span files")
			}
			if severityRank(member.Severity) > severityRank(g.Severity) {
				g.Severity = member.Severity
			}
			g.Members = append(g.Members, member.Members...)
			g.MergedFrom = append(g.MergedFrom, member.Digest)
		}
		g.Digest = bytesDigest(objectBytes([]any{doc.Kind, doc.FilesDigest, doc.Reviewer, g.MergedFrom, g.Cause, g.MergeReason}))
		merged[ids[0]] = g
	}
	out := make([]FindingGroup, 0, len(base))
	for i, g := range base {
		if joined, ok := merged[i]; ok {
			out = append(out, joined)
		} else if !seen[i] {
			out = append(out, g)
		}
	}
	return out, nil
}

// IngestGrouping records one complete set of same-file merges before any
// challenge. It never rewrites the independent lens records or their quotes.
func IngestGrouping(run string, raw []byte) error {
	r, err := ComputeOrdinaryRun(run)
	if err != nil {
		return err
	}
	challenges, err := ReadChallengeRecords(run)
	if err != nil {
		return err
	}
	if len(challenges) != 0 {
		return errors.New("group before challenging. Resume into a new run to regroup")
	}
	base := make([]FindingGroup, len(r.Groups))
	for i, g := range r.Groups {
		base[i] = g.FindingGroup
	}
	if _, err := applyCauses(base, r.Files.Digest, raw); err != nil {
		return err
	}
	return writeReviewFile(run, groupingFile, raw)
}

func reviewedGroups(run string, files FrozenFiles, records []ReviewRecord) ([]FindingGroup, error) {
	groups := GroupFindings(records)
	root, err := os.OpenRoot(run)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat("grouping")
	if errors.Is(err, os.ErrNotExist) {
		return groups, nil
	}
	if err != nil || !info.IsDir() {
		return nil, errors.New("invalid grouping directory")
	}
	name := filepath.FromSlash(groupingFile)
	info, err = root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("missing or redirected cause decisions")
	}
	raw, err := root.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return applyCauses(groups, files.Digest, raw)
}
