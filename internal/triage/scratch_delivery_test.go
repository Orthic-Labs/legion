package triage

import (
	"context"
	"strings"
	"testing"
)

func TestSafeCommandRejectsShellSyntax(t *testing.T) {
	for _, line := range []string{"go test ./...; touch escaped", "echo $SECRET", "a | b", ""} {
		if _, err := safeCommand(context.Background(), line); err == nil {
			t.Fatalf("unsafe command accepted: %q", line)
		}
	}
	cmd, err := safeCommand(context.Background(), "go test ./...")
	if err != nil || cmd.Path == "" {
		t.Fatalf("plain command rejected: %v", err)
	}
}

func TestScratchDeliveryIsClosedAndNormalizesCandidateStatuses(t *testing.T) {
	if err := (ScratchDeliverySpec{ScratchOnly: false}).validate(); err == nil {
		t.Fatal("scratch adapter accepted an open delivery mode")
	}
	s := ScratchDeliverySpec{ScratchOnly: true, RunID: "run-1", PlanRevision: 2, OrderRevision: 3, Repo: "example/repo", RepoDir: "/tmp/repo", Base: strings.Repeat("a", 40), ExpectedTree: strings.Repeat("b", 40), RunDir: "/tmp/run", Provider: &FileFakeProvider{}, ClaudeBin: "/tmp/fixture-worker"}
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	if err := allowedDeliveryScope([]string{"src/a.go", "src/lib/b.go"}, []string{"src"}); err != nil {
		t.Fatal(err)
	}
	if err := allowedDeliveryScope([]string{"README.md"}, []string{"src"}); err == nil {
		t.Fatal("scope escape was accepted")
	}
}

func TestScratchDeliveryRequestIdentityIncludesRevisionAndAttempt(t *testing.T) {
	spec := ScratchDeliverySpec{RunID: "run-1", PlanRevision: 4, OrderRevision: 7, Base: "base"}
	item := AssignedItem{Repo: "example/repo", IssueNumber: 1, AttemptID: 9}
	receipt, err := deliveryCandidate(context.Background(), deliverer{}, spec, Ticket{ID: "ticket"}, item, deliveryResult{})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.RequestID != "run-1/ticket/p4/o7/a9" {
		t.Fatalf("request identity lost revision/attempt: %q", receipt.RequestID)
	}
}

func TestScratchDeliverySpecNeverDefaultsToRealWorker(t *testing.T) {
	s := ScratchDeliverySpec{ScratchOnly: true, RunID: "r", PlanRevision: 1, OrderRevision: 1, Repo: "r", RepoDir: "/tmp/repo", Base: "base", ExpectedTree: "tree", RunDir: "/tmp/run", Provider: &FileFakeProvider{}}
	if err := s.validate(); err == nil || !strings.Contains(err.Error(), "fixture worker executable") {
		t.Fatalf("missing fixture worker was accepted: %v", err)
	}
}
