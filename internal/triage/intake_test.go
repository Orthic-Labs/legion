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

func confirmedIntake(t *testing.T, s *Store, r intakeResult, now int64) verifiedIntakeFinding {
	t.Helper()
	f := verifiedIntakeFinding{EventID: r.Packet.ID, SourceDigest: r.Packet.SourceDigest, PolicyDigest: r.Packet.PolicyDigest, Revision: r.Packet.Revision, ReceiptDigest: ih("verified fixture finding:" + r.Packet.ID), Result: "observed"}
	if err := s.recordIntakeFinding(context.Background(), f, now); err != nil {
		t.Fatal(err)
	}
	return f
}
func fixtureAssociation(p intakePolicy, e verifiedIntake, f verifiedIntakeFinding) verifiedIntakeIssueLink {
	return verifiedIntakeIssueLink{Adapter: p.Adapter, Source: p.Source, RepoID: p.RepoID, Repo: p.Repo, IssuePolicyDigest: intakeDigest(p), IssueNumber: e.Issue.Number, IssueRevision: e.Revision, IssueContentDigest: e.Issue.ContentDigest, AnchorEventID: f.EventID, AnchorSourceDigest: f.SourceDigest, AnchorPolicyDigest: f.PolicyDigest, AnchorRevision: f.Revision, FindingReceiptDigest: f.ReceiptDigest, AssociationReceiptDigest: ih("independent verified projection receipt:" + e.Issue.ContentDigest)}
}
func countCandidates(t *testing.T, s *Store) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM intake_events WHERE status='candidate'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAutomaticIntakeCrossSourceProjectionBothOrderingsAndReplay(t *testing.T) {
	for _, issueFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "anchor-first", true: "issue-first"}[issueFirst], func(t *testing.T) {
			dir := t.TempDir()
			s, err := OpenStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			gate := gatePolicy("queue", "ms")
			github := issuePolicy(gate.RepoID, gate.Repo)
			issue := issueEvent(github, 1, 1, 42, intakeClock, "benign", "sanitized confirmed fixture issue")
			if issueFirst {
				first := admitOK(t, s, github, issue, intakeClock)
				if first.Status != intakeCandidate {
					t.Fatal(first)
				}
			}
			anchor := admitOK(t, s, gate, gateEvent(gate, 1, 1, intakeClock), intakeClock)
			finding := confirmedIntake(t, s, anchor, intakeClock)
			link := fixtureAssociation(github, issue, finding)
			if err := s.registerIntakeIssueLink(context.Background(), github, link, intakeClock); err != nil {
				t.Fatal(err)
			}
			if err := s.registerIntakeIssueLink(context.Background(), github, link, intakeClock); err != nil {
				t.Fatal(err)
			}
			projected := admitOK(t, s, github, issue, intakeClock)
			if projected.Status != intakeHeld || projected.Reason != "linked_investigation" || projected.LinkedInvestigationID != anchor.Packet.ID || projected.LinkDisposition != "linked_investigation" || countCandidates(t, s) != 1 || drainIntake(t, s, "intake_events") != 2 || drainIntake(t, s, "intake_issue_links") != 1 {
				t.Fatalf("duplicate investigation: %+v", projected)
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			s, err = OpenStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			replay := admitOK(t, s, github, issue, intakeClock+1)
			if !replay.Duplicate || replay.Packet.ID != projected.Packet.ID || replay.LinkedInvestigationID != anchor.Packet.ID || countCandidates(t, s) != 1 {
				t.Fatal("projection replay/reopen changed investigation")
			}
			if err := s.recordIntakeFinding(context.Background(), finding, intakeClock+1); err != nil {
				t.Fatal(err)
			}
			// Independent, unlinked issue is not suppressed.
			ordinary := admitOK(t, s, github, issueEvent(github, 2, 1, 43, intakeClock+1, "benign", "ordinary fixture"), intakeClock+1)
			if ordinary.Status != intakeCandidate || ordinary.LinkedInvestigationID != "" {
				t.Fatal("unrelated issue suppressed")
			}
		})
	}
}

