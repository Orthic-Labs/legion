package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const usage = "Usage: lg-audit-run --root DIR --plan FILE --inventory FILE --out FILE [--shellcheck PATH] [--expected FILE]\n"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("lg-audit-run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("root", "", "")
	planPath := fs.String("plan", "", "")
	invPath := fs.String("inventory", "", "")
	outPath := fs.String("out", "", "")
	tool := fs.String("shellcheck", "shellcheck", "")
	timeout := fs.Duration("timeout", 5*time.Minute, "")
	expectedPath := fs.String("expected", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *root == "" || *planPath == "" || *invPath == "" || *outPath == "" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	plan, err := os.ReadFile(*planPath)
	if err != nil {
		fmt.Fprintln(stderr, "lg-audit-run: plan unreadable")
		return 2
	}
	inv, err := os.ReadFile(*invPath)
	if err != nil {
		fmt.Fprintln(stderr, "lg-audit-run: inventory unreadable")
		return 2
	}
	var expected []byte
	if *expectedPath != "" {
		expected, err = os.ReadFile(*expectedPath)
		if err != nil {
			fmt.Fprintln(stderr, "lg-audit-run: expected report unreadable")
			return 2
		}
	}
	if *timeout <= 0 {
		fmt.Fprintln(stderr, "lg-audit-run: timeout must be positive")
		return 2
	}
	res, err := audit.RunShellCheck(context.Background(), audit.ShellRunConfig{Root: *root, Plan: plan, Inventory: inv, ShellCheck: *tool, ExpectedJSON: expected, Timeout: *timeout})
	if err != nil {
		fmt.Fprintln(stderr, "lg-audit-run: rejected audit input")
		return 2
	}
	raw, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return 2
	}
	raw = append(raw, '\n')
	file, err := os.OpenFile(*outPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		fmt.Fprintln(stderr, "lg-audit-run: output must be a new file")
		return 2
	}
	_, writeErr := file.Write(raw)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		fmt.Fprintln(stderr, "lg-audit-run: report cannot be written")
		return 2
	}
	check, err := os.ReadFile(filepath.Clean(*outPath))
	if err != nil {
		return 2
	}
	if _, err = audit.VerifyShellRunReport(check); err != nil || !bytes.Equal(check, raw) {
		fmt.Fprintln(stderr, "lg-audit-run: report verification failed")
		return 2
	}
	if _, err := stdout.Write(raw); err != nil {
		return 2
	}
	if res.Status != audit.ShellRunMatch {
		return 1
	}
	return 0
}
