package host

import (
	"encoding/json"
	"fmt"
	"io"
)

// RunCLI is `legion host`; args are what follows the subcommand.
func RunCLI(args []string, out, errOut io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(errOut, "usage: legion host discover")
		return 2
	}
	var value any
	switch args[0] {
	case "discover":
		value = Discover(EnvironmentEvidence())
	default:
		fmt.Fprintf(errOut, "unknown command %q\n", args[0])
		return 2
	}
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	fmt.Fprintln(out, string(b))
	return 0
}
