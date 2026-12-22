package lgtask

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

func critOf(specs ...string) []lifecycle.Criterion {
	var out []lifecycle.Criterion
	for i, s := range specs {
		out = append(out, lifecycle.ParseCriterion(s, i+1))
	}
	return out
}

func TestTaskKindWarningsBindBugsToAReproducerAndFeaturesToMeasurableAcceptance(t *testing.T) {
	tests := []struct {
		name     string
		title    string
		criteria []lifecycle.Criterion
		want     string // substring of the one warning, "" for none
	}{
		{"bug with no criterion", "Fix login crash", nil, "no reproducer criterion"},
		{"bug with only a manual criterion", "Fix login crash", critOf("login works again"), "no reproducer criterion"},
		{"bug with a check command", "Fix login crash", critOf("login works again :: go test ./auth -run TestLogin"), ""},
		{"bug wins over a feature word", "Fix and add login retry", critOf("it retries"), "no reproducer criterion"},
		{"feature with a vague criterion", "Add CSV export", critOf("export is nice"), "no measurable acceptance criterion"},
		{"feature with no criterion", "Add CSV export", nil, "no measurable acceptance criterion"},
		{"feature with a stated threshold", "Add CSV export", critOf("a 10000-row export finishes in under 2 seconds"), ""},
		{"feature with a check command", "Add CSV export", critOf("export exists :: test -f out.csv"), ""},
		{"neither a bug nor a feature", "docs", nil, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := taskKindWarnings(tc.title, tc.criteria)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("warnings = %v, want none", got)
				}
				return
			}
			if len(got) != 1 || !strings.HasPrefix(got[0], "warning: ") || !strings.Contains(got[0], tc.want) {
				t.Fatalf("warnings = %v, want one containing %q", got, tc.want)
			}
		})
	}
}

func TestAnImplicitTaskIsNotWarnedAbout(t *testing.T) {
	task := &lifecycle.Task{Title: "fix/legion-hook-failures", Implicit: true}
	if got := taskWarnings(task); len(got) != 0 {
		t.Fatalf("an implicit task named for its branch has no kind: %v", got)
	}
	task.Implicit = false
	if got := taskWarnings(task); len(got) != 1 {
		t.Fatalf("the same title as a declared task is a bug task: %v", got)
	}
}

func TestTaskNewAndShowWarnButNeverRefuse(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	out := te.mustRun(t, RunTask, "new", "Fix login crash", "--accept", "login works again")
	if !strings.Contains(out, "task ") || !strings.Contains(out, "  warning: a bug task has no reproducer criterion") {
		t.Fatalf("new printed %q", out)
	}
	if show := te.mustRun(t, RunTask, "show"); !strings.Contains(show, "warning: a bug task has no reproducer criterion") {
		t.Fatalf("show printed %q", show)
	}
	var view map[string]any
	if err := json.Unmarshal([]byte(te.mustRun(t, RunTask, "show", "--json")), &view); err != nil {
		t.Fatal(err)
	}
	if w, _ := view["warnings"].([]any); len(w) != 1 {
		t.Fatalf("show --json warnings = %v", view["warnings"])
	}

	te = newTestEnv(t)
	te.repo(t)
	out = te.mustRun(t, RunTask, "new", "Add CSV export", "--accept", "export is nice")
	if !strings.Contains(out, "warning: a feature task has no measurable acceptance criterion") {
		t.Fatalf("new printed %q", out)
	}

	te = newTestEnv(t)
	te.repo(t)
	out = te.mustRun(t, RunTask, "new", "Fix login crash", "--accept", "login works again :: true")
	if strings.Contains(out, "warning") {
		t.Fatalf("a bug task with a reproducer command is not warned: %q", out)
	}
	if show := te.mustRun(t, RunTask, "show", "--json"); strings.Contains(show, "warnings") {
		t.Fatalf("show --json has a warnings key with nothing to warn: %q", show)
	}
}
