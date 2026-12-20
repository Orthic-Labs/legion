package legioncli

import (
	"fmt"
	"io"
	"os"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func runAuditCandidates(cmd string, args []string, out, errOut io.Writer) int {
	if cmd == "candidates" {
		run, _, code := ordinaryArgs(cmd, args, errOut)
		if code != 0 {
			return code
		}
		r, err := audit.ComputeOrdinaryRun(run)
		if err != nil {
			fmt.Fprintln(errOut, "legion audit candidates:", err)
			return ordinaryIntegrity
		}
		tasks := r.Pending
		if tasks == nil {
			tasks = []audit.ObservationTask{}
		}
		return writeJSONExit(out, map[string]any{"kind": "legion-observation-tasks", "schemaVersion": 1, "run": run, "tasks": tasks, "recorded": len(r.Decisions)}, 0)
	}
	run, flags, code := ordinaryArgs(cmd, args, errOut, "--result")
	if code != 0 {
		return code
	}
	if len(flags["--result"]) != 1 {
		fmt.Fprintln(errOut, "legion audit adjudicate requires exactly one --result <file>")
		return 2
	}
	raw, err := os.ReadFile(flags["--result"][0])
	if err != nil {
		fmt.Fprintln(errOut, "legion audit adjudicate:", err)
		return 1
	}
	n, err := audit.IngestObservationDecisions(run, raw)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit adjudicate:", err)
		return 2
	}
	return writeJSONExit(out, map[string]any{"kind": "legion-observation-ingest", "schemaVersion": 1, "run": run, "recorded": n}, 0)
}
