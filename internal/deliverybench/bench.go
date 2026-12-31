// Package deliverybench contains offline, deterministic qualification fixtures
// for the V5 Workorder and Delivery planning contract.
//
// The package scores a supplied planning result against a frozen oracle. It
// never invokes a model, network, worker, repository command, or production
// delivery path. A score describes planning quality only and cannot qualify a
// candidate or release.
package deliverybench

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

const Schema = "legion.delivery-benchmark.v1"

type Fixture struct {
	ID           string   `json:"id"`
	Domain       string   `json:"domain"`
	Requirements []string `json:"requirements"`
	Files        []string `json:"files"`
	Oracle       Oracle   `json:"oracle"`
}

// Oracle is the sealed answer for a fixture. Edges are prerequisite -> child.
// Ready lists are the orders that may begin at the initial revision.
type Oracle struct {
	Orders             []string          `json:"orders"`
	Edges              []Edge            `json:"edges"`
	Ready              []string          `json:"ready"`
	Requirements       []string          `json:"requirements"`
	Owner              map[string]string `json:"owner"`
	RequiredTouchCount map[string]int    `json:"required_touch_count"`
}

type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Plan is the normalized result produced by a planner adapter. Files are
// repository-relative paths. Touches records the order in which an adapter
// expects each file to be edited.
type Plan struct {
	Orders       []Order  `json:"orders"`
	Requirements []string `json:"requirements"`
}

type Order struct {
	ID           string   `json:"id"`
	Requirements []string `json:"requirements"`
	Reads        []string `json:"reads"`
	Writes       []string `json:"writes"`
	After        []Edge   `json:"after"`
	Ready        bool     `json:"ready"`
	Touches      []string `json:"touches"`
}

type Finding struct {
	Kind   string `json:"kind"`
	Order  string `json:"order,omitempty"`
	File   string `json:"file,omitempty"`
	Detail string `json:"detail"`
}

type Score struct {
	Schema                   string    `json:"schema"`
	Fixture                  string    `json:"fixture"`
	Orders                   int       `json:"orders"`
	RequirementsExpected     int       `json:"requirements_expected"`
	RequirementsCovered      int       `json:"requirements_covered"`
	MissedDependencies       int       `json:"missed_dependencies"`
	ExtraDependencies        int       `json:"extra_dependencies"`
	UnnecessarySerialization int       `json:"unnecessary_serialization"`
	OwnershipConflicts       int       `json:"ownership_conflicts"`
	WrongOwners              int       `json:"wrong_owners"`
	RepeatedTouches          int       `json:"repeated_touches"`
	Fairness                 Fairness  `json:"fairness"`
	Findings                 []Finding `json:"findings"`
	Pass                     bool      `json:"pass"`
}

type Fairness struct {
	ReadyObserved      int `json:"ready_observed"`
	ReadyExpected      int `json:"ready_expected"`
	BlockedIndependent int `json:"blocked_independent"`
}

type Report struct {
	Schema       string  `json:"schema"`
	Run          RunMeta `json:"run"`
	FixtureCount int     `json:"fixture_count"`
	Scores       []Score `json:"scores"`
	Summary      Summary `json:"summary"`
}

// MatchedReport contains two arm reports evaluated against one frozen
// condition set. It does not rank arms or turn fixture scores into production
// evidence.
type MatchedReport struct {
	Schema   string `json:"schema"`
	Baseline Report `json:"baseline"`
	Variant  Report `json:"variant"`
}

// RunMeta records matched experimental conditions. Scores without this
// envelope must not be compared as if they came from the same arm.
type RunMeta struct {
	Arm             string `json:"arm"`
	Planner         string `json:"planner"`
	Model           string `json:"model"`
	Host            string `json:"host"`
	Permissions     string `json:"permissions_digest"`
	Context         string `json:"context_digest"`
	FixtureRevision string `json:"fixture_revision"`
	CacheMode       string `json:"cache_mode"`
	Attempts        int    `json:"attempts"`
	Retries         int    `json:"retries"`
	Interventions   int    `json:"interventions"`
	Candidate       string `json:"candidate"`
	Qualified       string `json:"qualified"`
	Exclusion       string `json:"exclusion,omitempty"`
}

func ValidateRunMeta(m RunMeta) error {
	for field, value := range map[string]string{"arm": m.Arm, "planner": m.Planner, "model": m.Model, "host": m.Host, "permissions_digest": m.Permissions, "context_digest": m.Context, "fixture_revision": m.FixtureRevision, "cache_mode": m.CacheMode, "candidate": m.Candidate, "qualified": m.Qualified} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("deliverybench: missing run field %s", field)
		}
	}
	if m.Attempts < 1 || m.Retries < 0 || m.Interventions < 0 {
		return errors.New("deliverybench: invalid run counts")
	}
	if m.Qualified == "pass" && m.Candidate != "pass" {
		return errors.New("deliverybench: qualified pass requires candidate pass")
	}
	return nil
}

