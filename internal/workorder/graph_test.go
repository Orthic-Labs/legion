package workorder

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func example() (Plan, Evidence) {
	e := Evidence{Commit: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40), Workspace: "root", Query: "contract", Blueprint: "fresh", Generation: "g1", Gate: "observed", GateReads: []string{"src"}}
	p := Plan{Schema: "legion.workorder.v1", Batch: "settings", Revision: 1, Target: "linux", Host: "linux-runner", Mode: "scratch", Authority: "owner", SourceCommit: e.Commit, SourceTree: e.Tree, Resources: Resources{CPUSeconds: 600, MemoryMB: 512, DiskMB: 512, CompileSlots: 1}, Time: TimeBounds{SoftSeconds: 300, HardSeconds: 600, NoProgressSeconds: 120}, Cost: CostBounds{Estimated: 1, Maximum: 5, PerAttemptEstimated: .2, PerAttemptMaximum: 1}, EvidenceID: digest(e), Requirements: []string{"interface"}}
	common := func(id string, writes []string, reads []string, req string) Order {
		return Order{Schema: "legion.workorder.v1", ID: id, Revision: 1, Goal: "Apply " + id, Scope: "bounded source change", Base: "base", Ref: "head", Target: "linux", Host: "linux-runner", AllowedFiles: writes, Method: Method{Type: "implementation", InputHash: "sha256:" + strings.Repeat("c", 64)}, Acceptance: []Check{{ID: id + "-check", Kind: "command", Command: "check", Target: "linux"}}, Resources: Resources{CPUSeconds: 300, MemoryMB: 256, DiskMB: 256, CompileSlots: 1}, Time: TimeBounds{SoftSeconds: 120, HardSeconds: 300, NoProgressSeconds: 60}, Cost: CostBounds{Estimated: .5, Maximum: 2, PerAttemptEstimated: .1, PerAttemptMaximum: .5}, Attempts: AttemptBounds{MaxAttempts: 2, Cost: CostBounds{Estimated: .1, Maximum: .5, PerAttemptEstimated: .1, PerAttemptMaximum: .5}, Time: TimeBounds{SoftSeconds: 60, HardSeconds: 120, NoProgressSeconds: 30}}, Priority: 1, Authority: "owner", Writes: writes, Reads: reads, Source: []string{"src/api.go"}, Requirements: []string{req}, Check: "check"}
	}
	p.Orders = []Order{common("api", []string{"src/api.go"}, nil, "interface")}
	p.Orders[0].Goal = "Add the interface"
	p.Orders[0].Check = "original consumers still pass"
	for i := 1; i <= 4; i++ {
		id := fmt.Sprintf("client%d", i)
		p.Requirements = append(p.Requirements, id)
		o := common(id, []string{"src/" + id + ".go"}, []string{"src/api.go"}, id)
		o.Goal = "Adopt the interface"
		o.Check = "consumer journey"
		o.After = []Edge{{Order: "api", Revision: 1, Milestone: "integrated", Reason: "requires new API"}}
		p.Orders = append(p.Orders, o)
	}
	return p, e
}

func TestOneOwnerAndIntegratedDependencies(t *testing.T) {
	p, e := example()
	a, err := freeze(p, e)
	if err != nil || len(a.Owners) != 5 || len(a.Waiting) != 4 || !slices.Equal(a.Ready, []string{"api"}) {
		t.Fatalf("initial %+v %v", a, err)
	}
	p, e = example()
	slices.Reverse(p.Orders)
	slices.Reverse(p.Requirements)
	b, err := freeze(p, e)
	if err != nil || a.Digest != b.Digest {
		t.Fatalf("unstable digest: %v", err)
	}
	for _, tc := range []struct {
		name   string
		edit   func(*Plan)
		reason string
	}{
		{"sequential writer", func(p *Plan) {
			p.Orders[1].Writes = []string{"src/api.go"}
			p.Orders[1].AllowedFiles = []string{"src/api.go"}
		}, "writer"},
		{"case alias", func(p *Plan) {
			p.Orders[2].Writes = []string{"src/CLIENT1.go"}
			p.Orders[2].AllowedFiles = []string{"src/CLIENT1.go"}
		}, "writer"},
		{"escape", func(p *Plan) { p.Orders[0].Writes = []string{"../x"} }, "path"},
		{"glob", func(p *Plan) { p.Orders[0].Writes = []string{"src/*.go"} }, "path"},
		{"missing link", func(p *Plan) { p.Orders[1].After = nil }, "producer"},
		{"stale", func(p *Plan) { p.Orders[0].Revision++ }, "revision"},
		{"candidate", func(p *Plan) { p.Orders[1].After[0].Milestone = "candidate" }, "milestone"},
		{"cycle", func(p *Plan) { p.Orders[0].After = []Edge{{"client1", 1, "integrated", "cycle"}} }, "cycle"},
		{"unknown", func(p *Plan) { p.Orders[1].After[0].Order = "missing" }, "unknown"},
		{"lost issue", func(p *Plan) { p.Requirements = append(p.Requirements, "extra") }, "uncovered"},
		{"new observation", func(p *Plan) { p.EvidenceID = "old" }, "evidence"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, e := example()
			tc.edit(&p)
			if _, err := freeze(p, e); err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("wanted %s, got %v", tc.reason, err)
			}
		})
	}
}

