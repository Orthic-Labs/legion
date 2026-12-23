package audit

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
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
		plan := lensPlans[strings.TrimPrefix(lens, "reasoning.")]
		if err != nil || len(qs) != 1+n+1+len(plan.Cues) {
			t.Fatalf("%s has %d questions: %v", lens, len(qs), err)
		}
	}
	for id, plan := range lensPlans {
		qs, err := reviewQuestions("reasoning." + id)
		if err != nil || !slices.Contains(qs, plan.Question) {
			t.Fatalf("%s lacks its lens plan question: %v", id, err)
		}
		for _, cue := range plan.Cues {
			if strings.Contains(cue, "negative-space") || strings.Contains(cue, "test_skew") || strings.Contains(cue, "unsafe_sites") {
				t.Fatalf("%s carries the retired cue %q", id, cue)
			}
		}
	}
	qs, _ := reviewQuestions("reasoning.security")
	if !strings.Contains(strings.Join(qs, " "), "security.ics-ot") {
		t.Fatal("missing specialist topic")
	}
}

func TestSecurityNotesMatchFrozenQuestionsOrAreAbsent(t *testing.T) {
	qs, err := reviewQuestions("reasoning.security")
	if err != nil {
		t.Fatal(err)
	}
	lens := ReviewLens{ID: "reasoning.security", Questions: qs}
	notes := map[string]string{}
	for _, question := range qs[1:] {
		key, _, _ := strings.Cut(question, " — ")
		if strings.HasPrefix(key, "security.") {
			notes[key] = "No applicable platform in this unit."
		}
	}
	if err := validateTopicNotes(lens, notes); err != nil {
		t.Fatal(err)
	}
	if validateTopicNotes(lens, nil) != nil || validateTopicNotes(ReviewLens{ID: "reasoning.performance"}, notes) == nil {
		t.Fatal("topic notes changed earlier units or credited a different lens")
	}
	delete(notes, "security.credentials")
	notes["security.unknown"] = "invalid"
	if validateTopicNotes(lens, notes) == nil {
		t.Fatal("wrong set of 23 topic notes accepted")
	}
}

func TestPendingUnitRerunUsesTheIngestInterface(t *testing.T) {
	id := "reasoning.correctness"
	scopes := LensScopes{Lenses: map[string]LensScope{id: {Paths: []string{"one.go"}}}}
	p := &ReviewPlan{Lenses: []ReviewLens{{ID: id, Units: []string{"u001"}}}}
	row := settleLensRow(t.TempDir(), CheckRow{ID: id}, scopes, p, nil, map[string]bool{"one.go": true}, false)
	if row.Status != CheckGap || !strings.Contains(row.Close, "u001") || !strings.Contains(row.Close, "legion audit ingest --run <run> --provider "+id+" --result <file>") {
		t.Fatalf("unusable recovery command: %+v", row)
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

func TestResumeAcceptsOnlyRootsOfTheSameRepository(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	linked := filepath.Join(t.TempDir(), "linked")
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Legion", "-c", "user.email=legion@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + filepath.Join(t.TempDir(), "off")}, args...)...)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, b)
		}
	}
	git(root, "init", "-q")
	git(root, "commit", "--allow-empty", "-qm", "fixture")
	git(root, "worktree", "add", "--detach", "-q", linked, "HEAD")
	git(other, "init", "-q")
	if !sameReviewRepository(root, linked) || sameReviewRepository(root, other) || sameReviewRepository(root, filepath.Join(root, ".git")) {
		t.Fatal("incorrect review repository identity")
	}
}
