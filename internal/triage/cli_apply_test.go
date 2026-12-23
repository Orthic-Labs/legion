package triage

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

	// 1. Default dry-run without --confirm must perform 0 mutations, write exact approved plan, not count already-CLOSED #12 against cap, and not mutate manifest.db.
	planPath := filepath.Join(runDir, "approved-plan.json")
	var stdout, stderr bytes.Buffer
	code := runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "5", "--write-plan", planPath}, fp, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("dry-run exit=%d stderr=%s", code, stderr.String())
	}
	var dry applyDryRunReport
	if err := json.Unmarshal(stdout.Bytes(), &dry); err != nil {
		t.Fatalf("unmarshal dry-run: %v (%s)", err, stdout.String())
	}
	if dry.Mode != "dry_run" || dry.PlannedCount != 2 || len(dry.AlreadySatisfied) != 1 || dry.PlanDigest == "" || dry.CapExceeded || fp.totalMutations != 0 {
		t.Fatalf("unexpected dry-run=%+v totalMutations=%d", dry, fp.totalMutations)
	}

	// 2a. --confirm WITHOUT --approved-plan must refuse with 0 mutations.
	stdout.Reset()
	stderr.Reset()
	code = runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "5", "--confirm"}, fp, &stdout, &stderr)
	if code != 2 || fp.totalMutations != 0 {
		t.Fatalf("expected missing approved-plan refusal exit=2 and 0 mutations, got code=%d mutations=%d stderr=%s", code, fp.totalMutations, stderr.String())
	}

	// 2b. --confirm with tampered approved-plan (wrong ID) must refuse with 0 mutations.
	tamperedPath := filepath.Join(runDir, "tampered-plan.json")
	rawPlan, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	var tampered ApprovedPlan
	if err := json.Unmarshal(rawPlan, &tampered); err != nil {
		t.Fatal(err)
	}
	tampered.Targets[0].IssueNumber = 999
	tamperedBytes, _ := json.MarshalIndent(tampered, "", "  ")
	if err := os.WriteFile(tamperedPath, tamperedBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "5", "--approved-plan", tamperedPath, "--confirm"}, fp, &stdout, &stderr)
	if code != 2 || fp.totalMutations != 0 {
		t.Fatalf("expected tampered approved-plan refusal exit=2 and 0 mutations, got code=%d mutations=%d stderr=%s", code, fp.totalMutations, stderr.String())
	}

	// 2c. --confirm with --post-comments when approved-plan is close-only (postComments=false) must refuse with 0 mutations.
	stdout.Reset()
	stderr.Reset()
	code = runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--post-comments", "--max-closes", "5", "--approved-plan", planPath, "--confirm"}, fp, &stdout, &stderr)
	if code != 2 || fp.totalMutations != 0 {
		t.Fatalf("expected unapproved --post-comments refusal exit=2 and 0 mutations, got code=%d mutations=%d stderr=%s", code, fp.totalMutations, stderr.String())
	}

	// 2d. --confirm with --max-closes below planned open count (1 < 2) must refuse with 0 mutations.
	stdout.Reset()
	stderr.Reset()
	code = runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "1", "--approved-plan", planPath, "--confirm"}, fp, &stdout, &stderr)
	if code != 2 || fp.totalMutations != 0 {
		t.Fatalf("expected cap refusal exit=2 and 0 mutations, got code=%d mutations=%d stderr=%s", code, fp.totalMutations, stderr.String())
	}

	// 3. --confirm with exact approved plan within cap (max-closes=2) closes #10 and #11, marks #12 already_satisfied with 0 mutations, leaves #13 open.
	stdout.Reset()
	stderr.Reset()
	code = runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "2", "--approved-plan", planPath, "--confirm"}, fp, &stdout, &stderr)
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
	code = runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "5", "--approved-plan", planPath, "--confirm"}, fp, &stdout, &stderr)
	if code != 0 || fp.totalMutations != 2 {
		t.Fatalf("expected idempotent 0 extra mutations, got code=%d totalMutations=%d stderr=%s", code, fp.totalMutations, stderr.String())
	}
}

