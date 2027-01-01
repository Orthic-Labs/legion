// Package dependencyprogram evaluates the locked RightKit dependency stages.
//
// It is deliberately read-only.  It reads a frozen program and its evidence
// references, but never edits a repository, starts Gate, dispatches work, or
// advances a stage.
package dependencyprogram

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	ProgramSchema         = "legion.rightkit-dependency-program.v1"
	ReportSchema          = "legion.rightkit-dependency-report.v1"
	MetricLimit           = 1.10
	StageWorkLimitSeconds = 590
)

// Evidence is a named, on-disk receipt or plan source.  Paths are resolved
// relative to the CLI --root unless absolute.  Evidence is only stat'ed.
type Evidence struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	Kind string `json:"kind"`
}

type Metric struct {
	Name     string  `json:"name"`
	Baseline float64 `json:"baseline"`
	Observed float64 `json:"observed"`
	Unit     string  `json:"unit"`
	Measured bool    `json:"measured"`
}

// Proof contains claims made by a stage's recorded receipt.  The evaluator
// checks every named check against the locked stage contract; a claimed
// qualified status never overrides a missing or false proof.
type Proof struct {
	Checks                 map[string]bool `json:"checks"`
	Metrics                []Metric        `json:"metrics"`
	WorkSeconds            float64         `json:"work_seconds"`
	DenominatorEstablished bool            `json:"denominator_established"`
}

type Stage struct {
	Number   int      `json:"number"`
	Name     string   `json:"name"`
	Depends  []int    `json:"depends"`
	Evidence []string `json:"evidence"`
	Status   string   `json:"status"`
	Proof    Proof    `json:"proof"`
}

type Program struct {
	Schema   string     `json:"schema"`
	PlanRef  string     `json:"plan_ref"`
	Evidence []Evidence `json:"evidence"`
	Stages   []Stage    `json:"stages"`
}

type StageResult struct {
	Number       int      `json:"number"`
	Name         string   `json:"name"`
	Status       string   `json:"status"`
	Qualified    bool     `json:"qualified"`
	Ready        bool     `json:"ready"`
	Missing      []string `json:"missing,omitempty"`
	Failures     []string `json:"failures,omitempty"`
	Dependencies []int    `json:"dependencies"`
}

type Report struct {
	Schema    string        `json:"schema"`
	PlanRef   string        `json:"plan_ref"`
	Valid     bool          `json:"valid"`
	Requested *int          `json:"requested_stage,omitempty"`
	NextStage *int          `json:"next_stage,omitempty"`
	Stages    []StageResult `json:"stages"`
}

type stageContract struct {
	Name         string
	Depends      []int
	Evidence     []string
	Checks       []string
	Metrics      []string
	WorkLimit    bool
	ParallelWith []int
}

var contracts = []stageContract{
	{
		Name:     "Gate and CI first",
		Checks:   []string{"control_unchanged_repeat", "real_shared_root_edit", "unrelated_edit", "changed_input", "interrupted_release", "cache_safety", "bounded_compile_jobs", "arrival_order", "failure_stops_affected_job", "prior_39_campaign", "prior_94_campaign", "hosted_gate_self_proof", "ci_equivalent_coverage", "interrupted_publish_fixture"},
		Evidence: []string{"plan-rewrite", "baseline", "load"}, WorkLimit: true,
	},
	{
		Name: "Prepare", ParallelWith: []int{0},
		Checks:   []string{"no_root_manifest_edit", "drift_check", "old_webview2_removed", "windows_generation_removed", "rightkit_qa_retired", "four_libraries_updated", "tauri_webview2_version", "repository_state_recorded", "matched_timings", "machine_gate_proof"},
		Evidence: []string{"plan-rewrite", "baseline"},
	},
	{
		Name: "Declare once", Depends: []int{0, 1},
		Checks:   []string{"resolved_features_unchanged", "published_manifests_unchanged", "pins_unchanged", "lock_unchanged", "drift_violation_rejected", "exceptions_tracked"},
		Evidence: []string{"plan-rewrite", "detail-plan", "declare-once"},
	},
	{
		Name: "Cumulative features", Depends: []int{2},
		Checks:   []string{"consumer_alone", "combined_app", "behavior_check", "shared_manifest_owned", "cache_invalidation"},
		Evidence: []string{"plan-rewrite", "detail-plan"},
	},
	{
		Name: "Up to date", Depends: []int{3},
		Checks:   []string{"every_eligible_upgrade", "blockers_recorded", "app_pins", "tauri_version", "native_qualification"},
		Evidence: []string{"plan-rewrite", "detail-plan", "baseline"},
	},
	{
		Name: "Fewer external libraries", Depends: []int{4},
		Checks:   []string{"behavior_parity", "portability_parity", "build_maintenance_improvement", "independent_review", "hard_cases_decided"},
		Evidence: []string{"plan-rewrite", "detail-plan"},
	},
	{
		Name: "Off Tauri", Depends: []int{5},
		Checks:   []string{"page_host_protocol", "tauri_absent", "qa_passed", "signed_upgrade", "signed_rollback"},
		Metrics:  []string{"startup", "memory", "wakeups", "size"},
		Evidence: []string{"plan-rewrite", "detail-plan", "baseline"},
	},
	{
		Name: "Windows generation", Depends: []int{6},
		Checks:   []string{"windows_0101", "published_and_refreshed"},
		Metrics:  []string{"startup", "memory", "wakeups", "size"},
		Evidence: []string{"plan-rewrite", "detail-plan", "baseline"},
	},
}

