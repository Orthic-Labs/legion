package arcane

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type LandingFence struct {
	Epoch     int64
	Authority string
	Target    string
	Now       time.Time
}

func validateIntent(in LandingIntent) error {
	for name, value := range map[string]string{
		"schema": in.Schema, "intent_id": in.IntentID, "order_id": in.OrderID,
		"attempt_id": in.AttemptID, "repository": in.Repository, "target": in.Target,
		"expected_tip": in.ExpectedTip, "candidate_sha": in.CandidateSHA,
		"prior_proof_digest": in.PriorProofDigest, "required_milestone": in.RequiredMilestone,
		"authority": in.Authority, "operation": in.Operation,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("landing %s is empty", name)
		}
	}
	if in.Schema != LandingSchema {
		return fmt.Errorf("unsupported landing schema %q", in.Schema)
	}
	if in.OrderRevision < 1 || in.CoordinatorEpoch < 1 {
		return fmt.Errorf("landing revision and epoch must be positive")
	}
	return nil
}

func validateFence(in LandingIntent, f LandingFence) error {
	if in.CoordinatorEpoch != f.Epoch {
		return fmt.Errorf("%w: coordinator epoch", ErrFenced)
	}
	if in.Authority != f.Authority {
		return fmt.Errorf("%w: authority", ErrFenced)
	}
	if in.Target != f.Target {
		return fmt.Errorf("%w: target", ErrFenced)
	}
	return nil
}

// PrepareLanding durably records the pre-effect intent. Repeating the exact
// request is idempotent; changing any bound field is a conflict.
func PrepareLanding(ctx context.Context, store LandingStore, in LandingIntent, fence LandingFence) error {
	if err := validateIntent(in); err != nil {
		return err
	}
	if err := validateFence(in, fence); err != nil {
		return err
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = fence.Now
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = time.Now().UTC()
	}
	return store.PutIntent(ctx, in)
}

func makeReceipt(in LandingIntent, status LandingStatus, reason string, now time.Time) LandingReceipt {
	return LandingReceipt{Schema: LandingSchema, IntentID: in.IntentID, OrderID: in.OrderID,
		OrderRevision: in.OrderRevision, AttemptID: in.AttemptID, CoordinatorEpoch: in.CoordinatorEpoch,
		Status: status, Repository: in.Repository, Target: in.Target, ExpectedTip: in.ExpectedTip,
		CandidateSHA: in.CandidateSHA, PriorProofDigest: in.PriorProofDigest,
		RequiredMilestone: in.RequiredMilestone, Authority: in.Authority, Reason: reason,
		CreatedAt: in.CreatedAt, FinishedAt: now}
}

func matchesTarget(in LandingIntent, state TargetState) bool {
	// ExpectedTip is the precondition of the compare-and-swap. A successful
	// effect advances it to the candidate or a verified provider merge commit.
	return state.Tip != "" && state.Tip != in.ExpectedTip && state.Candidate == in.CandidateSHA &&
		state.CandidatePresent && state.AncestryVerified && (state.Tip == in.CandidateSHA || state.ProviderReceipt != "")
}

