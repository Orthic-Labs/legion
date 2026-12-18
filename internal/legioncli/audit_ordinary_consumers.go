package legioncli

import (
	"fmt"
	"io"

	"github.com/Orthic-Labs/legion/internal/audit"
)

// verifyOrdinary is legion verify for an unsigned run: it re-derives the verdict and checks the run holds together.
// Exit status: 0 PASS, 1 BLOCK, 2 UNKNOWN, 5 a run that does not hold together.
func verifyOrdinary(run string, out, errOut io.Writer) int {
	report, err := audit.VerifyOrdinaryRun(run)
	if err != nil {
		fmt.Fprintln(errOut, "legion verify:", err)
		return ordinaryIntegrity
	}
	status := "consistent"
	if !report.Intact {
		status = "inconsistent"
	}
	doc := map[string]any{
		"schemaVersion": 1, "kind": "legion-verify", "run": run, "runKind": "ordinary", "signing": "none", "status": status,
		"verdict": report.Verdict, "problems": report.Problems, "drift": report.Drift, "releaseApproval": false,
		"note": "an unsigned ordinary run is evidence for a reader, never release approval",
	}
	if !report.Intact {
		return writeJSONExit(out, doc, ordinaryIntegrity)
	}
	return writeJSONExit(out, doc, ordinaryExit(report.Verdict))
}

// gateOrdinary is legion audit gate for an unsigned run. It never returns eligible: only a signed run can.
func gateOrdinary(run, profile string, out, errOut io.Writer) int {
	report, err := audit.VerifyOrdinaryRun(run)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit gate:", err)
		return gateIntegrity
	}
	reasons := []string{"unsigned-ordinary-run-is-not-release-approval"}
	reasons = append(reasons, report.Problems...)
	for _, p := range report.Drift {
		reasons = append(reasons, "file-changed-since-freeze:"+p)
	}
	verdict, exit := "incomplete", gateIncomplete
	switch {
	case !report.Intact:
		verdict, exit = "integrity-failure", gateIntegrity
	case report.Verdict == audit.VerdictBlock:
		verdict, exit = "blocked-findings", gateBlocked
	}
	doc := map[string]any{
		"schemaVersion": 1, "kind": "audit-gate", "run": run, "verdict": verdict, "requiredProfile": profile,
		"ordinaryVerdict": report.Verdict, "reasons": uniqueStrings(reasons), "signing": "none",
	}
	if writeJSON(out, doc) != 0 {
		return 1
	}
	return exit
}
