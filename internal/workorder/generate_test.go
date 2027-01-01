package workorder

import (
	"encoding/json"
	"slices"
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

func TestGenerateSameOwnerPreservesAllApprovedChecksAndScopes(t *testing.T) {
	in := approvedFixture()
	in.Entries[1].Owner = in.Entries[0].Owner
	in.Entries[0].Check = "first behavior"
	in.Entries[1].Check = "second behavior"
	in.Entries[1].AllowedFiles = nil // derive only from that entry's own writes
	result, err := Generate(in)
	if err != nil || result.Graph == nil {
		t.Fatalf("generation: %v %+v", err, result.Summary)
	}
	o := result.Graph.Plan.Orders[0]
	if len(result.Graph.Plan.Orders) != 1 || len(o.Requirements) != 2 || len(o.Acceptance) != 2 || len(o.AllowedFiles) != 2 ||
		!strings.Contains(o.Scope, "api") || !strings.Contains(o.Scope, "consumer") ||
		!strings.Contains(o.Check, "first behavior") || !strings.Contains(o.Check, "second behavior") ||
		o.Method.InputHash != Digest(in.Entries) {
		t.Fatalf("lost grouped entry: %+v", o)
	}
	slices.Reverse(in.Entries)
	reversed, err := Generate(in)
	if err != nil || reversed.Graph == nil || reversed.Graph.Digest != result.Graph.Digest {
		t.Fatalf("grouped execution order changed when approved entries were reordered: %v", err)
	}
}

func TestGenerateRejectsConflictingGroupedContracts(t *testing.T) {
	for name, edit := range map[string]func(*ApprovedPlan){
		"same ID different command": func(in *ApprovedPlan) {
			in.Entries[1].Acceptance[0].ID = in.Entries[0].Acceptance[0].ID
			in.Entries[1].Acceptance[0].Command = "different"
		},
		"target":       func(in *ApprovedPlan) { in.Entries[1].Target = "windows" },
		"authority":    func(in *ApprovedPlan) { in.Entries[1].Authority = "other" },
		"method input": func(in *ApprovedPlan) { in.Entries[1].Method.InputHash = strings.Repeat("c", 64) },
		"resource":     func(in *ApprovedPlan) { in.Entries[1].Resources.MemoryMB = 1 },
		"attempts":     func(in *ApprovedPlan) { in.Entries[1].Attempts.MaxAttempts = 2 },
		"entry ID":     func(in *ApprovedPlan) { in.Entries[1].ID = in.Entries[0].ID },
	} {
		t.Run(name, func(t *testing.T) {
			in := approvedFixture()
			in.Entries[1].Owner = in.Entries[0].Owner
			edit(&in)
			if _, err := Generate(in); err == nil {
				t.Fatal("accepted conflicting grouped contract")
			}
		})
	}
}

func TestGenerateNoPlaceholderProofOrReadiness(t *testing.T) {
	in := approvedFixture()
	in.Entries[1].Acceptance = nil
	in.Entries[1].Check = "unbound prose"
	r, err := Generate(in)
	if err != nil || r.Graph != nil || r.Summary.Blocked == "" {
		t.Fatalf("unbound acceptance created executable graph: %+v %v", r.Summary, err)
	}
	for _, order := range r.Plan.Orders {
		if order.ID == "consumer" && (len(order.Acceptance) != 0 || !strings.Contains(order.Hold, "missing frozen acceptance")) {
			t.Fatalf("invented proof: %+v", order)
		}
	}
	in.Entries[1].Owner = in.Entries[0].Owner
	r, err = Generate(in)
	if err != nil || r.Graph == nil || len(r.Graph.Ready) != 0 || !strings.Contains(r.Graph.Held["api"], "missing frozen acceptance") {
		t.Fatalf("grouped unbound acceptance became ready: %+v %v", r.Summary, err)
	}
}

func TestGeneratePinnedReadDoesNotDependOnPlannedWriter(t *testing.T) {
	in := approvedFixture()
	in.Entries[1].PinnedReads = in.Entries[1].Reads
	in.Entries[1].Reads = nil
	r, err := Generate(in)
	if err != nil || r.Graph == nil || len(r.Graph.Ready) != 2 || len(r.Graph.Waiting) != 0 {
		t.Fatalf("pinned read incorrectly waits: %+v %v", r.Summary, err)
	}
}
