package main

import (
	"bytes"
	"encoding/base64"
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
	exitOK        = 0
	exitGaps      = 1
	exitInvalid   = 2
	schemaVersion = 1
	kindName      = "legion-audit-js-evidence"
	claimText     = "recorded evidence only: no execution, provenance or audit coverage proof"
)

type input struct {
	Inventory    string            `json:"inventory"`
	PackageDir   string            `json:"packageDir"`
	SourceBytes  map[string]string `json:"sourceBytes"`
	Linter       audit.JSLinter    `json:"linter"`
	PinVersion   string            `json:"pinVersion"`
	PinDigest    string            `json:"pinDigest"`
	ToolDigest   string            `json:"toolDigest"`
	ConfigDigest string            `json:"configDigest"`
	Probe        probeInput        `json:"probe"`
	ExitCode     *int              `json:"exitCode"`
	Stdout       string            `json:"stdout"`
	Stderr       string            `json:"stderr"`
	MaxFindings  int               `json:"maxFindings"`
}

type probeInput struct {
	Available bool   `json:"available"`
	HasExit   bool   `json:"hasExit"`
	ExitCode  int    `json:"exitCode"`
	Output    string `json:"output"`
}

type output struct {
	SchemaVersion     int               `json:"schemaVersion"`
	Kind              string            `json:"kind"`
	Claim             string            `json:"claim"`
	Status            string            `json:"status"`
	Findings          []audit.JSFinding `json:"findings"`
	FindingsTruncated int               `json:"findingsTruncated"`
	FilesExpected     int               `json:"filesExpected"`
	FilesScanned      *int              `json:"filesScanned,omitempty"`
	Gaps              []string          `json:"gaps"`
	ReportDigest      string            `json:"reportDigest,omitempty"`
	ScopeDigest       string            `json:"scopeDigest,omitempty"`
	ExecutionProven   bool              `json:"executionProven"`
	ProvenanceProven  bool              `json:"provenanceProven"`
	CoverageProven    bool              `json:"coverageProven"`
}

const usageText = `Usage: lg-audit-js-evidence --digest <sha256:hex> < input.json

Verifies one pre-recorded JavaScript/TypeScript unit using internal audit evidence.
Input is strict JSON; byte fields are base64. No process or filesystem input is executed.
The expected inventory digest is supplied separately and is never taken from stdin.
No execution, provenance or audit coverage claim is made.

Exit status: 0 when evidence has no gaps, 1 when verifier returns gaps, 2 on invalid input or errors.
`

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Fprint(stdout, usageText)
		return exitOK
	}
	fs := flag.NewFlagSet(kindName, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	digest := fs.String("digest", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *digest == "" {
		return fail(stderr, "--digest is required, with no positional arguments")
	}
	raw, err := io.ReadAll(io.LimitReader(stdin, maxInputBytes+1))
	if err != nil || len(raw) > maxInputBytes {
		return fail(stderr, "stdin cannot be read")
	}
	if audit.ValidateEvidenceJSON(raw) != nil || !exactInputKeys(raw) {
		return fail(stderr, "stdin is invalid JSON")
	}
	var wire input
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&wire); err != nil {
		return fail(stderr, "stdin is invalid JSON")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return fail(stderr, "stdin is invalid JSON")
	}
	if err := decodeAndVerify(wire, *digest, stdout); err != nil {
		if _, ok := err.(gapResult); ok {
			return exitGaps
		}
		return fail(stderr, redact(err))
	}
	return exitOK
}

func decodeAndVerify(w input, expected string, stdout io.Writer) error {
	inventory, err := decode64(w.Inventory)
	if err != nil {
		return errors.New("invalid recorded evidence")
	}
	sources := make(map[string][]byte, len(w.SourceBytes))
	for path, encoded := range w.SourceBytes {
		b, err := decode64(encoded)
		if err != nil {
			return errors.New("invalid recorded evidence")
		}
		sources[path] = b
	}
	report, err := decode64(w.Stdout)
	if err != nil {
		return errors.New("invalid recorded evidence")
	}
	stderrBytes, err := decode64(w.Stderr)
	if err != nil {
		return errors.New("invalid recorded evidence")
	}
	probeOutput, err := decode64(w.Probe.Output)
	if err != nil {
		return errors.New("invalid recorded evidence")
	}
	result, err := audit.VerifyJSUnit(audit.JSEvidenceInput{
		Inventory: inventory, ExpectedInventoryDigest: expected, PackageDir: w.PackageDir,
		SourceBytes: sources, Linter: w.Linter, PinVersion: w.PinVersion, PinDigest: w.PinDigest,
		ToolDigest: w.ToolDigest, ConfigDigest: w.ConfigDigest,
		Probe:    audit.JSProbeEvidence{Available: w.Probe.Available, HasExit: w.Probe.HasExit, ExitCode: w.Probe.ExitCode, Output: probeOutput},
		ExitCode: w.ExitCode, Stdout: report, Stderr: stderrBytes, MaxFindings: w.MaxFindings,
	})
	if err != nil {
		return err
	}
	out := output{SchemaVersion: schemaVersion, Kind: kindName, Claim: claimText, Status: result.Status,
		Findings: result.Findings, FindingsTruncated: result.FindingsTruncated, FilesExpected: result.FilesExpected,
		FilesScanned: result.FilesScanned, Gaps: result.Gaps, ReportDigest: result.ReportDigest, ScopeDigest: result.ScopeDigest,
		ExecutionProven: result.ExecutionProven, ProvenanceProven: result.ProvenanceProven, CoverageProven: result.CoverageProven}
	encoded, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return errors.New("output encoding failed")
	}
	if _, err := stdout.Write(append(encoded, '\n')); err != nil {
		return errors.New("output write failed")
	}
	if len(result.Gaps) != 0 || (result.Status != "clean" && result.Status != "findings") {
		return gapResult{}
	}
	return nil
}

type gapResult struct{}

func (gapResult) Error() string { return "recorded evidence contains gaps" }

func decode64(value string) ([]byte, error) { return base64.StdEncoding.DecodeString(value) }

func fail(stderr io.Writer, msg string) int {
	fmt.Fprintf(stderr, "%s: %s\n", kindName, msg)
	return exitInvalid
}

func redact(err error) string {
	if _, ok := err.(gapResult); ok {
		return err.Error()
	}
	for _, known := range []error{audit.ErrJSMissingMeta, audit.ErrJSUnknownPackage, audit.ErrJSUnitRejected} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "rejected recorded evidence"
}

// encoding/json otherwise accepts case variants of a tagged key, including
// two different spellings of the same field in one document.
func exactInputKeys(raw []byte) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return false
	}
	for key, value := range fields {
		switch key {
		case "inventory", "packageDir", "sourceBytes", "linter", "pinVersion", "pinDigest", "toolDigest", "configDigest", "exitCode", "stdout", "stderr", "maxFindings":
		case "probe":
			var probe map[string]json.RawMessage
			if json.Unmarshal(value, &probe) != nil || probe == nil {
				return false
			}
			for k, v := range probe {
				switch k {
				case "available", "hasExit", "exitCode", "output":
				default:
					return false
				}
				if string(v) == "null" {
					return false
				}
			}
			if string(probe["hasExit"]) == "true" && probe["exitCode"] == nil {
				return false
			}
		default:
			return false
		}
	}
	return true
}
