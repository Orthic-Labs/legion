package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const maxInputBytes = 16 << 20
const shellProvider = "security.scanner-shellcheck"

type counts struct {
	Selected   *uint64 `json:"selected"`
	Applicable *uint64 `json:"applicable"`
	Examined   *uint64 `json:"examined"`
}

type comparison struct {
	PathDifferences    map[string][]string `json:"pathDifferences,omitempty"`
	Unexamined         []string            `json:"unexamined"`
	UnexpectedGapPaths []string            `json:"unexpectedGapPaths"`
	DuplicateGapPaths  []string            `json:"duplicateGapPaths"`
	SchemaVersion      int                 `json:"schemaVersion"`
	Kind               string              `json:"kind"`
	Provider           string              `json:"provider"`
	Status             string              `json:"status"`
	Input              map[string]string   `json:"input"`
	Expected           counts              `json:"expected"`
	Observed           counts              `json:"observed"`
	Missing            []string            `json:"missingBatchInputs"`
	Unexpected         []string            `json:"unexpectedBatchInputs"`
	Duplicate          []string            `json:"duplicateBatchInputs"`
	Diagnostics        []string            `json:"diagnostics"`
	Evidence           map[string]int      `json:"evidence"`
	Gaps               []string            `json:"gaps"`
	Reason             string              `json:"reason"`
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
func run(args []string, out, errw io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Fprintln(out, "Usage: lg-audit-compare RUN_DIR --provider security.scanner-shellcheck")
		return 0
	}
	r := comparison{SchemaVersion: 1, Kind: "legion-audit-compare", Provider: shellProvider, Status: "UNKNOWN", Reason: "invalid arguments"}
	dir, _, ok := parseArgs(args, out, errw)
	if ok {
		r.compare(dir)
	}
	writeJSON(out, r)
	if r.Status == "DIFFERENCE" {
		return 1
	}
	return 2
}

func (r *comparison) compare(dir string) {
	files, err := readRunFiles(dir)
	if err != nil {
		r.Reason = "requires regular inventory.json, plan.json and report.json files of at most 16 MiB each"
		return
	}
	r.Input = map[string]string{}
	for name, data := range files {
		r.Input[name] = fingerprint(string(data))
	}
	plan, err := audit.ParseShellPlanWithInventory(files["plan.json"], files["inventory.json"])
	if err != nil {
		r.Reason = "frozen plan or inventory missing, unsupported or inconsistent"
		return
	}
	r.Expected.Selected = &plan.DenominatorCount
	obs, err := audit.ParseShellObservation(files["report.json"])
	if err != nil {
		r.Reason = "missing or malformed ShellCheck provider result, claims or coverage"
		return
	}
	if !obs.BoundTo(plan) {
		r.Reason = "report identity does not match frozen plan, inventory and denominator"
		return
	}
	r.Observed.Examined = &obs.Coverage.Examined
	r.Evidence = map[string]int{"analysisGaps": len(obs.CoverageGaps), "providerGaps": obs.ProviderGaps, "coverageGaps": len(obs.Coverage.Gaps), "degradations": obs.Degradations, "selectionRows": len(obs.SelectionLedger), "lossRows": len(obs.LossLedger)}
	r.Gaps = []string{"producer provenance and run admission unverified"}
	if !obs.ProviderComplete || !obs.Coverage.Complete() || obs.ProviderGaps+obs.Degradations+len(obs.CoverageGaps) > 0 {
		r.Gaps = append(r.Gaps, "provider incomplete or degraded")
	}
	excluded, err := audit.CompareShellSelection(plan, obs)
	if err != nil {
		r.Reason = "unverified base-side exclusions"
		return
	}
	pathDifference := false
	paths, present, err := audit.ParseShellPathEvidence(obs.Details)
	if err != nil {
		r.Reason = "malformed per-path scanner evidence"
		return
	}
	if !present {
		r.Gaps = append(r.Gaps, "report lacks per-path source digests, applicable and examined sets")
	} else {
		diff, err := audit.CompareShellPaths(plan, obs, paths)
		if err != nil {
			r.Reason = "unbound per-path scanner evidence"
			return
		}
		pathDifference = diff.Differs()
		r.PathDifferences = map[string][]string{}
		for kind, items := range map[string][]string{
			"missingApplicable": diff.MissingApplicable, "missingExamined": diff.MissingExamined,
			"missingDigests": diff.MissingDigests, "unexpectedApplicable": diff.UnexpectedApplicable,
			"unexpectedExamined": diff.UnexpectedExamined, "unexpectedDigests": diff.UnexpectedDigests,
			"changedDigests": diff.ChangedDigests,
		} {
			if len(items) > 0 {
				r.PathDifferences[kind] = fingerprintList(items)
			}
		}
		if len(diff.MissingApplicable)+len(diff.MissingExamined)+len(diff.MissingDigests) > 0 {
			r.Gaps = append(r.Gaps, "incomplete per-path scanner evidence")
		}
		r.Evidence["applicablePaths"] = len(paths.Applicable)
		r.Evidence["examinedPaths"] = len(paths.Examined)
		r.Evidence["sourceDigests"] = len(paths.SourceDigests)
		if diff.CountMismatch {
			r.Gaps = append(r.Gaps, "examined path count contradicts reported denominator")
		}
	}
	omit := map[string]bool{}
	for _, p := range excluded {
		omit[p] = true
	}
	var inputs []string
	for _, p := range plan.Selected {
		if !omit[p] {
			inputs = append(inputs, p)
		}
	}
	gaps, err := audit.CompareShellGaps(obs, plan.Selected)
	if err != nil {
		r.Reason = "malformed scanner gap evidence"
		return
	}
	r.Unexamined = fingerprintList(gaps.Unexamined)
	r.UnexpectedGapPaths = fingerprintList(gaps.Unexpected)
	r.DuplicateGapPaths = fingerprintList(gaps.Duplicates)
	r.Evidence["unresolvedGapKinds"] = gaps.Unresolved
	for kind, count := range gaps.Known {
		r.Evidence[kind] = count
	}
	batch, err := audit.ParseShellBatchObservation(obs.Details, inputs, plan.InventoryDigest)
	if err != nil {
		r.Reason = "unreadable batch evidence"
		return
	}
	r.Diagnostics = batch.Diagnostics
	r.Evidence["runs"] = batch.Runs
	if batch.Runs > 0 {
		r.Missing = fingerprintList(batch.MissingPaths)
		r.Unexpected = fingerprintList(batch.UnexpectedPaths)
		r.Duplicate = fingerprintList(batch.DuplicatePaths)
	}
	c, err := audit.CompareShellCandidates(obs.Candidates, inputs)
	if err != nil {
		r.Reason = "invalid candidate array"
		return
	}
	r.Evidence["candidates"] = c.Total
	r.Evidence["unresolved"] = c.Unresolved
	r.Evidence["different"] = c.Different
	missing, extra, err := audit.CompareShellLossLedger(obs.Candidates, obs.LossLedger)
	if err != nil {
		r.Reason = "invalid loss ledger or candidate identity"
		return
	}
	r.Evidence["missingLossRows"] = missing
	r.Evidence["unexpectedLossRows"] = extra
	if obs.Coverage.Expected != plan.DenominatorCount || obs.AnalysisExpected != obs.Coverage.Expected || obs.AnalysisExamined != obs.Coverage.Examined || obs.Coverage.Examined > obs.Coverage.Expected {
		r.Diagnostics = append(r.Diagnostics, "inconsistent-denominator-counts")
		sort.Strings(r.Diagnostics)
	}
	if pathDifference || len(gaps.Unexpected)+len(gaps.Duplicates) > 0 || reportDiffers(c, missing, extra, batch, obs.Coverage.Expected, plan.DenominatorCount) {
		r.Status = "DIFFERENCE"
		r.Reason = "report contradicts frozen scope, candidate records or loss ledger"
		return
	}
	r.Reason = "report cannot establish authenticated per-path execution"
}

