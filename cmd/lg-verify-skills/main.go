package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Orthic-Labs/legion/internal/skills"
)

const (
	exitOK        = 0
	exitProblem   = 1
	exitInvalid   = 2
	schemaVersion = 1
	verifyKind    = "legion-skill-verify"
	libraryDir    = "skill-library"
	proofNote     = "devSource checks the skill-library manifest against its files. pinnedAlias checks skill stubs against the library lock. The two are reported separately and never compared by digest. No install, model or host proof."
)

type sourceReport struct {
	OK       bool     `json:"ok"`
	Skills   int      `json:"skills"`
	Files    int      `json:"files"`
	Bytes    int64    `json:"bytes"`
	Problems []string `json:"problems"`
}

type aliasReport struct {
	OK       bool                  `json:"ok"`
	Mappings []skills.AliasMapping `json:"mappings"`
	Issues   []skills.AliasIssue   `json:"issues"`
}

type report struct {
	SchemaVersion int          `json:"schemaVersion"`
	Kind          string       `json:"kind"`
	Proof         string       `json:"proof"`
	OK            bool         `json:"ok"`
	DevSource     sourceReport `json:"devSource"`
	PinnedAlias   aliasReport  `json:"pinnedAlias"`
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: lg-verify-skills [repo-root]")
	fmt.Fprintln(w, "Verifies the skill-library source against its manifest, and the skill aliases against the pinned library lock.")
	fmt.Fprintln(w, "Prints a JSON report. Source and pin are checked separately and never compared by digest.")
	fmt.Fprintln(w, "repo-root defaults to the current directory.")
	fmt.Fprintln(w, "Exit codes: 0 both checks pass, 1 a check reported problems, 2 invalid input or an unreadable input.")
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		usage(stdout)
		return exitOK
	}
	if len(args) > 1 {
		fmt.Fprintln(stderr, "lg-verify-skills: expected at most one repo-root argument")
		usage(stderr)
		return exitInvalid
	}

	root := "."
	if len(args) == 1 {
		root = args[0]
	}
	info, err := os.Stat(root)
	if err != nil {
		fmt.Fprintf(stderr, "lg-verify-skills: %v\n", err)
		return exitInvalid
	}
	if !info.IsDir() {
		fmt.Fprintf(stderr, "lg-verify-skills: %s is not a directory\n", root)
		return exitInvalid
	}

	libReport, libErr := skills.VerifyLibrary(filepath.Join(root, libraryDir))
	var integrity *skills.LibraryError
	if libErr != nil && !errors.As(libErr, &integrity) {
		fmt.Fprintf(stderr, "lg-verify-skills: %v\n", libErr)
		return exitInvalid
	}
	source := sourceReport{
		OK:       libErr == nil,
		Skills:   libReport.Skills,
		Files:    libReport.Files,
		Bytes:    libReport.Bytes,
		Problems: []string{},
	}
	if integrity != nil {
		source.Problems = append(source.Problems, integrity.Problems...)
	}

	mappings, issues, err := skills.ValidateAliases(root)
	if err != nil {
		fmt.Fprintf(stderr, "lg-verify-skills: %v\n", err)
		return exitInvalid
	}
	if mappings == nil {
		mappings = []skills.AliasMapping{}
	}
	if issues == nil {
		issues = []skills.AliasIssue{}
	}
	pin := aliasReport{OK: len(issues) == 0, Mappings: mappings, Issues: issues}

	result := report{
		SchemaVersion: schemaVersion,
		Kind:          verifyKind,
		Proof:         proofNote,
		OK:            source.OK && pin.OK,
		DevSource:     source,
		PinnedAlias:   pin,
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintf(stderr, "lg-verify-skills: %v\n", err)
		return exitInvalid
	}
	if result.OK {
		return exitOK
	}
	return exitProblem
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
