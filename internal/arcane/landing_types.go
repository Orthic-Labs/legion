// Package arcane contains the durable, request-bound Delivery control seam.
//
// Landing is deliberately adapter-driven. The package records and fences an
// effect, then asks a host adapter to perform it. It does not know GitHub,
// Git, or a provider's mutation API.
package arcane

import (
	"context"
	"errors"
	"time"
)

const LandingSchema = "legion.arcane.landing.v1"

var (
	ErrLandingConflict = errors.New("landing intent conflicts with an existing intent")
	ErrFenced          = errors.New("landing intent is fenced by a changed target, epoch, authority, or proof")
	ErrMissing         = errors.New("landing intent does not exist")
	ErrUnresolved      = errors.New("landing effect outcome is unresolved")
	ErrAlreadyDone     = errors.New("landing effect already has a terminal receipt")
)

// LandingIntent is persisted before an external effect is attempted. Every
// field that can make a receipt unsafe to reuse is part of the identity.
type LandingIntent struct {
	Schema            string     `json:"schema"`
	IntentID          string     `json:"intent_id"`
	OrderID           string     `json:"order_id"`
	OrderRevision     int        `json:"order_revision"`
	AttemptID         string     `json:"attempt_id"`
	CoordinatorEpoch  int64      `json:"coordinator_epoch"`
	Repository        string     `json:"repository"`
	Target            string     `json:"target"`
	ExpectedTip       string     `json:"expected_tip"`
	CandidateSHA      string     `json:"candidate_sha"`
	PriorProofDigest  string     `json:"prior_proof_digest"`
	RequiredMilestone string     `json:"required_milestone"`
	Authority         string     `json:"authority"`
	Operation         string     `json:"operation"`
	CreatedAt         time.Time  `json:"created_at"`
	EffectStartedAt   *time.Time `json:"effect_started_at,omitempty"`
}

type LandingStatus string

const (
	LandingPrepared   LandingStatus = "prepared"
	LandingStarted    LandingStatus = "started"
	LandingApplied    LandingStatus = "applied"
	LandingHeld       LandingStatus = "held"
	LandingUnknown    LandingStatus = "unknown"
	LandingFailed     LandingStatus = "failed"
	LandingCancelled  LandingStatus = "cancelled"
	LandingSuperseded LandingStatus = "superseded"
)

// LandingReceipt is the only record that can qualify a landing. A telemetry
// observation, provider log, or worker claim cannot substitute for it.
type LandingReceipt struct {
	Schema            string        `json:"schema"`
	IntentID          string        `json:"intent_id"`
	OrderID           string        `json:"order_id"`
	OrderRevision     int           `json:"order_revision"`
	AttemptID         string        `json:"attempt_id"`
	CoordinatorEpoch  int64         `json:"coordinator_epoch"`
	Status            LandingStatus `json:"status"`
	Repository        string        `json:"repository"`
	Target            string        `json:"target"`
	ExpectedTip       string        `json:"expected_tip"`
	CandidateSHA      string        `json:"candidate_sha"`
	PriorProofDigest  string        `json:"prior_proof_digest"`
	RequiredMilestone string        `json:"required_milestone"`
	Authority         string        `json:"authority"`
	ProviderReceipt   string        `json:"provider_receipt,omitempty"`
	ObservedTip       string        `json:"observed_tip,omitempty"`
	AppliedTip        string        `json:"applied_tip,omitempty"`
	AncestryVerified  bool          `json:"ancestry_verified"`
	Reason            string        `json:"reason,omitempty"`
	CreatedAt         time.Time     `json:"created_at"`
	FinishedAt        time.Time     `json:"finished_at"`
}

func (s LandingStatus) terminal() bool {
	return s == LandingApplied || s == LandingFailed || s == LandingCancelled || s == LandingSuperseded
}

// LandingTarget is implemented by a host-specific adapter. Readback must be
// authoritative, and Apply must not silently claim success when its reply is
// ambiguous.
type LandingTarget interface {
	Read(ctx context.Context, intent LandingIntent) (TargetState, error)
	Apply(ctx context.Context, intent LandingIntent) (ApplyResult, error)
}

type TargetState struct {
	Tip              string
	Candidate        string
	ProviderReceipt  string
	CandidatePresent bool
	AncestryVerified bool
}

type ApplyResult struct {
	Started         bool
	ProviderReceipt string
	ObservedTip     string
	AppliedTip      string
}

type LandingStore interface {
	PutIntent(context.Context, LandingIntent) error
	GetIntent(context.Context, string) (LandingIntent, error)
	ListPending(context.Context) ([]LandingIntent, error)
	MarkStarted(context.Context, string, time.Time) error
	PutReceipt(context.Context, LandingReceipt) error
	GetReceipt(context.Context, string) (LandingReceipt, error)
}