func TestDryRunDoesNotMutateStoreAndRestartDistinguishesExternalClose(t *testing.T) {
	ctx := context.Background()
	runDir := t.TempDir()
	fp := newFake60Provider()
	fp.issues = []IssueSummary{
		{Repo: fp.repo, Number: 1, Title: "Cycle A", State: "OPEN"},
		{Repo: fp.repo, Number: 2, Title: "Cycle B", State: "OPEN"},
		{Repo: fp.repo, Number: 3, Title: "Interrupted external close", State: "OPEN"},
		{Repo: fp.repo, Number: 4, Title: "Dup of coded_qualification_pending", State: "OPEN"},
		{Repo: fp.repo, Number: 5, Title: "Canonical coded_qualification_pending", State: "OPEN"},
	}
	for i := 1; i <= 5; i++ {
		fp.states[i] = "OPEN"
	}
	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.FreezeIntake(ctx, fp, FreezeOptions{RunID: "oracle-fix-test", Repo: fp.repo}); err != nil {
		t.Fatal(err)
	}
	batch, err := st.LeaseBatch(ctx, "w1", 10, time.Minute, 1000)
	if err != nil {
		t.Fatal(err)
	}
	byNum := map[int]AssignedItem{}
	for _, it := range batch.Items {
		byNum[it.IssueNumber] = it
	}
	recs := []Receipt{
		{Repo: fp.repo, IssueNumber: 1, AttemptID: byNum[1].AttemptID, Disposition: DispSupersededBy, ProposedTarget: fp.repo + "#2", EvidenceURL: "https://example.invalid/2"},
		{Repo: fp.repo, IssueNumber: 2, AttemptID: byNum[2].AttemptID, Disposition: DispSupersededBy, ProposedTarget: fp.repo + "#1", EvidenceURL: "https://example.invalid/1"},
		{Repo: fp.repo, IssueNumber: 3, AttemptID: byNum[3].AttemptID, Disposition: DispImplemented, EvidenceURL: "https://example.invalid/3"},
		{Repo: fp.repo, IssueNumber: 4, AttemptID: byNum[4].AttemptID, Disposition: DispSupersededBy, ProposedTarget: fp.repo + "#5", EvidenceURL: "https://example.invalid/5"},
		{Repo: fp.repo, IssueNumber: 5, AttemptID: byNum[5].AttemptID, Disposition: DispCodedQualificationPending, EvidenceURL: "https://example.invalid/5"},
	}
	if _, err := st.SubmitBatch(ctx, batch.Items, recs, 1100); err != nil {
		t.Fatal(err)
	}
	// Simulate an in_flight apply intent on #3 where someone else closed #3 externally (no run marker comment).
	if err := st.recordApplyIntent(ctx, applyIntent{Repo: fp.repo, IssueNumber: 3, Action: EffectCloseCompleted, BeforeState: "OPEN"}, 1200); err != nil {
		t.Fatal(err)
	}
	fp.states[3] = "CLOSED"
	// Canonical #5 closed externally before duplicate #4 is processed.
	fp.states[5] = "CLOSED"
	st.Close()

	// Dry-run must NOT mutate manifest.db states for cycle #1/#2 and must classify #3 as inFlightRecovery, not plannedCloses.
	var stdout, stderr bytes.Buffer
	code := runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--close-duplicates", "--max-closes", "5"}, fp, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("dry-run exit=%d stderr=%s", code, stderr.String())
	}
	var dry applyDryRunReport
	if err := json.Unmarshal(stdout.Bytes(), &dry); err != nil {
		t.Fatalf("unmarshal dry-run: %v", err)
	}
	if len(dry.InFlightRecovery) != 1 || dry.InFlightRecovery[0].IssueNumber != 3 {
		t.Fatalf("expected #3 in InFlightRecovery, got %+v", dry)
	}
	st2, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	itemsBefore, err := st2.ListItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range itemsBefore {
		if (it.IssueNumber == 1 || it.IssueNumber == 2) && it.State != StateAccepted {
			t.Fatalf("dry-run mutated local DB for #%d: state=%s", it.IssueNumber, it.State)
		}
	}
	// Now run live ApplyAuthorized: #3 must resolve as closed_attribution_unknown (no run marker), #4 must be quarantined because canonical #5 is not OPEN.
	rep, err := ApplyAuthorized(ctx, st2, fp, ApplyOptions{
		AuthorizeCloseImplemented: true,
		AuthorizeCloseDuplicates:  true,
		MaxMutations:              5,
	})
	if err != nil {
		t.Fatalf("ApplyAuthorized: %v", err)
	}
	itemsAfter, _ := st2.ListItems(ctx)
	st2.Close()
	afterMap := map[int]ItemRow{}
	for _, it := range itemsAfter {
		afterMap[it.IssueNumber] = it
	}
	if afterMap[3].VerifiedResult != VerifyClosedAttributionUnknown {
		t.Fatalf("#3 closed externally after intent without run marker should be closed_attribution_unknown, got %+v", afterMap[3])
	}
	if afterMap[4].State != StateBlocked || afterMap[4].VerifiedResult != VerifyBlocked || fp.states[4] != "OPEN" {
		t.Fatalf("#4 should be quarantined when coded_qualification_pending canonical #5 is closed: row=%+v live=%s", afterMap[4], fp.states[4])
	}
	if rep.Effects.MutationsIssued != 0 {
		t.Fatalf("expected 0 live mutations in this test, got %+v", rep.Effects)
	}
}

