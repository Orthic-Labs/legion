package audit

import "testing"

func TestValidateReviewGatherSelection(t *testing.T) {
	valid := []byte(`{"contextRequests":[{"tool":"audit.list_files","arguments":{"prefix":"src"}}]}`)
	if got, err := ValidateReviewGatherSelection(valid); err != nil || len(got.ContextRequests) != 1 {
		t.Fatalf("valid selection rejected: %+v %v", got, err)
	}
	for _, raw := range [][]byte{
		[]byte(`{"contextRequests":[]}`),
		[]byte(`{"contextRequests":[],"noAdditionalContextReason":"  "}`),
		[]byte(`{"contextRequests":[{"tool":"x","arguments":{}}],"extra":true}`),
	} {
		if _, err := ValidateReviewGatherSelection(raw); err == nil {
			t.Errorf("invalid selection accepted: %s", raw)
		}
	}
}

func TestValidateReviewGatherSelectionAllowsEmptyWithReason(t *testing.T) {
	if _, err := ValidateReviewGatherSelection([]byte(`{"contextRequests":[],"noAdditionalContextReason":"mandatory excerpts suffice"}`)); err != nil {
		t.Fatal(err)
	}
}
