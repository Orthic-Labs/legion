package audit

import (
	"errors"
	"fmt"
	"strings"
)

// ReceiptExpectation holds identities the caller obtained independently of the
// receipt, such as from the request it issued and its own inventory.
type ReceiptExpectation struct {
	RequestID           string
	ProviderID          string
	RepositoryID        string
	Contract            string
	PlanDigest          string
	PlanSignature       string
	InventoryGeneration string
	InventoryDigest     string
	DenominatorDigest   string
	DenominatorCount    uint64
}

// BindReasoningReceipt compares the decoded receipt's request, provider,
// repository, contract, plan, generation, inventory and denominator fields to
// the expectation by exact string and integer equality. Every expected string
// and the receipt's own ReceiptID must be non-blank. It reports every
// mismatch and returns nil only when all match.
//
// Limits: this is structural only. It does not authenticate the receipt,
// compute or check any digest, check result digest, status, completeness or
// gaps, check schema version or kind, or prove the expectation is itself
// trustworthy. A nil result is not evidence of an executed review.
func BindReasoningReceipt(receipt ReasoningReceipt, expected ReceiptExpectation) error {
	var problems []error
	if blankReceiptID(receipt.ReceiptID) {
		problems = append(problems, errors.New("receipt id is blank"))
	}
	strs := []struct {
		name, got, want string
	}{
		{"request id", receipt.RequestID, expected.RequestID},
		{"provider id", receipt.ProviderID, expected.ProviderID},
		{"repository id", receipt.RepositoryID, expected.RepositoryID},
		{"contract", receipt.Contract, expected.Contract},
		{"plan digest", receipt.PlanDigest, expected.PlanDigest},
		{"plan signature", receipt.PlanSignature, expected.PlanSignature},
		{"inventory generation", receipt.InventoryGeneration, expected.InventoryGeneration},
		{"inventory digest", receipt.InventoryDigest, expected.InventoryDigest},
		{"denominator digest", receipt.DenominatorDigest, expected.DenominatorDigest},
	}
	for _, field := range strs {
		if blankReceiptID(field.want) {
			problems = append(problems, fmt.Errorf("expected %s is blank", field.name))
			continue
		}
		if blankReceiptID(field.got) {
			problems = append(problems, fmt.Errorf("receipt %s is blank", field.name))
			continue
		}
		if field.got != field.want {
			problems = append(problems, fmt.Errorf("receipt %s does not match expected", field.name))
		}
	}
	if receipt.DenominatorCount != expected.DenominatorCount {
		problems = append(problems, fmt.Errorf("receipt denominator count %d does not match expected %d",
			receipt.DenominatorCount, expected.DenominatorCount))
	}
	return errors.Join(problems...)
}

func blankReceiptID(value string) bool {
	return strings.TrimSpace(value) == ""
}