func TestAutomaticIntakeCorrelationForgeriesAndSameSource(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := issuePolicy("12", "owner/fixture")
	anchor := admitOK(t, s, p, issueEvent(p, 1, 1, 1, intakeClock, "benign", "confirmed report"), intakeClock)
	finding := confirmedIntake(t, s, anchor, intakeClock)
	target := issueEvent(p, 2, 1, 2, intakeClock, "benign", "linked report")
	link := fixtureAssociation(p, target, finding)
	for _, bad := range []verifiedIntakeIssueLink{func() verifiedIntakeIssueLink { x := link; x.AnchorSourceDigest = ih("wrong receipt"); return x }(), func() verifiedIntakeIssueLink { x := link; x.FindingReceiptDigest = ih("forged finding"); return x }(), func() verifiedIntakeIssueLink { x := link; x.AnchorPolicyDigest = ih("wrong scope"); return x }(), func() verifiedIntakeIssueLink { x := link; x.IssueNumber = 1; return x }(), func() verifiedIntakeIssueLink { x := link; x.AssociationReceiptDigest = "body-link"; return x }()} {
		if err := s.registerIntakeIssueLink(context.Background(), p, bad, intakeClock); err == nil {
			t.Fatal("forged/self correlation accepted")
		}
	}
	other := issuePolicy("13", "owner/other")
	wrongRepo := fixtureAssociation(other, issueEvent(other, 1, 1, 2, intakeClock, "benign", "linked report"), finding)
	if err := s.registerIntakeIssueLink(context.Background(), other, wrongRepo, intakeClock); err == nil {
		t.Fatal("cross-repo association accepted")
	}
	if drainIntake(t, s, "intake_issue_links") != 0 {
		t.Fatal("invalid link persisted")
	}
	if err := s.registerIntakeIssueLink(context.Background(), p, link, intakeClock); err != nil {
		t.Fatal(err)
	}
	collision := link
	collision.IssueContentDigest = ih("changed content at same revision")
	if err := s.registerIntakeIssueLink(context.Background(), p, collision, intakeClock); err == nil {
		t.Fatal("association collision overwrote proof")
	}
	linked := admitOK(t, s, p, target, intakeClock)
	if linked.Status != intakeHeld || linked.LinkedInvestigationID != anchor.Packet.ID || countCandidates(t, s) != 1 {
		t.Fatal("same-source projection duplicate")
	}
	separate := admitOK(t, s, other, issueEvent(other, 1, 1, 2, intakeClock, "benign", "linked report"), intakeClock)
	if separate.Status != intakeCandidate || separate.LinkedInvestigationID != "" {
		t.Fatal("other repository collision suppressed report")
	}
	// Merely matching issue identity is not a trusted link across revisions.
	edited := admitOK(t, s, p, issueEvent(p, 3, 2, 2, intakeClock+1, "benign", "new independent report revision"), intakeClock+1)
	if edited.Status != intakeCandidate || edited.LinkedInvestigationID != "" {
		t.Fatal("unverified edit suppressed")
	}
}