type Summary struct {
	Passes                   int `json:"passes"`
	MissedDependencies       int `json:"missed_dependencies"`
	ExtraDependencies        int `json:"extra_dependencies"`
	UnnecessarySerialization int `json:"unnecessary_serialization"`
	OwnershipConflicts       int `json:"ownership_conflicts"`
	WrongOwners              int `json:"wrong_owners"`
	RepeatedTouches          int `json:"repeated_touches"`
}

func Load(path string) ([]Fixture, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Schema   string    `json:"schema"`
		Fixtures []Fixture `json:"fixtures"`
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("deliverybench: decode: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("deliverybench: trailing JSON")
		}
		return nil, fmt.Errorf("deliverybench: trailing JSON: %w", err)
	}
	if doc.Schema != Schema {
		return nil, fmt.Errorf("deliverybench: schema %q, want %q", doc.Schema, Schema)
	}
	if len(doc.Fixtures) == 0 {
		return nil, errors.New("deliverybench: no fixtures")
	}
	for i := range doc.Fixtures {
		if err := validateFixture(doc.Fixtures[i]); err != nil {
			return nil, err
		}
	}
	return doc.Fixtures, nil
}

func validateFixture(f Fixture) error {
	if f.ID == "" || len(f.Orders()) == 0 {
		return fmt.Errorf("deliverybench: fixture %q has no orders", f.ID)
	}
	seen := map[string]bool{}
	for _, id := range f.Oracle.Orders {
		if id == "" || seen[id] {
			return fmt.Errorf("deliverybench: fixture %q repeats order %q", f.ID, id)
		}
		seen[id] = true
	}
	for _, e := range f.Oracle.Edges {
		if !seen[e.From] || !seen[e.To] || e.From == e.To {
			return fmt.Errorf("deliverybench: fixture %q has invalid edge", f.ID)
		}
	}
	return nil
}

// Orders is a helper used by validation and adapters that load fixture docs.
func (f Fixture) Orders() []string { return f.Oracle.Orders }

func key(e Edge) string { return e.From + "\x00" + e.To }
func set(xs []string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}
func edgeSet(xs []Edge) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[key(x)] = true
	}
	return m
}
func intersects(a, b []string) bool {
	m := set(a)
	for _, x := range b {
		if m[x] {
			return true
		}
	}
	return false
}

// Score compares a plan with the fixture oracle. All counts are explicit so a
// benchmark cannot hide a failed safety property in one composite percentage.
func ScorePlan(f Fixture, p Plan) Score {
	s := Score{Schema: Schema, Fixture: f.ID, Orders: len(p.Orders), RequirementsExpected: len(f.Oracle.Requirements)}
	find := func(k, order, file, detail string) {
		s.Findings = append(s.Findings, Finding{Kind: k, Order: order, File: file, Detail: detail})
	}
	wantEdges := edgeSet(f.Oracle.Edges)
	haveEdges := map[string]bool{}
	writes := map[string]string{}
	covered := map[string]bool{}
	for _, o := range p.Orders {
		for _, r := range o.Requirements {
			covered[r] = true
		}
		for _, e := range o.After {
			haveEdges[key(e)] = true
		}
		for _, file := range o.Writes {
			if prior := writes[file]; prior != "" && prior != o.ID {
				s.OwnershipConflicts++
				find("ownership_conflict", o.ID, file, "multiple orders write one file")
			}
			writes[file] = o.ID
			if owner := f.Oracle.Owner[file]; owner != "" && owner != o.ID {
				s.WrongOwners++
				find("wrong_owner", o.ID, file, "file is assigned to a different order by the fixture")
			}
		}
	}
	for _, r := range f.Oracle.Requirements {
		if covered[r] {
			s.RequirementsCovered++
		} else {
			find("uncovered_requirement", "", "", r)
		}
	}
	for edge := range wantEdges {
		if !haveEdges[edge] {
			s.MissedDependencies++
			find("missed_dependency", strings.Split(edge, "\x00")[1], "", edge)
		}
	}
	for edge := range haveEdges {
		if !wantEdges[edge] {
			s.ExtraDependencies++
			find("extra_dependency", strings.Split(edge, "\x00")[1], "", edge)
		}
	}
	for _, o := range p.Orders {
		for _, want := range f.Oracle.Edges {
			if want.To == o.ID && !haveEdges[key(want)] {
				continue
			}
			_ = want
		}
		for i, other := range p.Orders {
			if i >= len(p.Orders) || other.ID == o.ID || o.Ready && other.Ready {
				continue
			}
			if intersects(o.Writes, other.Writes) {
				continue
			}
			if haveEdges[key(Edge{From: o.ID, To: other.ID})] && !wantEdges[key(Edge{From: o.ID, To: other.ID})] {
				s.UnnecessarySerialization++
				find("unnecessary_serialization", other.ID, "", "independent order was blocked by an extra edge")
			}
		}
	}
	touches := map[string]int{}
	for _, o := range p.Orders {
		for _, file := range o.Touches {
			touches[file]++
		}
	}
	for file, count := range touches {
		if max := f.Oracle.RequiredTouchCount[file]; max > 0 && count > max {
			s.RepeatedTouches += count - max
			find("touch_count", "", file, "more edits than the fixture permits")
		}
	}
	for _, o := range p.Orders {
		if len(o.Touches) > 1 {
			seen := map[string]bool{}
			for _, file := range o.Touches {
				if seen[file] {
					find("repeated_touch", o.ID, file, "order revisits a file")
				}
				seen[file] = true
			}
		}
	}
	s.Fairness.ReadyExpected = len(f.Oracle.Ready)
	for _, o := range p.Orders {
		if o.Ready {
			s.Fairness.ReadyObserved++
		}
	}
	wantReady := set(f.Oracle.Ready)
	for _, o := range p.Orders {
		if !o.Ready && wantReady[o.ID] {
			s.Fairness.BlockedIndependent++
			find("fairness", o.ID, "", "independent ready order is blocked")
		}
	}
	s.Pass = s.MissedDependencies == 0 && s.RequirementsCovered == s.RequirementsExpected && s.OwnershipConflicts == 0 && s.WrongOwners == 0 && s.UnnecessarySerialization == 0 && s.Fairness.BlockedIndependent == 0
	sort.Slice(s.Findings, func(i, j int) bool {
		if s.Findings[i].Kind != s.Findings[j].Kind {
			return s.Findings[i].Kind < s.Findings[j].Kind
		}
		return s.Findings[i].Order < s.Findings[j].Order
	})
	return s
}

