package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const (
	maxInputBytes = 64 << 20
	schemaVersion = 1
	kindName      = "legion-audit-shell"
	claimText     = "counts only: inventory digest match does not prove ShellCheck ran, coverage unknown, no PASS verdict"
)

const usageText = `Usage: lg-audit-shell --inventory <file> --digest <sha256:hex> [--report <file>] [--candidates <file>]

Offline check of a frozen inventory against an independently supplied digest, then
the ShellCheck default selector. With --report, a raw "shellcheck -f json" file is
reconciled to the selected paths. With --candidates, each persisted candidate in
one full root-based JSON array is checked against its position, raw record,
digests and scope. Supplying both files also compares raw records by ordinal. Nothing is executed.

Output is JSON counts only. Coverage is always unknown. A matching digest proves the
canonical inventory contents only.

Exit status: 0 on success, 2 on invalid arguments, unreadable input or rejected data.
`

type reportCounts struct {
	Supplied   bool `json:"supplied"`
	Records    int  `json:"records"`
	Resolved   int  `json:"resolved"`
	Unresolved int  `json:"unresolved"`
}

type output struct {
	RawPairs       map[string]int   `json:"rawPairs,omitempty"`
	SchemaVersion  int              `json:"schemaVersion"`
	Kind           string           `json:"kind"`
	Claim          string           `json:"claim"`
	Coverage       string           `json:"coverage"`
	DigestVerified bool             `json:"digestVerified"`
	SelectedPaths  int              `json:"selectedPaths"`
	OversizePaths  int              `json:"oversizePaths"`
	Report         reportCounts     `json:"report"`
	Candidates     *candidateCounts `json:"candidates,omitempty"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Fprint(stdout, usageText)
		return 0
	}
	fs := flag.NewFlagSet("lg-audit-shell", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	inventoryPath := fs.String("inventory", "", "")
	digest := fs.String("digest", "", "")
	reportPath := fs.String("report", "", "")
	candidatePath := fs.String("candidates", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *inventoryPath == "" || *digest == "" {
		return fail(stderr, "--inventory and --digest are required, no other arguments (run with --help)")
	}
	inventory, err := readLimited(*inventoryPath)
	if err != nil {
		return fail(stderr, "inventory file "+err.Error())
	}
	scope, err := audit.BoundShellScope(inventory, audit.ShellDefaultSelector, *digest)
	if err != nil {
		return fail(stderr, redact(err))
	}
	out := output{
		SchemaVersion:  schemaVersion,
		Kind:           kindName,
		Claim:          claimText,
		Coverage:       "unknown",
		DigestVerified: scope.DigestVerified,
		SelectedPaths:  len(scope.Paths),
		OversizePaths:  len(scope.Oversize),
	}
	var report audit.ShellReport
	if *reportPath != "" {
		raw, err := readLimited(*reportPath)
		if err != nil {
			return fail(stderr, "report file "+err.Error())
		}
		report, err = audit.ParseShellReport(raw, scope.Paths)
		if err != nil {
			return fail(stderr, redact(err))
		}
		unresolved := len(report.Unresolved())
		out.Report = reportCounts{
			Supplied:   true,
			Records:    len(report.Records),
			Resolved:   len(report.Records) - unresolved,
			Unresolved: unresolved,
		}
	}
	if *candidatePath != "" {
		raw, err := readLimited(*candidatePath)
		if err != nil {
			return fail(stderr, "candidate file "+err.Error())
		}
		var persisted []audit.ShellPersistedRaw
		counts, err := collectCandidates(raw, scope.Paths, &persisted)
		if err != nil {
			return fail(stderr, redact(err))
		}
		out.Candidates = &counts
		if out.Report.Supplied {
			pairs := audit.CompareShellPairs(report, persisted)
			out.RawPairs = map[string]int{"invalidCandidate": counts.Records - len(persisted)}
			for _, entry := range pairs.Entries {
				out.RawPairs[entry.Status]++
			}
		}
	}
	enc, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fail(stderr, "encode failed")
	}
	if _, err := stdout.Write(append(enc, '\n')); err != nil {
		return fail(stderr, "write failed")
	}
	return 0
}

func fail(stderr io.Writer, msg string) int {
	fmt.Fprintf(stderr, "lg-audit-shell: %s\n", msg)
	return 2
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot be opened")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxInputBytes+1))
	if err != nil {
		return nil, errors.New("cannot be read")
	}
	if len(raw) > maxInputBytes {
		return nil, errors.New("exceeds 64 MiB")
	}
	return raw, nil
}

// redact reports only the error class, never wrapped detail that could carry paths or record data.
func redact(err error) string {
	for _, known := range []error{
		audit.ErrInventoryDigest,
		audit.ErrShellInventory,
		audit.ErrShellSelector,
		audit.ErrShellUnsupported,
		audit.ErrShellReport,
	} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "rejected"
}
