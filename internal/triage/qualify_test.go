package triage

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"
)

type fakeProvider struct {
	mu                 sync.Mutex
	repo               string
	issues             []IssueSummary
	states             map[int]string
	bodies             map[int]string
	comments           map[int][]string
	closeReceipts      map[int][]string
	prs                map[int]LivePRState
	dropCloseAck       map[int]bool
	failReadbackAfter  map[int]bool
	closeMutationsByID map[int]int
	totalMutations     int
	githubNetworkCalls int
}

func newFake60Provider() *fakeProvider {
	fp := &fakeProvider{
		repo:          "Orthic-Labs/fake",
		states:        map[int]string{},
		bodies:        map[int]string{},
		comments:      map[int][]string{},
		closeReceipts: map[int][]string{},
		prs: map[int]LivePRState{
			900: {Repo: "Orthic-Labs/fake", Number: 900, State: "MERGED", Merged: true, HeadSHA: "abc1234", ChecksGreen: true},
			901: {Repo: "Orthic-Labs/fake", Number: 901, State: "OPEN", Merged: false, HeadSHA: "new-sha-901", ChecksGreen: true},
		},
		dropCloseAck:       map[int]bool{42: true, 43: true},
		failReadbackAfter:  map[int]bool{43: true},
		closeMutationsByID: map[int]int{},
	}
	for i := 1; i <= 60; i++ {
		fp.issues = append(fp.issues, IssueSummary{
			Repo:      fp.repo,
			Number:    i,
			Title:     fmt.Sprintf("Synthetic triage issue #%d", i),
			State:     "OPEN",
			Labels:    []string{"coded"},
			LinkedPRs: []int{900},
			URL:       fmt.Sprintf("https://example.invalid/%s/issues/%d", fp.repo, i),
		})
		fp.states[i] = "OPEN"
		fp.bodies[i] = fmt.Sprintf("Acceptance criteria for synthetic issue #%d", i)
	}
	fp.states[44] = "CLOSED"
	// Inject duplicate row and PR row in paginated intake to prove deduplication and PR exclusion keep expected_total = 60.
	fp.issues = append(fp.issues,
		IssueSummary{Repo: fp.repo, Number: 1, Title: "Duplicate page entry #1", State: "OPEN"},
		IssueSummary{Repo: fp.repo, Number: 999, Title: "Pull request row", State: "OPEN", IsPullRequest: true},
	)
	return fp
}

func (f *fakeProvider) ListIssuesPage(_ context.Context, repo, _ string, cursor string) (Page, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	start := 0
	if cursor != "" {
		n, err := strconv.Atoi(cursor)
		if err != nil {
			return Page{}, err
		}
		start = n
	}
	const pageSize = 18
	end := start + pageSize
	if end > len(f.issues) {
		end = len(f.issues)
	}
	hasMore := end < len(f.issues)
	next := ""
	if hasMore {
		next = strconv.Itoa(end)
	}
	items := make([]IssueSummary, 0, end-start)
	for _, iss := range f.issues[start:end] {
		if iss.Body == "" && f.bodies != nil {
			iss.Body = f.bodies[iss.Number]
		}
		if iss.IssueContentDigest == "" && !iss.IsPullRequest {
			iss.IssueContentDigest = ComputeIssueContentDigest(iss.Title, iss.Body)
		}
		items = append(items, iss)
	}
	return Page{Items: items, NextCursor: next, HasNextPage: hasMore}, nil
}

func (f *fakeProvider) GetIssueState(_ context.Context, repo string, number int) (LiveIssueState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failReadbackAfter[number] && f.closeMutationsByID[number] > 0 {
		return LiveIssueState{}, errors.New("simulated readback transport outage")
	}
	st, ok := f.states[number]
	if !ok {
		return LiveIssueState{}, fmt.Errorf("unknown issue %d", number)
	}
	var title string
	for _, iss := range f.issues {
		if iss.Number == number && !iss.IsPullRequest {
			title = iss.Title
			break
		}
	}
	var body string
	if f.bodies != nil {
		body = f.bodies[number]
	}
	return LiveIssueState{
		Repo:            repo,
		Number:          number,
		State:           st,
		Title:           title,
		Body:            body,
		CommentBodies:   append([]string(nil), f.comments[number]...),
		CloseReceiptIDs: append([]string(nil), f.closeReceipts[number]...),
	}, nil
}

