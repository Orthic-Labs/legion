package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const wheelClaimText = "recorded wheel evidence only: no execution or audit coverage proof"

var wheelNameSeparators = regexp.MustCompile(`[-_.]+`)

type wheelResultJSON struct {
	SchemaVersion   int    `json:"schemaVersion"`
	Kind            string `json:"kind"`
	Claim           string `json:"claim"`
	Status          string `json:"status"`
	PackageName     string `json:"packageName"`
	PackageVersion  string `json:"packageVersion"`
	ArtifactDigest  string `json:"artifactDigest"`
	ArtifactBytes   uint64 `json:"artifactBytes"`
	ExecutionProven bool   `json:"executionProven"`
	CoverageProven  bool   `json:"coverageProven"`
}

// runWheel validates a recorded wheel completion against explicit expectations.
// ParsePythonWheelCompletion performs all artifact and RECORD byte validation;
// this wrapper binds the untrusted report name to the caller's package name.
func runWheel(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Fprintln(stdout, "Usage: lg-audit-python-evidence wheel --expected-source-digest <sha256:hex> --package-name <name> --package-version <version> --output-dir <dir> --report-file <file>")
		return exitOK
	}
	fs := flag.NewFlagSet(kindName+" wheel", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	expectedSourceDigest := fs.String("expected-source-digest", "", "")
	packageName := fs.String("package-name", "", "")
	packageVersion := fs.String("package-version", "", "")
	outputDir := fs.String("output-dir", "", "")
	reportFile := fs.String("report-file", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *expectedSourceDigest == "" || *packageName == "" || *packageVersion == "" || *outputDir == "" || *reportFile == "" {
		return fail(stderr, "wheel requires all explicit flags; no positional arguments")
	}
	report, err := readLimited(*reportFile)
	if err != nil {
		return fail(stderr, "wheel report "+err.Error())
	}
	result, err := audit.ParsePythonWheelCompletion(report, *expectedSourceDigest, *packageVersion, *outputDir)
	if err != nil {
		return fail(stderr, wheelError(err))
	}
	if normalizeWheelName(result.Completion.Name) != normalizeWheelName(*packageName) {
		return fail(stderr, "wheel package name rejected")
	}
	out := wheelResultJSON{
		SchemaVersion: 1, Kind: kindName + "/wheel", Claim: wheelClaimText, Status: "ok",
		PackageName: *packageName, PackageVersion: *packageVersion,
		ArtifactDigest: result.ArtifactDigest, ArtifactBytes: result.ArtifactBytes,
		ExecutionProven: false, CoverageProven: false,
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fail(stderr, "output encoding failed")
	}
	if _, err = stdout.Write(append(b, '\n')); err != nil {
		return fail(stderr, "output write failed")
	}
	return exitOK
}

func normalizeWheelName(name string) string {
	return strings.ToLower(wheelNameSeparators.ReplaceAllString(name, "-"))
}

func wheelError(err error) string {
	for _, known := range []error{audit.ErrPythonWheelCompletion, audit.ErrPythonWheelPath, audit.ErrPythonWheelArtifact} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "rejected recorded wheel evidence"
}
