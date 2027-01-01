package arcane

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// JudgeSpec binds an independent mechanical check to the attempt it judges.
type JudgeSpec struct {
	CheckID       string
	OrderID       string
	OrderRevision int
	AttemptID     string
	Candidate     Candidate
	Baseline      string
	Host          Host
	Dir           string
	Command       []string
	Timeout       time.Duration
	AllowedWrites []string
	Env           []string `json:"-"`
}

type JudgeReceipt struct {
	CheckID       string        `json:"check_id"`
	OrderID       string        `json:"order_id"`
	OrderRevision int           `json:"order_revision"`
	AttemptID     string        `json:"attempt_id"`
	Candidate     Candidate     `json:"candidate"`
	Baseline      string        `json:"baseline,omitempty"`
	Result        string        `json:"result"` // pass, fail, blocked, not-run
	HostResult    CommandResult `json:"host_result"`
	Reason        string        `json:"reason,omitempty"`
}

// Judge executes a fixed check outside worker control and binds its receipt to
// the exact candidate. A pass is only a mechanical check result. The
// coordinator must still verify current revision, lease and dependency state.
func Judge(ctx context.Context, s JudgeSpec) JudgeReceipt {
	r := JudgeReceipt{CheckID: s.CheckID, OrderID: s.OrderID, OrderRevision: s.OrderRevision, AttemptID: s.AttemptID, Candidate: s.Candidate, Baseline: s.Baseline, Result: "not-run"}
	if strings.TrimSpace(s.CheckID) == "" || strings.TrimSpace(s.OrderID) == "" || s.OrderRevision < 1 || strings.TrimSpace(s.AttemptID) == "" || s.Candidate.Commit == "" || s.Dir == "" || len(s.Command) == 0 {
		r.Result = "blocked"
		r.Reason = "incomplete judge binding"
		return r
	}
	if err := checkScope(s.Candidate.Files, s.AllowedWrites); err != nil {
		r.Result = "blocked"
		r.Reason = err.Error()
		return r
	}
	if s.Baseline != "" && s.Candidate.Base != s.Baseline {
		r.Result = "blocked"
		r.Reason = "candidate baseline mismatch"
		return r
	}
	// Do not trust a worker-provided diff or tree. Reconstruct the candidate
	// from the actual scratch worktree before and after the independent check.
	current, err := captureCandidate(s.Dir, s.Candidate.Base, s.AllowedWrites)
	if err != nil {
		r.Result = "blocked"
		r.Reason = fmt.Sprintf("candidate before judge: %v", err)
		return r
	}
	if !sameCandidate(current, s.Candidate) {
		r.Result = "blocked"
		r.Reason = "candidate identity changed before judge"
		return r
	}
	h := s.Host
	if !h.Valid() {
		r.Result = "blocked"
		r.Reason = "invalid judge host"
		return r
	}
	host := runHostCheck(ctx, h, s.Dir, s.Command, s.Env, s.Timeout)
	r.HostResult = host
	after, afterErr := captureCandidate(s.Dir, s.Candidate.Base, s.AllowedWrites)
	if afterErr != nil {
		r.Result = "blocked"
		r.Reason = fmt.Sprintf("candidate after judge: %v", afterErr)
		return r
	}
	if !sameCandidate(after, s.Candidate) {
		r.Result = "blocked"
		r.Reason = "judge changed candidate identity"
		return r
	}
	if err := HostReceipt(host, h, s.Command); err != nil {
		r.Result = "blocked"
		r.Reason = err.Error()
		return r
	}
	switch host.State {
	case "pass":
		r.Result = "pass"
	case "fail":
		r.Result = "fail"
		r.Reason = host.Reason
	case "cancelled":
		r.Result = "not-run"
		r.Reason = host.Reason
	default:
		r.Result = "blocked"
		r.Reason = "host result unknown"
	}
	return r
}

func sameCandidate(a, b Candidate) bool {
	if a.Base != b.Base || a.Commit != b.Commit || a.Tree != b.Tree || len(a.Files) != len(b.Files) {
		return false
	}
	for i := range a.Files {
		if a.Files[i] != b.Files[i] {
			return false
		}
	}
	return true
}

func ValidateReceipt(r JudgeReceipt, expected JudgeSpec) error {
	if r.CheckID != expected.CheckID || r.OrderID != expected.OrderID || r.OrderRevision != expected.OrderRevision || r.AttemptID != expected.AttemptID {
		return fmt.Errorf("judge receipt identity mismatch")
	}
	if r.Candidate.Commit != expected.Candidate.Commit || r.Candidate.Tree != expected.Candidate.Tree {
		return fmt.Errorf("judge receipt candidate mismatch")
	}
	if r.Result != "pass" && r.Result != "fail" && r.Result != "blocked" && r.Result != "not-run" {
		return fmt.Errorf("invalid judge result %q", r.Result)
	}
	return nil
}
