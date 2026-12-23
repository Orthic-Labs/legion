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
	"syscall"
	"testing"
	"time"
)

// TestHelperTriageCoordinatorProcess is invoked as a separate OS process by
// TestRealProcessSuperviseKillAndRestart so RunProcessSupervisor launches, monitors,
// and relaunches a real child OS process across SIGKILL.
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

	// Wait until >= 20 accepted receipts are durably persisted in manifest.db, then SIGKILL the real child PID with no cleanup.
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
						if err := syscall.Kill(pid, syscall.SIGKILL); err == nil {
							killedPID = pid
							break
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
		t.Fatalf("RunProcessSupervisor failed after SIGKILL: %v", res.err)
	}
	if !res.rep.Complete || res.rep.Meta.RunID != runID || res.rep.Coverage.ExpectedTotal != 60 || res.rep.Coverage.Accounted != 60 || res.rep.AcceptedCount != 60 {
		t.Fatalf("unexpected supervisor completion report: %+v", res.rep)
	}
	if res.rep.Telemetry.DriverRestarts < 1 {
		t.Fatalf("expected driverRestarts >= 1 after real SIGKILL, got %d", res.rep.Telemetry.DriverRestarts)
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
			if ev.Event == "exit" && ev.ChildPID == killedPID && strings.Contains(ev.ExitError, "killed") {
				sawKilledExit = true
			}
		}
	}
	if len(spawnPIDs) < 2 || !sawKilledExit {
		t.Fatalf("expected >=2 distinct child PIDs and SIGKILL exit in supervisor.jsonl, spawnPIDs=%v sawKilledExit=%v", spawnPIDs, sawKilledExit)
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
			Repo:        it.Repo,
			IssueNumber: it.IssueNumber,
			AttemptID:   it.AttemptID,
			Disposition: DispImplemented,
			EvidenceURL: "https://example.invalid/pr/1",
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
		{Repo: fp.repo, Number: 21, Title: "Clean ours", State: "OPEN"},
		{Repo: fp.repo, Number: 22, Title: "External close after intent", State: "OPEN"},
		{Repo: fp.repo, Number: 23, Title: "Lost ack WITH marker", State: "OPEN"},
		{Repo: fp.repo, Number: 24, Title: "Lost ack WITHOUT marker", State: "OPEN"},
		{Repo: fp.repo, Number: 25, Title: "Crash right before outcome commit", State: "OPEN"},
	}
	fp.states = map[int]string{
		20: "CLOSED", // pre-existing closed before any intent
		21: "OPEN",
		22: "OPEN",
		23: "OPEN",
		24: "OPEN",
		25: "OPEN",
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
			Repo:        it.Repo,
			IssueNumber: it.IssueNumber,
			AttemptID:   it.AttemptID,
			Disposition: DispImplemented,
			EvidenceURL: "https://example.invalid/commit/abc",
		})
	}
	if _, err := st.SubmitBatch(ctx, b.Items, recs, 1100); err != nil {
		t.Fatal(err)
	}

	// Wrap provider so #23 simulates lost HTTP ack AFTER our comment+close committed on server (marker IS present),
	// while #22 simulates external close after intent (no marker) and CloseIssue failing.
	wrapped := &attrTestProvider{fakeProvider: fp}

	errCrashBeforeCommit := errors.New("simulated crash right before atomic outcome commit")
	crashed25 := false
	_, err = ApplyAuthorized(ctx, st, wrapped, ApplyOptions{
		AuthorizeCloseImplemented: true,
		CoordinatorID:             "attr-coord-1",
		AfterIntentBeforeEffect: func(_ string, num int) error {
			if num == 22 {
				// External actor closes #22 without our marker right after intent is admitted.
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

	// Restart coordinator: must reconcile #25 atomically from trustworthy run marker without re-mutating any issue.
	rep, err := ApplyAuthorized(ctx, st, wrapped, ApplyOptions{
		AuthorizeCloseImplemented: true,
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
	if byNum[23].VerifiedResult != VerifyChangedByRun || fp.closeMutationsByID[23] != 1 {
		t.Fatalf("#23 lost ack WITH trustworthy marker should be verified_changed_by_run: row=%+v mut=%d", byNum[23], fp.closeMutationsByID[23])
	}
	if byNum[24].VerifiedResult != VerifyClosedAttributionUnknown || fp.closeMutationsByID[24] != 1 {
		t.Fatalf("#24 lost ack WITHOUT marker should be closed_attribution_unknown: row=%+v mut=%d", byNum[24], fp.closeMutationsByID[24])
	}
	if byNum[25].VerifiedResult != VerifyChangedByRun || fp.closeMutationsByID[25] != 1 {
		t.Fatalf("#25 crash before outcome commit should reconcile as verified_changed_by_run with 1 mutation: row=%+v mut=%d", byNum[25], fp.closeMutationsByID[25])
	}
	if rep.Effects.AlreadySatisfied != 1 || rep.Effects.VerifiedChangedByRun != 3 || rep.Effects.ClosedAttributionUnknown != 2 || rep.Effects.Unknown != 0 {
		t.Fatalf("unexpected separate attribution counters: %+v", rep.Effects)
	}
}

type attrTestProvider struct {
	*fakeProvider
}

func (a *attrTestProvider) CloseIssue(ctx context.Context, repo string, number int, reason, comment string) error {
	if number == 22 {
		// External actor already closed #22; simulate close RPC failing without writing our marker.
		return errors.New("422 issue already closed by another actor")
	}
	if number == 23 {
		// Server committed BOTH close AND our marker comment, then dropped HTTP ack.
		a.mu.Lock()
		a.states[23] = "CLOSED"
		a.comments[23] = append(a.comments[23], comment)
		a.closeMutationsByID[23]++
		a.totalMutations++
		a.mu.Unlock()
		return errors.New("simulated HTTP ack drop after comment+close commit")
	}
	return a.fakeProvider.CloseIssue(ctx, repo, number, reason, comment)
}
