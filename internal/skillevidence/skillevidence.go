// Package skillevidence is `legion skill-evidence`: a JSON inventory of the skill
// specifications and their static checks.
package skillevidence

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/Orthic-Labs/legion/internal/skills"
)

const (
	exitOK        = 0
	exitFailed    = 1
	exitInvalid   = 2
	schemaVersion = 1
	inventoryKind = "legion-skill-evidence-inventory"
	proofNote     = "static checks are literal text assertions, no model execution proof"
)

type counts struct {
	Passed     int `json:"passed"`
	Failed     int `json:"failed"`
	Unverified int `json:"unverified"`
}

type inventory struct {
	SchemaVersion int              `json:"schemaVersion"`
	Kind          string           `json:"kind"`
	Proof         string           `json:"proof"`
	Skills        []skills.Summary `json:"skills"`
	StaticChecks  []skills.Check   `json:"staticChecks"`
	Counts        counts           `json:"counts"`
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: legion skill-evidence [repo-root]")
	fmt.Fprintln(w, "Prints a JSON inventory of Legion skill specifications and static checks.")
	fmt.Fprintln(w, "Static mode only: static checks are literal text assertions, no model execution proof.")
	fmt.Fprintln(w, "repo-root defaults to the current directory.")
	fmt.Fprintln(w, "Exit codes: 0 all static checks passed, 1 a static check failed, 2 invalid input or unverified static checks.")
}

func tallyChecks(checks []skills.Check) counts {
	var c counts
	for _, check := range checks {
		switch check.Status {
		case skills.StatusPassed:
			c.Passed++
		case skills.StatusFailed:
			c.Failed++
		default:
			c.Unverified++
		}
	}
	return c
}

func exitFor(c counts) int {
	switch {
	case c.Failed > 0:
		return exitFailed
	case c.Unverified > 0, c.Passed == 0:
		return exitInvalid
	default:
		return exitOK
	}
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		usage(stdout)
		return exitOK
	}
	if len(args) > 1 {
		fmt.Fprintln(stderr, "legion skill-evidence: expected at most one repo-root argument")
		usage(stderr)
		return exitInvalid
	}

	root := "."
	if len(args) == 1 {
		root = args[0]
	}
	if len(args) == 0 {
		wd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "legion skill-evidence: %v\n", err)
			return exitInvalid
		}
		root = wd
	}

	summaries, err := skills.Inventory(root)
	if err != nil {
		fmt.Fprintf(stderr, "legion skill-evidence: %v\n", err)
		return exitInvalid
	}
	if summaries == nil {
		summaries = []skills.Summary{}
	}
	checks, err := skills.StaticChecks(root)
	if err != nil {
		fmt.Fprintf(stderr, "legion skill-evidence: %v\n", err)
		return exitInvalid
	}
	if checks == nil {
		checks = []skills.Check{}
	}
	tally := tallyChecks(checks)

	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(inventory{
		SchemaVersion: schemaVersion,
		Kind:          inventoryKind,
		Proof:         proofNote,
		Skills:        summaries,
		StaticChecks:  checks,
		Counts:        tally,
	})
	if err != nil {
		fmt.Fprintf(stderr, "legion skill-evidence: %v\n", err)
		return exitInvalid
	}
	return exitFor(tally)
}

// Run is `legion skill-evidence`; args are what follows the subcommand.
func Run(args []string, stdout, stderr io.Writer) int { return run(args, stdout, stderr) }