func TestAutomaticIntakeAssociationDoesNotSuppressMismatchedOrAlreadyInvestigatedIssue(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	gate := gatePolicy("queue", "ms")
	p := issuePolicy(gate.RepoID, gate.Repo)
	anchor := admitOK(t, s, gate, gateEvent(gate, 1, 1, intakeClock), intakeClock)
	f := confirmedIntake(t, s, anchor, intakeClock)
	verified := issueEvent(p, 1, 1, 9, intakeClock, "benign", "actual issue content")
	a := admitOK(t, s, p, verified, intakeClock)
	wrong := fixtureAssociation(p, verified, f)
	wrong.IssueContentDigest = ih("mismatched actual content")
	if err := s.registerIntakeIssueLink(context.Background(), p, wrong, intakeClock); err == nil {
		t.Fatal("mismatched issue content suppressed candidate")
	}
	_ = confirmedIntake(t, s, a, intakeClock)
	if err := s.registerIntakeIssueLink(context.Background(), p, fixtureAssociation(p, verified, f), intakeClock); err == nil {
		t.Fatal("second independently confirmed finding was overwritten")
	}
	if drainIntake(t, s, "intake_issue_links") != 0 || drainIntake(t, s, "intake_findings") != 2 || countCandidates(t, s) != 2 {
		t.Fatal("independent source evidence lost")
	}
	// A previous projection receipt for different content cannot suppress an
	// actual subsequently observed issue with that provider identity/revision.
	projected := issueEvent(p, 2, 1, 10, intakeClock, "benign", "projection receipt content")
	if err := s.registerIntakeIssueLink(context.Background(), p, fixtureAssociation(p, projected, f), intakeClock); err != nil {
		t.Fatal(err)
	}
	actual := issueEvent(p, 2, 1, 10, intakeClock, "benign", "different actual content")
	r := admitOK(t, s, p, actual, intakeClock)
	if r.Status != intakeCandidate || r.LinkedInvestigationID != "" {
		t.Fatal("mismatched projection suppressed actual issue")
	}
}

func TestAutomaticIntakeLinkedSensitiveAndSupersededAnchorHold(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := issuePolicy("12", "owner/fixture")
	anchor := admitOK(t, s, p, issueEvent(p, 1, 1, 1, intakeClock, "benign", "confirmed"), intakeClock)
	f := confirmedIntake(t, s, anchor, intakeClock)
	sensitive := issueEvent(p, 2, 1, 2, intakeClock, "sensitive", "unclassified or security-sensitive fixture")
	if err := s.registerIntakeIssueLink(context.Background(), p, fixtureAssociation(p, sensitive, f), intakeClock); err != nil {
		t.Fatal(err)
	}
	r := admitOK(t, s, p, sensitive, intakeClock)
	if r.Status != intakeHeld || r.Reason != "maintainer_review" {
		t.Fatal("link changed security classification")
	}
	pending := issueEvent(p, 4, 1, 3, intakeClock, "benign", "projected from previously known finding")
	if err := s.registerIntakeIssueLink(context.Background(), p, fixtureAssociation(p, pending, f), intakeClock); err != nil {
		t.Fatal(err)
	}
	_ = admitOK(t, s, p, issueEvent(p, 3, 2, 1, intakeClock+1, "benign", "new anchor revision"), intakeClock+1)
	projected := admitOK(t, s, p, pending, intakeClock+1)
	if projected.Status != intakeHeld || projected.Reason != "linked_anchor_not_current" || projected.LinkedInvestigationID != anchor.Packet.ID {
		t.Fatalf("superseded anchor falsely certified: %+v", projected)
	}
}

