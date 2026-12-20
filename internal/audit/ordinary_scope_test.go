package audit

import (
	"context"
	"strings"
	"testing"
)

func TestOrdinarySelectionNeverSealsAPlan(t *testing.T) {
	root := repoFixture(t, map[string]string{"scripts/lint.sh": "#!/bin/sh\necho ok\n", "main.go": "package main\n"})
	plain, err := CompileOrdinaryScope(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(plain.Key) != 0 || plain.RunID != "" || plain.Sealed.Signature != "" || len(plain.Sealed.Raw) != 0 || len(plain.ProviderInputs()) == 0 {
		t.Fatal("ordinary scope produced a signed artifact")
	}
	release, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	defer clear(release.Key)
	if len(release.Key) == 0 || release.Sealed.Signature == "" || VerifySealedPlan(release.ProviderInputs(), release.Key) != nil {
		t.Fatal("release plan lost its authentication")
	}
	if strings.Join(plain.Selected, ",") != strings.Join(release.Selected, ",") {
		t.Fatal("the ordinary selector lost providers")
	}
}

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
