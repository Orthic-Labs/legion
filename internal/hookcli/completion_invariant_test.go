package hookcli

import (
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

// The end of a turn works out no rung, criterion or lifecycle state (owner
// decision L7 and L8, C04 22D-2, 22D-3). legion verify and legion task do, when
// someone runs them, and their answer is unchanged.
func TestOnlyACommandJudgesACriterion(t *testing.T) {
	j := docsJourney(t, `{"ladder": {"mode": "local"}, `+journeyLightGate+`}`, "the page is right :: exit 1")
	quiet := func(what string) {
		t.Helper()
		lacks(t, what, j.hook("stop", map[string]any{"last_assistant_message": "Done."}), "criteri", "unproven", "lifecycle", `"decision":"block"`)
	}
	quiet("nothing was verified")
	lacks(t, "the stop moved no state", j.must(lgtask.RunTask, "show"), "implemented")
	code, out := j.cli(lgtask.RunVerify)
	has(t, "the criterion's own command ran and failed", out, "depth: L0", "R0 pass", "ac1: not-run -> fail")
	if code != 1 {
		t.Fatalf("exit %d: %s", code, out)
	}
	quiet("a criterion failed")
	lacks(t, "the task is not complete", j.must(lgtask.RunTask, "show"), "state: complete", "state: verified")
}

func TestCloseDoesNotTrustACompleteStateWithoutCriterionProof(t *testing.T) {
	j := docsJourney(t, `{"ladder": {"mode": "local"}, `+journeyLightGate+`}`, "the page is right :: git hash-object README.md")
	has(t, "the criterion ran on its own and passed", j.must(lgtask.RunVerify), "depth: L0", "ac1: not-run -> pass", "lifecycle: complete")
	j.sql("DELETE FROM evidence_entries")
	if code, out := j.cli(lgtask.RunTask, "close"); code == 0 || !strings.Contains(out, "no pass of its own is recorded for ac1") {
		t.Fatalf("close accepted it: %d %s", code, out)
	}
}
