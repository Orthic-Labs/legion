// Package verifyskills is `legion verify-skills`: it checks the skill-library
// source against its manifest and the skill aliases against the library lock.
package verifyskills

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
	evalFlag      = "--eval-inventory"
	evalProofNote = "The eval inventory reads declared eval files only. Nothing was executed and no model proof is given. Structural errors fail the report, and unknowns are reported without failing it."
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

type evalFinding struct {
	Skill   string `json:"skill"`
	Path    string `json:"path"`
	Problem string `json:"problem"`
}

type evalReport struct {
	OK               bool           `json:"ok"`
	Proof            string         `json:"proof"`
	Executed         bool           `json:"executed"`
	Error            string         `json:"error,omitempty"`
	Skills           int            `json:"skills"`
	Files            int            `json:"files"`
	Cases            int            `json:"cases"`
	NoMode           int            `json:"noMode"`
	StaticCases      int            `json:"staticCases"`
	StaticAsserted   int            `json:"staticAsserted"`
	Modes            map[string]int `json:"modes"`
	Missing          []string       `json:"missing"`
	StructuralErrors []evalFinding  `json:"structuralErrors"`
	Unknowns         []evalFinding  `json:"unknowns"`
}

type report struct {
	SchemaVersion int          `json:"schemaVersion"`
	Kind          string       `json:"kind"`
	Proof         string       `json:"proof"`
	OK            bool         `json:"ok"`
	DevSource     sourceReport `json:"devSource"`
	PinnedAlias   aliasReport  `json:"pinnedAlias"`
	Evals         *evalReport  `json:"evalInventory,omitempty"`
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: legion verify-skills [--eval-inventory] [repo-root]")
	fmt.Fprintln(w, "Verifies the skill-library source against its manifest, and the skill aliases against the pinned library lock.")
	fmt.Fprintln(w, "Prints a JSON report. Source and pin are checked separately and never compared by digest.")
	fmt.Fprintln(w, "repo-root defaults to the current directory.")
	fmt.Fprintln(w, "--eval-inventory adds an evalInventory section that counts declared eval files. It reads declarations only and gives no model proof.")
	fmt.Fprintln(w, "Exit codes: 0 both checks pass, 1 a check reported problems, 2 invalid input or an unreadable input.")
}

func splitFlags(args []string) (bool, []string) {
	withEvals := false
	var rest []string
	for _, arg := range args {
		if arg == evalFlag {
			withEvals = true
			continue
		}
		rest = append(rest, arg)
	}
	return withEvals, rest
}

func newEvalReport() evalReport {
	return evalReport{
		Proof:            evalProofNote,
		Modes:            map[string]int{},
		Missing:          []string{},
		StructuralErrors: []evalFinding{},
		Unknowns:         []evalFinding{},
	}
}

func buildEvalReport(inv skills.EvalInventory) evalReport {
	t := inv.Totals()
	rep := newEvalReport()
	rep.Executed = inv.Executed
	rep.Skills = t.Skills
	rep.Files = t.Files
	rep.Cases = t.Cases
	rep.NoMode = t.NoMode
	rep.StaticCases = t.StaticCases
	rep.StaticAsserted = t.StaticAsserted
	rep.Modes = t.Modes
	for _, s := range inv.Skills {
		if s.Missing {
			rep.Missing = append(rep.Missing, s.ID)
		}
		for _, f := range s.Files {
			switch f.Shape {
			case skills.EvalShapeMalformed:
				rep.StructuralErrors = append(rep.StructuralErrors, evalFinding{Skill: s.ID, Path: f.Path, Problem: f.Problem})
			case skills.EvalShapeUnknown:
				rep.Unknowns = append(rep.Unknowns, evalFinding{Skill: s.ID, Path: f.Path, Problem: f.Problem})
			}
			for _, m := range f.UnknownModes() {
				rep.Unknowns = append(rep.Unknowns, evalFinding{Skill: s.ID, Path: f.Path, Problem: "unknown mode " + m})
			}
		}
	}
	rep.OK = len(rep.StructuralErrors) == 0
	return rep
}

func evalReportFor(library string, libErr error) (evalReport, error) {
	if libErr != nil {
		rep := newEvalReport()
		rep.Error = "the library failed the integrity check, so its eval files were not inventoried"
		return rep, nil
	}
	inv, err := skills.InventoryEvals(library)
	if err != nil {
		return evalReport{}, err
	}
	return buildEvalReport(inv), nil
}

func run(args []string, stdout, stderr io.Writer) int {
	withEvals, rest := splitFlags(args)
	if len(rest) > 0 && (rest[0] == "-h" || rest[0] == "--help" || rest[0] == "help") {
		usage(stdout)
		return exitOK
	}
	if len(rest) > 1 {
		fmt.Fprintln(stderr, "legion verify-skills: expected at most one repo-root argument")
		usage(stderr)
		return exitInvalid
	}

	root := "."
	if len(rest) == 1 {
		root = rest[0]
	}
	root = filepath.Clean(root)
	info, err := os.Lstat(root)
	if err != nil {
		fmt.Fprintf(stderr, "legion verify-skills: %v\n", err)
		return exitInvalid
	}
	if !info.IsDir() {
		fmt.Fprintf(stderr, "legion verify-skills: %s is not a directory\n", root)
		return exitInvalid
	}

	libReport, libErr := skills.VerifyLibrary(filepath.Join(root, libraryDir))
	var integrity *skills.LibraryError
	if libErr != nil && !errors.As(libErr, &integrity) {
		fmt.Fprintf(stderr, "legion verify-skills: %v\n", libErr)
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
		fmt.Fprintf(stderr, "legion verify-skills: %v\n", err)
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
	if withEvals {
		ev, err := evalReportFor(filepath.Join(root, libraryDir), libErr)
		if err != nil {
			fmt.Fprintf(stderr, "legion verify-skills: %v\n", err)
			return exitInvalid
		}
		result.Evals = &ev
		result.OK = result.OK && ev.OK
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintf(stderr, "legion verify-skills: %v\n", err)
		return exitInvalid
	}
	if result.OK {
		return exitOK
	}
	return exitProblem
}

// Run is `legion verify-skills`; args are what follows the subcommand.
func Run(args []string, stdout, stderr io.Writer) int { return run(args, stdout, stderr) }
