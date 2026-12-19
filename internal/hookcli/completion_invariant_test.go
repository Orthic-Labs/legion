package hookcli

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/lgtask"
)

const journeyLightGate = `"verify": {"commands": [{"name": "lint", "cmd": "exit 0", "rung": 0, "compiles": false}]}`

func docsJourney(t *testing.T, config, accept string) *journey {
	t.Helper()
	j := newJourney(t, "claude")
	j.write(".legion/config.json", config)
	j.must(lgtask.RunTask, "new", "docs", "--accept", accept)
	j.hook("prompt", map[string]any{"prompt": "fix the page"})
	j.write("README.md", "one line of documentation\n")
	return j
}

func TestStopNamesAnUnprovenCriterionWhenTheRungIsGreen(t *testing.T) {
	for name, config := range map[string]string{
		"legacy configuration": `{` + journeyLightGate + `}`,
		"cognition turned off": `{"cognition": {"enabled": false}, ` + journeyLightGate + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			j := docsJourney(t, config, "the page is right :: exit 1")
			code, out := j.cli(lgtask.RunVerify)
			has(t, "the rung is green and the criterion never ran", out, "depth: L0", "R0 pass", "ac1: not-run -> blocked", "lifecycle: active")
			if code == 0 {
				t.Fatalf("lg-verify was satisfied: %s", out)
			}
			first := j.hook("stop", map[string]any{"last_assistant_message": "Done."})
			has(t, "a green rung does not hide the criterion", first, `Unproven criteria: ac1 \"the page is right\" (blocked)`)
			lacks(t, "and the turn is not reopened for it", first, `"decision":"block"`)
			second := j.hook("stop", map[string]any{"last_assistant_message": "ac1 is blocked: its command cannot start here. Not verified.", "stop_hook_active": true})
			has(t, "the list is still shown on the next stop", second, `Unproven criteria: ac1`)
			lacks(t, "one reopen and no loop", second, `"decision":"block"`)
			lacks(t, "and none on a later stop of the same turn", j.hook("stop", map[string]any{"last_assistant_message": "Not verified.", "stop_hook_active": true}), `"decision":"block"`)
			lacks(t, "the task is still not complete", j.must(lgtask.RunTask, "show"), "state: complete", "state: verified")
		})
	}
}

func TestStopNamesAFailedCriterionOfAnR0OnlyTask(t *testing.T) {
	j := docsJourney(t, `{"ladder": {"mode": "local"}, `+journeyLightGate+`}`, "the page is right :: exit 1")
	code, out := j.cli(lgtask.RunVerify)
	has(t, "the criterion's own command ran and failed", out, "depth: L0", "R0 pass", "ac1: not-run -> fail")
	if code != 1 {
		t.Fatalf("exit %d: %s", code, out)
	}
	stop := j.hook("stop", map[string]any{"last_assistant_message": "Done."})
	has(t, "the stop names it", stop, `ac1 \"the page is right\" (fail)`)
	lacks(t, "the task is not complete", j.must(lgtask.RunTask, "show"), "state: complete", "state: verified")
}

func TestStopIsQuietWhenEachCriterionHasItsOwnPass(t *testing.T) {
	j := docsJourney(t, `{"ladder": {"mode": "local"}, `+journeyLightGate+`}`, "the page is right :: git hash-object README.md")
	has(t, "the criterion ran on its own and passed", j.must(lgtask.RunVerify), "depth: L0", "ac1: not-run -> pass", "lifecycle: complete")
	lacks(t, "nothing is open", j.hook("stop", map[string]any{"last_assistant_message": "Done."}), "criteria", `"decision":"block"`)
}

func TestStopDoesNotTrustACompleteStateWithoutCriterionProof(t *testing.T) {
	j := docsJourney(t, `{"ladder": {"mode": "local"}, `+journeyLightGate+`}`, "the page is right :: git hash-object README.md")
	j.must(lgtask.RunVerify)
	db, err := sql.Open("sqlite", filepath.Join(j.project, ".git", "legion", "state.db")+stateWaits)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM evidence_entries"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	stop := j.hook("stop", map[string]any{"last_assistant_message": "Done."})
	has(t, "a complete state on record is not proof of a criterion", stop, "Unproven criteria: ac1", "(lifecycle: complete)")
	lacks(t, "a state that is left by its own transition is not reopened", stop, `"decision":"block"`)
	if code, out := j.cli(lgtask.RunTask, "close"); code == 0 || !strings.Contains(out, "no pass of its own is recorded for ac1") {
		t.Fatalf("close accepted it: %d %s", code, out)
	}
}
