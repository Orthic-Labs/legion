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
			recs = append(recs, Receipt{Repo: it.Repo, IssueNumber: it.IssueNumber, AttemptID: it.AttemptID, IssueContentDigest: it.IssueContentDigest, Disposition: DispKeepOpen, Notes: "still open"})
			continue
		}
		recs = append(recs, Receipt{
			Repo:               it.Repo,
			IssueNumber:        it.IssueNumber,
			AttemptID:          it.AttemptID,
			IssueContentDigest: it.IssueContentDigest,
			Disposition:        DispImplemented,
			EvidenceURL:        "https://example.invalid/pr/900",
			Edges:              []ProposedEdge{{Kind: EdgeDependsOnPR, TargetRepo: fp.repo, TargetNumber: 900, EvidenceURL: "https://example.invalid/pr/900"}},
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
		{Repo: fp.repo, IssueNumber: 1, AttemptID: byNum[1].AttemptID, IssueContentDigest: byNum[1].IssueContentDigest, Disposition: DispSupersededBy, ProposedTarget: fp.repo + "#2", EvidenceURL: "https://example.invalid/2"},
		{Repo: fp.repo, IssueNumber: 2, AttemptID: byNum[2].AttemptID, IssueContentDigest: byNum[2].IssueContentDigest, Disposition: DispSupersededBy, ProposedTarget: fp.repo + "#1", EvidenceURL: "https://example.invalid/1"},
		{Repo: fp.repo, IssueNumber: 3, AttemptID: byNum[3].AttemptID, IssueContentDigest: byNum[3].IssueContentDigest, Disposition: DispImplemented, EvidenceURL: "https://example.invalid/3"},
		{Repo: fp.repo, IssueNumber: 4, AttemptID: byNum[4].AttemptID, IssueContentDigest: byNum[4].IssueContentDigest, Disposition: DispSupersededBy, ProposedTarget: fp.repo + "#5", EvidenceURL: "https://example.invalid/5"},
		{Repo: fp.repo, IssueNumber: 5, AttemptID: byNum[5].AttemptID, IssueContentDigest: byNum[5].IssueContentDigest, Disposition: DispCodedQualificationPending, EvidenceURL: "https://example.invalid/5"},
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
		Repo:               fp.repo,
		IssueNumber:        10,
		AttemptID:          batch.Items[0].AttemptID,
		IssueContentDigest: batch.Items[0].IssueContentDigest,
		Disposition:        DispImplemented,
		EvidenceURL:        "https://example.invalid/pr/900",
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

func TestIssueEditedAfterWorkerReviewBeforePlanCreationStaysOpenAndSentBackForReview(t *testing.T) {
	ctx := context.Background()
	runDir := t.TempDir()
	fp := newFake60Provider()
	const origTitle10 = "Parity LRC-BOOK-TYPE: Book typography"
	const origBody10 = "Acceptance check: Row LRC-BOOK-TYPE is verified in docs/parity-checklist.md."
	const origTitle11 = "Parity LRC-BOOK-CELL: Book cell padding"
	const origBody11 = "Acceptance check: Row LRC-BOOK-CELL scales with DPI."
	fp.issues = []IssueSummary{
		{Repo: fp.repo, Number: 10, Title: origTitle10, State: "OPEN", LinkedPRs: []int{900}},
		{Repo: fp.repo, Number: 11, Title: origTitle11, State: "OPEN", LinkedPRs: []int{900}},
	}
	fp.states = map[int]string{10: "OPEN", 11: "OPEN"}
	fp.bodies = map[int]string{10: origBody10, 11: origBody11}

	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.FreezeIntake(ctx, fp, FreezeOptions{RunID: "worker-to-plan-revision-test", Repo: fp.repo}); err != nil {
		t.Fatal(err)
	}

	// Step 1: Worker leases #10 and #11 and reviews their exact intake revisions (digest10v1, digest11v1).
	batch, err := st.LeaseBatch(ctx, "worker-1", 10, time.Minute, 1000)
	if err != nil || len(batch.Items) != 2 {
		t.Fatalf("LeaseBatch: items=%d err=%v", len(batch.Items), err)
	}
	digest10v1 := ComputeIssueContentDigest(origTitle10, origBody10)
	digest11v1 := ComputeIssueContentDigest(origTitle11, origBody11)
	if batch.Items[0].IssueContentDigest != digest10v1 || batch.Items[1].IssueContentDigest != digest11v1 {
		t.Fatalf("unexpected leased digests: got (%s, %s) want (%s, %s)", batch.Items[0].IssueContentDigest, batch.Items[1].IssueContentDigest, digest10v1, digest11v1)
	}

	var recs []Receipt
	for _, it := range batch.Items {
		recs = append(recs, Receipt{
			Repo:               it.Repo,
			IssueNumber:        it.IssueNumber,
			AttemptID:          it.AttemptID,
			IssueContentDigest: it.IssueContentDigest,
			Disposition:        DispImplemented,
			EvidenceURL:        "https://example.invalid/pr/900",
		})
	}
	if _, err := st.SubmitBatch(ctx, batch.Items, recs, 1100); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// Step 2: AFTER worker review and BEFORE plan creation, someone edits #10 to add a new requirement!
	editedBody10 := origBody10 + "\n- [ ] Added after worker review: must also support vertical text flow"
	digest10v2 := ComputeIssueContentDigest(origTitle10, editedBody10)
	fp.mu.Lock()
	fp.bodies[10] = editedBody10
	fp.mu.Unlock()

	// Step 3: Plan creation (`legion triage apply --write-plan`) runs.
	// - #10 must NOT enter the close plan (even though live #10 is OPEN and worker previously marked it implemented!),
	// - #10 must be sent back for review (state = 'ready', refreshed to digest10v2),
	// - #11 (unedited) carries its exact worker-reviewed digest11v1 into the close plan,
	// - Zero external writes occur and #10 stays OPEN.
	planPath := filepath.Join(runDir, "approved-plan.json")
	var stdout, stderr bytes.Buffer
	code := runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "5", "--write-plan", planPath}, fp, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("plan creation failed: code=%d stderr=%s", code, stderr.String())
	}
	var dry applyDryRunReport
	if err := json.Unmarshal(stdout.Bytes(), &dry); err != nil {
		t.Fatalf("unmarshal dry-run: %v (%s)", err, stdout.String())
	}
	if fp.totalMutations != 0 || fp.closeMutationsByID[10] != 0 || fp.states[10] != "OPEN" {
		t.Fatalf("expected zero writes and #10 OPEN at plan creation: totalMutations=%d state10=%s", fp.totalMutations, fp.states[10])
	}
	if dry.PlannedCount != 1 || len(dry.PlannedCloses) != 1 || dry.PlannedCloses[0].IssueNumber != 11 || dry.PlannedCloses[0].IssueContentDigest != digest11v1 {
		t.Fatalf("expected only unedited #11 (with worker digest %s) in close plan, got %+v", digest11v1, dry.PlannedCloses)
	}
	if len(dry.RequeuedForReview) != 1 || dry.RequeuedForReview[0].IssueNumber != 10 || dry.RequeuedForReview[0].ReviewedContentDigest != digest10v1 || dry.RequeuedForReview[0].CurrentContentDigest != digest10v2 {
		t.Fatalf("expected #10 in RequeuedForReview with (%s -> %s), got %+v", digest10v1, digest10v2, dry.RequeuedForReview)
	}

	// Verify approved-plan.json on disk contains only #11 with digest11v1 (never #10!).
	rawPlan, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	var savedPlan ApprovedPlan
	if err := json.Unmarshal(rawPlan, &savedPlan); err != nil {
		t.Fatal(err)
	}
	if len(savedPlan.Targets) != 1 || savedPlan.Targets[0].IssueNumber != 11 || savedPlan.Targets[0].IssueContentDigest != digest11v1 {
		t.Fatalf("saved approved-plan.json must exclude edited #10 and bind worker revision on #11: %+v", savedPlan)
	}

	// Step 4: Verify #10 in manifest.db was sent back to state='ready' with old verdict cleared and new text queued for review.
	st2, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	items, err := st2.ListItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byNum := map[int]ItemRow{}
	for _, it := range items {
		byNum[it.IssueNumber] = it
	}
	row10 := byNum[10]
	if row10.State != StateReady || row10.Disposition != "" || row10.RequiredEffect != EffectNone || row10.ReviewedContentDigest != "" || row10.IssueContentDigest != digest10v2 || row10.Body != editedBody10 {
		t.Fatalf("#10 was not cleanly reset to ready for fresh worker review: %+v", row10)
	}
	rep, err := st2.Reconcile(ctx, 2000)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ReadyCount != 1 || rep.Complete || rep.Effects.MutationsIssued != 0 {
		t.Fatalf("expected ReadyCount=1, Complete=false, MutationsIssued=0 after sending #10 back for review: %+v", rep)
	}

	// Step 4b: Replaying worker-1's stale receipt (with or without IssueContentDigest) after #10 was sent back to ready MUST be rejected!
	staleReplay, err := st2.SubmitBatch(ctx, nil, []Receipt{{
		Repo:        fp.repo,
		IssueNumber: 10,
		AttemptID:   batch.Items[0].AttemptID,
		Disposition: DispImplemented,
		EvidenceURL: "https://example.invalid/pr/900",
	}}, 2100)
	if err != nil {
		t.Fatal(err)
	}
	if staleReplay.StaleRejected != 1 || staleReplay.Accepted != 0 {
		t.Fatalf("expected stale receipt replay after send-back to be fenced: %+v", staleReplay)
	}

	// Step 5: Even a forged plan trying to force-close #10 with digest10v2 must be refused with 0 writes to #10!
	forgedTargets := []ApprovedTarget{{
		Repo:               fp.repo,
		IssueNumber:        10,
		Disposition:        DispImplemented,
		RequiredEffect:     EffectCloseCompleted,
		EvidenceURL:        "https://example.invalid/pr/900",
		IssueContentDigest: digest10v2,
	}}
	forgedPlan := ApprovedPlan{
		RunID:      "worker-to-plan-revision-test",
		Repo:       fp.repo,
		PlanDigest: ComputePlanDigest("worker-to-plan-revision-test", fp.repo, false, forgedTargets),
		Targets:    forgedTargets,
	}
	forgedPath := filepath.Join(runDir, "forged-10.json")
	forgedRaw, _ := json.MarshalIndent(forgedPlan, "", "  ")
	_ = os.WriteFile(forgedPath, forgedRaw, 0o644)
	st2.Close()

	stdout.Reset()
	stderr.Reset()
	forgedCode := runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--max-closes", "5", "--approved-plan", forgedPath, "--confirm"}, fp, &stdout, &stderr)
	if forgedCode != 2 || !strings.Contains(stderr.String(), "fresh review required") || fp.closeMutationsByID[10] != 0 || fp.states[10] != "OPEN" {
		t.Fatalf("forged plan targeting requeued #10 must refuse with 0 writes: code=%d stderr=%q mut10=%d state10=%s", forgedCode, stderr.String(), fp.closeMutationsByID[10], fp.states[10])
	}

	// Step 6: Next worker LeaseBatch immediately picks #10 back up with its NEW edited text and digest10v2!
	st3, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st3.Close()
	reReviewBatch, err := st3.LeaseBatch(ctx, "worker-2", 10, time.Minute, 3000)
	if err != nil {
		t.Fatal(err)
	}
	if len(reReviewBatch.Items) != 1 || reReviewBatch.Items[0].IssueNumber != 10 || reReviewBatch.Items[0].Body != editedBody10 || reReviewBatch.Items[0].IssueContentDigest != digest10v2 {
		t.Fatalf("expected worker-2 LeaseBatch to receive #10 with updated body and digest %s, got %+v", digest10v2, reReviewBatch.Items)
	}
	// If worker-2 submits a receipt attesting the OLD/mismatched digest10v1 instead of leased digest10v2, SubmitBatch requeues it rather than accepting a mismatched revision.
	mismatchOut, err := st3.SubmitBatch(ctx, reReviewBatch.Items, []Receipt{{
		Repo:               fp.repo,
		IssueNumber:        10,
		AttemptID:          reReviewBatch.Items[0].AttemptID,
		IssueContentDigest: digest10v1,
		Disposition:        DispImplemented,
		EvidenceURL:        "https://example.invalid/pr/900",
	}}, 3100)
	if err != nil || mismatchOut.Accepted != 0 || mismatchOut.Requeued != 1 {
		t.Fatalf("expected mismatched receipt digest to be requeued (0 accepted): out=%+v err=%v", mismatchOut, err)
	}
	if fp.closeMutationsByID[10] != 0 || fp.states[10] != "OPEN" {
		t.Fatalf("#10 must remain OPEN with zero writes: closeMutations=%d state=%s", fp.closeMutationsByID[10], fp.states[10])
	}
}