func TestAutomaticIntakeExpiredDeliverySettlementAndReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := issuePolicy("10", "owner/fixture")
	p.MaxAgeMS = 100
	a := admitOK(t, s, p, issueEvent(p, 1, 2, 1, intakeClock, "benign", "current"), intakeClock)
	expired := issueEvent(p, 2, 3, 1, intakeClock-101, "benign", "first-seen expired newer revision")
	b := admitOK(t, s, p, expired, intakeClock)
	if b.Status != intakeHeld || b.Reason != "expired_delivery" || countCandidates(t, s) != 1 {
		t.Fatalf("expired triggered work: %+v", b)
	}
	var head string
	var seq int64
	s.db.QueryRow(`SELECT id FROM intake_heads WHERE subject=?`, a.Packet.Subject).Scan(&head)
	s.db.QueryRow(`SELECT sequence FROM intake_cursors`).Scan(&seq)
	if head != a.Packet.ID || seq != 1 {
		t.Fatal("expired event changed current head/cursor")
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := admitOK(t, s, p, expired, intakeClock+1)
	if !c.Duplicate || c.Packet.ID != b.Packet.ID {
		t.Fatal("expiry replay changed record")
	}
	fresh := issueEvent(p, 3, 4, 1, intakeClock+2, "benign", "fresh after settlement")
	if _, err := s.admitIntake(context.Background(), p, fresh, intakeClock+2); err == nil {
		t.Fatal("unsettled gap accepted")
	}
	proof := verifiedIntakeContinuity{Adapter: p.Adapter, Source: p.Source, RepoID: p.RepoID, PolicyDigest: intakeDigest(p), EventID: b.Packet.ID, EnvelopeDigest: intakeDigest(expired), ReceiptDigest: ih("verified expiry continuity"), Sequence: 2}
	bad := proof
	bad.EventID = a.Packet.ID
	if err = s.settleIntakeCursor(context.Background(), p, bad, intakeClock+2); err == nil {
		t.Fatal("wrong expiry settlement accepted")
	}
	bad = proof
	bad.PolicyDigest = ih("wrong policy")
	if err = s.settleIntakeCursor(context.Background(), p, bad, intakeClock+2); err == nil {
		t.Fatal("wrong policy accepted")
	}
	if err = s.settleIntakeCursor(context.Background(), p, proof, intakeClock+2); err != nil {
		t.Fatal(err)
	}
	if err = s.settleIntakeCursor(context.Background(), p, proof, intakeClock+2); err != nil {
		t.Fatal(err)
	}
	z := admitOK(t, s, p, fresh, intakeClock+2)
	if z.Status != intakeCandidate || countCandidates(t, s) != 1 || drainIntake(t, s, "intake_cursor_settlements") != 1 {
		t.Fatalf("fresh event did not progress: %+v", z)
	}
	s.db.QueryRow(`SELECT id FROM intake_heads WHERE subject=?`, a.Packet.Subject).Scan(&head)
	if head != z.Packet.ID {
		t.Fatal("fresh head did not advance")
	}
	var reason string
	s.db.QueryRow(`SELECT reason FROM intake_events WHERE id=?`, b.Packet.ID).Scan(&reason)
	if reason != "expired_delivery" {
		t.Fatal("expiry history replaced")
	}
}

