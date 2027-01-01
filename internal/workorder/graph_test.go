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
		return Order{Schema: "legion.workorder.v1", ID: id, Revision: 1, Goal: "Apply " + id, Scope: "bounded source change", Base: "base", Ref: "head", Target: "linux", Host: "linux-runner", AllowedFiles: writes, Method: Method{Type: "patch", InputHash: "sha256:" + strings.Repeat("c", 64)}, Acceptance: []Check{{ID: id + "-check", Kind: "sha256", Command: strings.Repeat("d", 64) + " " + writes[0], Target: "linux"}}, Resources: Resources{CPUSeconds: 300, MemoryMB: 256, DiskMB: 256, CompileSlots: 1}, Time: TimeBounds{SoftSeconds: 120, HardSeconds: 300, NoProgressSeconds: 60}, Cost: CostBounds{Estimated: .5, Maximum: 2, PerAttemptEstimated: .1, PerAttemptMaximum: .5}, Attempts: AttemptBounds{MaxAttempts: 2, Cost: CostBounds{Estimated: .1, Maximum: .5, PerAttemptEstimated: .1, PerAttemptMaximum: .5}, Time: TimeBounds{SoftSeconds: 60, HardSeconds: 120, NoProgressSeconds: 30}}, Priority: 1, Authority: "owner", Writes: writes, Reads: reads, Source: []string{"src/api.go"}, Requirements: []string{req}, Check: "check"}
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

func TestPinnedReadsArePlanningObservationsNotConsumedOutputs(t *testing.T) {
	p, e := example()
	p.Orders[1].PinnedReads = p.Orders[1].Reads
	p.Orders[1].Reads = nil
	p.Orders[1].After = nil
	g, err := freeze(p, e)
	if err != nil || !slices.Equal(g.Ready, []string{"api", "client1"}) {
		t.Fatalf("pinned read incorrectly serialized: %+v %v", g.Ready, err)
	}
	p.Orders[1].Reads = append([]string{}, p.Orders[1].PinnedReads...)
	if _, err := freeze(p, e); err == nil {
		t.Fatal("same read accepted as pinned and consumed")
	}
}

func TestJourneyAndManualChecksHoldOnlyDependentWork(t *testing.T) {
	p, e := example()
	// Keep one independent lower-layer order to show no blanket QA gate.
	p.Orders[2].PinnedReads = p.Orders[2].Reads
	p.Orders[2].Reads, p.Orders[2].After = nil, nil
	for _, check := range []Check{
		{ID: "journey", Kind: "qa-journey", Target: p.Target, Command: "declared runner"},
		{ID: "manual", Kind: "manual", Target: p.Target, Manual: true},
	} {
		p.Orders[0].Acceptance = []Check{check}
		g, err := freeze(p, e)
		if err != nil || !slices.Equal(g.Ready, []string{"client2"}) ||
			!strings.Contains(g.Held["api"], "qualified") || g.Held["client1"] == "" {
			t.Fatalf("unqualified route or unrelated hold: %+v %v", g, err)
		}
	}
}

func TestFreezeRejectsMismatchedOrDuplicateAcceptance(t *testing.T) {
	p, e := example()
	p.Orders[0].Acceptance[0].Target = "windows"
	if _, err := freeze(p, e); err == nil {
		t.Fatal("accepted wrong check target")
	}
	p, e = example()
	p.Orders[0].Acceptance = append(p.Orders[0].Acceptance, p.Orders[0].Acceptance[0])
	if _, err := freeze(p, e); err == nil {
		t.Fatal("accepted duplicate acceptance ID")
	}
}

func TestRevalidationUsesObservedGateAndBlueprintInputs(t *testing.T) {
	for _, name := range []string{"shared gate file", "gate digest", "graph-match set", "unowned graph hit"} {
		t.Run(name, func(t *testing.T) {
			p, e := example()
			e.GateReads = []string{"go.mod"}
			e.Matches = []string{"src/shared.go"}
			p.EvidenceID = Digest(e)
			g, err := freeze(p, e)
			if err != nil {
				t.Fatal(err)
			}
			next := e
			next.Commit = strings.Repeat("c", 40)
			next.Tree = strings.Repeat("d", 40)
			paths := []string{"src/client1.go"}
			switch name {
			case "shared gate file":
				paths = []string{"go.mod"}
			case "gate digest":
				next.GateDigest = "fresh-observation"
			case "graph-match set":
				next.Matches = []string{"src/shared.go", "src/new.go"}
			case "unowned graph hit":
				paths = []string{"src/shared.go"}
			}
			r, err := Revalidate(g, next, paths)
			if err != nil || len(r.Held) != len(p.Orders) {
				t.Fatalf("missed shared change: %+v %v", r, err)
			}
		})
	}
}

