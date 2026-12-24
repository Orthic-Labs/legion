package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Each ordinary run keeps its raw outputs. Their hashes are a consistency
// check, never an attestation. Keep them out of the reproducible facts because
// scanner output can include clocks and private staging paths.
const OrdinaryEvidenceIndex = "outputs.json"

func WriteOutputIndex(run string, outputs map[string][]byte) error {
	hashes := make(map[string]string, len(outputs))
	for name, raw := range outputs {
		if !outputName(name) {
			return fmt.Errorf("invalid output name %q", name)
		}
		hashes[name] = bytesDigest(raw)
	}
	raw, err := json.MarshalIndent(hashes, "", "  ")
	if err != nil {
		return err
	}
	return writeRunFile(run, OrdinaryEvidenceIndex, append(raw, '\n'))
}

func outputName(name string) bool {
	dir, file, ok := strings.Cut(name, "/")
	return ok && (dir == "checks" || dir == "tools") && !strings.ContainsAny(file, "/\\") && filepath.IsLocal(file) && file != "."
}

func checkOutputIndex(run string, facts OrdinaryFacts) []string {
	root, err := os.OpenRoot(run)
	if err != nil {
		return []string{"cannot open run folder"}
	}
	defer root.Close()
	hashes := map[string]string{}
	if facts.OutputIndex != "" {
		raw, err := root.ReadFile(OrdinaryEvidenceIndex)
		if err != nil || facts.OutputIndex != OrdinaryEvidenceIndex || json.Unmarshal(raw, &hashes) != nil || hashes == nil {
			return []string{"missing or unreadable output index"}
		}
	}
	names := map[string]bool{}
	for name := range hashes {
		names[name] = true
	}
	for _, name := range facts.Visual {
		names[name] = true
	}
	for _, t := range facts.Tools {
		if t.Output != "" {
			names[t.Output] = true
		}
	}
	for _, r := range facts.Checks {
		if strings.HasPrefix(r.Evidence, "tools/") || strings.HasPrefix(r.Evidence, "checks/") {
			names[r.Evidence] = true
		}
	}
	var problems []string
	for name := range names {
		if !outputName(name) {
			problems = append(problems, "invalid evidence path "+name)
			continue
		}
		path := filepath.FromSlash(name)
		dir, err := root.Lstat(filepath.Dir(path))
		if err != nil || !dir.IsDir() {
			problems = append(problems, "missing or redirected evidence folder for "+name)
			continue
		}
		info, err := root.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			problems = append(problems, "missing or redirected evidence "+name)
			continue
		}
		if facts.OutputIndex == "" {
			continue
		}
		f, err := root.Open(path)
		if err != nil {
			problems = append(problems, "cannot read "+name)
			continue
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil || hashes[name] != "sha256:"+hex.EncodeToString(h.Sum(nil)) {
			problems = append(problems, "evidence changed or missing from index: "+name)
		}
	}
	sort.Strings(problems)
	return problems
}

// Keep old review plans readable. New plans must reproduce the entire lens
// assignment and the questions and standards that accompanied it.
func checkReviewAssignment(run string, plan ReviewPlan, files FrozenFiles) error {
	if plan.Limits == nil {
		return nil
	}
	scopes, err := ReadLensScopes(run, files)
	if err != nil {
		return err
	}
	if !slices.Equal(plan.Standards, reviewStandards(files.Judged())) {
		return errors.New("review standards differ from the frozen inventory")
	}
	selected := map[string]bool{}
	for _, p := range plan.Sample {
		selected[p] = true
	}
	units := map[string][]string{}
	for _, u := range plan.Units {
		units[u.ID] = u.Files
	}
	for _, l := range plan.Lenses {
		scope, ok := scopes.Lenses[l.ID]
		questions, err := reviewQuestions(l.ID)
		if plan.GuidanceVersion == 0 {
			questions, err = baseReviewQuestions(l.ID)
		}
		if !ok || err != nil || !slices.Equal(questions, l.Questions) || l.Contract != scope.Contract {
			return fmt.Errorf("review contract differs for %s", l.ID)
		}
		var want, got []string
		for _, p := range scope.Paths {
			if !plan.Sampled || selected[p] {
				want = append(want, p)
			}
		}
		for _, id := range l.Units {
			got = append(got, units[id]...)
		}
		// Units may retain their old boundaries across insertions. Compare the
		// entire multiset so a duplicate can never replace an omitted path.
		slices.Sort(got)
		if l.Files != len(want) || !slices.Equal(want, got) {
			return fmt.Errorf("incomplete or repeated assignment for %s", l.ID)
		}
	}
	return nil
}

