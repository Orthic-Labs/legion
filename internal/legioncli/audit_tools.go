package legioncli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"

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

// runAuditToolsFetch downloads the pinned JavaScript linters, which the audit then finds without a flag.
func runAuditToolsFetch(args []string, out, errOut io.Writer) int {
	if len(args) != 1 || args[0] != "fetch" {
		fmt.Fprintln(errOut, "Usage: legion audit tools [fetch]")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	code := 0
	for _, linter := range []audit.JSLinter{audit.JSLinterBiome, audit.JSLinterOxlint} {
		file, err := audit.FetchJSDistribution(ctx, linter, nil)
		if err != nil {
			fmt.Fprintf(errOut, "GAP %s: %v\n", linter, err)
			code = 1
			continue
		}
		fmt.Fprintf(out, "FETCHED %s at %s\n", linter, file)
	}
	return code
}