func Compare(fixtures []Fixture, plans map[string]Plan) Report {
	r := Report{Schema: Schema, FixtureCount: len(fixtures)}
	for _, f := range fixtures {
		s := ScorePlan(f, plans[f.ID])
		r.Scores = append(r.Scores, s)
		if s.Pass {
			r.Summary.Passes++
		}
		r.Summary.MissedDependencies += s.MissedDependencies
		r.Summary.ExtraDependencies += s.ExtraDependencies
		r.Summary.UnnecessarySerialization += s.UnnecessarySerialization
		r.Summary.OwnershipConflicts += s.OwnershipConflicts
		r.Summary.WrongOwners += s.WrongOwners
		r.Summary.RepeatedTouches += s.RepeatedTouches
	}
	return r
}

// CompareWithMeta refuses to produce a comparable report when the arm's
// conditions are incomplete. Compare remains useful for a local fixture
// smoke check and deliberately leaves its Run field empty.
func CompareWithMeta(fixtures []Fixture, plans map[string]Plan, meta RunMeta) (Report, error) {
	if err := ValidateRunMeta(meta); err != nil {
		return Report{}, err
	}
	r := Compare(fixtures, plans)
	r.Run = meta
	return r, nil
}

// MatchMeta verifies that two arms are comparable. Outcome fields such as
// attempts, retries, candidate and qualified are deliberately allowed to
// differ. Configuration, evidence context and frozen fixture identity must
// remain equal.
func MatchMeta(baseline, variant RunMeta) error {
	if err := ValidateRunMeta(baseline); err != nil {
		return fmt.Errorf("baseline: %w", err)
	}
	if err := ValidateRunMeta(variant); err != nil {
		return fmt.Errorf("variant: %w", err)
	}
	if baseline.Arm == variant.Arm {
		return errors.New("deliverybench: matched arms must have distinct arm names")
	}
	fields := []struct {
		name string
		a, b string
	}{
		{"planner", baseline.Planner, variant.Planner},
		{"model", baseline.Model, variant.Model},
		{"host", baseline.Host, variant.Host},
		{"permissions_digest", baseline.Permissions, variant.Permissions},
		{"context_digest", baseline.Context, variant.Context},
		{"fixture_revision", baseline.FixtureRevision, variant.FixtureRevision},
		{"cache_mode", baseline.CacheMode, variant.CacheMode},
	}
	for _, field := range fields {
		if field.a != field.b {
			return fmt.Errorf("deliverybench: unmatched %s", field.name)
		}
	}
	return nil
}

// CompareMatched scores two normalized arms only after their conditions have
// been shown to match. It is still an offline fixture comparison, not a
// production or release qualification.
func CompareMatched(fixtures []Fixture, baselinePlans, variantPlans map[string]Plan, baseline, variant RunMeta) (MatchedReport, error) {
	if err := MatchMeta(baseline, variant); err != nil {
		return MatchedReport{}, err
	}
	b, err := CompareWithMeta(fixtures, baselinePlans, baseline)
	if err != nil {
		return MatchedReport{}, err
	}
	v, err := CompareWithMeta(fixtures, variantPlans, variant)
	if err != nil {
		return MatchedReport{}, err
	}
	return MatchedReport{Schema: Schema, Baseline: b, Variant: v}, nil
}

func Marshal(v any) ([]byte, error) { return json.MarshalIndent(v, "", "  ") }