// ExecuteLanding performs at most one external effect. It persists the intent
// start marker before Apply, and always performs readback after an ambiguous
// adapter result. A changed target is held and never retried automatically.
func ExecuteLanding(ctx context.Context, store LandingStore, target LandingTarget, id string, fence LandingFence) (LandingReceipt, error) {
	in, err := store.GetIntent(ctx, id)
	if err != nil {
		return LandingReceipt{}, err
	}
	if err := validateIntent(in); err != nil {
		return LandingReceipt{}, err
	}
	if err := validateFence(in, fence); err != nil {
		return LandingReceipt{}, err
	}
	if existing, err := store.GetReceipt(ctx, id); err == nil {
		return existing, nil
	} else if err != ErrMissing {
		return LandingReceipt{}, err
	}
	state, err := target.Read(ctx, in)
	if err != nil {
		return LandingReceipt{}, err
	}
	now := fence.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if in.EffectStartedAt != nil && matchesTarget(in, state) {
		r := makeReceipt(in, LandingApplied, "already applied and verified by readback", now)
		r.ObservedTip, r.AppliedTip, r.ProviderReceipt = state.Tip, state.Tip, state.ProviderReceipt
		r.AncestryVerified = true
		return r, store.PutReceipt(ctx, r)
	}
	if state.Tip != in.ExpectedTip {
		r := makeReceipt(in, LandingHeld, "target changed before effect", now)
		r.ObservedTip = state.Tip
		return r, store.PutReceipt(ctx, r)
	}
	if in.EffectStartedAt != nil {
		return LandingReceipt{}, fmt.Errorf("%w: prior effect requires recovery", ErrLandingConflict)
	}
	if err := store.MarkStarted(ctx, id, now); err != nil {
		return LandingReceipt{}, err
	}
	result, applyErr := target.Apply(ctx, in)
	post, readErr := target.Read(ctx, in)
	if readErr == nil && matchesTarget(in, post) && (result.AppliedTip == "" || post.Tip == result.AppliedTip) {
		r := makeReceipt(in, LandingApplied, "applied and verified by readback", now)
		r.ObservedTip, r.AppliedTip, r.ProviderReceipt = post.Tip, post.Tip, post.ProviderReceipt
		r.AncestryVerified = true
		return r, store.PutReceipt(ctx, r)
	}
	if readErr != nil {
		r := makeReceipt(in, LandingUnknown, "effect and readback are unresolved", now)
		r.ObservedTip = result.ObservedTip
		if applyErr != nil {
			r.Reason += ": " + applyErr.Error()
		}
		return r, store.PutReceipt(ctx, r)
	}
	if applyErr != nil {
		r := makeReceipt(in, LandingFailed, "adapter rejected effect: "+applyErr.Error(), now)
		r.ObservedTip = post.Tip
		return r, store.PutReceipt(ctx, r)
	}
	r := makeReceipt(in, LandingHeld, "effect returned without matching target readback", now)
	r.ObservedTip = post.Tip
	return r, store.PutReceipt(ctx, r)
}

// RecoverLanding reconciles pending intents after coordinator restart. It never
// replays an ambiguous effect. Callers must supply the same target adapter and
// current coordinator fence for the original request.
func RecoverLanding(ctx context.Context, store LandingStore, target LandingTarget, fence LandingFence) ([]LandingReceipt, error) {
	pending, err := store.ListPending(ctx)
	if err != nil {
		return nil, err
	}
	results := make([]LandingReceipt, 0, len(pending))
	for _, in := range pending {
		if err := validateFence(in, fence); err != nil {
			now := fence.Now
			if now.IsZero() {
				now = time.Now().UTC()
			}
			r := makeReceipt(in, LandingSuperseded, "coordinator fence no longer matches", now)
			if err := persistRecoveryReceipt(ctx, store, &results, r); err != nil {
				return results, err
			}
			continue
		}
		state, err := target.Read(ctx, in)
		now := fence.Now
		if now.IsZero() {
			now = time.Now().UTC()
		}
		if err != nil {
			r := makeReceipt(in, LandingUnknown, "readback unavailable during recovery", now)
			if err := persistRecoveryReceipt(ctx, store, &results, r); err != nil {
				return results, err
			}
			continue
		}
		if in.EffectStartedAt != nil && matchesTarget(in, state) {
			r := makeReceipt(in, LandingApplied, "recovered from authoritative readback", now)
			r.ObservedTip, r.AppliedTip, r.ProviderReceipt = state.Tip, state.Tip, state.ProviderReceipt
			r.AncestryVerified = true
			if err := persistRecoveryReceipt(ctx, store, &results, r); err != nil {
				return results, err
			}
			continue
		}
		if state.Tip != in.ExpectedTip {
			r := makeReceipt(in, LandingHeld, "target changed while coordinator was unavailable", now)
			r.ObservedTip = state.Tip
			if err := persistRecoveryReceipt(ctx, store, &results, r); err != nil {
				return results, err
			}
			continue
		}
		// An unstarted intent may safely be retried. Started intents need a
		// provider-specific reconciliation before any new Apply call.
		if in.EffectStartedAt != nil {
			r := makeReceipt(in, LandingUnknown, "effect started before coordinator restart; no replay", now)
			if err := persistRecoveryReceipt(ctx, store, &results, r); err != nil {
				return results, err
			}
			continue
		}
	}
	return results, nil
}

// PutReceipt may retain the first unknown observation. Always return the
// durable receipt rather than a newly generated observation that was not saved.
func persistRecoveryReceipt(ctx context.Context, store LandingStore, results *[]LandingReceipt, r LandingReceipt) error {
	if err := store.PutReceipt(ctx, r); err != nil {
		return err
	}
	persisted, err := store.GetReceipt(ctx, r.IntentID)
	if err != nil {
		return err
	}
	*results = append(*results, persisted)
	return nil
}