func (f *fakeProvider) GetPRState(_ context.Context, _ string, number int) (LivePRState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pr, ok := f.prs[number]
	if !ok {
		return LivePRState{}, fmt.Errorf("unknown PR %d", number)
	}
	return pr, nil
}

func (f *fakeProvider) CloseIssue(_ context.Context, _ string, number int, _, comment string) (CloseResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	wasOpen := f.states[number] != "CLOSED"
	f.states[number] = "CLOSED"
	f.closeMutationsByID[number]++
	f.totalMutations++
	var receiptID string
	if wasOpen {
		receiptID = fmt.Sprintf("CE_fake_%d_%d", number, len(f.closeReceipts[number])+1)
		f.closeReceipts[number] = append(f.closeReceipts[number], receiptID)
	}
	if f.dropCloseAck[number] {
		delete(f.dropCloseAck, number)
		return CloseResult{CloseConfirmed: false, CommentOutcome: CommentOutcomeNone}, errors.New("simulated HTTP close ack dropped after server commit")
	}
	commentOut := CommentOutcomeNone
	if wasOpen && comment != "" {
		f.comments[number] = append(f.comments[number], comment)
		commentOut = CommentOutcomePosted
	}
	return CloseResult{CloseConfirmed: wasOpen, CloseReceiptID: receiptID, CommentOutcome: commentOut}, nil
}

func (f *fakeProvider) MergePR(_ context.Context, _ string, number int, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	pr := f.prs[number]
	pr.Merged = true
	pr.State = "MERGED"
	f.prs[number] = pr
	f.totalMutations++
	return nil
}

func dispositionForIssue(item AssignedItem) Receipt {
	repo, num, attemptID, digest := item.Repo, item.IssueNumber, item.AttemptID, item.IssueContentDigest
	switch num {
	case 1:
		// Valid chain A (#1) -> B (#2): #1 superseded by canonical #2.
		return Receipt{
			Repo:               repo,
			IssueNumber:        1,
			AttemptID:          attemptID,
			IssueContentDigest: digest,
			Disposition:        DispSupersededBy,
			ProposedTarget:     repo + "#2",
			EvidenceURL:        "https://example.invalid/commits/canon-2",
			Notes:              "duplicate of canonical #2",
		}
	case 2:
		// Canonical B (#2) survives with open obligations (keep_open).
		return Receipt{
			Repo:               repo,
			IssueNumber:        2,
			AttemptID:          attemptID,
			IssueContentDigest: digest,
			Disposition:        DispKeepOpen,
			Notes:              "canonical issue retaining open obligations",
		}
	case 3:
		// Cycle C (#3) <-> D (#4).
		return Receipt{
			Repo:               repo,
			IssueNumber:        3,
			AttemptID:          attemptID,
			IssueContentDigest: digest,
			Disposition:        DispSupersededBy,
			ProposedTarget:     repo + "#4",
			EvidenceURL:        "https://example.invalid/issues/4",
		}
	case 4:
		return Receipt{
			Repo:               repo,
			IssueNumber:        4,
			AttemptID:          attemptID,
			IssueContentDigest: digest,
			Disposition:        DispSupersededBy,
			ProposedTarget:     repo + "#3",
			EvidenceURL:        "https://example.invalid/issues/3",
		}
	case 5:
		return Receipt{
			Repo:               repo,
			IssueNumber:        5,
			AttemptID:          attemptID,
			IssueContentDigest: digest,
			Disposition:        DispCodedQualificationPending,
			EvidenceURL:        "https://example.invalid/commits/coded-5",
			Notes:              "coded on branch, qualification not yet run",
		}
	case 7:
		return Receipt{
			Repo:               repo,
			IssueNumber:        7,
			AttemptID:          attemptID,
			IssueContentDigest: digest,
			Disposition:        DispPRReadyForAuthorizedMerge,
			ProposedTarget:     repo + "#901",
			EvidenceURL:        "https://example.invalid/pull/901",
			PRHeadSHA:          "stale-sha-901",
			PRChecksGreen:      true,
			Edges: []ProposedEdge{{
				Kind:         EdgeDependsOnPR,
				TargetRepo:   repo,
				TargetNumber: 901,
				HeadSHA:      "stale-sha-901",
				EvidenceURL:  "https://example.invalid/pull/901",
			}},
		}
	case 8:
		return Receipt{
			Repo:               repo,
			IssueNumber:        8,
			AttemptID:          attemptID,
			IssueContentDigest: digest,
			Disposition:        DispSupersededBy,
			ProposedTarget:     repo + "#2",
			EvidenceURL:        "https://example.invalid/issues/2",
			Edges: []ProposedEdge{
				{Kind: EdgeSupersededBy, TargetRepo: repo, TargetNumber: 2, EvidenceURL: "https://example.invalid/issues/2"},
				{Kind: EdgeSupersededBy, TargetRepo: repo, TargetNumber: 5, EvidenceURL: "https://example.invalid/issues/5"},
			},
		}
	default:
		return Receipt{
			Repo:               repo,
			IssueNumber:        num,
			AttemptID:          attemptID,
			IssueContentDigest: digest,
			Disposition:        DispImplemented,
			EvidenceURL:        fmt.Sprintf("https://example.invalid/pull/900#issue-%d", num),
			Notes:              "merged fix verified",
		}
	}
}

