package audit

import (
	"strings"
	"testing"
)

func bindingFixture() (ReasoningReceipt, ReceiptExpectation) {
	receipt := ReasoningReceipt{
		ReceiptID:           "receipt-1",
		RequestID:           "req-1",
		ProviderID:          "provider-1",
		Contract:            "contract-1",
		PlanDigest:          "plan-digest",
		PlanSignature:       "plan-sig",
		RepositoryID:        "repo-1",
		InventoryGeneration: "gen-1",
		InventoryDigest:     "inv-digest",
		DenominatorDigest:   "den-digest",
		DenominatorCount:    7,
	}
	expected := ReceiptExpectation{
		RequestID:           "req-1",
		ProviderID:          "provider-1",
		RepositoryID:        "repo-1",
		Contract:            "contract-1",
		PlanDigest:          "plan-digest",
		PlanSignature:       "plan-sig",
		InventoryGeneration: "gen-1",
		InventoryDigest:     "inv-digest",
		DenominatorDigest:   "den-digest",
		DenominatorCount:    7,
	}
	return receipt, expected
}

func TestBindReasoningReceiptMatches(t *testing.T) {
	receipt, expected := bindingFixture()
	if err := BindReasoningReceipt(receipt, expected); err != nil {
		t.Fatalf("matching receipt rejected: %v", err)
	}
}

func TestBindReasoningReceiptMismatches(t *testing.T) {
	cases := map[string]struct {
		mutate func(*ReasoningReceipt)
		want   string
	}{
		"request":     {func(r *ReasoningReceipt) { r.RequestID = "req-2" }, "request id"},
		"provider":    {func(r *ReasoningReceipt) { r.ProviderID = "other" }, "provider id"},
		"repository":  {func(r *ReasoningReceipt) { r.RepositoryID = "other" }, "repository id"},
		"contract":    {func(r *ReasoningReceipt) { r.Contract = "other" }, "contract"},
		"planDigest":  {func(r *ReasoningReceipt) { r.PlanDigest = "other" }, "plan digest"},
		"planSig":     {func(r *ReasoningReceipt) { r.PlanSignature = "other" }, "plan signature"},
		"generation":  {func(r *ReasoningReceipt) { r.InventoryGeneration = "gen-2" }, "inventory generation"},
		"inventory":   {func(r *ReasoningReceipt) { r.InventoryDigest = "other" }, "inventory digest"},
		"denomDigest": {func(r *ReasoningReceipt) { r.DenominatorDigest = "other" }, "denominator digest"},
		"denomCount":  {func(r *ReasoningReceipt) { r.DenominatorCount = 8 }, "denominator count"},
		"paddedExact": {func(r *ReasoningReceipt) { r.RequestID = " req-1" }, "request id"},
		"caseExact":   {func(r *ReasoningReceipt) { r.RepositoryID = "REPO-1" }, "repository id"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			receipt, expected := bindingFixture()
			tc.mutate(&receipt)
			err := BindReasoningReceipt(receipt, expected)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error mentioning %q, got %v", tc.want, err)
			}
		})
	}
}

func TestBindReasoningReceiptBlankIdentities(t *testing.T) {
	receipt, expected := bindingFixture()
	receipt.ReceiptID = "  "
	if err := BindReasoningReceipt(receipt, expected); err == nil || !strings.Contains(err.Error(), "receipt id is blank") {
		t.Fatalf("blank receipt id accepted: %v", err)
	}

	receipt, expected = bindingFixture()
	receipt.PlanSignature, expected.PlanSignature = "", ""
	if err := BindReasoningReceipt(receipt, expected); err == nil || !strings.Contains(err.Error(), "expected plan signature is blank") {
		t.Fatalf("blank matching signatures accepted: %v", err)
	}

	receipt, expected = bindingFixture()
	receipt.Contract = "\t"
	if err := BindReasoningReceipt(receipt, expected); err == nil || !strings.Contains(err.Error(), "receipt contract is blank") {
		t.Fatalf("blank receipt contract accepted: %v", err)
	}
}

func TestBindReasoningReceiptZeroValuesRejected(t *testing.T) {
	err := BindReasoningReceipt(ReasoningReceipt{}, ReceiptExpectation{})
	if err == nil {
		t.Fatal("zero receipt and expectation accepted")
	}
}

func TestBindReasoningReceiptReportsAllMismatches(t *testing.T) {
	receipt, expected := bindingFixture()
	receipt.RequestID = "x"
	receipt.DenominatorCount = 0
	err := BindReasoningReceipt(receipt, expected)
	if err == nil || !strings.Contains(err.Error(), "request id") || !strings.Contains(err.Error(), "denominator count") {
		t.Fatalf("expected both mismatches, got %v", err)
	}
}