func parseArgs(a []string, out, errw io.Writer) (string, string, bool) {
	if len(a) == 3 && a[1] == "--provider" && a[2] != shellProvider {
		fmt.Fprintln(errw, "unsupported provider or run directory")
		return "", "", false
	}
	if len(a) == 3 && a[1] == "--provider" && a[2] == shellProvider && a[0] != "" && !strings.HasPrefix(a[0], "-") {
		return a[0], a[2], true
	}
	fmt.Fprintln(errw, "usage: lg-audit-compare RUN_DIR --provider security.scanner-shellcheck")
	return "", "", false
}
func readRunFiles(dir string) (map[string][]byte, error) {
	for _, part := range strings.Split(filepath.ToSlash(dir), "/") {
		if part == ".." {
			return nil, errors.New("parent traversal")
		}
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil, errors.New("run directory unavailable")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("run directory changed")
	}
	files := make(map[string][]byte, 3)
	for _, name := range []string{"inventory.json", "plan.json", "report.json"} {
		st, err := root.Lstat(name)
		if err != nil || !st.Mode().IsRegular() {
			return nil, errors.New("run input unavailable")
		}
		f, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		openedFile, statErr := f.Stat()
		if statErr != nil || !os.SameFile(st, openedFile) {
			_ = f.Close()
			return nil, errors.New("run input changed or is linked")
		}
		b, readErr := io.ReadAll(io.LimitReader(f, maxInputBytes+1))
		closeErr := f.Close()
		if readErr != nil || closeErr != nil || len(b) == 0 || len(b) > maxInputBytes {
			return nil, errors.New("run input exceeds limit")
		}
		files[name] = b
	}
	return files, nil
}
func fingerprint(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}
func fingerprintList(paths []string) []string {
	out := make([]string, len(paths))
	for i, path := range paths {
		out[i] = fingerprint(path)
	}
	sort.Strings(out)
	return out
}
func writeJSON(w io.Writer, r comparison) {
	b, _ := json.MarshalIndent(r, "", "  ")
	fmt.Fprintln(w, string(b))
}

// A duplicate is a contradiction in the persisted batch list. It does
// not establish that any external tool actually ran twice.
func reportDiffers(c audit.ShellCandidateComparison, missing, extra int, batch audit.ShellBatchObservation, reported, planned uint64) bool {
	return c.Different > 0 || missing+extra > 0 || len(batch.UnexpectedPaths) > 0 || len(batch.DuplicatePaths) > 0 || reported != planned
}
