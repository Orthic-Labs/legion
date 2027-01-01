package deliverybench

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// PlanBundle is the offline adapter output accepted by the benchmark CLI.
// The bundle is intentionally normalized. A planner adapter is responsible for
// converting its own output to this shape before qualification.
type PlanBundle struct {
	Schema string          `json:"schema"`
	Plans  map[string]Plan `json:"plans"`
}

func LoadPlans(path string) (map[string]Plan, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc PlanBundle
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("deliverybench: decode plans: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("deliverybench: trailing JSON in plans")
		}
		return nil, fmt.Errorf("deliverybench: trailing JSON in plans: %w", err)
	}
	if doc.Schema != Schema {
		return nil, fmt.Errorf("deliverybench: plan schema %q, want %q", doc.Schema, Schema)
	}
	if len(doc.Plans) == 0 {
		return nil, errors.New("deliverybench: no plans")
	}
	return doc.Plans, nil
}

func LoadMeta(path string) (RunMeta, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return RunMeta{}, err
	}
	var meta RunMeta
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&meta); err != nil {
		return RunMeta{}, fmt.Errorf("deliverybench: decode metadata: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return RunMeta{}, errors.New("deliverybench: trailing JSON in metadata")
		}
		return RunMeta{}, fmt.Errorf("deliverybench: trailing JSON in metadata: %w", err)
	}
	return meta, nil
}

func fileRevision(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// RunCLI runs the fully offline benchmark. It returns 0 when all fixture
// scores pass, 1 when a score fails, and 2 for invalid invocation or input.
// The command never invokes a planner or writes files.
//
//	deliverybench score --fixtures fixtures.json --plans plans.json --meta run.json
func RunCLI(args []string, out, diag io.Writer) int {
	if out == nil {
		out = io.Discard
	}
	if diag == nil {
		diag = io.Discard
	}
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		printUsage(out)
		return 0
	}
	if len(args) == 0 || args[0] != "score" {
		fmt.Fprintln(diag, "deliverybench: command must be score")
		printUsage(diag)
		return 2
	}
	fs := flag.NewFlagSet("deliverybench score", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fixturesPath := fs.String("fixtures", "", "frozen fixture JSON")
	plansPath := fs.String("plans", "", "normalized planner result JSON")
	metaPath := fs.String("meta", "", "matched-run metadata JSON")
	if err := fs.Parse(args[1:]); err != nil {
		fmt.Fprintln(diag, "deliverybench:", err)
		printUsage(diag)
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(diag, "deliverybench: unexpected positional arguments")
		printUsage(diag)
		return 2
	}
	if *fixturesPath == "" || *plansPath == "" || *metaPath == "" {
		fmt.Fprintln(diag, "deliverybench: --fixtures, --plans and --meta are required")
		printUsage(diag)
		return 2
	}
	fixtures, err := Load(*fixturesPath)
	if err != nil {
		fmt.Fprintln(diag, "deliverybench:", err)
		return 2
	}
	plans, err := LoadPlans(*plansPath)
	if err != nil {
		fmt.Fprintln(diag, "deliverybench:", err)
		return 2
	}
	meta, err := LoadMeta(*metaPath)
	if err != nil {
		fmt.Fprintln(diag, "deliverybench:", err)
		return 2
	}
	revision, err := fileRevision(*fixturesPath)
	if err != nil {
		fmt.Fprintln(diag, "deliverybench:", err)
		return 2
	}
	if meta.FixtureRevision != revision {
		fmt.Fprintf(diag, "deliverybench: fixture revision %q does not match %s\n", meta.FixtureRevision, revision)
		return 2
	}
	report, err := CompareWithMeta(fixtures, plans, meta)
	if err != nil {
		fmt.Fprintln(diag, "deliverybench:", err)
		return 2
	}
	b, err := Marshal(report)
	if err != nil {
		fmt.Fprintln(diag, "deliverybench:", err)
		return 2
	}
	if _, err := fmt.Fprintln(out, string(b)); err != nil {
		fmt.Fprintln(diag, "deliverybench: write report:", err)
		return 2
	}
	if report.Summary.Passes != report.FixtureCount {
		return 1
	}
	return 0
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: deliverybench score --fixtures FILE --plans FILE --meta FILE")
}