func TestSixtyIssueFaultInjectedQualificationSuite(t *testing.T) {
	ctx := context.Background()
	runDir := t.TempDir()
	provider := newFake60Provider()

	var mu sync.Mutex
	partialExitFired := false
	crashFired := false
	var staleCandidate *AssignedItem
	acceptedPersistedBeforeCrash := 0
	seenAcceptedAttempts := map[int]int{}

	clockMs := int64(1700000000000)
	nowFn := func() int64 {
		mu.Lock()
		defer mu.Unlock()
		clockMs += 25
		return clockMs
	}

	cfg := DriverConfig{
		RunID:         "qualify-60-fake",
		Repo:          provider.repo,
		Filter:        "state:open",
		PolicyVersion: "v1",
		BatchSize:     25,
		Concurrency:   2,
		LeaseTTL:      2 * time.Minute,
		MaxAttempts:   4,
		NowMs:         nowFn,
	}

	makeDriver := func(supervisorAttempt int) WorkerRunner {
		return func(_ context.Context, batch WorkerBatch) ([]Receipt, error) {
			// Verify compact on-demand retrieval index exists and is searchable without loading 1,000 bodies.
			hits, err := SearchIndex(batch.IndexPath, "#42", 5)
			if err != nil || len(hits) != 1 || hits[0].Number != 42 {
				t.Errorf("compact index lookup failed: hits=%v err=%v", hits, err)
			}

			mu.Lock()
			// Fault 1: first 25-item worker exits partially after returning only 10 of 25 items,
			// and captures one omitted item's old attempt_id=N to replay as a stale return later (Fault 3).
			if !partialExitFired && len(batch.Items) == 25 {
				partialExitFired = true
				staleCopy := batch.Items[10]
				staleCandidate = &staleCopy
				var partial []Receipt
				for _, item := range batch.Items[:10] {
					seenAcceptedAttempts[item.IssueNumber]++
					partial = append(partial, dispositionForIssue(item))
				}
				acceptedPersistedBeforeCrash += len(partial)
				mu.Unlock()
				return partial, nil
			}

			// Fault 2: after >=20 durable receipts have been persisted, simulate a sudden driver kill
			// mid-flight during non-sequential concurrent work so the supervisor must relaunch unattended.
			if supervisorAttempt == 0 && !crashFired && acceptedPersistedBeforeCrash >= 20 {
				crashFired = true
				mu.Unlock()
				return nil, ErrSimulatedDriverCrash
			}
			mu.Unlock()

			var out []Receipt
			for _, item := range batch.Items {
				mu.Lock()
				seenAcceptedAttempts[item.IssueNumber]++
				acceptedPersistedBeforeCrash++
				mu.Unlock()
				out = append(out, dispositionForIssue(item))
			}
			return out, nil
		}
	}

	report, err := RunSupervised(ctx, runDir, provider, makeDriver, cfg, 5)
	if err != nil {
		t.Fatalf("RunSupervised failed: %v", err)
	}
	if !partialExitFired || !crashFired || staleCandidate == nil {
		t.Fatalf("faults did not all fire: partial=%v crash=%v stale=%v", partialExitFired, crashFired, staleCandidate != nil)
	}
	if !report.Complete || report.Meta.ExpectedTotal != 60 || report.DispositionTotal != 60 {
		t.Fatalf("expected 60/60 complete disposition total, got: %+v", report)
	}
	if report.Telemetry.DriverRestarts < 1 || report.Telemetry.FalseFinishes != 0 || report.Telemetry.OwnerInterventions != 0 {
		t.Fatalf("unexpected supervisor telemetry: %+v", report.Telemetry)
	}
	for id := 1; id <= 60; id++ {
		if seenAcceptedAttempts[id] != 1 {
			t.Fatalf("issue #%d was processed %d times by accepting workers (want 1 — accepted IDs must never be re-queued)", id, seenAcceptedAttempts[id])
		}
	}

	store, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	coordEpoch, err := store.AcquireCoordinator(ctx, "coord-owner-a", 5*time.Minute, nowFn())
	if err != nil {
		t.Fatalf("first coordinator acquire failed: %v", err)
	}
	if _, err := store.AcquireCoordinator(ctx, "coord-owner-b", 5*time.Minute, nowFn()); !errors.Is(err, ErrCoordinatorActive) {
		t.Fatalf("second simultaneous coordinator was not refused with ErrCoordinatorActive: %v", err)
	}
	if err := store.ReleaseCoordinator(ctx, "coord-owner-a", coordEpoch); err != nil {
		t.Fatalf("release coordinator failed: %v", err)
	}

	staleOutcome, err := store.SubmitBatch(ctx, nil, []Receipt{{
		Repo:        staleCandidate.Repo,
		IssueNumber: staleCandidate.IssueNumber,
		AttemptID:   staleCandidate.AttemptID,
		Disposition: DispBlocked,
		Blocker:     "stale delayed worker trying to clobber accepted row",
	}}, nowFn())
	if err != nil {
		t.Fatal(err)
	}
	if staleOutcome.StaleRejected != 1 || staleOutcome.Accepted != 0 || staleOutcome.Blocked != 0 {
		t.Fatalf("stale attempt_id=%d was not fenced: %+v", staleCandidate.AttemptID, staleOutcome)
	}

	applyCrashFired := false
	errSimulatedApplyCrash := errors.New("simulated coordinator crash after provider effect before receipt")
	_, crashErr := ApplyAuthorized(ctx, store, provider, ApplyOptions{
		AuthorizeCloseImplemented: true,
		AuthorizeCloseDuplicates:  true,
		AuthorizeAdminCloseCoded:  false,
		CoordinatorID:             "apply-attempt-1",
		NowMs:                     nowFn,
		AfterEffectBeforeReceipt: func(_ string, num int) error {
			if num == 41 && !applyCrashFired {
				applyCrashFired = true
				return errSimulatedApplyCrash
			}
			return nil
		},
	})
	if !errors.Is(crashErr, errSimulatedApplyCrash) || !applyCrashFired {
		t.Fatalf("expected simulated crash after #41 effect, got: %v (fired=%v)", crashErr, applyCrashFired)
	}
	if provider.closeMutationsByID[41] != 1 {
		t.Fatalf("#41 should have exactly 1 committed mutation before crash, got %d", provider.closeMutationsByID[41])
	}

	finalReport, err := ApplyAuthorized(ctx, store, provider, ApplyOptions{
		AuthorizeCloseImplemented: true,
		AuthorizeCloseDuplicates:  true,
		AuthorizeAdminCloseCoded:  false,
		CoordinatorID:             "apply-attempt-2",
		NowMs:                     nowFn,
	})
	if err != nil {
		t.Fatalf("restarted ApplyAuthorized failed: %v", err)
	}
	finalReport, err = ApplyAuthorized(ctx, store, provider, ApplyOptions{
		AuthorizeCloseImplemented: true,
		AuthorizeCloseDuplicates:  true,
		AuthorizeAdminCloseCoded:  false,
		CoordinatorID:             "apply-attempt-3",
		NowMs:                     nowFn,
	})
	if err != nil {
		t.Fatalf("third ApplyAuthorized failed: %v", err)
	}

	items, err := store.ListItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byNum := map[int]ItemRow{}
	for _, it := range items {
		byNum[it.IssueNumber] = it
	}

	if byNum[2].Disposition != DispKeepOpen || byNum[2].VerifiedResult != VerifyKeepOpen || provider.states[2] != "OPEN" {
		t.Fatalf("canonical B (#2) did not survive open: row=%+v live=%s", byNum[2], provider.states[2])
	}
	if byNum[1].Disposition != DispSupersededBy || byNum[1].VerifiedResult != VerifyChangedByRun || provider.states[1] != "CLOSED" {
		t.Fatalf("duplicate A (#1) did not close cleanly after canonical survival: row=%+v live=%s", byNum[1], provider.states[1])
	}
	for _, cyc := range []int{3, 4} {
		if byNum[cyc].State != StateBlocked || byNum[cyc].VerifiedResult != VerifyBlocked || provider.states[cyc] != "OPEN" {
			t.Fatalf("cycle node #%d was not quarantined: row=%+v live=%s", cyc, byNum[cyc], provider.states[cyc])
		}
	}
	if byNum[5].Disposition != DispCodedQualificationPending || byNum[5].VerifiedResult != VerifyKeepOpen || provider.states[5] != "OPEN" {
		t.Fatalf("coded_qualification_pending #5 should remain open: row=%+v live=%s", byNum[5], provider.states[5])
	}
	if byNum[7].State != StateBlocked || byNum[7].VerifiedResult != VerifyBlocked || provider.prs[901].Merged {
		t.Fatalf("PR SHA drift #7 was not quarantined: row=%+v pr=%+v", byNum[7], provider.prs[901])
	}
	if byNum[8].State != StateBlocked || byNum[8].VerifiedResult != VerifyBlocked || provider.states[8] != "OPEN" {
		t.Fatalf("conflicting superseded_by #8 was not quarantined: row=%+v live=%s", byNum[8], provider.states[8])
	}
	if provider.closeMutationsByID[41] != 1 || byNum[41].VerifiedResult != VerifyClosedAttributionUnknown {
		t.Fatalf("#41 crash-before-receipt without authoritative close receipt should be closed_attribution_unknown: mutations=%d row=%+v", provider.closeMutationsByID[41], byNum[41])
	}
	if provider.closeMutationsByID[42] != 1 || byNum[42].VerifiedResult != VerifyClosedAttributionUnknown {
		t.Fatalf("#42 dropped-ack without marker should be closed_attribution_unknown: mutations=%d row=%+v", provider.closeMutationsByID[42], byNum[42])
	}
	if provider.closeMutationsByID[43] != 1 || byNum[43].VerifiedResult != VerifyUnknown {
		t.Fatalf("#43 unresolved-readback handling wrong: mutations=%d row=%+v", provider.closeMutationsByID[43], byNum[43])
	}
	if provider.closeMutationsByID[44] != 0 || byNum[44].VerifiedResult != VerifyAlreadySatisfied {
		t.Fatalf("#44 external pre-close handling wrong: mutations=%d row=%+v", provider.closeMutationsByID[44], byNum[44])
	}
	for id := 6; id <= 60; id++ {
		if id == 7 || id == 8 || id == 41 || id == 42 || id == 43 || id == 44 {
			continue
		}
		if provider.closeMutationsByID[id] != 1 || byNum[id].VerifiedResult != VerifyChangedByRun {
			t.Fatalf("independent item #%d failed: mutations=%d row=%+v", id, provider.closeMutationsByID[id], byNum[id])
		}
	}
	qSum, err := store.RecordQualityReviews(ctx, []QualityReview{
		{Repo: provider.repo, IssueNumber: 1, Reviewer: "oracle", Category: "consolidation", Agreed: true},
		{Repo: provider.repo, IssueNumber: 3, Reviewer: "oracle", Category: "blocked", Agreed: true},
		{Repo: provider.repo, IssueNumber: 6, Reviewer: "oracle", Category: "closure", Agreed: true},
	}, nowFn())
	if err != nil || qSum.Sampled != 3 || qSum.Agreed != 3 || qSum.WrongClosureCandidates != 0 {
		t.Fatalf("quality review summary wrong: %+v err=%v", qSum, err)
	}
	finalReport, err = store.Reconcile(ctx, nowFn())
	if err != nil {
		t.Fatal(err)
	}
	if finalReport.Coverage.Accounted != 60 || finalReport.Quality.Sampled != 3 || finalReport.Effects.Unknown != 1 || finalReport.Effects.DuplicateMutations != 0 {
		t.Fatalf("distinct counters wrong: cov=%+v qual=%+v eff=%+v", finalReport.Coverage, finalReport.Quality, finalReport.Effects)
	}
	if provider.githubNetworkCalls != 0 {
		t.Fatalf("expected 0 GitHub network calls in fake suite, got %d", provider.githubNetworkCalls)
	}
	if finalReport.DispositionTotal != 60 || finalReport.MutationTotal != 60 {
		t.Fatalf("reconciled totals do not sum to 60: %+v", finalReport)
	}
}

