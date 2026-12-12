package audit

import (
	"errors"
	"fmt"
	"slices"
)

const (
	ReasoningReceiptSchemaVersion = 1
	ReasoningReceiptKind          = "legion-reasoning-receipt"
)

// ResultSemantics holds what the caller derived from the host result itself,
// independently of the receipt. ResultDigest is the canonical digest of the
// result without its executionReceipt detail; this package does not compute it.
// RequiredGaps are gaps the caller established from the request, such as packet
// or candidate gaps.
type ResultSemantics struct {
	ResultDigest string
	Status       string
	Complete     bool
	Gaps         []string
	RequiredGaps []string
}

func knownProviderStatus(status string) bool {
	switch status {
	case "ok", "complete", "partial", "failed", "cancelled":
		return true
	}
	return false
}

// ValidateReceiptSemantics mirrors the result checks of verify_response in
// native_providers/reasoning/mod.rs. It requires the receipt schema version and
// kind, a non-blank result digest equal to the supplied one, and status,
// complete and gaps equal to the result's. A complete result must carry no
// required gaps and every required gap must appear in the result's gaps. It
// reports every problem and returns nil only when all hold.
//
// Limits: this is structural only. It does not authenticate the receipt,
// compute or verify the canonical digest, validate the result against the
// provider contract, or check delivery evidence, lens schemas or adjudication
// stages. A nil result is not evidence of an executed review.
func ValidateReceiptSemantics(receipt ReasoningReceipt, result ResultSemantics) error {
	var problems []error
	if receipt.SchemaVersion != ReasoningReceiptSchemaVersion {
		problems = append(problems, fmt.Errorf("receipt schema version %d is not %d",
			receipt.SchemaVersion, ReasoningReceiptSchemaVersion))
	}
	if receipt.Kind != ReasoningReceiptKind {
		problems = append(problems, errors.New("receipt kind is not a reasoning receipt"))
	}
	switch {
	case blankReceiptID(result.ResultDigest):
		problems = append(problems, errors.New("expected result digest is blank"))
	case blankReceiptID(receipt.ResultDigest):
		problems = append(problems, errors.New("receipt result digest is blank"))
	case receipt.ResultDigest != result.ResultDigest:
		problems = append(problems, errors.New("receipt result digest does not match result"))
	}
	if !knownProviderStatus(result.Status) {
		problems = append(problems, fmt.Errorf("result status %q is not a known provider status", result.Status))
	}
	if !knownProviderStatus(receipt.Status) {
		problems = append(problems, fmt.Errorf("receipt status %q is not a known provider status", receipt.Status))
	}
	if receipt.Status != result.Status {
		problems = append(problems, errors.New("receipt status does not match result"))
	}
	if result.Complete {
		if result.Status != "ok" && result.Status != "complete" {
			problems = append(problems, fmt.Errorf("complete result has status %q", result.Status))
		}
		if len(result.Gaps) > 0 {
			problems = append(problems, fmt.Errorf("complete result has coverage gaps: %v", result.Gaps))
		}
	}
	if receipt.Complete != result.Complete {
		problems = append(problems, errors.New("receipt complete flag does not match result"))
	}
	if !slices.Equal(receipt.Gaps, result.Gaps) {
		problems = append(problems, errors.New("receipt gaps do not match result"))
	}
	if result.Complete && len(result.RequiredGaps) > 0 {
		problems = append(problems, fmt.Errorf("complete result has required gaps: %v", result.RequiredGaps))
	}
	for _, gap := range result.RequiredGaps {
		if !slices.Contains(result.Gaps, gap) {
			problems = append(problems, fmt.Errorf("result omits required gap %q", gap))
		}
	}
	return errors.Join(problems...)
}