func TestAutomaticIntakePolicyRotationBothOrderings(t *testing.T) {
	for _, webhookFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "revalidate-first", true: "webhook-first"}[webhookFirst], func(t *testing.T) {
			dir := t.TempDir()
			s, err := OpenStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			gate := gatePolicy("queue", "ms")
			old := issuePolicy(gate.RepoID, gate.Repo)
			current := old
			current.Version = "v2"
			current.AuthorityDigest = ih("new approved policy")
			a := admitOK(t, s, gate, gateEvent(gate, 1, 1, intakeClock), intakeClock)
			f := confirmedIntake(t, s, a, intakeClock)
			oldIssue := issueEvent(old, 1, 1, 42, intakeClock, "benign", "exact projected issue")
			issue := issueEvent(current, 1, 1, 42, intakeClock, "benign", "exact projected issue")
			original := fixtureAssociation(old, oldIssue, f)
			if err = s.registerIntakeIssueLink(context.Background(), old, original, intakeClock); err != nil {
				t.Fatal(err)
			}
			priorPacket, _, _, _, err := prepareIntake(old, oldIssue, intakeClock)
			if err != nil {
				t.Fatal(err)
			}
			currentPacket, _, _, _, err := prepareIntake(current, issue, intakeClock)
			if err != nil || priorPacket.ID != currentPacket.ID {
				t.Fatal("policy epoch changed stable provider identity")
			}
			if webhookFirst {
				r := admitOK(t, s, current, issue, intakeClock+1)
				if r.Status != intakeHeld || r.Reason != "linked_policy_revalidation" || r.LinkDisposition != "linked_policy_revalidation" || r.LinkedInvestigationID != a.Packet.ID || countCandidates(t, s) != 1 {
					t.Fatalf("stale policy silently authorized or duplicated: %+v", r)
				}
				again := admitOK(t, s, current, issue, intakeClock+1)
				if !again.Duplicate || again.Packet.ID != r.Packet.ID || again.Reason != r.Reason {
					t.Fatal("pre-revalidation replay changed hold")
				}
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			s, err = OpenStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			revalidation := fixtureAssociation(current, issue, f)
			revalidation.AssociationReceiptDigest = ih("verified renewed policy receipt")
			if err = s.registerIntakeIssueLink(context.Background(), current, original, intakeClock+2); err == nil {
				t.Fatal("old authority accepted as current")
			}
			for _, bad := range []verifiedIntakeIssueLink{func() verifiedIntakeIssueLink { x := revalidation; x.AnchorEventID = ih("other anchor"); return x }(), func() verifiedIntakeIssueLink {
				x := revalidation
				x.IssueContentDigest = ih("different source")
				return x
			}(), func() verifiedIntakeIssueLink {
				x := revalidation
				x.FindingReceiptDigest = ih("wrong confirmed finding")
				return x
			}()} {
				if err = s.registerIntakeIssueLink(context.Background(), current, bad, intakeClock+2); err == nil {
					t.Fatal("conflicting revalidation accepted")
				}
			}
			if err = s.registerIntakeIssueLink(context.Background(), current, revalidation, intakeClock+2); err != nil {
				t.Fatal(err)
			}
			if err = s.registerIntakeIssueLink(context.Background(), current, revalidation, intakeClock+2); err != nil {
				t.Fatal(err)
			}
			conflict := revalidation
			conflict.AssociationReceiptDigest = ih("different proof")
			if err = s.registerIntakeIssueLink(context.Background(), current, conflict, intakeClock+2); err == nil {
				t.Fatal("changed proof overwrote revalidation")
			}
			r := admitOK(t, s, current, issue, intakeClock+2)
			if r.Packet.ID != priorPacket.ID || r.Status != intakeHeld || r.Reason != "linked_investigation" || r.LinkDisposition != "linked_investigation" || r.LinkedInvestigationID != a.Packet.ID || countCandidates(t, s) != 1 || drainIntake(t, s, "intake_events") != 2 || drainIntake(t, s, "intake_issue_links") != 1 || drainIntake(t, s, "intake_issue_link_revalidations") != 1 {
				t.Fatalf("revalidation created duplicate: %+v", r)
			}
			var originalBinding, originalPolicy string
			if err = s.db.QueryRow(`SELECT binding_digest,policy_digest FROM intake_issue_links`).Scan(&originalBinding, &originalPolicy); err != nil || originalBinding != intakeDigest(original) || originalPolicy != intakeDigest(old) {
				t.Fatal("prior policy evidence rewritten")
			}
		})
	}
}

func TestAutomaticIntakePolicyRotationDoesNotSuppressMismatchedOrSensitive(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	g := gatePolicy("queue", "ms")
	old := issuePolicy(g.RepoID, g.Repo)
	current := old
	current.Version = "v2"
	current.AuthorityDigest = ih("changed approval")
	a := admitOK(t, s, g, gateEvent(g, 1, 1, intakeClock), intakeClock)
	f := confirmedIntake(t, s, a, intakeClock)
	sensitiveOld := issueEvent(old, 1, 1, 1, intakeClock, "sensitive", "sensitive fixture")
	if err = s.registerIntakeIssueLink(context.Background(), old, fixtureAssociation(old, sensitiveOld, f), intakeClock); err != nil {
		t.Fatal(err)
	}
	sensitive := issueEvent(current, 1, 1, 1, intakeClock, "sensitive", "sensitive fixture")
	r := admitOK(t, s, current, sensitive, intakeClock+1)
	if r.Status != intakeHeld || r.Reason != "maintainer_review" {
		t.Fatal("stale policy link changed security disposition")
	}
	sensitiveRevalidation := fixtureAssociation(current, sensitive, f)
	sensitiveRevalidation.AssociationReceiptDigest = ih("new independently bound sensitive association receipt")
	if err = s.registerIntakeIssueLink(context.Background(), current, sensitiveRevalidation, intakeClock+2); err != nil {
		t.Fatal(err)
	}
	r = admitOK(t, s, current, sensitive, intakeClock+2)
	if r.Reason != "maintainer_review" || r.Status != intakeHeld {
		t.Fatal("revalidation overrode security HOLD")
	}
	oldIssue := issueEvent(old, 2, 1, 2, intakeClock, "benign", "projected content")
	if err = s.registerIntakeIssueLink(context.Background(), old, fixtureAssociation(old, oldIssue, f), intakeClock); err != nil {
		t.Fatal(err)
	}
	actual := issueEvent(current, 2, 1, 2, intakeClock, "benign", "different immutable source digest")
	b := admitOK(t, s, current, actual, intakeClock+2)
	if b.Status != intakeCandidate || b.LinkedInvestigationID != "" {
		t.Fatal("old-policy mismatched association suppressed new report")
	}
	if err = s.registerIntakeIssueLink(context.Background(), current, fixtureAssociation(current, actual, f), intakeClock+3); err == nil {
		t.Fatal("changed content laundered through policy revision")
	}
}

