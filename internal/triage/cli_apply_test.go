package triage

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestRunApplyCLIDryRunCapAndConfirmIdempotency(t *testing.T) {
	ctx := context.Background()
	runDir := t.TempDir()
	fp := newFake60Provider()
	fp.issues = []IssueSummary{
		{Repo: fp.repo, Number: 10, Title: "Fixed issue 10", State: "OPEN", LinkedPRs: []int{900}},
		{Repo: fp.repo, Number: 11, Title: "Fixed issue 11", State: "OPEN", LinkedPRs: []int{900}},
		{Repo: fp.repo, Number: 12, Title: "Already closed externally", State: "OPEN", LinkedPRs: []int{900}},
		{Repo: fp.repo, Number: 13, Title: "Keep open issue", State: "OPEN"},
	}
	fp.states[10] = "OPEN"
	fp.states[11] = "OPEN"
	fp.states[12] = "CLOSED"
	fp.states[13] = "OPEN"

	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.FreezeIntake(ctx, fp, FreezeOptions{RunID: "cli-apply-test", Repo: fp.repo}); err != nil {
		t.Fatal(err)
	}
	batch, err := st.LeaseBatch(ctx, "w1", 10, time.Minute, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var recs []Receipt
	for _, it := range batch.Items {
		if it.IssueNumber == 13 {
			recs = append(recs, Receipt{Repo: it.Repo, IssueNumber: it.IssueNumber, AttemptID: it.AttemptID, Disposition: DispKeepOpen, Notes: "still open"})
			continue
		}
		recs = append(recs, Receipt{
			Repo:        it.Repo,
			IssueNumber: it.IssueNumber,
			AttemptID:   it.AttemptID,
			Disposition: DispImplemented,
			EvidenceURL: "https://example.invalid/pr/900",
			Edges:       []ProposedEdge{{Kind: EdgeDependsOnPR, TargetRepo: fp.repo, TargetNumber: 900, EvidenceURL: "https://example.invalid/pr/900"}},
		})
	}
	if _, err := st.SubmitBatch(ctx, batch.Items, recs, 1100); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// 1. Default dry-run without --confirm must perform 0 mutations.
	var stdout, stderr bytes.Buffer
	code := runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "5"}, fp, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("dry-run exit=%d stderr=%s", code, stderr.String())
	}
	var dry applyDryRunReport
	if err := json.Unmarshal(stdout.Bytes(), &dry); err != nil {
		t.Fatalf("unmarshal dry-run: %v (%s)", err, stdout.String())
	}
	if dry.Mode != "dry_run" || dry.PlannedCount != 3 || dry.CapExceeded || fp.totalMutations != 0 {
		t.Fatalf("unexpected dry-run=%+v totalMutations=%d", dry, fp.totalMutations)
	}

	// 2. --confirm with --max-closes below planned count must refuse with 0 mutations.
	stdout.Reset()
	stderr.Reset()
	code = runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "2", "--confirm"}, fp, &stdout, &stderr)
	if code != 2 || fp.totalMutations != 0 {
		t.Fatalf("expected cap refusal exit=2 and 0 mutations, got code=%d mutations=%d stderr=%s", code, fp.totalMutations, stderr.String())
	}

	// 3. --confirm within cap closes #10 and #11, marks #12 already_satisfied with 0 mutations, leaves #13 open.
	stdout.Reset()
	stderr.Reset()
	code = runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "5", "--confirm"}, fp, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("confirm apply exit=%d stderr=%s", code, stderr.String())
	}
	var rep ReconcileReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal reconcile: %v", err)
	}
	if fp.totalMutations != 2 || rep.Effects.MutationsIssued != 2 || rep.Effects.VerifiedChangedByRun != 2 || rep.Effects.AlreadySatisfied != 1 || fp.states[13] != "OPEN" {
		t.Fatalf("unexpected live apply result: fp.totalMutations=%d rep.Effects=%+v state13=%s", fp.totalMutations, rep.Effects, fp.states[13])
	}

	// 4. Second --confirm run must be idempotent with 0 extra mutations.
	stdout.Reset()
	stderr.Reset()
	code = runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "5", "--confirm"}, fp, &stdout, &stderr)
	if code != 0 || fp.totalMutations != 2 {
		t.Fatalf("expected idempotent 0 extra mutations, got code=%d totalMutations=%d stderr=%s", code, fp.totalMutations, stderr.String())
	}
}
