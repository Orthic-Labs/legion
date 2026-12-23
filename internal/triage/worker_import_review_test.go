package triage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeWorkerImportFixture(t *testing.T, path string, value any) {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerImportMatchesRepositoryNumberAndDigest(t *testing.T) {
	dir := t.TempDir()
	source, batch, result := filepath.Join(dir, "prior.json"), filepath.Join(dir, "batch.json"), filepath.Join(dir, "results.json")
	d := strings.Repeat("a", 64)
	changed := strings.Repeat("b", 64)
	prior := judgment{Repo: "Example/Origin", IssueNumber: 1, IssueContentDigest: strings.ToUpper(d), Disposition: DispKeepOpen, Notes: "Origin only"}
	writeWorkerImportFixture(t, source, []judgment{prior, prior}) // identical duplicates are unambiguous
	writeWorkerImportFixture(t, batch, WorkerBatch{Items: []AssignedItem{
		{Repo: "example/recipient", IssueNumber: 1, AttemptID: 1, IssueContentDigest: d},
		{Repo: "example/origin", IssueNumber: 2, AttemptID: 2, IssueContentDigest: d},
		{Repo: "example/origin", IssueNumber: 1, AttemptID: 3, IssueContentDigest: changed},
		{Repo: "example/origin", IssueNumber: 1, AttemptID: 4, IssueContentDigest: d},
	}})
	t.Setenv("LEGION_TRIAGE_BATCH_FILE", batch)
	t.Setenv("LEGION_TRIAGE_RECEIPTS_FILE", result)
	var errLog bytes.Buffer
	if code := runWorkerCLI(context.Background(), []string{"--import", source, "--import-only"}, &errLog); code != 0 {
		t.Fatalf("worker exit %d: %s", code, &errLog)
	}
	raw, err := os.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}
	var receipts []Receipt
	if err := json.Unmarshal(raw, &receipts); err != nil {
		t.Fatal(err)
	}
	if len(receipts) != 1 || receipts[0].AttemptID != 4 || receipts[0].Repo != "example/origin" || receipts[0].IssueContentDigest != d {
		t.Fatalf("expected only the exact matching attempt: %+v", receipts)
	}
}

func TestWorkerImportRejectsMissingProvenanceAndConflict(t *testing.T) {
	source := filepath.Join(t.TempDir(), "prior.json")
	eligible := judgment{Repo: "example/origin", IssueNumber: 1, IssueContentDigest: strings.Repeat("c", 64), Disposition: DispKeepOpen, Notes: "First"}
	for _, c := range []struct {
		name   string
		change func(*judgment)
		want   string
	}{
		{"missing-repo", func(j *judgment) { j.Repo = "" }, "needs explicit owner/repo"},
		{"bad-digest", func(j *judgment) { j.IssueContentDigest = strings.Repeat("z", 64) }, "hexadecimal issueContentDigest"},
		{"conflicting-duplicate", func(j *judgment) { j.Repo = "Example/Origin"; j.Notes = "Second" }, "conflicting imported judgments"},
	} {
		t.Run(c.name, func(t *testing.T) {
			changed := eligible
			c.change(&changed)
			writeWorkerImportFixture(t, source, []judgment{eligible, changed})
			if _, err := loadJudgments(source); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("wanted %q, got %v", c.want, err)
			}
		})
	}
}

func TestWorkerModelDeadlineIsNotQuotaOrRunCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture is a POSIX executable script")
	}
	script := filepath.Join(t.TempDir(), "model")
	// A process stuck after output containing quota language is a timeout, not a confirmed quota refusal.
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'quota check in progress\\n' >&2\nexec sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	worker := modelWorker{bin: script, timeout: 250 * time.Millisecond}
	start := time.Now()
	_, err := worker.judge(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "model call timed out") || errors.Is(err, ErrWorkerQuota) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected worker-local timeout, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("model timeout did not bound process wait: %s", elapsed)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := worker.judge(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("parent cancellation was not propagated: %v", err)
	}
}