func TestRevalidationHoldsConsumersOfChangedPredecessor(t *testing.T) {
	p, e := example()
	p.Orders[2].PinnedReads = p.Orders[2].Reads
	p.Orders[2].Reads, p.Orders[2].After = nil, nil
	// Keep client2's pinned observation of the API unchanged; a changed
	// implementation-only file of the producer must not invalidate it.
	p.Orders[0].Writes = append(p.Orders[0].Writes, "src/apiprivate.go")
	p.Orders[0].AllowedFiles = append(p.Orders[0].AllowedFiles, "src/apiprivate.go")
	g, err := freeze(p, e)
	if err != nil {
		t.Fatal(err)
	}
	next := e
	next.Commit = strings.Repeat("c", 40)
	next.Tree = strings.Repeat("d", 40)
	r, err := Revalidate(g, next, []string{"src/apiprivate.go"})
	if err != nil || !slices.Equal(r.Held, []string{"api", "client1", "client3", "client4"}) {
		t.Fatalf("incorrect dependency revalidation: %+v %v", r, err)
	}
}

func TestScratchAdmissionHoldsUnsupportedChecksWithoutWideningScope(t *testing.T) {
	cases := []struct {
		name, reason string
		edit         func(*Order)
	}{
		{"unqualified method", "qualified host adapter", func(o *Order) { o.Method.Type = "implementation" }},
		{"command without approved adapter", "approved executable judge adapter", func(o *Order) { o.Acceptance[0].Kind = "command"; o.Acceptance[0].Command = "python3 check.py" }},
		{"untrusted shell text", "approved executable judge adapter", func(o *Order) { o.Acceptance[0].Kind = "exec"; o.Acceptance[0].Command = "echo done" }},
		{"unknown kind", "approved executable judge adapter", func(o *Order) { o.Acceptance[0].Kind = "future-proof" }},
		{"unsupported quick check", "approved executable judge adapter", func(o *Order) { o.QuickCheck = &Check{ID: "quick", Kind: "command", Command: "true", Target: o.Target} }},
		{"invalid hash", "SHA-256 digest", func(o *Order) { o.Acceptance[0].Command = strings.Repeat("z", 64) + " src/api.go" }},
		{"path escape", "exact repository file path", func(o *Order) { o.Acceptance[0].Command = strings.Repeat("d", 64) + " ../api.go" }},
		{"not allowed", "outside exact allowed files", func(o *Order) { o.Acceptance[0].Command = strings.Repeat("d", 64) + " src/client1.go" }},
		{"uncovered write", "no independent hash check", func(o *Order) {
			o.Writes = append(o.Writes, "src/extra.go")
			o.AllowedFiles = append(o.AllowedFiles, "src/extra.go")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, e := example()
			p.Orders[2].PinnedReads = p.Orders[2].Reads
			p.Orders[2].Reads, p.Orders[2].After = nil, nil
			tc.edit(&p.Orders[0])
			g, err := freeze(p, e)
			if err != nil || !slices.Equal(g.Ready, []string{"client2"}) || !strings.Contains(g.Held["api"], tc.reason) || g.Held["client1"] == "" {
				t.Fatalf("unsupported admission or unrelated hold: %+v %v", g, err)
			}
			// An old or worker-edited graph claiming this unsupported order is ready
			// cannot enter the runtime merely by changing its derived fields.
			delete(g.Held, "api")
			g.Ready = append(g.Ready, "api")
			data, _ := json.Marshal(g)
			if _, err := DecodeGraph(data); err == nil {
				t.Fatal("accepted forged readiness")
			}
		})
	}
}

func TestScratchCapabilityHoldDoesNotChangeOtherPlanningModes(t *testing.T) {
	for _, mode := range []string{"offline", "live"} {
		t.Run(mode, func(t *testing.T) {
			p, e := example()
			p.Mode = mode
			p.Orders[0].Method.Type = "implementation"
			p.Orders[0].Acceptance[0].Kind = "command"
			p.Orders[0].Acceptance[0].Command = "approved runner check"
			p.Orders[0].QuickCheck = &Check{ID: "gate", Kind: "gate", Target: p.Target, Command: "required Gate workspace"}
			g, err := freeze(p, e)
			if err != nil || !slices.Equal(g.Ready, []string{"api"}) || len(g.Waiting) != 4 || len(g.Held) != 0 {
				t.Fatalf("scratch-only capability rule changed other planning modes: %+v %v", g, err)
			}
		})
	}
	p, e := example()
	p.Orders[0].QuickCheck = &Check{ID: "hash", Kind: "sha256", Target: p.Target, Command: p.Orders[0].Acceptance[0].Command}
	g, err := freeze(p, e)
	if err != nil || !slices.Equal(g.Ready, []string{"api"}) || len(g.Waiting) != 4 || len(g.Held) != 0 {
		t.Fatalf("supported quick hash check was not admitted: %+v %v", g, err)
	}
}
