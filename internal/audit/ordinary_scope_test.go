package audit

import (
	"strings"
	"testing"
)

func TestOrdinaryReviewQuestionsUseEveryTopic(t *testing.T) {
	for lens, n := range map[string]int{"reasoning.security": 23, "reasoning.architecture": 9} {
		qs, err := reviewQuestions(lens)
		if err != nil || len(qs) != 1+n {
			t.Fatalf("%s has %d questions: %v", lens, len(qs), err)
		}
	}
	qs, _ := reviewQuestions("reasoning.security")
	if !strings.Contains(strings.Join(qs, " "), "security.ics-ot") {
		t.Fatal("missing specialist topic")
	}
}

func TestUnitScopeCannotExpandARestrictedReview(t *testing.T) {
	files := FrozenFiles{Files: []FrozenFile{{Path: "a", Digest: "abc", Judged: true}, {Path: "b", Digest: "def", Judged: true}}}
	plan := ReviewPlan{Sampled: true, Sample: []string{"a"}, Units: []ReviewUnit{{ID: "u001", Files: []string{"b"}}}}
	if validateReviewPlan(plan, files) == nil {
		t.Fatal("unit outside sample accepted")
	}
	plan.Units[0].Files = []string{"a"}
	if err := validateReviewPlan(plan, files); err != nil {
		t.Fatal(err)
	}
	plan.Units[0].ID = "../escape"
	if validateReviewPlan(plan, files) == nil {
		t.Fatal("unsafe unit id accepted")
	}
}
