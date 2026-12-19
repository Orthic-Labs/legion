package legioncli

import (
	"fmt"
	"io"
	"os/exec"
	"sort"

	"github.com/Orthic-Labs/legion/internal/audit"
)

// runAuditTools lists the tools of the audit's tool table, whether each is on PATH and how to install it.
func runAuditTools(out io.Writer) int {
	fmt.Fprintln(out, "tool\tstate\tinstall")
	for _, tool := range audit.ToolTableInstalls() {
		state := "missing"
		if _, err := exec.LookPath(tool[0]); err == nil {
			state = "found"
		}
		fmt.Fprintf(out, "%s\t%s\t%s\n", tool[0], state, tool[1])
	}
	held := audit.HeldTools()
	ids := make([]string, 0, len(held))
	for id := range held {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		fmt.Fprintf(out, "held: %s: %s\n", id, held[id])
	}
	return 0
}
