//go:build !windows

package triage

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func deliveryRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "t"}, {"config", "user.email", "t@localhost"}, {"commit", "-q", "--allow-empty", "-m", "base"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return dir
}

// A worker program that always says done and runs script in its worktree.
func sayDone(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(path, []byte("#!/bin/sh\ncat > /dev/null\n"+script+"\necho '{\"type\":\"result\",\"result\":\"done\"}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func deliverOnce(t *testing.T, script, check string) (deliveryResult, deliverer) {
	t.Helper()
	d := deliverer{bin: sayDone(t, script), model: "m", budget: "1", repoDir: deliveryRepo(t), base: "HEAD", runDir: t.TempDir(), attemptTimeout: 20 * time.Second, checkTimeout: 20 * time.Second}
	result, err := d.deliver(context.Background(), Ticket{ID: "T1", Number: 1, Title: "x", Brief: "do it", Files: []string{"a"}, Check: check})
	if err != nil {
		t.Fatal(err)
	}
	return result, d
}

func TestDeliverCountsTheCheckNotTheModel(t *testing.T) {
	passed, _ := deliverOnce(t, "echo yes > a", "grep -q yes a")
	if passed.Disposition != DispDelivered || passed.Attempts != 1 || passed.Commit == "" {
		t.Fatalf("a passing check is delivered on the first attempt: %+v", passed)
	}
	failed, _ := deliverOnce(t, "echo no > a", "grep -q yes a")
	if failed.Disposition != DispBlocked || failed.Attempts != 2 || !strings.Contains(failed.Blocker, "check failed 2 times") {
		t.Fatalf("a worker that says done and fails the check twice is blocked: %+v", failed)
	}
}

func TestDeliverSecondAttemptSeesTheFailure(t *testing.T) {
	result, d := deliverOnce(t, "if [ -f a ]; then echo yes > a; else echo no > a; fi", "cat a; grep -q yes a")
	if result.Disposition != DispDelivered || result.Attempts != 2 {
		t.Fatalf("got %+v", result)
	}
	prompt, err := os.ReadFile(filepath.Join(d.runDir, "deliver", "T1", "attempt-2", "prompt.md"))
	if err != nil || !strings.Contains(string(prompt), "The last attempt failed the check") {
		t.Fatalf("the second prompt lacks the failure: %v %s", err, prompt)
	}
}

func TestDeliverKeepsADeclaredBlocker(t *testing.T) {
	result, _ := deliverOnce(t, "echo 'needs a device' > BLOCKED.md", "test ! -s BLOCKED.md || exit 3")
	if result.Disposition != DispBlocked || result.Attempts != 1 || result.Blocker != "needs a device" {
		t.Fatalf("got %+v", result)
	}
}

func TestDeliverAnswersAFinishedTicketAgainWithoutWork(t *testing.T) {
	first, d := deliverOnce(t, "echo yes > a", "grep -q yes a")
	d.bin = "/nonexistent"
	again, err := d.deliver(context.Background(), Ticket{ID: "T1", Number: 1, Title: "x", Brief: "do it", Files: []string{"a"}, Check: "grep -q yes a"})
	if err != nil || again != first {
		t.Fatalf("got %+v, %v; want %+v", again, err, first)
	}
}

func TestDeliverRejectsResultBoundToChangedCheck(t *testing.T) {
	first, d := deliverOnce(t, "echo yes > a", "grep -q yes a")
	if first.Commit == "" {
		t.Fatal("first delivery did not produce a candidate")
	}
	_, err := d.deliver(context.Background(), Ticket{ID: "T1", Number: 1, Title: "x", Brief: "do it", Files: []string{"a"}, Check: "false"})
	if err == nil || !strings.Contains(err.Error(), "not bound") {
		t.Fatalf("changed check reused saved result: %v", err)
	}
}

func TestTicketStateUsesStableNumbersAndRejectsDuplicates(t *testing.T) {
	raw, err := json.Marshal(map[string]any{"tickets": []Ticket{
		{ID: "T1", Number: 101, Title: "one", Brief: "b", Files: []string{"a"}, Check: "true"},
		{ID: "T2", Number: 101, Title: "two", Brief: "b", Files: []string{"b"}, Check: "true"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ticketState("local/tickets", raw); err == nil || !strings.Contains(err.Error(), "ticket number 101") {
		t.Fatalf("duplicate stable ticket number accepted: %v", err)
	}
}

func TestTicketsBecomeADeliveryRunThatFinishes(t *testing.T) {
	repo, runDir := deliveryRepo(t), t.TempDir()
	raw, err := json.Marshal(map[string]any{"tickets": []Ticket{
		{ID: "T1", Number: 101, Title: "good", Brief: "b", Files: []string{"a"}, Check: "grep -q yes a"},
		{ID: "T2", Number: 202, Title: "bad", Brief: "b", Files: []string{"a"}, Check: "false"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	state, err := ticketState("local/tickets", raw)
	if err != nil {
		t.Fatal(err)
	}
	provider := filepath.Join(t.TempDir(), "p.json")
	if err := WriteFileFakeState(provider, state); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	d := deliverer{bin: sayDone(t, "echo yes > a"), model: "m", budget: "1", repoDir: repo, base: "HEAD", runDir: runDir, attemptTimeout: 20 * time.Second, checkTimeout: 20 * time.Second}
	rep, err := RunDriverOnce(context.Background(), store, &FileFakeProvider{Path: provider}, func(ctx context.Context, batch WorkerBatch) ([]Receipt, error) {
		var recs []Receipt
		for _, item := range batch.Items {
			var ticket Ticket
			if err := json.Unmarshal([]byte(item.Body), &ticket); err != nil {
				return nil, err
			}
			result, err := d.deliver(ctx, ticket)
			if err != nil {
				return nil, err
			}
			disposition := DispBlocked
			if result.Disposition == DispDelivered {
				disposition = DispKeepOpen // candidate delivery is not integrated proof
			}
			recs = append(recs, Receipt{Repo: item.Repo, IssueNumber: item.IssueNumber, AttemptID: item.AttemptID, IssueContentDigest: item.IssueContentDigest, Disposition: disposition, EvidenceURL: result.Branch, Blocker: result.Blocker})
		}
		return recs, nil
	}, DriverConfig{Repo: "local/tickets", Filter: "state:open", BatchSize: 1, Concurrency: 2})
	if err != nil {
		t.Fatal(err)
	}
	if rep.AcceptedCount != 1 || rep.BlockedCount != 1 || rep.Effects.MutationsIssued != 0 {
		rows, rowsErr := store.ListItems(context.Background())
		log, logErr := os.ReadFile(filepath.Join(runDir, "supervisor.jsonl"))
		t.Fatalf("want one done, one blocked and no GitHub change: %+v; rows=%+v (%v); supervisor=%s (%v)", rep, rows, rowsErr, log, logErr)
	}
}
