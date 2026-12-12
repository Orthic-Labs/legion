package audit

import (
	"bytes"
	"errors"
	"fmt"
)

// CompareProviderResult checks a raw Rust ProviderResult against a supplied raw
// ReasoningReceipt and the identities the caller obtained independently.
//
// It strictly decodes the result (DecodeProviderResultWire) and the receipt
// (DecodeReasoningReceipt); requires the result's provider to equal
// expected.ProviderID; binds the receipt to expected (BindReasoningReceipt);
// removes details.executionReceipt from the result and computes the canonical
// digest of what remains; requires the receipt's result digest, status,
// complete flag and gaps to match the result (ValidateReceiptSemantics);
// validates status, complete and coverage against the expected denominator
// digest and count (ValidateResultCoverage); and, when the result embeds an
// executionReceipt, requires its canonical form to equal the canonical form of
// the supplied receipt. Every problem found after both documents decode is
// reported together.
//
// Limits: structural only. It does not verify the receipt's authentication, any
// MAC or signature, or who produced either document; it does not prove any item
// was examined or that a review ran. nil is not evidence of execution.
func CompareProviderResult(raw, receiptRaw []byte, expected ReceiptExpectation) error {
	wire, err := DecodeProviderResultWire(raw)
	if err != nil {
		return err
	}
	receipt, err := DecodeReasoningReceipt(receiptRaw)
	if err != nil {
		return fmt.Errorf("supplied receipt: %w", err)
	}

	var problems []error
	switch {
	case blankReceiptID(expected.ProviderID):
		problems = append(problems, errors.New("expected provider id is blank"))
	case wire.ProviderID != expected.ProviderID:
		problems = append(problems, fmt.Errorf("result provider %q does not match expected %q",
			wire.ProviderID, expected.ProviderID))
	}
	if err := BindReasoningReceipt(receipt, expected); err != nil {
		problems = append(problems, err)
	}

	digest, err := canonicalResultDigest(wire.StrippedRaw)
	if err != nil {
		problems = append(problems, fmt.Errorf("result digest: %w", err))
	} else if err := ValidateReceiptSemantics(receipt, ResultSemantics{
		ResultDigest: digest,
		Status:       wire.Status,
		Complete:     wire.Complete,
		Gaps:         wire.Gaps,
	}); err != nil {
		problems = append(problems, err)
	}

	if err := ValidateResultCoverage(wire.Coverage, wire.Complete, wire.Status, wire.Gaps, CoverageExpectation{
		DenominatorDigest: expected.DenominatorDigest,
		Expected:          expected.DenominatorCount,
	}); err != nil {
		problems = append(problems, err)
	}

	if wire.HasExecutionReceipt {
		embedded, err1 := canonicalResultJSON(wire.ExecutionReceipt)
		supplied, err2 := canonicalResultJSON(receiptRaw)
		switch {
		case err1 != nil:
			problems = append(problems, fmt.Errorf("embedded receipt: %w", err1))
		case err2 != nil:
			problems = append(problems, fmt.Errorf("supplied receipt: %w", err2))
		case !bytes.Equal(embedded, supplied):
			problems = append(problems, errors.New("embedded executionReceipt conflicts with supplied receipt"))
		}
	}
	return errors.Join(problems...)
}