func TestDecodeGraphRecomputesDerivedReadiness(t *testing.T) {
	p, e := example()
	g, err := freeze(p, e)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeGraph(data); err != nil {
		t.Fatal(err)
	}
	g.Ready = append(g.Ready, "client1")
	data, _ = json.Marshal(g)
	if _, err := DecodeGraph(data); err == nil {
		t.Fatal("accepted caller-forged ready order")
	}
}

func TestScopeDegradedEvidenceAndNoFalseIndependence(t *testing.T) {
	p, e := example()
	e.Blueprint = "unavailable"
	p.EvidenceID = digest(e)
	p.Orders[1].Reads = nil
	p.Orders[1].After = nil
	p.Orders[1].Fallback = "verified stable input at src/api.go"
	a, err := freeze(p, e)
	if err != nil || !slices.Equal(a.Ready, []string{"client1"}) || len(a.Held) != 4 {
		t.Fatalf("%+v %v", a, err)
	}
	data, _ := json.Marshal(p)
	if _, err := decodePlan(append(data, data...)); err == nil {
		t.Fatal("trailing data accepted")
	}
	if _, err := decodePlan([]byte(`{"batch":"a","release":true}`)); err == nil {
		t.Fatal("unknown field accepted")
	}
}

func TestRevalidateHoldsOnlyAffectedOrders(t *testing.T) {
	p, e := example()
	g, err := freeze(p, e)
	if err != nil {
		t.Fatal(err)
	}
	next := e
	next.Commit = strings.Repeat("c", 40)
	next.Tree = strings.Repeat("d", 40)
	r, err := Revalidate(g, next, []string{"src/client1.go"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Affected, []string{"client1"}) || !slices.Equal(r.Held, []string{"client1"}) {
		t.Fatalf("revalidation = %+v", r)
	}
}

func TestRevalidateUnboundedChangeHoldsAllOrders(t *testing.T) {
	p, e := example()
	g, err := freeze(p, e)
	if err != nil {
		t.Fatal(err)
	}
	next := e
	next.Tree = strings.Repeat("d", 40)
	r, err := Revalidate(g, next, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Affected) != len(p.Orders) {
		t.Fatalf("revalidation = %+v", r)
	}
}

func TestRevalidateRejectsUnknownChangedPath(t *testing.T) {
	p, e := example()
	g, err := freeze(p, e)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Revalidate(g, e, []string{"../outside"}); err == nil {
		t.Fatal("accepted path outside repository")
	}
}

func TestRevalidateGenerationAdvanceKeepsUnchangedWork(t *testing.T) {
	p, e := example()
	g, err := freeze(p, e)
	if err != nil {
		t.Fatal(err)
	}
	next := e
	next.Generation = "g2"
	r, err := Revalidate(g, next, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Affected) != 0 {
		t.Fatalf("generation-only change affected work: %+v", r)
	}
}

func TestRevalidateDetectsNewCallerOutsideFrozenPaths(t *testing.T) {
	p, e := example()
	g, err := freeze(p, e)
	if err != nil {
		t.Fatal(err)
	}
	next := e
	next.Commit = strings.Repeat("c", 40)
	next.Tree = strings.Repeat("d", 40)
	r, err := Revalidate(g, next, []string{"src/newcaller.go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Affected) != len(p.Orders) {
		t.Fatalf("new caller did not hold graph: %+v", r)
	}
}
