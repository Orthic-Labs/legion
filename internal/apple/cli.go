package apple

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// RunCLI is `legion apple`; args are what follows the subcommand. The operation
// may stand before or after the flags.
func RunCLI(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("legion apple", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	input := fs.String("input", "", "")
	inputFile := fs.String("input-file", "", "")
	execute := fs.Bool("execute", false, "")
	policy := fs.String("policy-context", "", "")
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		args = append(append([]string{}, args[1:]...), args[0])
	}
	if err := fs.Parse(args); err != nil || fs.NArg() > 1 {
		fmt.Fprintln(errOut, "Usage: legion apple [operation] [--input JSON|--input-file FILE] [--execute --policy-context JSON]")
		return 2
	}
	if *input != "" && *inputFile != "" {
		fmt.Fprintln(errOut, "legion apple: provide at most one input source")
		return 2
	}
	raw := []byte(*input)
	var err error
	if *inputFile != "" {
		raw, err = os.ReadFile(filepath.Clean(*inputFile))
		if err != nil {
			fmt.Fprintln(errOut, "legion apple: input unreadable")
			return 2
		}
	}
	if *execute {
		var obj map[string]any
		if len(raw) > MaxInput || json.Unmarshal(raw, &obj) != nil || obj == nil {
			fmt.Fprintln(errOut, "legion apple: --execute requires JSON object input")
			return 2
		}
		obj["execute"] = true
		if *policy != "" {
			var policyCtx map[string]any
			if json.Unmarshal([]byte(*policy), &policyCtx) != nil || policyCtx == nil {
				fmt.Fprintln(errOut, "legion apple: --policy-context requires a JSON object")
				return 2
			}
			obj["policyContext"] = policyCtx
		}
		raw, _ = json.Marshal(obj)
	}
	op := "catalog"
	if fs.NArg() == 1 {
		op = fs.Arg(0)
	}
	if err := Run(context.Background(), op, raw, out); err != nil {
		fmt.Fprintln(errOut, "legion apple:", err)
		return 1
	}
	return 0
}
