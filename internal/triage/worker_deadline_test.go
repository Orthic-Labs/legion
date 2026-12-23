package triage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestWorkerTimeoutKeepsFinishedReceiptAndRetriesOnlyRemainder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dir := t.TempDir()
	repo := "example/deadline"
	providerPath := filepath.Join(dir, "provider.json")
	err := WriteFileFakeState(providerPath, FileFakeState{Repo: repo, Issues: []IssueSummary{
		{Repo: repo, Number: 1, Title: "First"},
		{Repo: repo, Number: 2, Title: "Second"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	st, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	calls := 0
	rep, err := RunDriverOnce(ctx, st, &FileFakeProvider{Path: providerPath}, func(wctx context.Context, b WorkerBatch) ([]Receipt, error) {
		calls++
		if len(b.Items) == 0 {
			return nil, errors.New("empty batch")
		}
		it := b.Items[0]
		rec := Receipt{Repo: it.Repo, IssueNumber: it.IssueNumber, AttemptID: it.AttemptID, Disposition: DispKeepOpen}
		if calls == 1 {
			if len(b.Items) != 2 || it.IssueNumber != 1 {
				return nil, errors.New("first batch must contain both rows")
			}
			<-wctx.Done()
			return []Receipt{rec}, wctx.Err()
		}
		if len(b.Items) != 1 || it.IssueNumber != 2 {
			return nil, errors.New("retry must contain only the unfinished row")
		}
		return []Receipt{rec}, nil
	}, DriverConfig{Repo: repo, BatchSize: 2, Concurrency: 1, WorkerTimeout: 80 * time.Millisecond})
	if err != nil || !rep.Complete || rep.AcceptedCount != 2 || rep.BlockedCount != 0 || calls != 2 {
		t.Fatalf("report=%+v calls=%d error=%v", rep, calls, err)
	}
}

func TestShellWorkerDeadlineStopsTheWorkerGroup(t *testing.T) {
	if err := checkWorkerCommand("required"); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "descendant-finished")
	started := filepath.Join(dir, "descendant-started")
	t.Setenv("TRIAGE_TEST_MARKER", marker)
	t.Setenv("TRIAGE_TEST_STARTED", started)
	ctx, cancel := context.WithTimeout(context.Background(), 550*time.Millisecond)
	defer cancel()
	run := externalWorkerRunner(dir, `(touch "$TRIAGE_TEST_STARTED"; sleep 1.2; touch "$TRIAGE_TEST_MARKER") & wait`)
	start := time.Now()
	_, err := run(ctx, WorkerBatch{WorkerID: "timeout"})
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 1050*time.Millisecond {
		t.Fatalf("worker did not stop on deadline: elapsed=%s err=%v", time.Since(start), err)
	}
	if _, err := os.Stat(started); err != nil {
		t.Fatalf("fixture did not start before cancellation: %v", err)
	}
	<-time.After(1250 * time.Millisecond)
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("worker descendant was not stopped: %v", err)
	}
}

func TestUnsupportedWindowsShellFailsBeforeCreatingRun(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows support boundary")
	}
	dir := filepath.Join(t.TempDir(), "not-started")
	if _, err := RunProcessSupervisor(context.Background(), ProcessSupervisorConfig{RunDir: dir, WorkerCmd: "anything"}); err == nil {
		t.Fatal("accepted unsupported shell worker")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created run state: %v", err)
	}
}