func TestOmittedOrBlankWorkerDigestYieldsZeroAcceptedCloseTargets(t *testing.T) {
	ctx := context.Background()
	runDir := t.TempDir()
	fp := newFake60Provider()
	fp.issues = []IssueSummary{
		{Repo: fp.repo, Number: 10, Title: "Implemented candidate", State: "OPEN", LinkedPRs: []int{900}},
		{Repo: fp.repo, Number: 11, Title: "Duplicate candidate", State: "OPEN", LinkedPRs: []int{900}},
		{Repo: fp.repo, Number: 12, Title: "Canonical keep-open", State: "OPEN"},
	}
	fp.states = map[int]string{10: "OPEN", 11: "OPEN", 12: "OPEN"}
	fp.bodies = map[int]string{10: "Body 10", 11: "Body 11", 12: "Body 12"}

	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.FreezeIntake(ctx, fp, FreezeOptions{RunID: "omitted-digest-test", Repo: fp.repo}); err != nil {
		t.Fatal(err)
	}
	batch, err := st.LeaseBatch(ctx, "worker-omitted", 10, time.Minute, 1000)
	if err != nil || len(batch.Items) != 3 {
		t.Fatalf("LeaseBatch: items=%d err=%v", len(batch.Items), err)
	}
	if batch.ContractVersion != WorkerContractV2DigestRequired {
		t.Fatalf("expected WorkerBatch contractVersion=%q, got %q", WorkerContractV2DigestRequired, batch.ContractVersion)
	}

	// 1. Worker omits IssueContentDigest on close-eligible #10 (implemented) and #11 (superseded_by),
	// and also omits it on #12 (keep_open). SubmitBatch must NOT backfill leased digests!
	out, err := st.SubmitBatch(ctx, batch.Items, []Receipt{
		{
			Repo:        fp.repo,
			IssueNumber: 10,
			AttemptID:   batch.Items[0].AttemptID,
			// IssueContentDigest omitted!
			Disposition: DispImplemented,
			EvidenceURL: "https://example.invalid/pr/900",
		},
		{
			Repo:        fp.repo,
			IssueNumber: 11,
			AttemptID:   batch.Items[1].AttemptID,
			// IssueContentDigest omitted!
			Disposition:    DispSupersededBy,
			ProposedTarget: fp.repo + "#12",
			EvidenceURL:    "https://example.invalid/issues/12",
		},
		{
			Repo:        fp.repo,
			IssueNumber: 12,
			AttemptID:   batch.Items[2].AttemptID,
			// IssueContentDigest omitted on keep_open -> reviewed_content_digest must remain empty, never filled in!
			Disposition: DispKeepOpen,
		},
	}, 1100)
	if err != nil {
		t.Fatal(err)
	}
	if out.Requeued != 2 || out.Accepted != 1 {
		t.Fatalf("expected both omitted-digest close receipts requeued (Requeued=2, Accepted=1 keep_open), got %+v", out)
	}

	items, err := st.ListItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byNum := map[int]ItemRow{}
	for _, it := range items {
		byNum[it.IssueNumber] = it
	}
	for _, n := range []int{10, 11} {
		if byNum[n].State != StateReady || byNum[n].Disposition != "" || byNum[n].ReviewedContentDigest != "" {
			t.Fatalf("omitted-digest close target #%d must NOT be accepted or backfilled: %+v", n, byNum[n])
		}
	}
	if byNum[12].ReviewedContentDigest != "" {
		t.Fatalf("keep_open #12 with omitted digest must NOT have leased digest backfilled: %+v", byNum[12])
	}

	// 2. Also exercise `legion triage submit` CLI directly with an omitted-digest close receipt JSON file -> 0 accepted!
	b2, err := st.LeaseBatch(ctx, "cli-worker", 1, time.Minute, 1200)
	if err != nil || len(b2.Items) != 1 || b2.Items[0].IssueNumber != 10 {
		t.Fatalf("LeaseBatch #10: %+v err=%v", b2.Items, err)
	}
	st.Close()
	recFile := filepath.Join(runDir, "omitted-cli-receipt.json")
	recRaw, _ := json.Marshal([]Receipt{{
		Repo:        fp.repo,
		IssueNumber: 10,
		AttemptID:   b2.Items[0].AttemptID,
		Disposition: DispImplemented,
		EvidenceURL: "https://example.invalid/pr/900",
	}})
	_ = os.WriteFile(recFile, recRaw, 0o644)

	var submitOut, submitErr bytes.Buffer
	if code := RunCLI([]string{"submit", "--run", runDir, "--receipts", recFile}, &submitOut, &submitErr); code != 0 {
		t.Fatalf("triage submit CLI exit=%d stderr=%s", code, submitErr.String())
	}
	var cliOutcome SubmitOutcome
	if err := json.Unmarshal(submitOut.Bytes(), &cliOutcome); err != nil || cliOutcome.Accepted != 0 || cliOutcome.Requeued != 1 {
		t.Fatalf("expected CLI submit with omitted digest to yield 0 accepted, 1 requeued: outcome=%+v err=%v", cliOutcome, err)
	}

	// 3. Also verify blank leased content_digest in DB (e.g. legacy unversioned row) rejects even a non-empty worker digest!
	stLegacy, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stLegacy.db.ExecContext(ctx, `UPDATE items SET content_digest = '' WHERE repo = ? AND issue_number = 11`, fp.repo); err != nil {
		t.Fatal(err)
	}
	bLegacy, err := stLegacy.LeaseBatch(ctx, "legacy-worker", 10, time.Minute, 1300)
	if err != nil {
		t.Fatal(err)
	}
	var item11 AssignedItem
	for _, it := range bLegacy.Items {
		if it.IssueNumber == 11 {
			item11 = it
		}
	}
	legacyOut, err := stLegacy.SubmitBatch(ctx, []AssignedItem{item11}, []Receipt{{
		Repo:               fp.repo,
		IssueNumber:        11,
		AttemptID:          item11.AttemptID,
		IssueContentDigest: ComputeIssueContentDigest("Duplicate candidate", "Body 11"),
		Disposition:        DispImplemented,
		EvidenceURL:        "https://example.invalid/pr/900",
	}}, 1400)
	stLegacy.Close()
	if err != nil || legacyOut.Accepted != 0 || legacyOut.Requeued != 1 {
		t.Fatalf("expected blank leased content_digest to reject close receipt with 0 accepted: out=%+v err=%v", legacyOut, err)
	}

	// 4. Plan creation (`legion triage apply --close-implemented --close-duplicates --write-plan`) yields ZERO planned close targets and ZERO writes!
	planPath := filepath.Join(runDir, "zero-targets-plan.json")
	var applyOut, applyErr bytes.Buffer
	if code := runApplyCLI(ctx, []string{"--run", runDir, "--close-implemented", "--close-duplicates", "--max-closes", "5", "--write-plan", planPath}, fp, &applyOut, &applyErr); code != 0 {
		t.Fatalf("dry-run apply failed: code=%d stderr=%s", code, applyErr.String())
	}
	var dry applyDryRunReport
	if err := json.Unmarshal(applyOut.Bytes(), &dry); err != nil {
		t.Fatal(err)
	}
	if dry.PlannedCount != 0 || len(dry.PlannedCloses) != 0 || fp.totalMutations != 0 {
		t.Fatalf("expected 0 accepted/planned close targets and 0 writes when worker omits digest, got dry=%+v mut=%d", dry, fp.totalMutations)
	}
}