func Contracts() []string {
	out := make([]string, len(contracts))
	for i := range contracts {
		out[i] = contracts[i].Name
	}
	return out
}

func Decode(data []byte) (Program, error) {
	var p Program
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return Program{}, fmt.Errorf("decode dependency program: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Program{}, errors.New("dependency program: trailing JSON")
	}
	return p, nil
}

func Load(path string) (Program, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Program{}, err
	}
	return Decode(b)
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func evidenceMap(p Program) map[string]Evidence {
	m := make(map[string]Evidence, len(p.Evidence))
	for _, e := range p.Evidence {
		m[e.ID] = e
	}
	return m
}

func validateProgram(p Program, root string) []string {
	var problems []string
	if p.Schema != ProgramSchema {
		problems = append(problems, fmt.Sprintf("schema %q, want %q", p.Schema, ProgramSchema))
	}
	if strings.TrimSpace(p.PlanRef) == "" {
		problems = append(problems, "plan_ref is required")
	}
	if root != "" && strings.TrimSpace(p.PlanRef) != "" {
		planPath := p.PlanRef
		if !filepath.IsAbs(planPath) {
			planPath = filepath.Join(root, filepath.FromSlash(planPath))
		}
		if info, err := os.Stat(planPath); err != nil {
			problems = append(problems, fmt.Sprintf("plan_ref: %v", err))
		} else if !info.Mode().IsRegular() {
			problems = append(problems, "plan_ref is not a regular file")
		}
	}
	if len(p.Stages) != len(contracts) {
		problems = append(problems, fmt.Sprintf("stages = %d, want %d", len(p.Stages), len(contracts)))
	}
	ev := evidenceMap(p)
	if len(ev) != len(p.Evidence) {
		problems = append(problems, "duplicate evidence id")
	}
	for _, e := range p.Evidence {
		if strings.TrimSpace(e.ID) == "" || strings.TrimSpace(e.Path) == "" {
			problems = append(problems, "evidence requires id and path")
			continue
		}
		if root != "" {
			path := e.Path
			if !filepath.IsAbs(path) {
				path = filepath.Join(root, filepath.FromSlash(path))
			}
			info, err := os.Stat(path)
			if err != nil {
				problems = append(problems, fmt.Sprintf("evidence %s: %v", e.ID, err))
			} else if !info.Mode().IsRegular() {
				problems = append(problems, fmt.Sprintf("evidence %s is not a regular file", e.ID))
			}
		}
	}
	for i, s := range p.Stages {
		if i >= len(contracts) {
			break
		}
		c := contracts[i]
		if s.Number != i {
			problems = append(problems, fmt.Sprintf("stage %d has number %d", i, s.Number))
		}
		if s.Name != c.Name {
			problems = append(problems, fmt.Sprintf("stage %d name %q, want %q", i, s.Name, c.Name))
		}
		if !sameInts(s.Depends, c.Depends) {
			problems = append(problems, fmt.Sprintf("stage %d prerequisites %v, want %v", i, s.Depends, c.Depends))
		}
		if s.Status != "proposed" && s.Status != "in_progress" && s.Status != "qualified" && s.Status != "blocked" {
			problems = append(problems, fmt.Sprintf("stage %d has invalid status %q", i, s.Status))
		}
		seen := map[string]bool{}
		for _, id := range s.Evidence {
			if seen[id] {
				problems = append(problems, fmt.Sprintf("stage %d repeats evidence %q", i, id))
			}
			seen[id] = true
			if _, ok := ev[id]; !ok {
				problems = append(problems, fmt.Sprintf("stage %d names unknown evidence %q", i, id))
			}
		}
		for _, id := range c.Evidence {
			if !seen[id] {
				problems = append(problems, fmt.Sprintf("stage %d missing evidence %q", i, id))
			}
		}
		metricNames := map[string]bool{}
		for _, m := range s.Proof.Metrics {
			if metricNames[m.Name] {
				problems = append(problems, fmt.Sprintf("stage %d repeats metric %q", i, m.Name))
			}
			metricNames[m.Name] = true
			if m.Baseline <= 0 || m.Observed < 0 || !m.Measured {
				problems = append(problems, fmt.Sprintf("stage %d metric %q is not a measured positive baseline", i, m.Name))
			}
			if len(c.Metrics) > 0 && !contains(c.Metrics, m.Name) {
				problems = append(problems, fmt.Sprintf("stage %d has unknown metric %q", i, m.Name))
			}
		}
	}
	return problems
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func evaluateStage(p Program, i int, prior map[int]bool) StageResult {
	s, c := p.Stages[i], contracts[i]
	r := StageResult{Number: i, Name: c.Name, Status: s.Status, Dependencies: append([]int(nil), c.Depends...)}
	for _, d := range c.Depends {
		if !prior[d] {
			r.Missing = append(r.Missing, fmt.Sprintf("stage %d is not qualified", d))
		}
	}
	for _, check := range c.Checks {
		if !s.Proof.Checks[check] {
			r.Failures = append(r.Failures, "missing or failed check: "+check)
		}
	}
	if c.WorkLimit && s.Proof.WorkSeconds > StageWorkLimitSeconds {
		r.Failures = append(r.Failures, fmt.Sprintf("work %.3fs exceeds %ds limit", s.Proof.WorkSeconds, StageWorkLimitSeconds))
	}
	if i == 0 && s.Proof.WorkSeconds <= 0 {
		r.Failures = append(r.Failures, "missing stage 0 work measurement")
	}
	for _, name := range c.Metrics {
		found := false
		for _, m := range s.Proof.Metrics {
			if m.Name != name {
				continue
			}
			found = true
			if m.Observed > m.Baseline*MetricLimit {
				r.Failures = append(r.Failures, fmt.Sprintf("%s %.3f exceeds 110%% of %.3f", name, m.Observed, m.Baseline))
			}
		}
		if !found {
			r.Failures = append(r.Failures, "missing metric: "+name)
		}
	}
	// Stage 0's 110% repeat target is proposed guidance, not a binding gate;
	// report a breach only when a denominator was explicitly established.
	if i == 0 && s.Proof.DenominatorEstablished {
		for _, m := range s.Proof.Metrics {
			if contains([]string{"unchanged_repeat"}, m.Name) && m.Observed > m.Baseline*MetricLimit {
				r.Failures = append(r.Failures, "proposed unchanged-repeat metric exceeds 110%")
			}
		}
	}
	r.Ready = len(r.Missing) == 0
	r.Qualified = r.Ready && len(r.Failures) == 0 && s.Status == "qualified"
	if !r.Qualified && s.Status == "qualified" {
		r.Failures = append(r.Failures, "status claims qualified without complete proof")
	}
	return r
}

// Evaluate validates the locked stage graph and computes qualification without
// changing it.  root is used only to stat evidence references; pass an empty
// root to validate structure without touching the filesystem.
func Evaluate(p Program, root string, requested *int) (Report, error) {
	if problems := validateProgram(p, root); len(problems) > 0 {
		return Report{}, fmt.Errorf("invalid dependency program: %s", strings.Join(problems, "; "))
	}
	report := Report{Schema: ReportSchema, PlanRef: p.PlanRef, Valid: true, Requested: requested}
	prior := make(map[int]bool)
	for i := range p.Stages {
		r := evaluateStage(p, i, prior)
		report.Stages = append(report.Stages, r)
		prior[i] = r.Qualified
	}
	for i, r := range report.Stages {
		if !r.Qualified {
			n := i
			report.NextStage = &n
			break
		}
	}
	if requested != nil && (*requested < 0 || *requested >= len(report.Stages)) {
		return Report{}, fmt.Errorf("requested stage %d is outside 0..%d", *requested, len(report.Stages)-1)
	}
	return report, nil
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: legion dependency-program evaluate --program FILE --root DIR [--stage N]")
}

// RunCLI evaluates a frozen program.  Exit 0 means the requested stage (or all
// stages when --stage is omitted) is qualified; 1 means valid input contains a
// blocker; 2 means invocation or input is invalid.  It never advances a stage.
func RunCLI(args []string, out, diag io.Writer) int {
	if out == nil {
		out = io.Discard
	}
	if diag == nil {
		diag = io.Discard
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		printUsage(out)
		return 0
	}
	if len(args) == 0 || args[0] != "evaluate" {
		fmt.Fprintln(diag, "dependency-program: command must be evaluate")
		printUsage(diag)
		return 2
	}
	fs := flag.NewFlagSet("dependency-program evaluate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	programPath := fs.String("program", "", "frozen stage program JSON")
	root := fs.String("root", "", "root for relative evidence paths")
	stage := fs.Int("stage", -1, "stage to require (0-7)")
	if err := fs.Parse(args[1:]); err != nil {
		fmt.Fprintln(diag, "dependency-program:", err)
		printUsage(diag)
		return 2
	}
	if fs.NArg() != 0 || *programPath == "" {
		fmt.Fprintln(diag, "dependency-program: --program is required")
		printUsage(diag)
		return 2
	}
	p, err := Load(*programPath)
	if err != nil {
		fmt.Fprintln(diag, "dependency-program:", err)
		return 2
	}
	var requested *int
	if *stage >= 0 {
		requested = stage
	}
	report, err := Evaluate(p, *root, requested)
	if err != nil {
		fmt.Fprintln(diag, "dependency-program:", err)
		return 2
	}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		fmt.Fprintln(diag, "dependency-program:", err)
		return 2
	}
	if requested != nil {
		return boolCode(report.Stages[*requested].Qualified)
	}
	return boolCode(report.NextStage == nil)
}

func boolCode(ok bool) int {
	if ok {
		return 0
	}
	return 1
}
