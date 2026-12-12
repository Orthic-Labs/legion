package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/Orthic-Labs/legion/internal/skills"
)

const (
	exitOK        = 0
	exitInvalid   = 2
	schemaVersion = 1
	inventoryKind = "legion-skill-evidence-inventory"
	proofNote     = "specification only; no execution proof"
)

type inventory struct {
	SchemaVersion int              `json:"schemaVersion"`
	Kind          string           `json:"kind"`
	Proof         string           `json:"proof"`
	Skills        []skills.Summary `json:"skills"`
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: lg-skill-evidence [repo-root]")
	fmt.Fprintln(w, "Prints a JSON inventory of Legion skill specifications.")
	fmt.Fprintln(w, "repo-root defaults to the current directory.")
	fmt.Fprintln(w, "Exit codes: 0 success or help, 2 invalid input or inventory failure.")
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		usage(stdout)
		return exitOK
	}
	if len(args) > 1 {
		fmt.Fprintln(stderr, "lg-skill-evidence: expected at most one repo-root argument")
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
			fmt.Fprintf(stderr, "lg-skill-evidence: %v\n", err)
			return exitInvalid
		}
		root = wd
	}

	summaries, err := skills.Inventory(root)
	if err != nil {
		fmt.Fprintf(stderr, "lg-skill-evidence: %v\n", err)
		return exitInvalid
	}
	if summaries == nil {
		summaries = []skills.Summary{}
	}

	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(inventory{
		SchemaVersion: schemaVersion,
		Kind:          inventoryKind,
		Proof:         proofNote,
		Skills:        summaries,
	})
	if err != nil {
		fmt.Fprintf(stderr, "lg-skill-evidence: %v\n", err)
		return exitInvalid
	}
	return exitOK
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
