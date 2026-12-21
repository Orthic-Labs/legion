package legioncli

import (
	"context"
	"fmt"
	"io"

	"github.com/Orthic-Labs/legion/internal/audit"
)

// runAuditTools lists the tools of the audit's tool table, whether the audit qualifies each on PATH and how to install it.
func runAuditTools(out io.Writer) int {
	fmt.Fprintln(out, "tool\tstate\tinstall")
	for _, tool := range audit.ToolTableInstalls() {
		state := "missing"
		if audit.ToolQualifiedOnPath(context.Background(), tool[0]) {
			state = "found"
		}
		fmt.Fprintf(out, "%s\t%s\t%s\n", tool[0], state, tool[1])
	}
	for _, id := range audit.GateReportChecks() {
		fmt.Fprintf(out, "import: %s\tgate artifact audit/%s.json\n", id, id)
	}
	return 0
}
