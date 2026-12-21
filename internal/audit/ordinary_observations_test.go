package audit

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

const observationFile = "src/profile.go"
const observationSource = "package profile\nconst firstControl = true\nconst secondControl = false\n"

func observationRun(t *testing.T) (string, string) {
	t.Helper()
	root := repoFixture(t, map[string]string{observationFile: observationSource})
	plan, err := CompileOrdinaryScope(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	files, err := FreezeFiles(context.Background(), root, plan.Inventory)
	if err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(root, ".audit", "run")
	if err := os.MkdirAll(filepath.Join(run, "checks"), 0700); err != nil {
		t.Fatal(err)
	}
	data, infra := candidateSuites[1], candidateSuites[2]
	rows := []CheckRow{
		{ID: data, Status: CheckGap, Required: true, Evidence: executedOutputName(data), Gaps: []string{"candidates-unadjudicated:" + data + ":2"}},
		{ID: infra, Status: CheckNA, Reason: "no infrastructure files"},
		{ID: candidateCheck, Status: CheckGap, Required: true},
		{ID: variantCheck, Status: CheckNA},
		{ID: surfaceCheck, Status: CheckGap, Files: 1},
		{ID: relationshipCheck, Status: CheckGap, Files: 1},
		{ID: chainCheck, Status: CheckGap, Files: 1, Required: true},
	}
	outputs := map[string][]byte{executedOutputName(data): objectBytes(map[string]any{"details": map[string]any{"candidateCount": 2, "candidates": []any{
		map[string]any{"ruleId": "first", "file": observationFile, "line": 2, "severityHint": "medium"},
		map[string]any{"ruleId": "second", "file": observationFile, "line": 3, "severityHint": "high"},
	}}})}
	if err := PrepareObservations(plan, files, rows, outputs); err != nil {
		t.Fatal(err)
	}
	facts := NewOrdinaryFacts(GitFacts{}, files, GateFacts{}, nil, rows, nil)
	facts.Observations = ObservationIndex
	facts.OutputIndex = OrdinaryEvidenceIndex
	for name, raw := range outputs {
		if err := writeRunFile(run, name, raw); err != nil {
			t.Fatal(err)
		}
	}
	for _, err := range []error{WriteFrozenFiles(run, files), WriteOutputIndex(run, outputs), WriteOrdinaryFacts(run, facts)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return run, root
}

func observationReply(task ObservationTask) ObservationDecision {
	return ObservationDecision{Subject: task.Subject, InputDigest: task.InputDigest, Reviewer: "fresh-review", FreshContext: true, Verdict: ChallengeConfirmed, Reason: "checked the declared defaults", Anchors: []ReasoningAnchor{{Path: observationFile, Line: 2, Text: "const firstControl = true\nconst secondControl = false"}}}
}
func decisionData(decisions ...ObservationDecision) []byte {
	return objectBytes(decisionBatch{1, "legion-observation-decisions", decisions})
}

func TestObservationDecisionsDependOnFrozenSourceAndDistinctReviews(t *testing.T) {
	run, _ := observationRun(t)
	r, err := ComputeOrdinaryRun(run)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Pending) != 2 || len(r.Facts.Findings) != 0 || r.Rows[0].Status != CheckGap {
		t.Fatalf("premature decision: %+v", r.Rows)
	}
	a, b := observationReply(r.Pending[0]), observationReply(r.Pending[1])
	bad := b
	bad.InputDigest = a.InputDigest
	if _, err := IngestObservationDecisions(run, decisionData(a, bad)); err == nil {
		t.Fatal("wrong digest accepted")
	}
	if _, err := os.Stat(filepath.Join(run, "decisions")); !os.IsNotExist(err) {
		t.Fatal("invalid batch wrote a valid prefix")
	}
	bad = b
	bad.Anchors = []ReasoningAnchor{{Path: observationFile, Line: 3, Text: "false"}}
	if _, err := IngestObservationDecisions(run, decisionData(bad)); err == nil {
		t.Fatal("short quote accepted")
	}
	b.Verdict = ChallengeRefuted
	if n, err := IngestObservationDecisions(run, decisionData(a, b)); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	r, err = ComputeOrdinaryRun(run)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Pending) != 2 || r.Rows[0].Status != CheckChecked || len(r.Facts.Findings) != 1 || r.Rows[3].Status != CheckGap {
		t.Fatalf("lost follow-up or promoted a refutation: %+v", r.Rows)
	}
	var batch []ObservationDecision
	for _, task := range r.Pending {
		d := observationReply(task)
		d.Verdict = ChallengeRefuted
		d.Controls = "separate settings"
		d.Connection = "the two settings have different consumers"
		if _, err := IngestObservationDecisions(run, decisionData(d)); err == nil {
			t.Fatal("reviewer reviewed own follow-up")
		}
		d.Reviewer = "separate-review"
		batch = append(batch, d)
	}
	if _, err := IngestObservationDecisions(run, decisionData(batch...)); err != nil {
		t.Fatal(err)
	}
	r, err = ComputeOrdinaryRun(run)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Pending) != 0 || len(r.GapIDs) > 0 || r.Rows[3].Status != CheckChecked {
		t.Fatalf("unexpected outstanding tasks: %+v", r.Rows)
	}
	if err := os.WriteFile(filepath.Join(run, executedOutputName(relationshipCheck)), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ComputeOrdinaryRun(run); err == nil {
		t.Fatal("accepted altered relationship inputs")
	}
}

func TestObservationReviewDeclinesDriftAndMissingProof(t *testing.T) {
	run, root := observationRun(t)
	r, err := ComputeOrdinaryRun(run)
	if err != nil {
		t.Fatal(err)
	}
	d := observationReply(r.Pending[0])
	d.FreshContext = false
	if _, err := IngestObservationDecisions(run, decisionData(d)); err == nil {
		t.Fatal("unidentified review accepted")
	}
	d.FreshContext = true
	d.Verdict = ChallengeUncertain
	if _, err := IngestObservationDecisions(run, decisionData(d)); err != nil {
		t.Fatal(err)
	}
	r, err = ComputeOrdinaryRun(run)
	if err != nil || r.Rows[0].Status != CheckGap || len(r.Facts.Findings) != 0 {
		t.Fatal("uncertain decision changed coverage", err)
	}
	if err := os.WriteFile(filepath.Join(root, observationFile), []byte(observationSource+"// changed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := IngestObservationDecisions(run, decisionData(observationReply(r.Pending[0]))); err == nil {
		t.Fatal("source drift accepted")
	}
}
