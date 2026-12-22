package audit

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
)

const (
	ObservationIndex  = "checks/observations.json"
	surfaceCheck      = "security.surface-model"
	relationshipCheck = "security.attack-path-synthesis"
	chainCheck        = "security.chain-adjudication"
	candidateCheck    = "legacy.security.adjudication"
	variantCheck      = "legacy.security.variant-analysis"
)

var candidateSuites = []string{"legacy.accessibility.internal-suite", "legacy.data.internal-suite", "legacy.infrastructure.internal-suite", "legacy.framework.major-suite", "docs.contract"}

// Observation is an existing scanner observation. Correlation is evidence for
// a reviewer, never a new finding or a statement about exploitability.
type Observation struct {
	ID           string `json:"id"`
	Provider     string `json:"provider"`
	Path         string `json:"path"`
	Line         int    `json:"line"`
	Rule         string `json:"rule"`
	Severity     string `json:"severity"`
	Claim        string `json:"claim,omitempty"`
	SourceID     string `json:"sourceId,omitempty"`
	SourceDigest string `json:"sourceDigest"`
}

type policySubject struct {
	File         string   `json:"file"`
	Digest       string   `json:"digest"`
	Component    string   `json:"component"`
	Observations []string `json:"observations"`
}

type observationSet struct {
	Kind            string         `json:"kind"`
	FilesDigest     string         `json:"filesDigest"`
	ModelDigest     string         `json:"modelDigest"`
	RelationsDigest string         `json:"relationsDigest"`
	Items           []Observation  `json:"items"`
	Missing         map[string]int `json:"missing"`
}

type policyRelation struct {
	File    string   `json:"file"`
	Members []string `json:"members"`
	Status  string   `json:"status"`
}

type suiteCandidate struct {
	File, Authority, ID, RuleID, Claim, SeverityHint string
	Line                                             int
}

func policyObservation(o Observation) bool {
	return o.Provider == "legacy.data.internal-suite" || o.Provider == "legacy.infrastructure.internal-suite"
}

func objectBytes(value any) []byte {
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil
	}
	return append(b, '\n')
}

func collectSuiteObservations(files FrozenFiles, outputs map[string][]byte) observationSet {
	set := observationSet{Kind: "legion-review-observations", FilesDigest: files.Digest, Items: []Observation{}, Missing: map[string]int{}}
	digests := map[string]string{}
	for _, f := range files.Judged() {
		digests[f.Path] = f.Digest
	}
	for _, check := range candidateSuites {
		data, ok := outputs[executedOutputName(check)]
		if !ok {
			continue
		}
		var doc struct {
			Details struct {
				CandidateCount       int
				Candidates, Findings []json.RawMessage
			}
		}
		if json.Unmarshal(data, &doc) != nil {
			set.Missing[check]++
			continue
		}
		rows := append(doc.Details.Candidates, doc.Details.Findings...)
		if len(rows) != doc.Details.CandidateCount {
			set.Missing[check]++
		}
		for ordinal, raw := range rows {
			var c suiteCandidate
			if json.Unmarshal(raw, &c) != nil {
				set.Missing[check]++
				continue
			}
			if check == "docs.contract" {
				c.File = c.Authority
				c.RuleID = "documentation-claim"
				c.SeverityHint = "low"
			}
			if c.Line < 1 || c.RuleID == "" || digests[c.File] == "" {
				set.Missing[check]++
				continue
			}
			o := Observation{Provider: check, Rule: c.RuleID, Severity: NormalizeSeverity(c.SeverityHint), Path: c.File, SourceID: c.ID, SourceDigest: digests[c.File], Line: c.Line, Claim: c.Claim}
			o.ID = bytesDigest(objectBytes([]any{files.Digest, check, ordinal, raw}))
			set.Items = append(set.Items, o)
		}
	}
	return set
}

// The model inventories the frozen source owners and the policy observations
// already supplied by suites. Link only distinct recorded controls at the same
// source. A shared path alone proves no relationship.
func policyEvidence(files FrozenFiles, selected map[string]bool, items []Observation) ([]policySubject, []policyRelation, []string) {
	byFile := map[string][]Observation{}
	for _, o := range items {
		if policyObservation(o) {
			byFile[o.Path] = append(byFile[o.Path], o)
		}
	}
	subjects := []policySubject{}
	links := []policyRelation{}
	var gaps []string
	for _, f := range files.Files {
		if !selected[f.Path] {
			continue
		}
		if !f.readable() || f.Digest == "" {
			gaps = append(gaps, "unread-source:"+f.Path)
			continue
		}
		subject := policySubject{File: f.Path, Digest: f.Digest, Component: path.Dir(f.Path), Observations: []string{}}
		rules := map[string]bool{}
		for _, o := range byFile[f.Path] {
			subject.Observations = append(subject.Observations, o.ID)
			rules[o.Rule] = true
		}
		slices.Sort(subject.Observations)
		subjects = append(subjects, subject)
		if len(rules) > 1 {
			if len(links) >= 512 || len(subject.Observations) > 64 {
				gaps = append(gaps, "relationship-limit:"+f.Path)
				continue
			}
			links = append(links, policyRelation{File: f.Path, Members: subject.Observations, Status: "hypothesis"})
		}
	}
	if len(subjects) != len(selected) && len(gaps) == 0 {
		gaps = append(gaps, "source-denominator-mismatch")
	}
	return subjects, links, gaps
}

