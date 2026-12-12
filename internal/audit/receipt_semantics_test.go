package audit

import (
	"strings"
	"testing"
)

func semanticsFixture() (ReasoningReceipt, ResultSemantics) {
	receipt := ReasoningReceipt{
		SchemaVersion: 1,
		Kind:          "legion-reasoning-receipt",
		ResultDigest:  "sha256:abc",
		Status:        "partial",
		Complete:      false,
		Gaps:          []string{"g1", "g2"},
	}
	result := ResultSemantics{
		ResultDigest: "sha256:abc",
		Status:       "partial",
		Gaps:         []string{"g1", "g2"},
		RequiredGaps: []string{"g2"},
	}
	return receipt, result
}

func TestValidateReceiptSemanticsAccepts(t *testing.T) {
	receipt, result := semanticsFixture()
	if err := ValidateReceiptSemantics(receipt, result); err != nil {
		t.Fatal(err)
	}
}

func TestValidateReceiptSemanticsRejects(t *testing.T) {
	cases := map[string]struct {
		mutate func(*ReasoningReceipt, *ResultSemantics)
		want   string
	}{
		"version":      {func(r *ReasoningReceipt, _ *ResultSemantics) { r.SchemaVersion = 2 }, "schema version"},
		"kind":         {func(r *ReasoningReceipt, _ *ResultSemantics) { r.Kind = "other" }, "kind"},
		"digest":       {func(r *ReasoningReceipt, _ *ResultSemantics) { r.ResultDigest = "sha256:def" }, "result digest does not match"},
		"blank digest": {func(r *ReasoningReceipt, _ *ResultSemantics) { r.ResultDigest = " " }, "receipt result digest is blank"},
		"blank want":   {func(_ *ReasoningReceipt, s *ResultSemantics) { s.ResultDigest = "" }, "expected result digest is blank"},
		"status":       {func(r *ReasoningReceipt, _ *ResultSemantics) { r.Status = "complete" }, "status"},
		"complete":     {func(r *ReasoningReceipt, _ *ResultSemantics) { r.Complete = true }, "complete flag"},
		"blank status both": {func(r *ReasoningReceipt, s *ResultSemantics) {
			r.Status, s.Status = "", ""
		}, "not a known provider status"},
		"unknown status both": {func(r *ReasoningReceipt, s *ResultSemantics) {
			r.Status, s.Status = "passed", "passed"
		}, "not a known provider status"},
		"unknown receipt status only": {func(r *ReasoningReceipt, _ *ResultSemantics) { r.Status = "Partial" }, "receipt status"},
		"complete with partial status": {func(r *ReasoningReceipt, s *ResultSemantics) {
			r.Complete, s.Complete = true, true
			r.Gaps, s.Gaps, s.RequiredGaps = nil, nil, nil
		}, "complete result has status"},
		"complete with failed status": {func(r *ReasoningReceipt, s *ResultSemantics) {
			r.Status, s.Status = "failed", "failed"
			r.Complete, s.Complete = true, true
			r.Gaps, s.Gaps, s.RequiredGaps = nil, nil, nil
		}, "complete result has status"},
		"complete with gaps": {func(r *ReasoningReceipt, s *ResultSemantics) {
			r.Status, s.Status = "complete", "complete"
			r.Complete, s.Complete = true, true
			s.RequiredGaps = nil
		}, "complete result has coverage gaps"},
		"gaps order":   {func(r *ReasoningReceipt, _ *ResultSemantics) { r.Gaps = []string{"g2", "g1"} }, "gaps do not match"},
		"gaps missing": {func(r *ReasoningReceipt, _ *ResultSemantics) { r.Gaps = nil }, "gaps do not match"},
		"required omitted": {func(r *ReasoningReceipt, s *ResultSemantics) {
			r.Gaps, s.Gaps = []string{"g1"}, []string{"g1"}
		}, "omits required gap"},
		"complete with required": {func(r *ReasoningReceipt, s *ResultSemantics) {
			r.Complete, s.Complete = true, true
		}, "complete result has required gaps"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			receipt, result := semanticsFixture()
			tc.mutate(&receipt, &result)
			err := ValidateReceiptSemantics(receipt, result)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestValidateReceiptSemanticsCompleteWithoutGaps(t *testing.T) {
	receipt, result := semanticsFixture()
	receipt.Complete, result.Complete = true, true
	receipt.Status, result.Status = "complete", "complete"
	receipt.Gaps, result.Gaps, result.RequiredGaps = nil, []string{}, nil
	if err := ValidateReceiptSemantics(receipt, result); err != nil {
		t.Fatal(err)
	}
}
