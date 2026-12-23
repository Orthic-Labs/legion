package triage

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestHelperTriageCoordinatorProcess is invoked as a separate OS process by
// TestRealProcessSuperviseKillAndRestart so RunProcessSupervisor launches, monitors,
// and relaunches a real child OS process across forced termination.
func TestHelperTriageCoordinatorProcess(t *testing.T) {
	if os.Getenv("LEGION_TRIAGE_HELPER_PROCESS") != "1" {
		return
	}
	var cliArgs []string
	for i, arg := range os.Args {
		if arg == "--" {
			cliArgs = os.Args[i+1:]
			break
		}
	}
	if len(cliArgs) == 0 {
		os.Exit(2)
	}
	os.Exit(RunCLI(cliArgs, os.Stdout, os.Stderr))
}

func TestRealProcessSuperviseKillAndRestart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	runDir := t.TempDir()
	fakePath := filepath.Join(runDir, "fake-provider.json")
	const repo = "Orthic-Labs/fake-proc"
	const runID = "proc-restart-60"
	state := FileFakeState{Repo: repo, States: map[int]string{}}
	for i := 1; i <= 60; i++ {
		state.Issues = append(state.Issues, IssueSummary{
			Repo:   repo,
			Number: i,
			Title:  fmt.Sprintf("Process restart synthetic issue #%d", i),
			State:  "OPEN",
			URL:    fmt.Sprintf("https://example.invalid/%s/issues/%d", repo, i),
		})
		state.States[i] = "OPEN"
	}
	if err := WriteFileFakeState(fakePath, state); err != nil {
		t.Fatal(err)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEGION_TRIAGE_HELPER_PROCESS", "1")

	type supRes struct {
		rep ReconcileReport
		err error
	}
	doneCh := make(chan supRes, 1)
	go func() {
		rep, err := RunProcessSupervisor(ctx, ProcessSupervisorConfig{
			RunDir:       runDir,
			Repo:         repo,
			RunID:        runID,
			BinaryPath:   exe,
			BinaryArgs:   []string{"-test.run=^TestHelperTriageCoordinatorProcess$", "--"},
			FakeProvider: fakePath,
			BatchSize:    5,
			Concurrency:  2,
			LeaseTTL:     10 * time.Second,
			CoordTTL:     10 * time.Second,
			StepDelay:    80 * time.Millisecond,
			MaxRestarts:  4,
		})
		doneCh <- supRes{rep: rep, err: err}
	}()

	// Wait until >= 20 accepted receipts are durably persisted in manifest.db, then kill the real child PID with no cleanup.
	var killedPID int
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		pidBytes, perr := os.ReadFile(filepath.Join(runDir, "coordinator.pid"))
		if perr == nil {
			pid, _ := strconv.Atoi(strings.TrimSpace(string(pidBytes)))
			if pid > 0 && pid != os.Getpid() {
				if st, oerr := OpenStore(runDir); oerr == nil {
					rep, rerr := st.Reconcile(ctx, 0)
					st.Close()
					if rerr == nil && rep.AcceptedCount >= 20 && rep.AcceptedCount < 55 {
						if child, err := os.FindProcess(pid); err == nil {
							killErr := child.Kill()
							_ = child.Release()
							if killErr == nil {
								killedPID = pid
								break
							}
						}
					}
				}
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if killedPID == 0 {
		t.Fatalf("did not kill child coordinator process after >=20 accepted receipts")
	}

	res := <-doneCh
	if res.err != nil {
		t.Fatalf("RunProcessSupervisor failed after forced termination: %v", res.err)
	}
	if !res.rep.Complete || res.rep.Meta.RunID != runID || res.rep.Coverage.ExpectedTotal != 60 || res.rep.Coverage.Accounted != 60 || res.rep.AcceptedCount != 60 {
		t.Fatalf("unexpected supervisor completion report: %+v", res.rep)
	}
	if res.rep.Telemetry.DriverRestarts < 1 {
		t.Fatalf("expected driverRestarts >= 1 after real process death, got %d", res.rep.Telemetry.DriverRestarts)
	}

	// Verify supervisor.jsonl recorded at least two distinct child OS PIDs (killed PID != relaunched PID).
	f, err := os.Open(filepath.Join(runDir, "supervisor.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	spawnPIDs := map[int]bool{}
	sawKilledExit := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var ev SupervisorEvent
		if json.Unmarshal(sc.Bytes(), &ev) == nil {
			if ev.Event == "spawn" && ev.ChildPID > 0 {
				spawnPIDs[ev.ChildPID] = true
			}
			if ev.Event == "exit" && ev.ChildPID == killedPID && ev.ExitError != "" {
				sawKilledExit = true
			}
		}
	}
	if len(spawnPIDs) < 2 || !sawKilledExit {
		t.Fatalf("expected >=2 distinct child PIDs and a failed exit in supervisor.jsonl, spawnPIDs=%v sawKilledExit=%v", spawnPIDs, sawKilledExit)
	}

	// Verify exactly one accepted receipt row per issue ID 1..60 in manifest.db.
	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	items, err := st.ListItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 60 {
		t.Fatalf("expected 60 rows, got %d", len(items))
	}
	for _, it := range items {
		if it.State != StateAccepted || it.Disposition != DispKeepOpen {
			t.Fatalf("unexpected row after restart: %+v", it)
		}
	}
}

func TestOverlappingCoordinatorsAcrossLeaseExpiry(t *testing.T) {
	ctx := context.Background()
	runDir := t.TempDir()
	fp := newFake60Provider()
	fp.issues = []IssueSummary{
		{Repo: fp.repo, Number: 10, Title: "Overlap issue 10", State: "OPEN"},
		{Repo: fp.repo, Number: 11, Title: "Overlap issue 11", State: "OPEN"},
		{Repo: fp.repo, Number: 12, Title: "Overlap issue 12", State: "OPEN"},
	}
	fp.states = map[int]string{10: "OPEN", 11: "OPEN", 12: "OPEN"}

	var clock atomic.Int64
	clock.Store(1700000000000)
	nowFn := func() int64 { return clock.Load() }

	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.FreezeIntake(ctx, fp, FreezeOptions{RunID: "overlap-test", Repo: fp.repo, NowMs: nowFn()}); err != nil {
		t.Fatal(err)
	}
	b, err := st.LeaseBatch(ctx, "w1", 10, time.Minute, nowFn())
	if err != nil {
		t.Fatal(err)
	}
	var recs []Receipt
	for _, it := range b.Items {
		recs = append(recs, Receipt{
			Repo:               it.Repo,
			IssueNumber:        it.IssueNumber,
			AttemptID:          it.AttemptID,
			IssueContentDigest: it.IssueContentDigest,
			Disposition:        DispImplemented,
			EvidenceURL:        "https://example.invalid/pr/1",
		})
	}
	if _, err := st.SubmitBatch(ctx, b.Items, recs, nowFn()); err != nil {
		t.Fatal(err)
	}

	// Owner A acquires a 100ms lease and admits intent on #10; before Owner A emits CloseIssue,
	// time advances past Owner A's lease expiry and Owner B takes over!
	var ownerBReport ReconcileReport
	var ownerBErr error
	_, ownerAErr := ApplyAuthorized(ctx, st, fp, ApplyOptions{
		AuthorizeCloseImplemented: true,
		CoordinatorID:             "owner-A",
		CoordinatorTTL:            100 * time.Millisecond,
		NowMs:                     nowFn,
		AfterIntentBeforeEffect: func(_ string, num int) error {
			if num == 10 {
				// Advance clock past Owner A's lease expiry while Owner A is still active.
				clock.Add(250)
				// Owner B starts concurrently across expiry: must NOT re-dispatch #10 (in_flight),
				// must close #11 and #12 cleanly.
				ownerBReport, ownerBErr = ApplyAuthorized(ctx, st, fp, ApplyOptions{
					AuthorizeCloseImplemented: true,
					CoordinatorID:             "owner-B",
					CoordinatorTTL:            5 * time.Minute,
					NowMs:                     nowFn,
				})
			}
			return nil
		},
	})
	if !errors.Is(ownerAErr, ErrCoordinatorLost) {
		t.Fatalf("expected Owner A to halt with ErrCoordinatorLost after expiry takeover, got %v", ownerAErr)
	}
	if ownerBErr != nil {
		t.Fatalf("Owner B failed: %v", ownerBErr)
	}
	// Owner A was fenced BEFORE emitting CloseIssue on #10, and Owner B refused to dispatch #10's ambiguous in_flight intent.
	if fp.closeMutationsByID[10] != 0 || fp.closeMutationsByID[11] != 1 || fp.closeMutationsByID[12] != 1 {
		t.Fatalf("unexpected mutations across overlapping owners: %+v", fp.closeMutationsByID)
	}
	if ownerBReport.Effects.Unknown != 1 || ownerBReport.Effects.VerifiedChangedByRun != 2 || ownerBReport.Effects.DuplicateMutations != 0 {
		t.Fatalf("unexpected Owner B reconciliation: %+v", ownerBReport.Effects)
	}
}

func TestAttributionSeparationAndAtomicReconciliation(t *testing.T) {
	ctx := context.Background()
	runDir := t.TempDir()
	fp := newFake60Provider()
	fp.issues = []IssueSummary{
		{Repo: fp.repo, Number: 20, Title: "Pre-existing closed", State: "OPEN"},
		{Repo: fp.repo, Number: 21, Title: "Clean ours (close-only default)", State: "OPEN"},
		{Repo: fp.repo, Number: 22, Title: "External close after intent", State: "OPEN"},
		{Repo: fp.repo, Number: 23, Title: "Comment succeeded, close failed, externally closed", State: "OPEN"},
		{Repo: fp.repo, Number: 24, Title: "Lost close ack without close receipt", State: "OPEN"},
		{Repo: fp.repo, Number: 25, Title: "Crash before outcome commit without close receipt", State: "OPEN"},
		{Repo: fp.repo, Number: 26, Title: "Ambiguous ack WITH authoritative close receipt ID", State: "OPEN"},
	}
	fp.states = map[int]string{
		20: "CLOSED", // pre-existing closed before any intent
		21: "OPEN",
		22: "OPEN",
		23: "OPEN",
		24: "OPEN",
		25: "OPEN",
		26: "OPEN",
	}
	fp.dropCloseAck = map[int]bool{24: true}

	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.FreezeIntake(ctx, fp, FreezeOptions{RunID: "attr-test", Repo: fp.repo}); err != nil {
		t.Fatal(err)
	}
	b, err := st.LeaseBatch(ctx, "w1", 10, time.Minute, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var recs []Receipt
	for _, it := range b.Items {
		recs = append(recs, Receipt{
			Repo:               it.Repo,
			IssueNumber:        it.IssueNumber,
			AttemptID:          it.AttemptID,
			IssueContentDigest: it.IssueContentDigest,
			Disposition:        DispImplemented,
			EvidenceURL:        "https://example.invalid/commit/abc",
		})
	}
	if _, err := st.SubmitBatch(ctx, b.Items, recs, 1100); err != nil {
		t.Fatal(err)
	}

	wrapped := &attrTestProvider{
		fakeProvider:   fp,
		closeReceiptID: map[int][]string{},
	}

	errCrashBeforeCommit := errors.New("simulated crash right before atomic outcome commit")
	crashed25 := false
	_, err = ApplyAuthorized(ctx, st, wrapped, ApplyOptions{
		AuthorizeCloseImplemented: true,
		AuthorizePostComments:     true, // exercises explicit comment + close separation on #23 while #21 proves close+comment
		CoordinatorID:             "attr-coord-1",
		AfterIntentBeforeEffect: func(_ string, num int) error {
			if num == 22 {
				// External actor closes #22 without our close right after intent is admitted.
				fp.mu.Lock()
				fp.states[22] = "CLOSED"
				fp.comments[22] = append(fp.comments[22], "Closed manually by human")
				fp.mu.Unlock()
			}
			return nil
		},
		BeforeOutcomeCommit: func(_ string, num int) error {
			if num == 25 && !crashed25 {
				crashed25 = true
				return errCrashBeforeCommit
			}
			return nil
		},
	})
	if !errors.Is(err, errCrashBeforeCommit) {
		t.Fatalf("expected crash before outcome commit on #25, got %v", err)
	}

	// Verify #25's intent is still in_flight and item is still pending (never half-committed!).
	in25, has25, _ := st.getApplyIntent(ctx, fp.repo, 25)
	if !has25 || in25.Status != "in_flight" {
		t.Fatalf("#25 intent should still be in_flight before atomic commit, got has=%v %+v", has25, in25)
	}

	// Restart coordinator: #25 has no persisted close receipt before crash -> closed_attribution_unknown (0 retries!).
	// #26 runs fresh and returns ambiguous error WITH matching authoritative CloseReceiptID -> verified_changed_by_run.
	rep, err := ApplyAuthorized(ctx, st, wrapped, ApplyOptions{
		AuthorizeCloseImplemented: true,
		AuthorizePostComments:     true,
		CoordinatorID:             "attr-coord-2",
	})
	if err != nil {
		t.Fatalf("restarted ApplyAuthorized failed: %v", err)
	}
	items, _ := st.ListItems(ctx)
	byNum := map[int]ItemRow{}
	for _, it := range items {
		byNum[it.IssueNumber] = it
	}
	if byNum[20].VerifiedResult != VerifyAlreadySatisfied || fp.closeMutationsByID[20] != 0 {
		t.Fatalf("#20 pre-existing closed mismatch: row=%+v mut=%d", byNum[20], fp.closeMutationsByID[20])
	}
	if byNum[21].VerifiedResult != VerifyChangedByRun || fp.closeMutationsByID[21] != 1 {
		t.Fatalf("#21 clean ours mismatch: row=%+v mut=%d", byNum[21], fp.closeMutationsByID[21])
	}
	if byNum[22].VerifiedResult != VerifyClosedAttributionUnknown {
		t.Fatalf("#22 external close after intent should be closed_attribution_unknown: %+v", byNum[22])
	}
	// CRITICAL REGRESSION (#23): comment with our marker WAS posted, close failed, independent actor closed #23.
	// Must NOT earn VerifyChangedByRun!
	if byNum[23].VerifiedResult != VerifyClosedAttributionUnknown || fp.closeMutationsByID[23] != 0 {
		t.Fatalf("#23 comment-succeeded/close-failed/externally-closed must NOT earn run credit: row=%+v closeMut=%d", byNum[23], fp.closeMutationsByID[23])
	}
	in23, has23, _ := st.getApplyIntent(ctx, fp.repo, 23)
	if !has23 || in23.CommentStatus != CommentOutcomePosted || in23.CloseConfirmed {
		t.Fatalf("#23 intent should record comment_status=posted and close_confirmed=false: %+v", in23)
	}
	if byNum[24].VerifiedResult != VerifyClosedAttributionUnknown || fp.closeMutationsByID[24] != 1 {
		t.Fatalf("#24 lost ack without close receipt should be closed_attribution_unknown: row=%+v mut=%d", byNum[24], fp.closeMutationsByID[24])
	}
	if byNum[25].VerifiedResult != VerifyClosedAttributionUnknown || fp.closeMutationsByID[25] != 1 {
		t.Fatalf("#25 crash before outcome commit without persisted close receipt should be closed_attribution_unknown with 0 retries: row=%+v mut=%d", byNum[25], fp.closeMutationsByID[25])
	}
	if byNum[26].VerifiedResult != VerifyChangedByRun || fp.closeMutationsByID[26] != 1 {
		t.Fatalf("#26 ambiguous ack WITH matching authoritative CloseReceiptID should be verified_changed_by_run: row=%+v mut=%d", byNum[26], fp.closeMutationsByID[26])
	}
	if rep.Effects.AlreadySatisfied != 1 || rep.Effects.VerifiedChangedByRun != 2 || rep.Effects.ClosedAttributionUnknown != 4 || rep.Effects.Unknown != 0 {
		t.Fatalf("unexpected separate attribution counters: %+v", rep.Effects)
	}
}

func TestProviderContractCommentSuccessFailedCloseIndependentClose(t *testing.T) {
	ctx := context.Background()
	runDir := t.TempDir()
	fp := newFake60Provider()
	fp.issues = []IssueSummary{
		{Repo: fp.repo, Number: 101, Title: "Comment succeeds, close fails, someone else closes inline", State: "OPEN"},
		{Repo: fp.repo, Number: 102, Title: "Comment succeeds, crash before close finishes, someone else closes before restart", State: "OPEN"},
		{Repo: fp.repo, Number: 103, Title: "Default close-only mode emits zero comments", State: "OPEN"},
	}
	fp.states = map[int]string{101: "OPEN", 102: "OPEN", 103: "OPEN"}

	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.FreezeIntake(ctx, fp, FreezeOptions{RunID: "gh-comment-close-regression", Repo: fp.repo}); err != nil {
		t.Fatal(err)
	}
	b, err := st.LeaseBatch(ctx, "w1", 10, time.Minute, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var recs []Receipt
	for _, it := range b.Items {
		recs = append(recs, Receipt{
			Repo:               it.Repo,
			IssueNumber:        it.IssueNumber,
			AttemptID:          it.AttemptID,
			IssueContentDigest: it.IssueContentDigest,
			Disposition:        DispImplemented,
			EvidenceURL:        "https://example.invalid/commit/123",
		})
	}
	if _, err := st.SubmitBatch(ctx, b.Items, recs, 1100); err != nil {
		t.Fatal(err)
	}

	prov := &attrTestProvider{fakeProvider: fp, closeReceiptID: map[int][]string{}}

	// Pass 1: AuthorizePostComments=true for #101 and #102; crash on #102 right after comment posted before close took effect.
	errCrash102 := errors.New("crash after comment before close")
	crashed := false
	_, err = ApplyAuthorized(ctx, st, prov, ApplyOptions{
		AuthorizeCloseImplemented: true,
		AuthorizePostComments:     true,
		CoordinatorID:             "reg-coord-1",
		AfterEffectBeforeReceipt: func(_ string, num int) error {
			if num == 102 && !crashed {
				crashed = true
				// Another actor independently closes #102 while Legion's marker comment is already on #102!
				fp.mu.Lock()
				fp.states[102] = "CLOSED"
				fp.mu.Unlock()
				return errCrash102
			}
			return nil
		},
	})
	if !errors.Is(err, errCrash102) {
		t.Fatalf("expected simulated crash on #102, got %v", err)
	}

	// Pass 2 (restart, default AuthorizePostComments=false):
	// - #101 was already reconciled as closed_attribution_unknown (0 retries)
	// - #102 reconciles from in_flight as closed_attribution_unknown despite having our marker comment (0 retries!)
	// - #103 closes cleanly in default close-only mode with ZERO comments posted!
	rep, err := ApplyAuthorized(ctx, st, prov, ApplyOptions{
		AuthorizeCloseImplemented: true,
		AuthorizePostComments:     false,
		CoordinatorID:             "reg-coord-2",
	})
	if err != nil {
		t.Fatalf("restart ApplyAuthorized: %v", err)
	}
	// Pass 3: verify no retries occur on a subsequent invocation.
	rep, err = ApplyAuthorized(ctx, st, prov, ApplyOptions{
		AuthorizeCloseImplemented: true,
		CoordinatorID:             "reg-coord-3",
	})
	if err != nil {
		t.Fatalf("idempotent ApplyAuthorized: %v", err)
	}

	items, _ := st.ListItems(ctx)
	byNum := map[int]ItemRow{}
	for _, it := range items {
		byNum[it.IssueNumber] = it
	}
	if byNum[101].VerifiedResult != VerifyClosedAttributionUnknown {
		t.Fatalf("#101 must be closed_attribution_unknown, got %+v", byNum[101])
	}
	if len(fp.comments[101]) != 1 {
		t.Fatalf("#101 should have exactly 1 posted comment and 0 retries, got %d", len(fp.comments[101]))
	}
	if byNum[102].VerifiedResult != VerifyClosedAttributionUnknown {
		t.Fatalf("#102 must be closed_attribution_unknown on restart despite comment marker, got %+v", byNum[102])
	}
	if byNum[103].VerifiedResult != VerifyChangedByRun || len(fp.comments[103]) != 0 {
		t.Fatalf("#103 default close-only must close with 0 comments, got row=%+v comments=%v", byNum[103], fp.comments[103])
	}
	if rep.Effects.VerifiedChangedByRun != 1 || rep.Effects.ClosedAttributionUnknown != 2 || rep.Effects.DuplicateMutations != 0 {
		t.Fatalf("unexpected effects summary: %+v", rep.Effects)
	}

	// Also verify external-effect cap counts comments when AuthorizePostComments=true:
	// 1 close + 1 comment = 2 external effects > MaxMutations=1 -> must refuse before admitting intent!
	capDir := t.TempDir()
	capSt, err := OpenStore(capDir)
	if err != nil {
		t.Fatal(err)
	}
	defer capSt.Close()
	fpCap := newFake60Provider()
	fpCap.issues = []IssueSummary{{Repo: fpCap.repo, Number: 201, Title: "Cap test", State: "OPEN"}}
	fpCap.states = map[int]string{201: "OPEN"}
	_, _ = capSt.FreezeIntake(ctx, fpCap, FreezeOptions{RunID: "cap-effects", Repo: fpCap.repo})
	cb, _ := capSt.LeaseBatch(ctx, "w1", 5, time.Minute, 1000)
	_, _ = capSt.SubmitBatch(ctx, cb.Items, []Receipt{{
		Repo: fpCap.repo, IssueNumber: 201, AttemptID: cb.Items[0].AttemptID, IssueContentDigest: cb.Items[0].IssueContentDigest,
		Disposition: DispImplemented, EvidenceURL: "https://example.invalid/1",
	}}, 1100)
	if _, capErr := ApplyAuthorized(ctx, capSt, fpCap, ApplyOptions{
		AuthorizeCloseImplemented: true,
		AuthorizePostComments:     true,
		MaxMutations:              1,
	}); capErr == nil || fpCap.totalMutations != 0 {
		t.Fatalf("expected MaxMutations=1 to refuse close+comment (2 external effects) with 0 mutations, err=%v mut=%d", capErr, fpCap.totalMutations)
	}
}

type attrTestProvider struct {
	*fakeProvider
	closeReceiptID map[int][]string
}

func (a *attrTestProvider) GetIssueState(ctx context.Context, repo string, number int) (LiveIssueState, error) {
	st, err := a.fakeProvider.GetIssueState(ctx, repo, number)
	if err != nil {
		return st, err
	}
	a.mu.Lock()
	if extra, ok := a.closeReceiptID[number]; ok {
		st.CloseReceiptIDs = append([]string(nil), extra...)
	}
	a.mu.Unlock()
	return st, nil
}

func (a *attrTestProvider) CloseIssue(ctx context.Context, repo string, number int, reason, comment string) (CloseResult, error) {
	if number == 22 {
		// External actor already closed #22; close RPC fails.
		return CloseResult{CloseConfirmed: false, CommentOutcome: CommentOutcomeNone}, errors.New("422 issue already closed by another actor")
	}
	if number == 23 || number == 101 {
		// Models gh issue close --comment failure mode:
		// 1) Comment creation succeeds (marker comment is posted to the issue),
		// 2) Close mutation fails,
		// 3) Someone else independently closes the issue before readback!
		a.mu.Lock()
		if comment != "" {
			a.comments[number] = append(a.comments[number], comment)
		}
		a.states[number] = "CLOSED" // closed independently by another actor, NOT by our failed close mutation
		a.mu.Unlock()
		return CloseResult{CloseConfirmed: false, CommentOutcome: CommentOutcomePosted}, errors.New("graphql closeIssue mutation failed after commentCreate succeeded")
	}
	if number == 102 {
		// Comment posted, close mutation failed while issue remained OPEN (then external actor closes during crash window).
		a.mu.Lock()
		if comment != "" {
			a.comments[number] = append(a.comments[number], comment)
		}
		a.mu.Unlock()
		return CloseResult{CloseConfirmed: false, CommentOutcome: CommentOutcomePosted}, errors.New("closeIssue timed out after commentCreate")
	}
	if number == 26 {
		// Server committed close and issued authoritative close event receipt ID, though transport returned ambiguous error.
		a.mu.Lock()
		a.states[26] = "CLOSED"
		a.closeReceiptID[26] = []string{"CE_authoritative_26"}
		a.closeMutationsByID[26]++
		a.totalMutations++
		a.mu.Unlock()
		return CloseResult{CloseConfirmed: false, CloseReceiptID: "CE_authoritative_26", CommentOutcome: CommentOutcomeNone}, errors.New("transport reset after close event receipt header")
	}
	return a.fakeProvider.CloseIssue(ctx, repo, number, reason, comment)
}

func TestInitialReadOpenOtherActorClosesPatchReturnsClosedZeroCreditZeroRetries(t *testing.T) {
	ctx := context.Background()
	const repo = "Orthic-Labs/gh-race"

	type mockEvent struct {
		ID          int64  `json:"id"`
		NodeID      string `json:"node_id"`
		Event       string `json:"event"`
		CommitID    string `json:"commit_id,omitempty"`
		StateReason string `json:"state_reason,omitempty"`
		Actor       struct {
			Login string `json:"login"`
		} `json:"actor"`
	}
	makeClosedEvent := func(nodeID, actor, reason string) mockEvent {
		var ev mockEvent
		ev.ID = 1
		ev.NodeID = nodeID
		ev.Event = "closed"
		ev.StateReason = reason
		ev.Actor.Login = actor
		return ev
	}

	// Simulate real GitHub REST API responses behind GitHubProvider with a dedicated writer ("legion-triage[bot]"):
	// - #301: Initial read OPEN -> another actor closes BEFORE CloseIssue's pre-PATCH /events read -> PATCH returns 200 OK CLOSED -> 0 run credit, 0 retries.
	// - #302: Initial read OPEN -> CloseIssue reads pre-PATCH /events [] -> another actor ("teammate") closes right before PATCH -> PATCH returns 200 OK CLOSED -> post-PATCH /events shows teammate's close event -> 0 run credit, 0 retries.
	// - #303: Initial read OPEN -> dedicated writer's PATCH transitions OPEN -> CLOSED and emits 1 new close event by "legion-triage[bot]" (no timestamp heuristics) -> verified_changed_by_run (1 credit, 0 retries).
	states := map[int]string{301: "OPEN", 302: "OPEN", 303: "OPEN"}
	closedBy := map[int]string{}
	eventsByIssue := map[int][]mockEvent{}
	patchCalls := map[int]int{}

	ghProv := &GitHubProvider{
		AllowMutations:  true,
		DedicatedWriter: true,
		FixedNumbers:    []int{301, 302, 303},
		runGHFn: func(_ context.Context, args ...string) ([]byte, error) {
			joined := strings.Join(args, " ")
			switch {
			case len(args) >= 2 && args[0] == "api" && args[1] == "graphql":
				return []byte(`{"data":{"repository":{
					"i0":{"number":301,"title":"Issue 301","body":"Body 301","state":"OPEN","url":"https://example.invalid/301"},
					"i1":{"number":302,"title":"Issue 302","body":"Body 302","state":"OPEN","url":"https://example.invalid/302"},
					"i2":{"number":303,"title":"Issue 303","body":"Body 303","state":"OPEN","url":"https://example.invalid/303"}
				}}}`), nil
			case joined == "api user":
				return []byte(`{"login":"legion-triage[bot]"}`), nil
			case len(args) >= 3 && args[0] == "issue" && args[1] == "view":
				num, _ := strconv.Atoi(args[2])
				return json.Marshal(map[string]any{
					"number":   num,
					"state":    states[num],
					"title":    fmt.Sprintf("Issue %d", num),
					"body":     fmt.Sprintf("Body %d", num),
					"comments": []any{},
				})
			case strings.Contains(joined, "/events?per_page=100"):
				var num int
				for _, n := range []int{301, 302, 303} {
					if strings.Contains(joined, fmt.Sprintf("/issues/%d/events", n)) {
						num = n
						break
					}
				}
				page := eventsByIssue[num]
				if page == nil {
					page = []mockEvent{}
				}
				return json.Marshal([][]mockEvent{page})
			case len(args) >= 4 && args[0] == "api" && args[1] == "--method" && args[2] == "PATCH":
				var num int
				for _, n := range []int{301, 302, 303} {
					if strings.HasSuffix(args[3], fmt.Sprintf("/issues/%d", n)) {
						num = n
						break
					}
				}
				patchCalls[num]++
				if num == 302 && states[302] == "OPEN" {
					// Another actor ("teammate") closed #302 milliseconds before Legion's PATCH arrived!
					// GitHub's idempotent PATCH returns 200 OK state="closed" without creating a second close event.
					states[302] = "CLOSED"
					closedBy[302] = "teammate"
					eventsByIssue[302] = append(eventsByIssue[302], makeClosedEvent("CE_teammate_302", "teammate", "completed"))
				} else if states[num] == "OPEN" {
					states[num] = "CLOSED"
					closedBy[num] = "legion-triage[bot]"
					eventsByIssue[num] = append(eventsByIssue[num], makeClosedEvent(fmt.Sprintf("CE_legion_%d", num), "legion-triage[bot]", "completed"))
				}
				return json.Marshal(map[string]any{
					"number":    num,
					"state":     "closed",
					"closed_by": map[string]any{"login": closedBy[num]},
				})
			default:
				return nil, fmt.Errorf("unexpected gh invocation: %s", joined)
			}
		},
	}

	runDir := t.TempDir()
	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.FreezeIntake(ctx, ghProv, FreezeOptions{RunID: "gh-patch-race", Repo: repo}); err != nil {
		t.Fatal(err)
	}
	b, err := st.LeaseBatch(ctx, "w1", 10, time.Minute, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var recs []Receipt
	for _, it := range b.Items {
		recs = append(recs, Receipt{
			Repo:               it.Repo,
			IssueNumber:        it.IssueNumber,
			AttemptID:          it.AttemptID,
			IssueContentDigest: it.IssueContentDigest,
			Disposition:        DispImplemented,
			EvidenceURL:        "https://example.invalid/commit/fix",
		})
	}
	if _, err := st.SubmitBatch(ctx, b.Items, recs, 1100); err != nil {
		t.Fatal(err)
	}

	rep, err := ApplyAuthorized(ctx, st, ghProv, ApplyOptions{
		AuthorizeCloseImplemented: true,
		CoordinatorID:             "race-coord-1",
		AfterIntentBeforeEffect: func(_ string, num int) error {
			if num == 301 {
				// Initial GetIssueState saw OPEN; another actor closes #301 before Legion's CloseIssue runs!
				// Legion's PATCH will still return 200 OK {"state":"closed"}.
				states[301] = "CLOSED"
				closedBy[301] = "other-actor"
				eventsByIssue[301] = append(eventsByIssue[301], makeClosedEvent("CE_other_301", "other-actor", "completed"))
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("ApplyAuthorized failed: %v", err)
	}

	// Second pass must issue ZERO retries on #301, #302, or #303.
	rep2, err := ApplyAuthorized(ctx, st, ghProv, ApplyOptions{
		AuthorizeCloseImplemented: true,
		CoordinatorID:             "race-coord-2",
	})
	if err != nil {
		t.Fatalf("second ApplyAuthorized failed: %v", err)
	}

	items, err := st.ListItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byNum := map[int]ItemRow{}
	for _, it := range items {
		byNum[it.IssueNumber] = it
	}

	if byNum[301].VerifiedResult != VerifyClosedAttributionUnknown || patchCalls[301] != 1 {
		t.Fatalf("#301 concurrent close before pre-PATCH snapshot must record closed_attribution_unknown with 1 PATCH and 0 retries: row=%+v patches=%d", byNum[301], patchCalls[301])
	}
	if byNum[302].VerifiedResult != VerifyClosedAttributionUnknown || patchCalls[302] != 1 {
		t.Fatalf("#302 concurrent close right before PATCH must record closed_attribution_unknown with 1 PATCH and 0 retries: row=%+v patches=%d", byNum[302], patchCalls[302])
	}
	if byNum[303].VerifiedResult != VerifyChangedByRun || patchCalls[303] != 1 {
		t.Fatalf("#303 dedicated-writer attributable close must record verified_changed_by_run with 1 PATCH: row=%+v patches=%d", byNum[303], patchCalls[303])
	}
	if rep.Effects.VerifiedChangedByRun != 1 || rep.Effects.ClosedAttributionUnknown != 2 || rep2.Effects.MutationsIssued != rep.Effects.MutationsIssued {
		t.Fatalf("unexpected effect attribution or retry count: rep1=%+v rep2=%+v", rep.Effects, rep2.Effects)
	}
}

func TestSameAccountConcurrentCloseUnderSharedIdentityZeroCreditZeroRetries(t *testing.T) {
	ctx := context.Background()
	const repo = "Orthic-Labs/gh-shared-identity"

	type mockEvent struct {
		ID          int64  `json:"id"`
		NodeID      string `json:"node_id"`
		Event       string `json:"event"`
		StateReason string `json:"state_reason,omitempty"`
		Actor       struct {
			Login string `json:"login"`
		} `json:"actor"`
	}
	makeClosedEvent := func(nodeID, actor string) mockEvent {
		var ev mockEvent
		ev.ID = 1
		ev.NodeID = nodeID
		ev.Event = "closed"
		ev.StateReason = "completed"
		ev.Actor.Login = actor
		return ev
	}

	// Default GitHubProvider uses a shared identity (DedicatedWriter == false, login "bogusyogi"):
	// - #401: Initial read OPEN -> another agent or human closes #401 AS "bogusyogi" right before Legion's PATCH ->
	//   PATCH returns 200 OK {"state":"closed","closed_by":{"login":"bogusyogi"}} and /events has CE_other_session_401 by "bogusyogi" ->
	//   MUST record closed_attribution_unknown (0 run credit, 0 retries!).
	// - #402: Initial read OPEN -> Legion's PATCH closes #402 under shared identity "bogusyogi" ->
	//   without a dedicated writer or request-bound receipt, MUST ALSO record closed_attribution_unknown (0 run credit, 0 retries!).
	states := map[int]string{401: "OPEN", 402: "OPEN"}
	eventsByIssue := map[int][]mockEvent{}
	patchCalls := map[int]int{}

	ghProv := &GitHubProvider{
		AllowMutations: true, // DedicatedWriter defaults to false (shared identity!)
		FixedNumbers:   []int{401, 402},
		runGHFn: func(_ context.Context, args ...string) ([]byte, error) {
			joined := strings.Join(args, " ")
			switch {
			case len(args) >= 2 && args[0] == "api" && args[1] == "graphql":
				return []byte(`{"data":{"repository":{
					"i0":{"number":401,"title":"Shared identity issue 401","body":"Acceptance criteria 401","state":"OPEN","url":"https://example.invalid/401"},
					"i1":{"number":402,"title":"Shared identity issue 402","body":"Acceptance criteria 402","state":"OPEN","url":"https://example.invalid/402"}
				}}}`), nil
			case joined == "api user":
				return []byte(`{"login":"bogusyogi"}`), nil
			case len(args) >= 3 && args[0] == "issue" && args[1] == "view":
				num, _ := strconv.Atoi(args[2])
				return json.Marshal(map[string]any{
					"number":   num,
					"state":    states[num],
					"title":    fmt.Sprintf("Shared identity issue %d", num),
					"body":     fmt.Sprintf("Acceptance criteria %d", num),
					"comments": []any{},
				})
			case strings.Contains(joined, "/events?per_page=100"):
				var num int
				for _, n := range []int{401, 402} {
					if strings.Contains(joined, fmt.Sprintf("/issues/%d/events", n)) {
						num = n
						break
					}
				}
				page := eventsByIssue[num]
				if page == nil {
					page = []mockEvent{}
				}
				return json.Marshal([][]mockEvent{page})
			case len(args) >= 4 && args[0] == "api" && args[1] == "--method" && args[2] == "PATCH":
				var num int
				for _, n := range []int{401, 402} {
					if strings.HasSuffix(args[3], fmt.Sprintf("/issues/%d", n)) {
						num = n
						break
					}
				}
				patchCalls[num]++
				if num == 401 && states[401] == "OPEN" {
					// Another session authenticated as bogusyogi closed #401 right before Legion's PATCH!
					states[401] = "CLOSED"
					eventsByIssue[401] = append(eventsByIssue[401], makeClosedEvent("CE_other_bogusyogi_401", "bogusyogi"))
				} else if states[num] == "OPEN" {
					states[num] = "CLOSED"
					eventsByIssue[num] = append(eventsByIssue[num], makeClosedEvent(fmt.Sprintf("CE_shared_%d", num), "bogusyogi"))
				}
				return json.Marshal(map[string]any{
					"number":    num,
					"state":     "closed",
					"closed_by": map[string]any{"login": "bogusyogi"},
				})
			default:
				return nil, fmt.Errorf("unexpected gh invocation: %s", joined)
			}
		},
	}

	runDir := t.TempDir()
	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.FreezeIntake(ctx, ghProv, FreezeOptions{RunID: "gh-same-account-race", Repo: repo}); err != nil {
		t.Fatal(err)
	}
	b, err := st.LeaseBatch(ctx, "w1", 10, time.Minute, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var recs []Receipt
	for _, it := range b.Items {
		recs = append(recs, Receipt{
			Repo:               it.Repo,
			IssueNumber:        it.IssueNumber,
			AttemptID:          it.AttemptID,
			IssueContentDigest: it.IssueContentDigest,
			Disposition:        DispImplemented,
			EvidenceURL:        "https://example.invalid/commit/fix",
		})
	}
	if _, err := st.SubmitBatch(ctx, b.Items, recs, 1100); err != nil {
		t.Fatal(err)
	}

	rep, err := ApplyAuthorized(ctx, st, ghProv, ApplyOptions{
		AuthorizeCloseImplemented: true,
		CoordinatorID:             "shared-coord-1",
	})
	if err != nil {
		t.Fatalf("ApplyAuthorized failed: %v", err)
	}
	// Second pass must issue ZERO retries.
	rep2, err := ApplyAuthorized(ctx, st, ghProv, ApplyOptions{
		AuthorizeCloseImplemented: true,
		CoordinatorID:             "shared-coord-2",
	})
	if err != nil {
		t.Fatalf("second ApplyAuthorized failed: %v", err)
	}

	items, err := st.ListItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byNum := map[int]ItemRow{}
	for _, it := range items {
		byNum[it.IssueNumber] = it
	}
	for _, n := range []int{401, 402} {
		if byNum[n].VerifiedResult != VerifyClosedAttributionUnknown || patchCalls[n] != 1 {
			t.Fatalf("#%d under shared identity bogusyogi must record closed_attribution_unknown with 1 PATCH and 0 retries: row=%+v patches=%d", n, byNum[n], patchCalls[n])
		}
	}
	if rep.Effects.VerifiedChangedByRun != 0 || rep.Effects.ClosedAttributionUnknown != 2 || rep2.Effects.MutationsIssued != rep.Effects.MutationsIssued {
		t.Fatalf("expected 0 run credit and 0 retries under shared identity: rep1=%+v rep2=%+v", rep.Effects, rep2.Effects)
	}
}

func TestApprovedIssueModifiedImmediatelyBeforePatchAbortsWithZeroWrites(t *testing.T) {
	ctx := context.Background()
	const repo = "Orthic-Labs/gh-prepatch-digest"
	const origTitle = "Ember canary #501"
	const origBody = "- [x] Verified parity checklist row 792"

	curTitle := origTitle
	curBody := origBody
	curState := "OPEN"
	patchCalls := 0

	ghProv := &GitHubProvider{
		AllowMutations: true,
		FixedNumbers:   []int{501},
		runGHFn: func(_ context.Context, args ...string) ([]byte, error) {
			joined := strings.Join(args, " ")
			switch {
			case len(args) >= 2 && args[0] == "api" && args[1] == "graphql":
				return []byte(`{"data":{"repository":{"i0":{"number":501,"title":"Ember canary #501","body":"- [x] Verified parity checklist row 792","state":"OPEN","url":"https://example.invalid/501"}}}}`), nil
			case len(args) >= 3 && args[0] == "issue" && args[1] == "view":
				return json.Marshal(map[string]any{
					"number":   501,
					"state":    curState,
					"title":    curTitle,
					"body":     curBody,
					"comments": []any{},
				})
			case strings.Contains(joined, "/events?per_page=100"):
				return []byte(`[[]]`), nil
			case len(args) >= 4 && args[0] == "api" && args[1] == "--method" && args[2] == "PATCH":
				patchCalls++
				curState = "CLOSED"
				return []byte(`{"number":501,"state":"closed"}`), nil
			default:
				return nil, fmt.Errorf("unexpected gh invocation: %s", joined)
			}
		},
	}

	runDir := t.TempDir()
	st, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.FreezeIntake(ctx, ghProv, FreezeOptions{RunID: "prepatch-digest-run", Repo: repo}); err != nil {
		t.Fatal(err)
	}
	b, err := st.LeaseBatch(ctx, "w1", 5, time.Minute, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SubmitBatch(ctx, b.Items, []Receipt{{
		Repo:               repo,
		IssueNumber:        501,
		AttemptID:          b.Items[0].AttemptID,
		IssueContentDigest: b.Items[0].IssueContentDigest,
		Disposition:        DispImplemented,
		EvidenceURL:        "https://example.invalid/checklist#L792",
	}}, 1100); err != nil {
		t.Fatal(err)
	}

	targets := []ApprovedTarget{{
		Repo:               repo,
		IssueNumber:        501,
		Disposition:        DispImplemented,
		RequiredEffect:     EffectCloseCompleted,
		EvidenceURL:        "https://example.invalid/checklist#L792",
		IssueContentDigest: ComputeIssueContentDigest(origTitle, origBody),
	}}
	approved := ApprovedPlan{
		RunID:      "prepatch-digest-run",
		Repo:       repo,
		PlanDigest: ComputePlanDigest("prepatch-digest-run", repo, false, targets),
		Targets:    targets,
	}

	// Issue #501 stays OPEN, and someone appends a new requirement AFTER intent admission, immediately before PATCH!
	_, applyErr := ApplyAuthorized(ctx, st, ghProv, ApplyOptions{
		AuthorizeCloseImplemented: true,
		ApprovedPlan:              &approved,
		CoordinatorID:             "prepatch-coord-1",
		AfterIntentBeforeEffect: func(_ string, num int) error {
			if num == 501 {
				curBody = origBody + "\n- [ ] New acceptance requirement added right before PATCH"
			}
			return nil
		},
	})
	if applyErr == nil || !strings.Contains(applyErr.Error(), "fresh review required") {
		t.Fatalf("expected pre-PATCH content change refusal ('fresh review required'), got %v", applyErr)
	}
	if patchCalls != 0 || curState != "OPEN" {
		t.Fatalf("expected ZERO PATCH writes and issue still OPEN, got patchCalls=%d state=%s", patchCalls, curState)
	}
	_, hasIntent, ierr := st.getApplyIntent(ctx, repo, 501)
	if ierr != nil || hasIntent {
		t.Fatalf("expected unfired intent to be rolled back cleanly, hasIntent=%v err=%v", hasIntent, ierr)
	}
	rep, rerr := st.Reconcile(ctx, 2000)
	if rerr != nil || rep.Effects.MutationsIssued != 0 || rep.Effects.VerifiedChangedByRun != 0 {
		t.Fatalf("expected 0 mutationsIssued after pre-PATCH abort: rep.Effects=%+v err=%v", rep.Effects, rerr)
	}
}
