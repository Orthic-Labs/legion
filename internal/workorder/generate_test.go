package workorder

import (
	"encoding/json"
	"strings"
	"testing"
)

func approvedFixture() ApprovedPlan {
	e := Evidence{Commit: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40), Workspace: "root", Query: "interface", Blueprint: "fresh", Generation: "g1", Gate: "observed"}
	check := func(id string) []Check {
		return []Check{{ID: id + "-check", Kind: "command", Command: "verify", Target: "linux"}}
	}
	return ApprovedPlan{
		Schema: IntakeSchema, Batch: "batch", Revision: 1, Target: "linux", Host: "runner", Mode: "offline", Authority: "owner",
		SourceCommit: e.Commit, SourceTree: e.Tree, Evidence: e,
		Entries: []ApprovedEntry{
			{ID: "issue-1", Issues: []string{"#1"}, Owner: "api", Goal: "change API", Scope: "api", Source: []string{"src/api.go"}, Writes: []string{"src/api.go"}, AllowedFiles: []string{"src/api.go"}, Acceptance: check("api")},
			{ID: "issue-2", Issues: []string{"#2"}, Owner: "consumer", Goal: "migrate consumer", Scope: "consumer", Source: []string{"src/client.go"}, Writes: []string{"src/client.go"}, Reads: []string{"src/api.go"}, AllowedFiles: []string{"src/client.go"}, Acceptance: check("consumer")},
		},
	}
}

func TestGenerateGroupsOwnersAndPreservesCoverage(t *testing.T) {
	result, err := Generate(approvedFixture())
	if err != nil {
		t.Fatal(err)
	}
	if result.Graph == nil {
		t.Fatalf("generation blocked: %+v", result.Summary)
	}
	if result.Summary.Orders != 2 || result.Summary.Requirements != 2 || len(result.Summary.Groups["api"]) != 1 {
		t.Fatalf("summary = %+v", result.Summary)
	}
	if len(result.Graph.Ready) != 1 || result.Graph.Ready[0] != "api" || len(result.Graph.Waiting) != 1 {
		t.Fatalf("graph = %+v", result.Graph)
	}
	if len(result.Summary.Coverage["#1"]) != 1 || len(result.Summary.Coverage["#2"]) != 1 {
		t.Fatalf("coverage = %+v", result.Summary.Coverage)
	}
}

func TestGenerateAllowsNoModelOfflineBudget(t *testing.T) {
	result, err := Generate(approvedFixture())
	if err != nil || result.Graph == nil {
		t.Fatalf("offline generation = %+v, %v", result.Summary, err)
	}
	for _, order := range result.Plan.Orders {
		if order.Resources.CompileSlots != 0 || order.Cost.Maximum != 0 {
			t.Fatalf("offline order reserved paid/build capacity: %+v", order)
		}
	}
}

func TestDecodeApprovedPlanRejectsUnknownAndTrailing(t *testing.T) {
	b, err := json.Marshal(approvedFixture())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeApprovedPlan(append(b, b...)); err == nil {
		t.Fatal("accepted trailing intake")
	}
	if _, err := DecodeApprovedPlan([]byte(`{"schema":"legion.workorder.intake.v1","unexpected":true}`)); err == nil {
		t.Fatal("accepted unknown intake field")
	}
}