func TestAutomaticIntakePreviouslyObservedIssuePolicyReplayAndContinuity(t *testing.T) {
	for _, revalidateFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "replay-first", true: "revalidate-first"}[revalidateFirst], func(t *testing.T) {
			dir := t.TempDir()
			s, err := OpenStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			gate := gatePolicy("queue", "ms")
			old := issuePolicy(gate.RepoID, gate.Repo)
			current := old
			current.Version = "v2"
			current.AuthorityDigest = ih("rotated policy")
			anchor := admitOK(t, s, gate, gateEvent(gate, 1, 1, intakeClock), intakeClock)
			finding := confirmedIntake(t, s, anchor, intakeClock)
			oldIssue := issueEvent(old, 1, 1, 55, intakeClock, "benign", "same exact previously observed issue")
			originalLink := fixtureAssociation(old, oldIssue, finding)
			if err = s.registerIntakeIssueLink(context.Background(), old, originalLink, intakeClock); err != nil {
				t.Fatal(err)
			}
			prior := admitOK(t, s, old, oldIssue, intakeClock)
			if prior.Status != intakeHeld || prior.Reason != "linked_investigation" {
				t.Fatal(prior)
			}
			issue := issueEvent(current, 2, 1, 55, intakeClock, "benign", "same exact previously observed issue")
			revalidation := fixtureAssociation(current, issue, finding)
			revalidation.AssociationReceiptDigest = ih("new policy verified association")
			if revalidateFirst {
				if err = s.registerIntakeIssueLink(context.Background(), current, revalidation, intakeClock+1); err != nil {
					t.Fatal(err)
				}
			}
			r := admitOK(t, s, current, issue, intakeClock+1)
			want := "linked_policy_revalidation"
			if revalidateFirst {
				want = "linked_investigation"
			}
			if !r.Duplicate || r.Packet.ID != prior.Packet.ID || r.Packet.PolicyDigest != intakeDigest(old) || r.DeliveryPolicyDigest != intakeDigest(current) || r.Status != intakeHeld || r.Reason != want || r.LinkedInvestigationID != anchor.Packet.ID || countCandidates(t, s) != 1 {
				t.Fatalf("policy-only replay lost source continuity or authority: %+v", r)
			}
			var seq int64
			var envelope string
			if err = s.db.QueryRow(`SELECT sequence FROM intake_cursors WHERE scope=?`, intakeDigest([]string{current.Adapter, current.Source, current.RepoID})).Scan(&seq); err != nil || seq != 2 {
				t.Fatal("known source replay wedged trusted cursor")
			}
			if err = s.db.QueryRow(`SELECT envelope FROM intake_deliveries WHERE scope=? AND sequence=2`, intakeDigest([]string{current.Adapter, current.Source, current.RepoID})).Scan(&envelope); err != nil || envelope != intakeDigest(issue) {
				t.Fatal("current-policy envelope not retained")
			}
			// This acknowledges only the known source observation, not work. A fresh
			// unrelated source sequence can progress even before link revalidation.
			fresh := admitOK(t, s, current, issueEvent(current, 3, 1, 56, intakeClock+2, "benign", "ordinary new issue"), intakeClock+2)
			if fresh.Status != intakeCandidate || fresh.LinkedInvestigationID != "" {
				t.Fatal("unrelated sequence stalled or suppressed")
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			s, err = OpenStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if !revalidateFirst {
				if err = s.registerIntakeIssueLink(context.Background(), current, revalidation, intakeClock+3); err != nil {
					t.Fatal(err)
				}
			}
			again := admitOK(t, s, current, issue, intakeClock+3)
			if !again.Duplicate || again.Reason != "linked_investigation" || again.Packet.PolicyDigest != intakeDigest(old) || again.DeliveryPolicyDigest != intakeDigest(current) || countCandidates(t, s) != 2 || drainIntake(t, s, "intake_events") != 3 || drainIntake(t, s, "intake_deliveries") != 4 {
				t.Fatalf("revalidation replay rewrote prior event or duplicated work: %+v", again)
			}
			var storedPolicy string
			if err = s.db.QueryRow(`SELECT policy_digest FROM intake_events WHERE id=?`, prior.Packet.ID).Scan(&storedPolicy); err != nil || storedPolicy != intakeDigest(old) {
				t.Fatal("immutable old policy rewritten")
			}
		})
	}
}