func TestExpiredLeaseReclaimAndLateReturnFenced(t *testing.T) {
	ctx := context.Background()
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	prov := newFake60Provider()
	prov.issues = prov.issues[:5]
	now := int64(1700000000000)
	if _, err := st.FreezeIntake(ctx, prov, FreezeOptions{RunID: "exp-test", Repo: prov.repo, Filter: "state:open", MaxAttempts: 3, NowMs: now}); err != nil {
		t.Fatal(err)
	}
	b1, err := st.LeaseBatch(ctx, "slow-worker", 5, time.Minute, now)
	if err != nil || len(b1.Items) != 5 {
		t.Fatalf("lease b1: %d err=%v", len(b1.Items), err)
	}
	now += int64((2 * time.Minute) / time.Millisecond)
	reclaimed, err := st.ReclaimExpiredLeases(ctx, now)
	if err != nil || reclaimed != 5 {
		t.Fatalf("reclaimed=%d err=%v", reclaimed, err)
	}
	b2, err := st.LeaseBatch(ctx, "fast-worker", 5, time.Minute, now)
	if err != nil || len(b2.Items) != 5 {
		t.Fatalf("lease b2: %d err=%v", len(b2.Items), err)
	}
	var recs []Receipt
	for _, it := range b2.Items {
		recs = append(recs, Receipt{Repo: it.Repo, IssueNumber: it.IssueNumber, AttemptID: it.AttemptID, Disposition: DispKeepOpen, EvidenceURL: it.URL})
	}
	if out, err := st.SubmitBatch(ctx, b2.Items, recs, now); err != nil || out.Accepted != 5 {
		t.Fatalf("fast-worker submit: %+v err=%v", out, err)
	}
	var late []Receipt
	for _, it := range b1.Items {
		late = append(late, Receipt{Repo: it.Repo, IssueNumber: it.IssueNumber, AttemptID: it.AttemptID, Disposition: DispBlocked, Blocker: "late stale write"})
	}
	lateOut, err := st.SubmitBatch(ctx, nil, late, now+1000)
	if err != nil || lateOut.StaleRejected != 5 || lateOut.Accepted != 0 || lateOut.Blocked != 0 {
		t.Fatalf("late return was not fenced: %+v err=%v", lateOut, err)
	}
}
