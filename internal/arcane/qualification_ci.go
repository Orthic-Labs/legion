package arcane

import (
	"errors"
	"fmt"
	"strings"
)

// CIJob is the admission identity of one provider run. Coverage is an
// obligation set, not a display label: a replacement may discard the prior
// run only when it covers every obligation of that run.
type CIJob struct {
	ID                string   `json:"id"`
	RequestID         string   `json:"request_id"`
	Owner             string   `json:"owner"`
	Repository        string   `json:"repository"`
	Branch            string   `json:"branch"`
	System            string   `json:"system"`
	Lane              string   `json:"lane"`
	Commit            string   `json:"commit"`
	Tree              string   `json:"tree,omitempty"`
	Target            string   `json:"target,omitempty"`
	Crates            []string `json:"crates,omitempty"`
	Checks            []string `json:"checks,omitempty"`
	Coverage          []string `json:"coverage,omitempty"`
	Consumers         []string `json:"consumers,omitempty"`
	AffectedConsumers []string `json:"affected_consumers,omitempty"`
	LockfileOnly      bool     `json:"lockfile_only"`
	Valid             bool     `json:"valid"`
	AncestryVerified  bool     `json:"ancestry_verified"`
	State             string   `json:"state,omitempty"`
}

type CIReplacementDecision struct {
	Allowed     bool     `json:"allowed"`
	PreserveOld bool     `json:"preserve_old"`
	Reason      string   `json:"reason"`
	Missing     []string `json:"missing,omitempty"`
}

// CIJobCoverageProof is the recovery record required before an old job can be
// considered settled. A provider status without this exact identity is not a
// cancellation or qualification proof.
type CIJobCoverageProof struct {
	ReceiptID string   `json:"receipt_id"`
	RequestID string   `json:"request_id"`
	Commit    string   `json:"commit"`
	Branch    string   `json:"branch"`
	System    string   `json:"system"`
	Lane      string   `json:"lane"`
	Coverage  []string `json:"coverage"`
	Result    string   `json:"result"`
	Recovered bool     `json:"recovered"`
}

type CIReplacementInput struct {
	Prior     CIJob `json:"prior"`
	Candidate CIJob `json:"candidate"`
}

func jobCoverage(j CIJob) []string {
	values := append([]string(nil), j.Coverage...)
	values = append(values, j.Crates...)
	values = append(values, j.Consumers...)
	values = append(values, j.AffectedConsumers...)
	// Checks are included independently. If a package list is supplied, the
	// package obligation and check obligation are both retained; callers may
	// also provide an explicit compound token in Coverage.
	values = append(values, j.Checks...)
	return SortedUnique(values)
}

func containsAll(have, need []string) []string {
	set := map[string]bool{}
	for _, value := range have {
		set[strings.ToLower(value)] = true
	}
	var missing []string
	for _, value := range need {
		if !set[strings.ToLower(value)] {
			missing = append(missing, value)
		}
	}
	return SortedUnique(missing)
}

func sameJobIdentity(a, b CIJob) error {
	fields := [][3]string{
		{"owner", a.Owner, b.Owner}, {"repository", a.Repository, b.Repository},
		{"branch", a.Branch, b.Branch}, {"system", a.System, b.System}, {"lane", a.Lane, b.Lane},
		{"target", a.Target, b.Target},
	}
	for _, field := range fields {
		if strings.TrimSpace(field[1]) == "" || strings.TrimSpace(field[2]) == "" || !strings.EqualFold(strings.TrimSpace(field[1]), strings.TrimSpace(field[2])) {
			return fmt.Errorf("CI replacement %s identity mismatch", field[0])
		}
	}
	return nil
}

// DecideCIReplacement performs the Stage 0 admission check. It never cancels
// a provider run; callers must apply the returned decision to their durable
// coordinator state and retain the old job if the decision is not allowed.
func DecideCIReplacement(old, next CIJob) CIReplacementDecision {
	d := CIReplacementDecision{PreserveOld: true}
	if !old.Valid || !next.Valid {
		d.Reason = "invalid CI request identity"
		return d
	}
	if err := sameJobIdentity(old, next); err != nil {
		d.Reason = err.Error()
		return d
	}
	if strings.TrimSpace(old.RequestID) == "" || strings.TrimSpace(next.RequestID) == "" || strings.TrimSpace(old.Commit) == "" || strings.TrimSpace(next.Commit) == "" {
		d.Reason = "CI request and commit are required"
		return d
	}
	if old.RequestID == next.RequestID {
		d.Reason = "replacement must have a distinct request ID"
		return d
	}
	if old.Commit != next.Commit && !next.AncestryVerified {
		d.Reason = "replacement commit ancestry is not verified"
		return d
	}
	need := jobCoverage(old)
	have := jobCoverage(next)
	if len(need) == 0 {
		d.Reason = "prior CI coverage is missing"
		return d
	}
	d.Missing = containsAll(have, need)
	if len(d.Missing) != 0 {
		d.Reason = "replacement coverage is narrower; preserve outstanding work"
		return d
	}
	if old.LockfileOnly && len(old.AffectedConsumers) != 0 {
		missing := containsAll(have, old.AffectedConsumers)
		if len(missing) != 0 {
			d.Missing, d.Reason = missing, "lockfile consumer coverage is missing; preserve outstanding work"
			return d
		}
	}
	d.Allowed, d.PreserveOld, d.Reason = true, false, "replacement has equivalent or broader verified coverage"
	return d
}

// ValidateCIJobCoverageProof binds recovered provider evidence to its job.
// Failed/interrupted/unknown results preserve the prior obligation.
func ValidateCIJobCoverageProof(job CIJob, proof CIJobCoverageProof) error {
	if !job.Valid {
		return errors.New("invalid CI job")
	}
	if strings.TrimSpace(proof.ReceiptID) == "" || strings.TrimSpace(proof.RequestID) == "" {
		return errors.New("CI proof identity is required")
	}
	if proof.RequestID != job.RequestID || proof.Commit != job.Commit || proof.Branch != job.Branch || proof.System != job.System || proof.Lane != job.Lane {
		return errors.New("CI proof identity mismatch")
	}
	missing := containsAll(proof.Coverage, jobCoverage(job))
	if len(missing) != 0 {
		return fmt.Errorf("CI proof is missing coverage: %s", strings.Join(missing, ", "))
	}
	switch strings.ToLower(strings.TrimSpace(proof.Result)) {
	case "pass", "fail", "cancelled", "interrupted", "unknown", "changed", "refused":
		return nil
	default:
		return fmt.Errorf("invalid CI proof result %q", proof.Result)
	}
}

// SettleCIReplacement preserves prior work for every non-passing candidate.
func SettleCIReplacement(admission CIReplacementDecision, proof CIJobCoverageProof) CIReplacementDecision {
	if !admission.Allowed || !strings.EqualFold(strings.TrimSpace(proof.Result), "pass") {
		admission.Allowed = false
		admission.PreserveOld = true
		if admission.Reason == "" {
			admission.Reason = "replacement did not produce a passing terminal proof"
		}
	}
	return admission
}