func TestAutomaticIntakePolicyRevalidationRequiresDistinctProof(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	gate := gatePolicy("queue", "ms")
	v1 := issuePolicy(gate.RepoID, gate.Repo)
	v2 := v1
	v2.Version = "v2"
	v2.AuthorityDigest = ih("policy 2")
	v3 := v2
	v3.Version = "v3"
	v3.AuthorityDigest = ih("policy 3")
	anchor := admitOK(t, s, gate, gateEvent(gate, 1, 1, intakeClock), intakeClock)
	f := confirmedIntake(t, s, anchor, intakeClock)
	link := func(p intakePolicy, receipt string) verifiedIntakeIssueLink {
		v := fixtureAssociation(p, issueEvent(p, 1, 1, 99, intakeClock, "benign", "same projection"), f)
		v.AssociationReceiptDigest = ih(receipt)
		return v
	}
	old := link(v1, "policy 1 association proof")
	if err = s.registerIntakeIssueLink(context.Background(), v1, old, intakeClock); err != nil {
		t.Fatal(err)
	}
	if err = s.registerIntakeIssueLink(context.Background(), v2, link(v2, "policy 1 association proof"), intakeClock+1); err == nil {
		t.Fatal("old association receipt authorized new epoch")
	}
	second := link(v2, "policy 2 association proof")
	if err = s.registerIntakeIssueLink(context.Background(), v2, second, intakeClock+1); err != nil {
		t.Fatal(err)
	}
	if err = s.registerIntakeIssueLink(context.Background(), v2, second, intakeClock+1); err != nil {
		t.Fatal(err)
	}
	if err = s.registerIntakeIssueLink(context.Background(), v3, link(v3, "policy 2 association proof"), intakeClock+2); err == nil {
		t.Fatal("previous revalidation receipt authorized later epoch")
	}
	third := link(v3, "policy 3 association proof")
	if err = s.registerIntakeIssueLink(context.Background(), v3, third, intakeClock+2); err != nil {
		t.Fatal(err)
	}
	if err = s.registerIntakeIssueLink(context.Background(), v3, third, intakeClock+2); err != nil {
		t.Fatal(err)
	}
	if drainIntake(t, s, "intake_issue_links") != 1 || drainIntake(t, s, "intake_issue_link_revalidations") != 2 {
		t.Fatal("receipt reuse changed durable association history")
	}
}
