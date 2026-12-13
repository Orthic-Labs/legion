package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const (
	maxInputBytes = 64 << 20
	schemaVersion = 1
	kindName      = "legion-audit-scope"
	claimText     = "inventory only: no coverage, no revision authentication, no PASS verdict"
)

var fullSHA = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

const usageText = `Usage: lg-audit-scope <commit-sha> [--workspace-uses FILE] [--go-variants FILE --go-requirements FILE [--go-packages FILE]]

Optional FILE is a JSON array of {"workspace":"sub/go.work","uses":[".","../other"]}.
Use operands are relative to their workspace. They are supplied observations.
Matching them to tracked modules does not prove that a build ran.

--go-variants supplies {"expected":[...],"observed":[...]}.
--go-requirements supplies an independent list of required checks per module,
for example [{"module":"go.mod","checks":["build","vet","test","race"]}].
Both inputs are caller declarations. Empty gaps do not prove execution.
--go-packages supplies package observations for the declared variants. It is
permitted only with both --go-variants and --go-requirements.

Reads the output of "git ls-tree -rz --full-tree <commit-sha>" on stdin and writes
an audit scope inventory as JSON to stdout. The argument must be the full 40- or
64-character lowercase hex SHA that the caller declared. Pass the same resolved SHA
to git and to this command.

The output is inventory only. It proves no coverage, no revision authentication and
no PASS verdict.

Exit status: 0 on success; 2 on invalid arguments, input over 64 MiB, read errors
or parse errors.

POSIX shell (sh, bash, or Git Bash on Windows):
  sha=$(git rev-parse --verify "HEAD^{commit}")
  git ls-tree -rz --full-tree "$sha" | lg-audit-scope "$sha"

Windows PowerShell: do not pipe through PowerShell. It decodes native output as text,
which can corrupt the NUL separators and bytes this command needs. Run the pipeline
above from a POSIX shell instead.
`