func TestApprovedIssueRequirementAddedAfterApprovalRefusesWithZeroWrites(t *testing.T) {
	ctx := context.Background()
	runDir := t.TempDir()
	fp := newFake60Provider()
	const origTitle = "Implement horizontal layout pass"
	const origBody = "## Acceptance\n- [x] Horizontal flexbox pass verified"
	fp.issues = []IssueSummary{
		{Repo: fp.repo, Number: 10, Title: origTitle, State: "OPEN", LinkedPRs: []int{900}},
	}
	fp.states = map[int]string{10: "OPEN"}
	fp.bodies = map[int]string{10: origBody}

	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.FreezeIntake(ctx, fp, FreezeOptions{RunID: "digest-bind-test", Repo: fp.repo}); err != nil {
		t.Fatal(err)
	}
	batch, err := st.LeaseBatch(ctx, "w1", 5, time.Minute, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SubmitBatch(ctx, batch.Items, []Receipt{{
		Repo:        fp.repo,
		IssueNumber: 10,
		AttemptID:   batch.Items[0].AttemptID,
		Disposition: DispImplemented,
		EvidenceURL: "https://example.invalid/pr/900",
	}}, 1100); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// Step 1: Dry-run writes approved-plan.json binding reviewed title+body digest.
	planPath := filepath.Join(runDir, "approved-plan.json")
	var stdout, stderr bytes.Buffer
	code := runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "1", "--write-plan", planPath}, fp, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("dry-run failed: code=%d stderr=%s", code, stderr.String())
	}
	var dry applyDryRunReport
	if err := json.Unmarshal(stdout.Bytes(), &dry); err != nil {
		t.Fatal(err)
	}
	wantContentDigest := ComputeIssueContentDigest(origTitle, origBody)
	if len(dry.PlannedCloses) != 1 || dry.PlannedCloses[0].IssueContentDigest != wantContentDigest {
		t.Fatalf("expected dry-run plan to bind content digest %s, got %+v", wantContentDigest, dry.PlannedCloses)
	}

	// Step 2a: Issue #10 remains OPEN, but someone adds a new requirement to its body after approval!
	fp.mu.Lock()
	fp.bodies[10] = origBody + "\n- [ ] Must also support vertical CJK layout"
	fp.mu.Unlock()

	stdout.Reset()
	stderr.Reset()
	code = runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "1", "--approved-plan", planPath, "--confirm"}, fp, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected exit=2 when body requirement added after approval, got code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "fresh review required") {
		t.Fatalf("expected 'fresh review required' error, got stderr=%q", stderr.String())
	}
	if fp.totalMutations != 0 || fp.closeMutationsByID[10] != 0 || fp.states[10] != "OPEN" {
		t.Fatalf("expected zero writes and OPEN state after post-approval body edit: totalMutations=%d closeMutations=%d state=%s", fp.totalMutations, fp.closeMutationsByID[10], fp.states[10])
	}

	// Step 2b: Restore body, but someone edits #10's title after approval while #10 stays OPEN -> still 0 writes!
	fp.mu.Lock()
	fp.bodies[10] = origBody
	fp.issues[0].Title = origTitle + " and RTL"
	fp.mu.Unlock()

	stdout.Reset()
	stderr.Reset()
	code = runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "1", "--approved-plan", planPath, "--confirm"}, fp, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "fresh review required") {
		t.Fatalf("expected exit=2 'fresh review required' on title edit, got code=%d stderr=%q", code, stderr.String())
	}
	if fp.totalMutations != 0 || fp.states[10] != "OPEN" {
		t.Fatalf("expected zero writes after post-approval title edit: totalMutations=%d state=%s", fp.totalMutations, fp.states[10])
	}

	// Step 2c: Verify manifest.db still has 0 mutations_issued and 0 apply_intents.
	stCheck, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := stCheck.Reconcile(ctx, 2000)
	if err != nil {
		t.Fatal(err)
	}
	_, hasIntent, _ := stCheck.getApplyIntent(ctx, fp.repo, 10)
	stCheck.Close()
	if rep.Effects.MutationsIssued != 0 || hasIntent {
		t.Fatalf("expected 0 mutationsIssued and no apply_intent after refused apply: effects=%+v hasIntent=%v", rep.Effects, hasIntent)
	}
}
