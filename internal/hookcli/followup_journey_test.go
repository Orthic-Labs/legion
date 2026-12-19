package hookcli

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/lgtask"
)

func (j *journey) sql(query string, args ...any) {
	j.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(j.project, ".git", "legion", "state.db")+stateWaits)
	if err != nil {
		j.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(query, args...); err != nil {
		j.t.Fatal(err)
	}
}

func (j *journey) followups() string {
	j.t.Helper()
	var out []string
	for _, n := range j.notes() {
		if strings.Contains(n, `"type":"followup"`) && (strings.Contains(n, `"slice"`) || strings.Contains(n, `"criterion"`)) {
			out = append(out, n)
		}
	}
	return strings.Join(out, "\n")
}

func refusedSliceJourney(t *testing.T) *journey {
	t.Helper()
	j := newJourney(t, "claude")
	j.write(".legion/config.json", `{"ladder": {"mode": "local"}}`)
	j.must(lgtask.RunTask, "new", "work", "--accept", "it holds :: git --version")
	j.must(lgtask.RunGuard, "plan", "plan.md")
	j.hook("prompt", map[string]any{"prompt": "start the second slice"})
	has(t, "the edit to a waiting slice's file is refused and logged", j.edit("src/b.go"), "belongs to slice S2")
	j.hook("stop", map[string]any{"last_assistant_message": "Stopped: S2 waits for S1."})
	j.sql("UPDATE events SET ts = ts - 120 WHERE kind = 'cognition'")
	j.hook("prompt", map[string]any{"prompt": "carry on"})
	return j
}

func TestFollowUpNeverCallsAReadySliceProven(t *testing.T) {
	j := refusedSliceJourney(t)
	has(t, "the prerequisite is proven, so S2 is ready and no more", j.must(lgtask.RunVerify, "--slice", "S1"), "slice S1: pass", "ready now: S2")
	j.hook("stop", map[string]any{"last_assistant_message": "S1 is verified. S2 is not verified."})
	got := j.followups()
	has(t, "a slice that is only ready is recorded as unproven", got, `"handler":"edit_guard","type":"followup","trigger":"waiting_slice","slice":"S2"`, `"outcome":"unproven"`)
	lacks(t, "and never as proven", got, `"outcome":"proven"`)
}

func TestFollowUpRecordsProvenOnlyForAnActualPass(t *testing.T) {
	j := refusedSliceJourney(t)
	j.must(lgtask.RunVerify, "--slice", "S1")
	has(t, "the slice itself is verified", j.must(lgtask.RunVerify, "--slice", "S2"), "slice S2: pass")
	j.hook("stop", map[string]any{"last_assistant_message": "Both slices are verified."})
	has(t, "a slice with its own current pass is recorded as proven", j.followups(), `"trigger":"waiting_slice","slice":"S2"`, `"outcome":"proven"`)
}

func TestFollowUpSaysNothingIsProvenWhenThePlanIsGone(t *testing.T) {
	for name, change := range map[string]func(j *journey){
		"no plan is active": func(j *journey) { j.guard("plan_slices", "") },
		"another plan is active": func(j *journey) {
			j.write("plan.md", "# Plan\n\n## Slices\n\n| id | goal | files | needs | depends | parallel | verify | criteria | final |\n|---|---|---|---|---|---|---|---|---|\n"+
				"| S1 | first | `src/a.go` | - | START | no | `git hash-object src/a.go` | ac1 | no |\n| S2 | second | `src/b.go` | `src/a.go` | S1 | no | `git hash-object src/b.go` | - | yes |\n")
			j.must(lgtask.RunGuard, "plan", "plan.md")
			j.must(lgtask.RunVerify, "--slice", "S1")
			j.must(lgtask.RunVerify, "--slice", "S2")
		},
	} {
		t.Run(name, func(t *testing.T) {
			j := refusedSliceJourney(t)
			change(j)
			j.hook("stop", map[string]any{"last_assistant_message": "Not verified."})
			got := j.followups()
			has(t, "the record is tied to the plan the check was made under", got, `"trigger":"waiting_slice","slice":"S2"`, `"outcome":"gone"`)
			lacks(t, "nothing is called proven", got, `"outcome":"proven"`)
		})
	}
}

func TestFollowUpOfACriterionCheckIsTiedToItsTask(t *testing.T) {
	j := newJourney(t, "claude")
	j.write(".legion/config.json", `{"ladder": {"mode": "local"}}`)
	j.must(lgtask.RunTask, "new", "work", "--accept", "it holds :: git hash-object src/a.go")
	j.hook("prompt", map[string]any{"prompt": "change a"})
	j.write("src/a.go", "package src\n\nvar x = 1\n")
	has(t, "the stop names the unproven criterion", j.hook("stop", map[string]any{"last_assistant_message": "Done."}), "Unproven criteria: ac1")
	j.sql("UPDATE events SET ts = ts - 120 WHERE kind = 'cognition'")
	j.hook("prompt", map[string]any{"prompt": "carry on"})
	j.hook("stop", map[string]any{"last_assistant_message": "ac1 was not run. Not verified.", "stop_hook_active": true})
	has(t, "a criterion that still has no pass is unproven", j.followups(), `"trigger":"unproven_criteria","criterion":"ac1","task":"`, `"outcome":"unproven"`)
	lacks(t, "and is not called proven", j.followups(), `"outcome":"proven"`)
}

func criterionCheckJourney(t *testing.T) *journey {
	t.Helper()
	j := newJourney(t, "claude")
	j.write(".legion/config.json", `{"ladder": {"mode": "local"}}`)
	j.must(lgtask.RunTask, "new", "work", "--accept", "it holds :: git hash-object src/a.go")
	j.hook("prompt", map[string]any{"prompt": "change a"})
	j.write("src/a.go", "package src\n\nvar x = 1\n")
	has(t, "the stop names the unproven criterion", j.hook("stop", map[string]any{"last_assistant_message": "Done."}), "Unproven criteria: ac1")
	j.sql("UPDATE events SET ts = ts - 120 WHERE kind = 'cognition'")
	return j
}

func TestFollowUpOfACriterionIsProvenOnlyByItsOwnPass(t *testing.T) {
	j := criterionCheckJourney(t)
	has(t, "the criterion's own command passes", j.must(lgtask.RunVerify), "verified")
	j.hook("prompt", map[string]any{"prompt": "carry on"})
	j.hook("stop", map[string]any{"last_assistant_message": "ac1 passes. Verified."})
	has(t, "a criterion with its own pass on this tree is proven", j.followups(), `"trigger":"unproven_criteria","criterion":"ac1","task":"`, `"outcome":"proven"`)
}

func TestFollowUpOfACriterionWhoseTaskIsDeletedIsGone(t *testing.T) {
	j := criterionCheckJourney(t)
	j.sql("DELETE FROM tasks")
	j.hook("prompt", map[string]any{"prompt": "carry on"})
	j.hook("stop", map[string]any{"last_assistant_message": "Nothing is verified."})
	got := j.followups()
	has(t, "a check whose task no longer exists is gone", got, `"trigger":"unproven_criteria","criterion":"ac1","task":"`, `"outcome":"gone"`)
	lacks(t, "and is not called proven", got, `"outcome":"proven"`)
}
