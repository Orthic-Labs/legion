package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Orthic-Labs/legion/internal/apple"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("lg-apple", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	input := fs.String("input", "", "")
	inputFile := fs.String("input-file", "", "")
	execute := fs.Bool("execute", false, "")
	policy := fs.String("policy-context", "", "")
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		args = append(append([]string{}, args[1:]...), args[0])
	}
	if err := fs.Parse(args); err != nil || fs.NArg() > 1 {
		fmt.Fprintln(errOut, "Usage: lg-apple [operation] [--input JSON|--input-file FILE] [--execute --policy-context JSON]")
		return 2
	}
	if *input != "" && *inputFile != "" {
		fmt.Fprintln(errOut, "lg-apple: provide at most one input source")
		return 2
	}
	raw := []byte(*input)
	var err error
	if *inputFile != "" {
		raw, err = os.ReadFile(filepath.Clean(*inputFile))
		if err != nil {
			fmt.Fprintln(errOut, "lg-apple: input unreadable")
			return 2
		}
	}
	if *execute {
		var obj map[string]any
		if len(raw) > apple.MaxInput || jsonUnmarshal(raw, &obj) != nil || obj == nil {
			fmt.Fprintln(errOut, "lg-apple: --execute requires JSON object input")
			return 2
		}
		obj["execute"] = true
		if *policy != "" {
			var context map[string]any
			if jsonUnmarshal([]byte(*policy), &context) != nil || context == nil {
				fmt.Fprintln(errOut, "lg-apple: --policy-context requires a JSON object")
				return 2
			}
			obj["policyContext"] = context
		}
		raw, _ = jsonMarshal(obj)
	}
	op := "catalog"
	if fs.NArg() == 1 {
		op = fs.Arg(0)
	}
	if err := apple.Run(context.Background(), op, raw, out); err != nil {
		fmt.Fprintln(errOut, "lg-apple:", err)
		return 1
	}
	return 0
}

// Small indirections keep command parsing testable without exposing internals.
func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }
func jsonMarshal(v any) ([]byte, error)   { return json.Marshal(v) }
