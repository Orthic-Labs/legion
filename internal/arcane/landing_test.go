package arcane

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAtomicLandingJSONReplacementAndFailedDestination(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "record.json")
	for _, value := range []string{"first", "replacement"} {
		if err := atomicJSON(path, value); err != nil {
			t.Fatal(err)
		}
		var got string
		if err := readJSON(path, &got); err != nil || got != value {
			t.Fatalf("replacement readback: %q, %v", got, err)
		}
	}
	blocked := filepath.Join(dir, "existing-directory")
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(blocked, "keep")
	if err := os.WriteFile(marker, []byte("preserve"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := atomicJSON(blocked, "must not replace directory"); err == nil {
		t.Fatal("invalid replacement reported success")
	}
	if got, err := os.ReadFile(marker); err != nil || string(got) != "preserve" {
		t.Fatalf("existing destination changed: %q, %v", got, err)
	}
	if leftovers, err := filepath.Glob(filepath.Join(dir, ".landing-*")); err != nil || len(leftovers) != 0 {
		t.Fatalf("temporary files left over: %v, %v", leftovers, err)
	}
}

type landingFake struct {
	state      TargetState
	afterApply TargetState
	apply      ApplyResult
	applyErr   error
	readErr    error
	applies    int
}

func (f *landingFake) Read(context.Context, LandingIntent) (TargetState, error) {
	return f.state, f.readErr
}
func (f *landingFake) Apply(context.Context, LandingIntent) (ApplyResult, error) {
	f.applies++
	// The first authoritative read observes the pre-effect target. Model the
	// target mutation at Apply so the second read can verify the resulting tip.
	if f.afterApply.Tip != "" {
		f.state = f.afterApply
	}
	return f.apply, f.applyErr
}

func testIntent() LandingIntent {
	return LandingIntent{Schema: LandingSchema, IntentID: "i-1", OrderID: "o-1", OrderRevision: 2, AttemptID: "a-1", CoordinatorEpoch: 9, Repository: "repo", Target: "main", ExpectedTip: "old", CandidateSHA: "new", PriorProofDigest: "sha256:proof", RequiredMilestone: "landed", Authority: "owner", Operation: "merge", CreatedAt: time.Unix(10, 0).UTC()}
}
func testFence() LandingFence {
	return LandingFence{Epoch: 9, Authority: "owner", Target: "main", Now: time.Unix(11, 0).UTC()}
}

func TestPrepareIsIdempotentAndConflictsOnBoundChange(t *testing.T) {
	dir := t.TempDir()
	s, err := NewFileLandingStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	in := testIntent()
	ctx := context.Background()
	if err := PrepareLanding(ctx, s, in, testFence()); err != nil {
		t.Fatal(err)
	}
	if err := PrepareLanding(ctx, s, in, testFence()); err != nil {
		t.Fatal(err)
	}
	in.CandidateSHA = "other"
	if err := PrepareLanding(ctx, s, in, testFence()); !errors.Is(err, ErrLandingConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
}

func TestExecutePersistsBeforeApplyAndReadbackMakesItIdempotent(t *testing.T) {
	s, _ := NewFileLandingStore(t.TempDir())
	in := testIntent()
	if err := PrepareLanding(context.Background(), s, in, testFence()); err != nil {
		t.Fatal(err)
	}
	f := &landingFake{
		state:      TargetState{Tip: "old"},
		afterApply: TargetState{Tip: "new", Candidate: "new", CandidatePresent: true, AncestryVerified: true, ProviderReceipt: "p-1"},
		apply:      ApplyResult{Started: true, AppliedTip: "new"},
	}
	r, err := ExecuteLanding(context.Background(), s, f, in.IntentID, testFence())
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != LandingApplied || f.applies != 1 || !r.AncestryVerified {
		t.Fatalf("%+v applies=%d", r, f.applies)
	}
	r2, err := ExecuteLanding(context.Background(), s, f, in.IntentID, testFence())
	if err != nil || r2 != r {
		t.Fatalf("repeat %+v %v", r2, err)
	}
	if f.applies != 1 {
		t.Fatalf("replayed apply %d", f.applies)
	}
}

func TestChangedTargetIsHeldWithoutApply(t *testing.T) {
	s, _ := NewFileLandingStore(t.TempDir())
	in := testIntent()
	_ = PrepareLanding(context.Background(), s, in, testFence())
	f := &landingFake{state: TargetState{Tip: "other"}}
	r, err := ExecuteLanding(context.Background(), s, f, in.IntentID, testFence())
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != LandingHeld || f.applies != 0 {
		t.Fatalf("%+v applies=%d", r, f.applies)
	}
}

func TestRecoveryNeverReplaysStartedAmbiguousEffect(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewFileLandingStore(dir)
	in := testIntent()
	_ = PrepareLanding(context.Background(), s, in, testFence())
	_ = s.MarkStarted(context.Background(), in.IntentID, time.Unix(12, 0).UTC())
	f := &landingFake{state: TargetState{Tip: "old"}}
	rs, err := RecoverLanding(context.Background(), s, f, testFence())
	if err != nil || len(rs) != 1 {
		t.Fatalf("%v %+v", err, rs)
	}
	if rs[0].Status != LandingUnknown || f.applies != 0 {
		t.Fatalf("%+v applies=%d", rs[0], f.applies)
	}
	if _, err := os.Stat(filepath.Join(dir, in.IntentID+".receipt.json")); err != nil {
		t.Fatal(err)
	}
}

func TestRecoveryFencesOldEpoch(t *testing.T) {
	s, _ := NewFileLandingStore(t.TempDir())
	in := testIntent()
	_ = PrepareLanding(context.Background(), s, in, testFence())
	f := &landingFake{state: TargetState{Tip: "old"}}
	rs, err := RecoverLanding(context.Background(), s, f, LandingFence{Epoch: 10, Authority: "owner", Target: "main", Now: time.Unix(13, 0).UTC()})
	if err != nil || len(rs) != 1 {
		t.Fatalf("%v %+v", err, rs)
	}
	if rs[0].Status != LandingSuperseded || f.applies != 0 {
		t.Fatalf("%+v applies=%d", rs[0], f.applies)
	}
}

func TestLostApplyResponseReconcilesWithoutRepeatingEffect(t *testing.T) {
	s, _ := NewFileLandingStore(t.TempDir())
	in, ctx := testIntent(), context.Background()
	if err := PrepareLanding(ctx, s, in, testFence()); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkStarted(ctx, in.IntentID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkStarted(ctx, in.IntentID, time.Now()); !errors.Is(err, ErrLandingConflict) {
		t.Fatal("duplicate effect authorization")
	}
	f := &landingFake{state: TargetState{Tip: "old"}}
	if _, err := ExecuteLanding(ctx, s, f, in.IntentID, testFence()); !errors.Is(err, ErrLandingConflict) || f.applies != 0 {
		t.Fatal("replayed ambiguous effect", err)
	}
	rs, err := RecoverLanding(ctx, s, f, testFence())
	if err != nil || len(rs) != 1 || rs[0].Status != LandingUnknown {
		t.Fatal(rs, err)
	}
	f.state = TargetState{Tip: "new", Candidate: "new", CandidatePresent: true, AncestryVerified: true}
	rs, err = RecoverLanding(ctx, s, f, testFence())
	if err != nil || len(rs) != 1 || rs[0].Status != LandingApplied || f.applies != 0 {
		t.Fatal(rs, err)
	}
}

func TestLandingRepeatedUnknownThenDefinitiveRecoveryWithoutReplay(t *testing.T) {
	for _, outcome := range []LandingStatus{LandingHeld, LandingSuperseded, LandingApplied} {
		t.Run(string(outcome), func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			s, err := NewFileLandingStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			in := testIntent()
			fence := testFence()
			if err := PrepareLanding(ctx, s, in, fence); err != nil {
				t.Fatal(err)
			}
			if err := s.MarkStarted(ctx, in.IntentID, fence.Now); err != nil {
				t.Fatal(err)
			}
			f := &landingFake{state: TargetState{Tip: in.ExpectedTip}, readErr: errors.New("readback unavailable")}
			rs, err := RecoverLanding(ctx, s, f, fence)
			if err != nil || len(rs) != 1 || rs[0].Status != LandingUnknown {
				t.Fatal(rs, err)
			}
			first := rs[0]
			// Reopen the store, retry with a different time and error reason:
			// repeated uncertainty must retain the actual prior receipt.
			s, err = NewFileLandingStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			fence.Now = fence.Now.Add(time.Second)
			f.readErr = nil
			rs, err = RecoverLanding(ctx, s, f, fence)
			if err != nil || len(rs) != 1 || rs[0] != first {
				t.Fatal(rs, err)
			}
			var other LandingFence = fence
			switch outcome {
			case LandingHeld:
				f.state = TargetState{Tip: "another-tip"}
			case LandingSuperseded:
				other.Epoch++
			case LandingApplied:
				f.state = TargetState{Tip: in.CandidateSHA, Candidate: in.CandidateSHA, CandidatePresent: true, AncestryVerified: true}
			}
			rs, err = RecoverLanding(ctx, s, f, other)
			if err != nil || len(rs) != 1 || rs[0].Status != outcome || f.applies != 0 {
				t.Fatal(rs, err, f.applies)
			}
			persisted, err := s.GetReceipt(ctx, in.IntentID)
			if err != nil || persisted != rs[0] {
				t.Fatal(persisted, err)
			}
			if pending, err := s.ListPending(ctx); err != nil || len(pending) != 0 {
				t.Fatal(pending, err)
			}
			if _, err := ExecuteLanding(ctx, s, f, in.IntentID, fence); err != nil || f.applies != 0 {
				t.Fatal(err, f.applies)
			}
		})
	}
}
