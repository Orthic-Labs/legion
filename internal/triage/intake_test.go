package triage

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/workorder"
)

const intakeClock int64 = 1_798_800_000_000

func ih(s string) string    { return digestText(s) }
func intptr(v int64) *int64 { return &v }
func boolptr(v bool) *bool  { return &v }
func issuePolicy(repoID, repo string) intakePolicy {
	return intakePolicy{Adapter: "fixture-github", Source: intakeGitHub, RepoID: repoID, Repo: repo, Target: "disposable", Version: "v1", AuthorityDigest: ih("synthetic owner policy"), WindowMS: int64(time.Hour / time.Millisecond), CooldownMS: 0, MaxAgeMS: int64(time.Hour / time.Millisecond), MaxEvents: 10, MaxCandidates: 5}
}
func issueEvent(p intakePolicy, seq, rev, number, now int64, classification, content string) verifiedIntake {
	return verifiedIntake{Adapter: p.Adapter, Source: p.Source, RepoID: p.RepoID, Repo: p.Repo, PolicyDigest: intakeDigest(p), Sequence: seq, Revision: rev, EventMS: now, Issue: &intakeIssue{Number: number, ContentDigest: ih(content), Public: true, Classification: classification}}
}
func gatePolicy(mode, units string) intakePolicy {
	p := issuePolicy("12", "owner/fixture")
	p.Source = intakeGate
	p.Adapter = "fixture-gate"
	p.Threshold = &intakeThreshold{Metric: "fixture-" + mode, Mode: mode, CohortDigest: ih("same measured cohort"), Units: units, MinimumSamples: 3, Absolute: 300000, Extra: 60000, RelativeBasisPoints: 15000}
	return p
}
func gateEvent(p intakePolicy, seq, rev, now int64) verifiedIntake {
	return verifiedIntake{Adapter: p.Adapter, Source: p.Source, RepoID: p.RepoID, Repo: p.Repo, PolicyDigest: intakeDigest(p), Sequence: seq, Revision: rev, EventMS: now, Anomaly: &intakeAnomaly{Metric: p.Threshold.Metric, CohortDigest: p.Threshold.CohortDigest, Units: p.Threshold.Units, ReceiptID: "gate-fixture-1", ReceiptDigest: ih("machine receipt"), Workspace: "fixture", Commit: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40), WindowStartMS: now - 1000, WindowEndMS: now, Observed: intptr(400000), Baseline: intptr(200000), SampleCount: intptr(5), Status: "pass"}}
}
func drainIntake(t *testing.T, s *Store, table string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
func admitOK(t *testing.T, s *Store, p intakePolicy, e verifiedIntake, now int64) intakeResult {
	t.Helper()
	r, err := s.admitIntake(context.Background(), p, e, now)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAutomaticIntakeReplayFenceAndNoExecution(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := issuePolicy("10", "owner/fixture")
	e := issueEvent(p, 1, 1, 1, intakeClock, "benign", "printer layout")
	a := admitOK(t, s, p, e, intakeClock)
	if a.Status != intakeCandidate || a.Packet.ExecutionHold == "" || a.Packet.Role != "scout" || a.Packet.Method != "triage" {
		t.Fatalf("unexpected candidate: %+v", a)
	}
	if drainIntake(t, s, "items") != 0 || drainIntake(t, s, "run_meta") != 0 {
		t.Fatal("event modified frozen legacy triage state")
	}
	// Actual current Workorder scratch admission refuses this kind of method.
	if workorder.ScratchAdmissionProblem(workorder.Order{Method: workorder.Method{Type: "investigation", InputHash: a.Packet.ID}}) == "" {
		t.Fatal("read-only method unexpectedly executable")
	}
	f := verifiedIntakeFinding{EventID: a.Packet.ID, SourceDigest: a.Packet.SourceDigest, PolicyDigest: a.Packet.PolicyDigest, Revision: 1, ReceiptDigest: ih("disposable finding"), Result: "observed"}
	if err := s.recordIntakeFinding(context.Background(), f, intakeClock-1); err == nil {
		t.Fatal("finding predates admission")
	}

	if err := s.recordIntakeFinding(context.Background(), f, intakeClock); err != nil {
		t.Fatal(err)
	}
	if err := s.recordIntakeFinding(context.Background(), f, intakeClock); err != nil {
		t.Fatal(err)
	}
	if drainIntake(t, s, "intake_findings") != 1 {
		t.Fatal("duplicated observation")
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	replay := admitOK(t, s, p, e, intakeClock+2*p.MaxAgeMS)
	if !replay.Duplicate || replay.Packet.ID != a.Packet.ID {
		t.Fatalf("replay lost: %+v", replay)
	}
	if drainIntake(t, s, "intake_events") != 1 || drainIntake(t, s, "intake_deliveries") != 1 {
		t.Fatal("replay duplicated durable records")
	}
	// Content edit fences the old candidate; late evidence cannot qualify it.
	b := admitOK(t, s, p, issueEvent(p, 2, 2, 1, intakeClock+2*p.MaxAgeMS, "benign", "new layout"), intakeClock+2*p.MaxAgeMS)
	if b.Packet.ID == a.Packet.ID || b.Status != intakeCandidate {
		t.Fatalf("revision not replaced: %+v", b)
	}
	if err := s.recordIntakeFinding(context.Background(), f, intakeClock+2*p.MaxAgeMS); err == nil {
		t.Fatal("superseded finding accepted")
	}
	var oldState string
	if err = s.db.QueryRow(`SELECT status FROM intake_events WHERE id=?`, a.Packet.ID).Scan(&oldState); err != nil || oldState != intakeSuperseded {
		t.Fatalf("lost prior event: %s %v", oldState, err)
	}
}

func TestAutomaticIntakeAuthorityAndSensitiveHold(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := issuePolicy("10", "owner/fixture")
	e := issueEvent(p, 1, 1, 1, intakeClock, "benign", "synthetic")
	e.RepoID = "11"
	if _, err := s.admitIntake(context.Background(), p, e, intakeClock); err == nil {
		t.Fatal("unapproved repo accepted")
	}
	e.RepoID = p.RepoID
	e.Issue.Public = false
	if _, err := s.admitIntake(context.Background(), p, e, intakeClock); err == nil {
		t.Fatal("private report accepted")
	}
	e.Issue.Public = true
	e.Issue.PullRequest = true
	if _, err := s.admitIntake(context.Background(), p, e, intakeClock); err == nil {
		t.Fatal("PR admitted as issue")
	}
	if drainIntake(t, s, "intake_events") != 0 || drainIntake(t, s, "intake_cursors") != 0 {
		t.Fatal("invalid source advanced state")
	}
	sensitive := admitOK(t, s, p, issueEvent(p, 1, 1, 1, intakeClock, "sensitive", "arbitrary external text remains inert"), intakeClock)
	if sensitive.Status != intakeHeld || sensitive.Reason != "maintainer_review" {
		t.Fatalf("sensitive admitted: %+v", sensitive)
	}
	other := issuePolicy("11", "owner/other")
	b := admitOK(t, s, other, issueEvent(other, 1, 1, 1, intakeClock, "benign", "same issue number"), intakeClock)
	if b.Packet.Subject == sensitive.Packet.Subject || b.Packet.ID == sensitive.Packet.ID {
		t.Fatal("repo identities aliased")
	}
	if drainIntake(t, s, "items") != 0 {
		t.Fatal("issue closure/mutation path touched")
	}
}

func TestAutomaticIntakeEqualConflictAndStaleCursor(t *testing.T) {
	for _, rev := range []int64{1, 2} {
		t.Run(string(rune('0'+rev)), func(t *testing.T) {
			s, err := OpenStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			p := issuePolicy("10", "owner/fixture")
			a := admitOK(t, s, p, issueEvent(p, 1, 2, 1, intakeClock, "benign", "first"), intakeClock)
			e := issueEvent(p, 2, rev, 1, intakeClock, "benign", "conflict")
			b := admitOK(t, s, p, e, intakeClock)
			if b.Status != intakeHeld || b.Reason != map[int64]string{1: "stale_revision", 2: "conflicting_revision"}[rev] {
				t.Fatalf("wrong disposition %+v", b)
			}
			var seq int64
			var head string
			s.db.QueryRow(`SELECT sequence FROM intake_cursors`).Scan(&seq)
			s.db.QueryRow(`SELECT id FROM intake_heads`).Scan(&head)
			if seq != 1 || head != a.Packet.ID {
				t.Fatal("stale conflict advanced head/cursor")
			}
			proof := verifiedIntakeContinuity{Adapter: p.Adapter, Source: p.Source, RepoID: p.RepoID, PolicyDigest: intakeDigest(p), EventID: b.Packet.ID, EnvelopeDigest: intakeDigest(e), ReceiptDigest: ih("independent synthetic continuity receipt"), Sequence: 2}
			e.Sequence = 3
			if _, err := s.admitIntake(context.Background(), p, e, intakeClock); err == nil {
				t.Fatal("cursor gap accepted")
			}
			bad := proof
			bad.EnvelopeDigest = ih("unrelated")
			if err := s.settleIntakeCursor(context.Background(), p, bad, intakeClock); err == nil {
				t.Fatal("unbound settlement accepted")
			}
			if err := s.settleIntakeCursor(context.Background(), p, proof, intakeClock); err != nil {
				t.Fatal(err)
			}
			if err := s.settleIntakeCursor(context.Background(), p, proof, intakeClock); err != nil {
				t.Fatal(err)
			}
			c := admitOK(t, s, p, issueEvent(p, 3, 3, 1, intakeClock, "benign", "resolved revision"), intakeClock)
			if c.Status != intakeCandidate || drainIntake(t, s, "intake_cursor_settlements") != 1 {
				t.Fatalf("scope not recoverable: %+v", c)
			}
			var held string
			s.db.QueryRow(`SELECT status FROM intake_events WHERE id=?`, b.Packet.ID).Scan(&held)
			if held != intakeHeld {
				t.Fatal("conflict history overwritten")
			}
		})
	}
}

func TestAutomaticIntakeBudgetCooldownAndRollback(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := issuePolicy("10", "owner/fixture")
	p.MaxEvents = 3
	p.MaxCandidates = 1
	p.CooldownMS = 1000
	a := admitOK(t, s, p, issueEvent(p, 1, 1, 1, intakeClock, "benign", "first"), intakeClock)
	if a.Status != intakeCandidate {
		t.Fatal(a)
	}
	b := admitOK(t, s, p, issueEvent(p, 2, 2, 1, intakeClock+1, "benign", "second"), intakeClock+1)
	if b.Status != intakeHeld || b.Reason != "admission_budget" {
		t.Fatal(b)
	}
	// Abort the actual cursor write; event and head must roll back with it.
	if _, err = s.db.Exec(`CREATE TRIGGER fail_intake_cursor BEFORE UPDATE ON intake_cursors BEGIN SELECT RAISE(ABORT,'fixture'); END`); err != nil {
		t.Fatal(err)
	}
	e := issueEvent(p, 3, 1, 3, intakeClock+2, "unknown", "third")
	if _, err = s.admitIntake(context.Background(), p, e, intakeClock+2); err == nil {
		t.Fatal("failed cursor transaction accepted")
	}
	if drainIntake(t, s, "intake_events") != 2 || drainIntake(t, s, "intake_deliveries") != 2 {
		t.Fatal("partial committed transaction")
	}
	if _, err = s.db.Exec(`DROP TRIGGER fail_intake_cursor`); err != nil {
		t.Fatal(err)
	}
	admitOK(t, s, p, e, intakeClock+2)
	if _, err = s.admitIntake(context.Background(), p, issueEvent(p, 4, 1, 4, intakeClock+3, "unknown", "held flood"), intakeClock+3); err == nil {
		t.Fatal("held flood bypassed budget")
	}
}

func TestAutomaticIntakeAnomalyThresholdsAndUnexpectedCacheMiss(t *testing.T) {
	for _, tc := range []struct {
		name, mode, units string
		change            func(*intakeAnomaly)
		want              string
	}{
		{"large queue", "queue", "ms", func(a *intakeAnomaly) {}, ""},
		{"low queue", "queue", "ms", func(a *intakeAnomaly) { a.Observed = intptr(200000) }, "threshold_not_met"},
		{"slowdown relative and absolute", "slowdown", "ms", func(a *intakeAnomaly) {}, ""},
		{"slowdown missing absolute extra", "slowdown", "ms", func(a *intakeAnomaly) { a.Observed = intptr(310000); a.Baseline = intptr(280000) }, "threshold_not_met"},
		{"insufficient samples", "queue", "ms", func(a *intakeAnomaly) { a.SampleCount = intptr(2) }, "insufficient_measurement"},
		{"unknown timing", "queue", "ms", func(a *intakeAnomaly) { a.Observed = nil }, "insufficient_measurement"},
		{"different cohort", "queue", "ms", func(a *intakeAnomaly) { a.CohortDigest = ih("other") }, "unmatched_cohort"},
		{"same inputs actual miss independent of duration", "cache", "count", func(a *intakeAnomaly) {
			a.Observed = intptr(1)
			a.Baseline = intptr(0)
			a.ExpectedInputDigest = ih("effective inputs")
			a.ObservedInputDigest = a.ExpectedInputDigest
			a.ExpectedReuse = boolptr(true)
			a.ActualMiss = boolptr(true)
		}, ""},
		{"changed inputs expected miss", "cache", "count", func(a *intakeAnomaly) {
			a.ExpectedInputDigest = ih("old")
			a.ObservedInputDigest = ih("new")
			a.ExpectedReuse = boolptr(true)
			a.ActualMiss = boolptr(true)
		}, "threshold_not_met"},
		{"opaque inputs", "cache", "count", func(a *intakeAnomaly) { a.ExpectedReuse = boolptr(true); a.ActualMiss = boolptr(true) }, "unknown_compiler_identity"},
		{"unexpected but no miss", "cache", "count", func(a *intakeAnomaly) {
			a.ExpectedInputDigest = ih("same")
			a.ObservedInputDigest = a.ExpectedInputDigest
			a.ExpectedReuse = boolptr(true)
			a.ActualMiss = boolptr(false)
		}, "threshold_not_met"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := OpenStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			p := gatePolicy(tc.mode, tc.units)
			e := gateEvent(p, 1, 1, intakeClock)
			tc.change(e.Anomaly)
			got := admitOK(t, s, p, e, intakeClock)
			if got.Reason != tc.want || ((got.Status == intakeCandidate) != (tc.want == "")) || got.Packet.Method != "debug" || got.Packet.ExecutionHold == "" {
				t.Fatalf("got %+v want %q", got, tc.want)
			}
			if got.Packet.Measurement == nil || got.Packet.SourceDigest != e.Anomaly.ReceiptDigest {
				t.Fatal("measurement or receipt binding lost")
			}
		})
	}
}

func TestAutomaticIntakeDuplicateDeliveryAndCooldown(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := issuePolicy("10", "owner/fixture")
	p.CooldownMS = 1000
	e := issueEvent(p, 1, 1, 1, intakeClock, "benign", "first")
	a := admitOK(t, s, p, e, intakeClock)
	e.Sequence = 2
	b := admitOK(t, s, p, e, intakeClock+1)
	if !b.Duplicate || a.Packet.ID != b.Packet.ID || drainIntake(t, s, "intake_events") != 1 || drainIntake(t, s, "intake_deliveries") != 2 {
		t.Fatalf("duplicate cursor continuity failed: %+v", b)
	}
	c := admitOK(t, s, p, issueEvent(p, 3, 2, 1, intakeClock+2, "benign", "edited"), intakeClock+2)
	if c.Status != intakeHeld || c.Reason != "cooldown_or_open_investigation" {
		t.Fatalf("cooldown ignored: %+v", c)
	}
}

func TestAutomaticIntakeAnomalyDoesNotFloodOpenInvestigation(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := gatePolicy("queue", "ms")
	a := admitOK(t, s, p, gateEvent(p, 1, 1, intakeClock), intakeClock)
	b := admitOK(t, s, p, gateEvent(p, 2, 1, intakeClock+1001), intakeClock+1001)
	if a.Packet.Subject == b.Packet.Subject || a.Status != intakeCandidate || b.Status != intakeHeld || b.Reason != "cooldown_or_open_investigation" {
		t.Fatalf("open investigation duplicated: %+v %+v", a, b)
	}
}

func TestAutomaticIntakeKnownOlderReplayDoesNotRollbackHead(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := issuePolicy("10", "owner/fixture")
	e := issueEvent(p, 1, 1, 1, intakeClock, "benign", "old")
	a := admitOK(t, s, p, e, intakeClock)
	b := admitOK(t, s, p, issueEvent(p, 2, 2, 1, intakeClock+1, "benign", "new"), intakeClock+1)
	e.Sequence = 3
	c := admitOK(t, s, p, e, intakeClock+2)
	if !c.Duplicate || c.Status != intakeSuperseded || c.Packet.ID != a.Packet.ID {
		t.Fatalf("old exact replay lost: %+v", c)
	}
	var head string
	if err = s.db.QueryRow(`SELECT id FROM intake_heads WHERE subject=?`, a.Packet.Subject).Scan(&head); err != nil || head != b.Packet.ID {
		t.Fatal("verified replay rolled back current head")
	}
	d := admitOK(t, s, p, issueEvent(p, 4, 1, 2, intakeClock+3, "benign", "another issue"), intakeClock+3)
	if d.Status != intakeCandidate {
		t.Fatalf("verified replay wedged cursor: %+v", d)
	}
}

func TestAutomaticIntakeCannotFreezeInvestigationAsImplementation(t *testing.T) {
	e := workorder.Evidence{Commit: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40), Workspace: "root", Query: "fixture", Blueprint: "fresh", Generation: "g1", Gate: "observed", GateReads: []string{"src"}}
	resources := workorder.Resources{CPUSeconds: 600, MemoryMB: 512, DiskMB: 512, CompileSlots: 1}
	bounds := workorder.TimeBounds{SoftSeconds: 300, HardSeconds: 600, NoProgressSeconds: 120}
	cost := workorder.CostBounds{Estimated: 1, Maximum: 5, PerAttemptEstimated: .2, PerAttemptMaximum: 1}
	p := workorder.Plan{Batch: "fixture", Revision: 1, Target: "linux", Host: "runner", Mode: "scratch", Authority: "fixture-owner", SourceCommit: e.Commit, SourceTree: e.Tree, Resources: resources, Time: bounds, Cost: cost, EvidenceID: workorder.Digest(e), Requirements: []string{"change"}}
	o := workorder.Order{ID: "change", Revision: 1, Goal: "approved fixture", Scope: "bounded change", Base: "base", Ref: "head", Target: "linux", Host: "runner", AllowedFiles: []string{"src/example.go"}, Method: workorder.Method{Type: "patch", InputHash: "sha256:" + strings.Repeat("c", 64)}, Acceptance: []workorder.Check{{ID: "check", Kind: "sha256", Command: strings.Repeat("d", 64) + " src/example.go", Target: "linux"}}, Resources: workorder.Resources{CPUSeconds: 300, MemoryMB: 256, DiskMB: 256, CompileSlots: 1}, Time: workorder.TimeBounds{SoftSeconds: 120, HardSeconds: 300, NoProgressSeconds: 60}, Cost: workorder.CostBounds{Estimated: .5, Maximum: 2, PerAttemptEstimated: .1, PerAttemptMaximum: .5}, Attempts: workorder.AttemptBounds{MaxAttempts: 2, Cost: workorder.CostBounds{Estimated: .1, Maximum: .5, PerAttemptEstimated: .1, PerAttemptMaximum: .5}, Time: workorder.TimeBounds{SoftSeconds: 60, HardSeconds: 120, NoProgressSeconds: 30}}, Priority: 1, Authority: "fixture-owner", Writes: []string{"src/example.go"}, Source: []string{"src/example.go"}, Requirements: []string{"change"}, Check: "existing frozen hash check"}
	p.Orders = []workorder.Order{o}
	g, err := workorder.Freeze(p, e)
	if err != nil || len(g.Ready) != 1 {
		t.Fatalf("owner-approved normal fixture not eligible: %+v %v", g, err)
	}
	p.Orders[0].Method.Type = "investigation"
	p.Orders[0].Writes = nil
	p.Orders[0].AllowedFiles = nil
	if _, err = workorder.Freeze(p, e); err == nil || !strings.Contains(err.Error(), "writes") {
		t.Fatalf("read-only candidate silently became implementation: %v", err)
	}
}