func requireReview(row *CheckRow, reason string) {
	row.Status = CheckGap
	row.Reason = ""
	row.Gaps = []string{reason}
	row.Close = "legion audit candidates " + RunToken + " then legion audit adjudicate " + RunToken + " --result <file>"
	row.Rerun = "legion audit candidates " + RunToken
}

func reviewNotApplicable(row *CheckRow, reason string) {
	row.Status, row.Reason = CheckNA, reason
	row.Gaps = nil
	row.Close, row.Rerun = "", ""
}

func reviewChecked(row *CheckRow, evidence string) {
	row.Status, row.Evidence = CheckChecked, evidence
	row.Gaps = nil
	row.Close, row.Rerun, row.Reason = "", "", ""
}

// PrepareObservations binds the deterministic results before facts.json is
// frozen. The report overlays accepted decisions without editing those facts.
func PrepareObservations(plan *NativePlan, files FrozenFiles, rows []CheckRow, outputs map[string][]byte) error {
	set := collectSuiteObservations(files, outputs)
	index := map[string]*CheckRow{}
	for i := range rows {
		index[rows[i].ID] = &rows[i]
	}
	source := index[surfaceCheck]
	var selected map[string]bool
	var err error
	if source != nil && source.Status != CheckNA {
		selected, err = plan.DenominatorPaths(surfaceCheck)
		if err != nil {
			return fmt.Errorf("security model source inventory: %w", err)
		}
	}
	subjects, links, gaps := policyEvidence(files, selected, set.Items)
	model := objectBytes(struct {
		Kind    string          `json:"kind"`
		Files   string          `json:"filesDigest"`
		Sources []policySubject `json:"sources"`
	}{"security-model", files.Digest, subjects})
	set.ModelDigest = bytesDigest(model)
	rel := objectBytes(struct {
		Kind  string           `json:"kind"`
		Model string           `json:"modelDigest"`
		Links []policyRelation `json:"relationships"`
	}{"attack-path-hypotheses", set.ModelDigest, links})
	set.RelationsDigest = bytesDigest(rel)
	outputs[executedOutputName(surfaceCheck)] = model
	outputs[executedOutputName(relationshipCheck)] = rel
	outputs[ObservationIndex] = objectBytes(set)
	count := 0
	for _, o := range set.Items {
		if policyObservation(o) {
			count++
		}
	}
	inputs := []string{}
	for _, id := range []string{"legacy.data.internal-suite", "legacy.infrastructure.internal-suite"} {
		r := index[id]
		if r == nil {
			inputs = append(inputs, "missing-provider:"+id)
			continue
		}
		if set.Missing[id] > 0 {
			inputs = append(inputs, "unread-candidates:"+id)
		}
		for _, g := range r.Gaps {
			if !strings.HasPrefix(g, "candidates-unadjudicated:") {
				inputs = append(inputs, id+":"+g)
			}
		}
	}
	sort.Strings(inputs)
	for _, id := range []string{surfaceCheck, relationshipCheck, chainCheck, candidateCheck, variantCheck} {
		r := index[id]
		if r == nil {
			continue
		}
		if id == variantCheck {
			reviewNotApplicable(r, "no independently confirmed policy observation yet")
			continue
		}
		if r.Status == CheckNA && id != candidateCheck {
			continue
		}
		switch id {
		case surfaceCheck, relationshipCheck:
			r.Evidence = executedOutputName(id)
			failed := slices.Clone(gaps)
			if id == relationshipCheck {
				failed = append(failed, inputs...)
			}
			if len(failed) > 0 {
				r.Status = CheckGap
				r.Gaps = failed
				r.Close = "restore missing source or provider evidence and repeat the audit"
				r.Reason = ""
				r.Rerun = "legion audit " + FolderToken
			} else {
				reviewChecked(r, r.Evidence)
			}
		case candidateCheck:
			r.Evidence = ObservationIndex
			r.Files = count
			if len(inputs) > 0 {
				requireReview(r, "candidate-input-incomplete")
				r.Close = "restore missing provider evidence and rerun legion audit " + FolderToken
				r.Gaps = append(r.Gaps, inputs...)
			} else if count == 0 {
				reviewNotApplicable(r, "the completed source suites supplied no policy observations")
			} else {
				requireReview(r, fmt.Sprintf("observations-pending:%d", count))
			}
		case chainCheck:
			r.Evidence = executedOutputName(relationshipCheck)
			if len(gaps) > 0 || len(inputs) > 0 {
				requireReview(r, "model-or-relationship-evidence-incomplete")
				r.Close = "restore missing model inputs and rerun legion audit " + FolderToken
			} else if count == 0 {
				reviewNotApplicable(r, "the completed source suites supplied no policy observations to relate")
			} else if len(links) == 0 {
				requireReview(r, "verify-empty-relationship-evidence")
			} else {
				requireReview(r, fmt.Sprintf("relationships-pending:%d", len(links)))
			}
		}
	}
	for _, id := range candidateSuites {
		r := index[id]
		if r == nil {
			continue
		}
		for _, g := range r.Gaps {
			if strings.HasPrefix(g, "candidates-unadjudicated:") {
				r.Close = "legion audit candidates " + RunToken + " then legion audit adjudicate " + RunToken + " --result <file>"
			}
		}
	}
	return nil
}