type report struct {
	GoVariantGaps       *[]audit.GoGap           `json:"goVariantGaps,omitempty"`
	GoPackageGaps       *[]audit.GoGap           `json:"goPackageGaps,omitempty"`
	WorkspaceMembership *audit.GoWorkspaceReport `json:"workspaceMembership,omitempty"`
	SchemaVersion       int                      `json:"schemaVersion"`
	Kind                string                   `json:"kind"`
	Claim               string                   `json:"claim"`
	Scope               audit.Scope              `json:"scope"`
	DeclaredRevision    string                   `json:"declaredRevision"`
	TreeDigest          string                   `json:"treeDigest"`
	Links               []string                 `json:"links"`
	Submodules          []string                 `json:"submodules"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Fprint(stdout, usageText)
		return 0
	}
	var evidencePath, variantsPath, requirementsPath, packagesPath string
	for len(args) >= 3 {
		dest := map[string]*string{"--workspace-uses": &evidencePath, "--go-variants": &variantsPath, "--go-requirements": &requirementsPath, "--go-packages": &packagesPath}[args[1]]
		if dest == nil || *dest != "" || args[2] == "" {
			fmt.Fprintln(stderr, "lg-audit-scope: invalid or repeated option")
			return 2
		}
		*dest = args[2]
		args = append(args[:1:1], args[3:]...)
	}
	if (variantsPath == "") != (requirementsPath == "") {
		fmt.Fprintln(stderr, "lg-audit-scope: go variants and requirements must be supplied together")
		return 2
	}
	if packagesPath != "" && (variantsPath == "" || requirementsPath == "") {
		fmt.Fprintln(stderr, "lg-audit-scope: go packages requires both go variants and requirements")
		return 2
	}
	if len(args) != 1 {
		fmt.Fprintln(stderr, "lg-audit-scope: exactly one full commit SHA argument is required (run with --help)")
		return 2
	}
	revision := args[0]
	if !fullSHA.MatchString(revision) {
		fmt.Fprintf(stderr, "lg-audit-scope: commit must be a full 40- or 64-character lowercase hex SHA, got %q\n", revision)
		return 2
	}

	raw, err := io.ReadAll(io.LimitReader(stdin, maxInputBytes+1))
	if err != nil {
		fmt.Fprintf(stderr, "lg-audit-scope: read stdin: %v\n", err)
		return 2
	}
	if len(raw) > maxInputBytes {
		fmt.Fprintf(stderr, "lg-audit-scope: stdin exceeds %d bytes\n", maxInputBytes)
		return 2
	}

	tree, err := audit.ParseTree(raw)
	if err != nil {
		fmt.Fprintf(stderr, "lg-audit-scope: parse ls-tree output: %v\n", err)
		return 2
	}
	if tree.OIDWidth != 0 && len(revision) != tree.OIDWidth {
		fmt.Fprintf(stderr, "lg-audit-scope: revision has %d hex characters but the tree uses %d-character object ids\n", len(revision), tree.OIDWidth)
		return 2
	}
	scope, err := audit.Classify(tree.Paths)
	if err != nil {
		fmt.Fprintf(stderr, "lg-audit-scope: classify paths: %v\n", err)
		return 2
	}

	var membership *audit.GoWorkspaceReport
	if evidencePath != "" {
		data, err := readObservation(evidencePath)
		if err != nil {
			fmt.Fprintln(stderr, "lg-audit-scope: cannot read workspace observations")
			return 2
		}
		matched, err := compareGoWorkspaces(scope, data)
		if err != nil {
			fmt.Fprintln(stderr, "lg-audit-scope: invalid or incomplete workspace observations")
			return 2
		}
		membership = &matched
	}
	var variantGaps *[]audit.GoGap
	var packageGaps *[]audit.GoGap
	if variantsPath != "" {
		data, err := readObservation(variantsPath)
		req, reqErr := readObservation(requirementsPath)
		if err != nil || reqErr != nil {
			fmt.Fprintln(stderr, "lg-audit-scope: cannot read Go observations or requirements")
			return 2
		}
		gaps, err := compareDeclaredVariants(scope, data, req, revision)
		if err != nil {
			fmt.Fprintln(stderr, "lg-audit-scope: invalid Go observations or requirements")
			return 2
		}
		if gaps == nil {
			gaps = []audit.GoGap{}
		}
		variantGaps = &gaps
		if packagesPath != "" {
			packageData, packageErr := readObservation(packagesPath)
			if packageErr != nil {
				fmt.Fprintln(stderr, "lg-audit-scope: cannot read Go package observations")
				return 2
			}
			gaps, packageErr := compareGoPackages(scope.Go, data, packageData, revision, tree.Digest)
			if packageErr != nil {
				fmt.Fprintln(stderr, "lg-audit-scope: invalid Go package observations")
				return 2
			}
			if gaps == nil {
				gaps = []audit.GoGap{}
			}
			packageGaps = &gaps
		}
	}
	links := tree.Links
	if links == nil {
		links = []string{}
	}
	submodules := tree.Submodules
	if submodules == nil {
		submodules = []string{}
	}
	out, err := json.MarshalIndent(report{
		GoVariantGaps:       variantGaps,
		GoPackageGaps:       packageGaps,
		WorkspaceMembership: membership,
		SchemaVersion:       schemaVersion,
		Kind:                kindName,
		Claim:               claimText,
		Scope:               scope,
		DeclaredRevision:    revision,
		TreeDigest:          tree.Digest,
		Links:               links,
		Submodules:          submodules,
	}, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "lg-audit-scope: encode report: %v\n", err)
		return 2
	}
	if _, err := stdout.Write(append(out, '\n')); err != nil {
		fmt.Fprintf(stderr, "lg-audit-scope: write stdout: %v\n", err)
		return 2
	}
	return 0
}

func readObservation(name string) ([]byte, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxInputBytes+1))
	if err != nil || len(data) > maxInputBytes {
		return nil, fmt.Errorf("invalid observation file")
	}
	return data, nil
}