func verifyReviewEvidence(run, root string, files FrozenFiles, plan *ReviewPlan) []string {
	reviews, err := ReadReviewRecords(run)
	if err != nil {
		return []string{err.Error()}
	}
	challenges, err := ReadChallengeRecords(run)
	if err != nil {
		return []string{err.Error()}
	}
	byPath, readable := map[string]FrozenFile{}, map[string]FrozenFile{}
	for _, f := range files.Files {
		readable[f.Path] = f
		if f.Judged {
			byPath[f.Path] = f
		}
	}
	var problems []string
	if plan != nil {
		digests := map[string]string{}
		for p, f := range byPath {
			digests[p] = f.Digest
		}
		for _, u := range plan.Units {
			if err := plan.checkPacket(run, u, digests); err != nil {
				problems = append(problems, err.Error())
			}
		}
		units := map[string]ReviewUnit{}
		for _, u := range plan.Units {
			units[u.ID] = u
		}
		for _, l := range plan.Lenses {
			for _, id := range l.Units {
				inv, err := plan.checkInvocation(run, l, units[id])
				if err == nil {
					_, err = plan.counterpartSources(root, byPath, inv)
				}
				if err != nil {
					problems = append(problems, err.Error())
				}
			}
		}
	}
	for _, rec := range reviews {
		if len(rec.Findings) == 0 && len(rec.Obligations) == 0 {
			continue
		}
		inputs := make([]FrozenFile, 0, len(rec.Files))
		for _, p := range rec.Files {
			inputs = append(inputs, byPath[p])
		}
		src, err := ReadJudgedSources(root, inputs)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		if plan != nil {
			cited, err := plan.recordCounterparts(run, root, byPath, rec.Lens, rec.Unit)
			if err != nil {
				problems = append(problems, err.Error())
				continue
			}
			for name, raw := range cited {
				src[name] = raw
			}
		}
		if err := validateRecordedFindings(rec, src); err != nil {
			problems = append(problems, err.Error())
		}
		if len(rec.Obligations) == 0 || plan == nil {
			continue
		}
		lens, unit, err := plan.assignment(rec.Lens, rec.Unit)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		inv, err := plan.checkInvocation(run, lens, unit)
		if err != nil {
			continue // reported above
		}
		receipts, err := toolReceipts(run)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		for _, r := range checkObligationAnswers(inv, rec.Obligations, src, receipts, acceptedIDs(rec.Findings)) {
			problems = append(problems, fmt.Sprintf("obligation %s in %s/%s: %s", r.ID, rec.Lens, rec.Unit, r.Reason))
		}
	}
	groups, err := reviewedGroups(run, files, reviews)
	if err != nil {
		return append(problems, err.Error())
	}
	for _, g := range groups {
		c, ok := challenges[g.ID]
		if !ok {
			continue
		}
		delete(challenges, g.ID)
		if !validChallengeStatus(g, c.Verdict, c.Status) || c.Digest != g.Digest || strings.TrimSpace(c.Reason) == "" || !validChallengeSeverity(c.Verdict, c.Severity) || !slices.Contains([]string{ChallengeConfirmed, ChallengeRefuted, ChallengeUncertain}, c.Verdict) {
			problems = append(problems, "invalid challenge "+g.ID)
			continue
		}
		if c.Verdict == ChallengeRefuted {
			if c.Disproof == nil {
				problems = append(problems, "missing disproof "+g.ID)
				continue
			}
			if plan == nil {
				problems = append(problems, "disproof without a review plan "+g.ID)
				continue
			}
			src, err := plan.disproofSources(run, root, readable, g, c.Disproof.Path)
			if err != nil || validateReasoningAnchor(*c.Disproof, src) != nil {
				problems = append(problems, "invalid disproof "+g.ID)
			}
		}
	}
	for id := range challenges {
		problems = append(problems, "unmatched challenge "+id)
	}
	problems = append(problems, verifyCauseSummaries(run, root, files)...)
	sort.Strings(problems)
	return problems
}

func replaceOrdinaryFile(run, name string, data []byte) error {
	// Replacing the directory entry avoids following a pre-existing symlink.
	f, err := os.CreateTemp(run, ".ordinary-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, werr := f.Write(data)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(run, name))
}

// WriteOrdinaryGroups replaces a derived list, never a file named by a link.
func WriteOrdinaryGroups(run string, data []byte) error {
	if _, err := OrdinaryRoot(run); err != nil {
		return err
	}
	return replaceOrdinaryFile(run, "groups.json", data)
}
