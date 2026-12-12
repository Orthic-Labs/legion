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
	exitOK        = 0
	exitGaps      = 1
	exitInvalid   = 2
	kindName      = "legion-audit-python-evidence"
	claimText     = "recorded evidence only: no execution or audit coverage proof"
)

type resultJSON struct {
	SchemaVersion     int                   `json:"schemaVersion"`
	Kind              string                `json:"kind"`
	Claim             string                `json:"claim"`
	Status            string                `json:"status"`
	Findings          []audit.PythonFinding `json:"findings"`
	FindingsTruncated int                   `json:"findingsTruncated"`
	CheckedFiles      int                   `json:"checkedFiles"`
	AffectedFiles     int                   `json:"affectedFiles"`
	Gaps              []string              `json:"gaps"`
	ReportDigest      string                `json:"reportDigest,omitempty"`
	ManifestDigest    string                `json:"manifestDigest,omitempty"`
	ExecutionProven   bool                  `json:"executionProven"`
	CoverageProven    bool                  `json:"coverageProven"`
}

const usageText = `Usage: lg-audit-python-evidence --inventory <file> --inventory-digest <sha256:hex> --manifest <file> --manifest-digest <sha256:hex> --original-source <dir> --stage-root <dir> --tool <compile|ruff|mypy> --exit-code <0|1> --stdout <file> [--stderr <file>] [--max-findings <n>]

Use lg-audit-python-evidence wheel --help for recorded wheel validation.
For mypy, --stderr must name an empty captured file.
Verifies recorded Python evidence against digest-authenticated inventory, manifest, source root and stage root. It reads only supplied files and never executes a tool. No execution or coverage claim is made.

Exit status: 0 with no gaps, 1 with gaps, 2 for invalid arguments or rejected evidence.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "wheel" {
		return runWheel(args[1:], stdout, stderr)
	}
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Fprint(stdout, usageText)
		return exitOK
	}
	fs := flag.NewFlagSet(kindName, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	inventoryPath := fs.String("inventory", "", "")
	inventoryDigest := fs.String("inventory-digest", "", "")
	manifestPath := fs.String("manifest", "", "")
	manifestDigest := fs.String("manifest-digest", "", "")
	originalSource := fs.String("original-source", "", "")
	stageRoot := fs.String("stage-root", "", "")
	tool := fs.String("tool", "", "")
	exitCode := fs.Int("exit-code", -1, "")
	stdoutPath := fs.String("stdout", "", "")
	stderrPath := fs.String("stderr", "", "")
	maxFindings := fs.Int("max-findings", 20, "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *inventoryPath == "" || *inventoryDigest == "" || *manifestPath == "" || *manifestDigest == "" || *originalSource == "" || *stageRoot == "" || *tool == "" || (*exitCode != 0 && *exitCode != 1) || *stdoutPath == "" || *maxFindings < 0 {
		return fail(stderr, "all required flags must be supplied; no positional arguments")
	}
	inventory, err := readLimited(*inventoryPath)
	if err != nil {
		return fail(stderr, "inventory "+err.Error())
	}
	manifest, err := readLimited(*manifestPath)
	if err != nil {
		return fail(stderr, "manifest "+err.Error())
	}
	// Authenticate manifest root before VerifyPythonEvidence can touch either tree.
	root, err := manifestRoot(manifest)
	if err != nil || root != *originalSource {
		return fail(stderr, "manifest original root does not match --original-source")
	}
	report, err := readLimited(*stdoutPath)
	if err != nil {
		return fail(stderr, "stdout "+err.Error())
	}
	var diagnostic []byte
	if *stderrPath != "" {
		diagnostic, err = readLimited(*stderrPath)
		if err != nil {
			return fail(stderr, "stderr "+err.Error())
		}
	}
	result, err := audit.VerifyPythonEvidence(audit.PythonEvidenceInput{Inventory: inventory, ExpectedInventoryDigest: *inventoryDigest, RawManifest: manifest, ExpectedManifestDigest: *manifestDigest, StageRoot: *stageRoot, Tool: audit.PythonEvidenceTool(*tool), ExitCode: exitCode, Stdout: report, Stderr: diagnostic, MaxFindings: *maxFindings})
	if err != nil {
		return fail(stderr, redact(err))
	}
	out := resultJSON{SchemaVersion: 1, Kind: kindName, Claim: claimText, Status: result.Status, Findings: result.Findings, FindingsTruncated: result.FindingsTruncated, CheckedFiles: result.CheckedFiles, AffectedFiles: result.AffectedFiles, Gaps: result.Gaps, ReportDigest: result.ReportDigest, ManifestDigest: result.ManifestDigest, ExecutionProven: result.ExecutionProven, CoverageProven: result.CoverageProven}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fail(stderr, "output encoding failed")
	}
	if _, err = stdout.Write(append(b, '\n')); err != nil {
		return fail(stderr, "output write failed")
	}
	if len(result.Gaps) != 0 {
		return exitGaps
	}
	return exitOK
}

func manifestRoot(raw []byte) (string, error) {
	if len(raw) > audit.PythonManifestMaxBytes || audit.ValidateEvidenceJSON(raw) != nil {
		return "", errors.New("invalid manifest")
	}
	var fields map[string]json.RawMessage
	var root string
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 3 || fields["schema"] == nil || fields["files"] == nil || json.Unmarshal(fields["originalRoot"], &root) != nil || root == "" {
		return "", errors.New("invalid manifest fields")
	}
	return root, nil
}

func readLimited(path string) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() > maxInputBytes {
		return nil, errors.New("requires a bounded regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot be opened")
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(before, opened) || !opened.Mode().IsRegular() {
		return nil, errors.New("changed before reading")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxInputBytes+1))
	if err != nil {
		return nil, errors.New("cannot be read")
	}
	if len(b) > maxInputBytes {
		return nil, errors.New("exceeds 64 MiB")
	}
	after, err := os.Lstat(path)
	if err != nil || !after.Mode().IsRegular() || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) || before.Size() != int64(len(b)) || before.Size() != after.Size() {
		return nil, errors.New("changed while reading")
	}
	return b, nil
}
func fail(w io.Writer, msg string) int { fmt.Fprintf(w, "%s: %s\n", kindName, msg); return exitInvalid }
func redact(err error) string {
	for _, known := range []error{audit.ErrPythonEvidenceMissing, audit.ErrPythonEvidenceTool, audit.ErrPythonEvidenceStderr, audit.ErrPythonEvidenceFinding, audit.ErrPythonEvidenceReport, audit.ErrPythonSnapshotManifest, audit.ErrPythonSnapshotDigest, audit.ErrPythonSnapshotSource, audit.ErrPythonTreePath} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "rejected recorded evidence"
}
