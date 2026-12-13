package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContinuationPlanningBudgetRejectsMissingParentState(t *testing.T) {
	run := t.TempDir()
	if _, err := ContinuationPlanningBudget(run); err == nil || !strings.Contains(err.Error(), "dispatch") {
		t.Fatalf("expected missing dispatch rejection, got %v", err)
	}
}

func TestContinuationPlanningBudgetRejectsUnsignedSnapshot(t *testing.T) {
	run := t.TempDir()
	for name, body := range map[string]string{
		"lens-dispatch.json": `{"reasoningBudget":{"schemaVersion":2,"totalTokens":100,"maxSeats":2,"perCallTokens":10,"outputTokens":5}}`,
		"plan.json":          `{"reviewContext":{"snapshotManifest":"snapshot.json"}}`,
		"next-state.json":    `{"terminalStatus":"incomplete:budget-overrun","issuances":0,"spent":{},"reservations":{}}`,
	} {
		if err := os.WriteFile(filepath.Join(run, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(run, "runtime-calls"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := ContinuationPlanningBudget(run)
	if err == nil || !strings.Contains(err.Error(), "plan authorization") {
		t.Fatalf("expected unsigned plan rejection, got %v", err)
	}
}
