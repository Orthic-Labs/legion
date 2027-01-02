// Package workorder checks an explicit planning draft. It cannot run a worker,
// execute a check, or certify a milestone.
package workorder

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

type Plan struct {
	Contract     *ContractSeal `json:"contract,omitempty"`
	Schema       string        `json:"schema,omitempty"`
	Batch        string        `json:"batch"`
	Revision     int           `json:"revision"`
	Target       string        `json:"target"`
	Host         string        `json:"host"`
	Mode         string        `json:"mode"`
	Authority    string        `json:"authority"`
	SourceCommit string        `json:"source_commit"`
	SourceTree   string        `json:"source_tree"`
	Resources    Resources     `json:"resources"`
	Time         TimeBounds    `json:"time"`
	Cost         CostBounds    `json:"cost"`
	EvidenceID   string        `json:"evidence_id"`
	Requirements []string      `json:"requirements"`
	Orders       []Order       `json:"orders"`
}
type Order struct {
	Schema       string        `json:"schema,omitempty"`
	ID           string        `json:"id"`
	Revision     int           `json:"revision"`
	Goal         string        `json:"goal"`
	Scope        string        `json:"scope"`
	NonGoals     []string      `json:"non_goals,omitempty"`
	Base         string        `json:"base"`
	Ref          string        `json:"ref"`
	Target       string        `json:"target"`
	Host         string        `json:"host"`
	AllowedFiles []string      `json:"allowed_files"`
	Method       Method        `json:"method"`
	Acceptance   []Check       `json:"acceptance"`
	QuickCheck   *Check        `json:"quick_check,omitempty"`
	Resources    Resources     `json:"resources"`
	Time         TimeBounds    `json:"time"`
	Cost         CostBounds    `json:"cost"`
	Attempts     AttemptBounds `json:"attempts"`
	Priority     int           `json:"priority"`
	Owner        string        `json:"owner,omitempty"`
	Authority    string        `json:"authority"`
	Requirements []string      `json:"requirements"`
	Source       []string      `json:"source"`
	Writes       []string      `json:"writes"`
	Reads        []string      `json:"reads,omitempty"`
	PinnedReads  []string      `json:"pinned_reads,omitempty"`
	After        []Edge        `json:"after,omitempty"`
	Check        string        `json:"check"`
	Hold         string        `json:"hold,omitempty"`
	Fallback     string        `json:"fallback,omitempty"`
}

type Method struct {
	Type      string `json:"type"`
	InputHash string `json:"input_hash"`
}

type Check struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Command string `json:"command,omitempty"`
	Target  string `json:"target"`
	Manual  bool   `json:"manual,omitempty"`
}

type Resources struct {
	CPUSeconds   int `json:"cpu_seconds"`
	MemoryMB     int `json:"memory_mb"`
	DiskMB       int `json:"disk_mb"`
	CompileSlots int `json:"compile_slots"`
}

type TimeBounds struct {
	SoftSeconds       int `json:"soft_seconds"`
	HardSeconds       int `json:"hard_seconds"`
	NoProgressSeconds int `json:"no_progress_seconds"`
}

type CostBounds struct {
	Estimated           float64 `json:"estimated"`
	Maximum             float64 `json:"maximum"`
	PerAttemptEstimated float64 `json:"per_attempt_estimated"`
	PerAttemptMaximum   float64 `json:"per_attempt_maximum"`
}

type AttemptBounds struct {
	MaxAttempts int        `json:"max_attempts"`
	Cost        CostBounds `json:"cost"`
	Time        TimeBounds `json:"time"`
}
type Edge struct {
	Order     string `json:"order"`
	Revision  int    `json:"revision"`
	Milestone string `json:"milestone"`
	Reason    string `json:"reason"`
}
type graph struct {
	Schema   string              `json:"schema"`
	Plan     Plan                `json:"plan"`
	Evidence Evidence            `json:"evidence"`
	Digest   string              `json:"digest"`
	Owners   map[string]string   `json:"owners"`
	Ready    []string            `json:"ready"`
	Waiting  map[string][]string `json:"waiting"`
	Held     map[string]string   `json:"held"`
}

// Graph is the immutable, evidence-bound execution graph produced by Freeze.
// It contains planning output only. It never starts workers or grants effects.
type Graph = graph

// Digest returns a canonical SHA-256 digest for a JSON value. Callers use it
// to bind plan, evidence and receipts to the exact content that was checked.
func Digest(v any) string { return digest(v) }

// DecodePlan parses a strict frozen plan document. Unknown fields and trailing
// data are rejected so an older reader cannot silently ignore a new contract.
func DecodePlan(data []byte) (Plan, error) { return decodePlan(data) }

// Freeze validates a planning draft against the observed repository evidence
// and returns its deterministic execution graph.
func Freeze(p Plan, e Evidence) (Graph, error) { return freeze(p, e) }

// DecodeGraph accepts only a complete graph produced by Freeze. Derived
// readiness, holds and ownership are recomputed, so a caller cannot forge a
// ready order by editing the JSON artifact.
func DecodeGraph(data []byte) (Graph, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var supplied graph
	if err := d.Decode(&supplied); err != nil {
		return graph{}, err
	}
	if d.Decode(new(any)) != io.EOF {
		return graph{}, fmt.Errorf("unexpected trailing data")
	}
	if supplied.Schema != "legion.workorder.v1" {
		return graph{}, fmt.Errorf("unsupported graph schema %q", supplied.Schema)
	}
	derived, err := freeze(supplied.Plan, supplied.Evidence)
	if err != nil {
		return graph{}, err
	}
	if supplied.Digest != derived.Digest || supplied.Schema != derived.Schema || !reflect.DeepEqual(supplied.Plan, derived.Plan) || !reflect.DeepEqual(supplied.Evidence, derived.Evidence) || !reflect.DeepEqual(supplied.Owners, derived.Owners) || !reflect.DeepEqual(supplied.Ready, derived.Ready) || !reflect.DeepEqual(supplied.Waiting, derived.Waiting) || !reflect.DeepEqual(supplied.Held, derived.Held) {
		return graph{}, fmt.Errorf("graph derived fields do not match the frozen plan")
	}
	return derived, nil
}

func digest(v any) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("sha256:%x", sha256.Sum256(b))
}
func decodePlan(data []byte) (Plan, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var p Plan
	if err := d.Decode(&p); err != nil {
		return p, err
	}
	if d.Decode(new(any)) != io.EOF {
		return p, fmt.Errorf("unexpected trailing data")
	}
	return p, nil
}

var identifier = regexp.MustCompile(`^[A-Za-z0-9#][A-Za-z0-9_./:#-]{0,159}$`)
var digestPattern = regexp.MustCompile(`^(?:sha256:)?[0-9a-fA-F]{64}$`)

// Git repositories normally identify commits and trees with 160-bit object
// IDs. Keep SHA-256 object-format repositories valid too; method inputs remain
// SHA-256 digests and continue using digestPattern.
var sourcePattern = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64}|sha256:[0-9a-fA-F]{64})$`)

func key(path string) string { return strings.ToLower(path) }
func exact(path string) bool {
	if !fs.ValidPath(path) || path == "." || !filepath.IsLocal(path) || strings.ContainsAny(path, "\\:*?[]\x00\r\n") {
		return false
	}
	for _, s := range strings.Split(path, "/") {
		if strings.EqualFold(s, ".git") || strings.TrimSpace(s) != s || strings.HasSuffix(s, ".") {
			return false
		}
	}
	return true
}
func unique(xs []string) bool {
	slices.Sort(xs)
	for i, v := range xs {
		if !identifier.MatchString(v) || i > 0 && v == xs[i-1] {
			return false
		}
	}
	return len(xs) > 0
}

func validTime(name string, t TimeBounds) error {
	if t.SoftSeconds <= 0 || t.HardSeconds <= 0 || t.SoftSeconds > t.HardSeconds || t.NoProgressSeconds < 0 {
		return fmt.Errorf("%s: invalid time bounds", name)
	}
	return nil
}

func validResources(name string, r Resources) error {
	if r.CPUSeconds < 0 || r.MemoryMB < 0 || r.DiskMB < 0 || r.CompileSlots < 0 {
		return fmt.Errorf("%s: resource bounds must be nonnegative", name)
	}
	return nil
}

func validCosts(name string, c CostBounds) error {
	if c.Estimated == 0 && c.Maximum == 0 && c.PerAttemptEstimated == 0 && c.PerAttemptMaximum == 0 {
		return nil // explicit no-model/offline work has no paid budget
	}
	if c.Estimated < 0 || c.Maximum <= 0 || c.Estimated > c.Maximum || c.PerAttemptEstimated < 0 || c.PerAttemptMaximum <= 0 || c.PerAttemptEstimated > c.PerAttemptMaximum {
		return fmt.Errorf("%s: invalid cost bounds", name)
	}
	return nil
}

func validatePlan(p Plan) error {
	if p.Schema != "" && p.Schema != "legion.workorder.v1" {
		return fmt.Errorf("unsupported plan schema %q", p.Schema)
	}
	if !identifier.MatchString(p.Host) || !identifier.MatchString(p.Mode) || !identifier.MatchString(p.Authority) || !sourcePattern.MatchString(p.SourceCommit) || !sourcePattern.MatchString(p.SourceTree) {
		return fmt.Errorf("plan: require named host, mode, authority and full source commit/tree digests")
	}
	if err := validResources("plan", p.Resources); err != nil {
		return err
	}
	if err := validTime("plan", p.Time); err != nil {
		return err
	}
	return validCosts("plan", p.Cost)
}

func validateCheck(name string, c Check) error {
	if !identifier.MatchString(c.ID) || !identifier.MatchString(c.Kind) || !identifier.MatchString(c.Target) {
		return fmt.Errorf("%s: check requires ID, kind and target", name)
	}
	if !c.Manual && strings.TrimSpace(c.Command) == "" {
		return fmt.Errorf("%s: mechanical check requires command", name)
	}
	return nil
}

// V1 only schedules implementation candidates. A journey or manual acceptance
// is not a mechanical implementation check; a qualified route and its receipts
// must be handled separately. Scratch admission also checks the runner’s
// actual mechanical capabilities; unsupported commands never become ready.
func requiresExternalProof(c Check) bool {
	if c.Manual {
		return true
	}
	switch strings.ToLower(c.Kind) {
	case "manual", "qa", "qa-journey", "qa-journeys", "journey", "journey-proof", "native", "native-qa", "native-proof", "visual", "visual-qa", "ui", "ux", "e2e", "integration-journey", "release-proof":
		return true
	default:
		return false
	}
}

// ScratchAdmissionProblem describes why this order cannot enter the currently
// supported patch runner. A declared command is not an approved executable
// adapter; neither the graph nor a worker can grant that authority. This check
// does not execute anything or prove the hash matches a candidate.
func ScratchAdmissionProblem(o Order) string {
	if o.Method.Type != "patch" {
		return fmt.Sprintf("method %s requires a qualified host adapter outside the V1 scratch runner", o.Method.Type)
	}
	checks := append([]Check(nil), o.Acceptance...)
	if o.QuickCheck != nil {
		checks = append(checks, *o.QuickCheck)
	}
	covered := map[string]bool{}
	for _, check := range checks {
		if requiresExternalProof(check) {
			return fmt.Sprintf("check %s requires an independently qualified QA or manual proof route", check.ID)
		}
		if check.Kind != "sha256" {
			return fmt.Sprintf("check %s kind %q requires an approved executable judge adapter; V1 scratch accepts only sha256", check.ID, check.Kind)
		}
		if check.Target != o.Target {
			return fmt.Sprintf("check %s has a mismatched target", check.ID)
		}
		fields := strings.Fields(check.Command)
		if len(fields) != 2 || len(fields[0]) != 64 || !digestPattern.MatchString(fields[0]) || !exact(fields[1]) {
			return fmt.Sprintf("check %s requires a SHA-256 digest and exact repository file path", check.ID)
		}
		if !slices.Contains(o.AllowedFiles, fields[1]) {
			return fmt.Sprintf("check %s path %q is outside exact allowed files", check.ID, fields[1])
		}
		covered[fields[1]] = true
	}
	for _, file := range o.Writes {
		if !covered[file] {
			return fmt.Sprintf("no independent hash check for %s", file)
		}
	}
	return ""
}

func validateOrder(p Plan, o Order) error {
	if o.Schema != "" && o.Schema != "legion.workorder.v1" {
		return fmt.Errorf("%s: unsupported order schema %q", o.ID, o.Schema)
	}
	if strings.TrimSpace(o.Scope) == "" || !identifier.MatchString(o.Base) || !identifier.MatchString(o.Ref) || o.Target != p.Target || o.Host != p.Host || (o.Owner != "" && !identifier.MatchString(o.Owner)) || !identifier.MatchString(o.Authority) {
		return fmt.Errorf("%s: require scope, base/ref, matching target/host and authority", o.ID)
	}
	if !identifier.MatchString(o.Method.Type) || !digestPattern.MatchString(o.Method.InputHash) {
		return fmt.Errorf("%s: method requires type and full input hash", o.ID)
	}
	if len(o.Acceptance) == 0 {
		return fmt.Errorf("%s: require acceptance criteria", o.ID)
	}
	checks := map[string]bool{}
	for i, check := range o.Acceptance {
		if err := validateCheck(fmt.Sprintf("%s acceptance %d", o.ID, i), check); err != nil {
			return err
		}
		if check.Target != o.Target || checks[check.ID] {
			return fmt.Errorf("%s: acceptance %s has a mismatched target or duplicate ID", o.ID, check.ID)
		}
		checks[check.ID] = true
	}
	for _, file := range o.PinnedReads {
		if slices.ContainsFunc(o.Reads, func(read string) bool { return key(read) == key(file) }) {
			return fmt.Errorf("%s: %s cannot be both pinned and consumed", o.ID, file)
		}
	}
	if o.QuickCheck != nil {
		if err := validateCheck(o.ID+" quick check", *o.QuickCheck); err != nil {
			return err
		}
		if o.QuickCheck.Target != o.Target {
			return fmt.Errorf("%s: quick check target differs from order", o.ID)
		}
	}
	if err := validResources(o.ID, o.Resources); err != nil {
		return err
	}
	if err := validTime(o.ID, o.Time); err != nil {
		return err
	}
	if err := validCosts(o.ID, o.Cost); err != nil {
		return err
	}
	if o.Attempts.MaxAttempts <= 0 {
		return fmt.Errorf("%s: max attempts must be positive", o.ID)
	}
	if err := validCosts(o.ID+" attempt", o.Attempts.Cost); err != nil {
		return err
	}
	if err := validTime(o.ID+" attempt", o.Attempts.Time); err != nil {
		return err
	}
	if o.Attempts.Cost.Maximum > 0 && o.Cost.Maximum > 0 && o.Attempts.Cost.Maximum > o.Cost.Maximum {
		return fmt.Errorf("%s: per-attempt maximum exceeds order maximum", o.ID)
	}
	allowed := map[string]bool{}
	for _, file := range o.AllowedFiles {
		if !exact(file) {
			return fmt.Errorf("%s: allowed file is not exact %q", o.ID, file)
		}
		allowed[key(file)] = true
	}
	for _, file := range o.Writes {
		if !exact(file) {
			return fmt.Errorf("%s: write path is not exact %q", o.ID, file)
		}
		if !allowed[key(file)] {
			return fmt.Errorf("%s: write %s is outside allowed files", o.ID, file)
		}
	}
	return nil
}

func freeze(p Plan, e Evidence) (graph, error) {
	if err := validateContractSeal(p); err != nil {
		return graph{}, err
	}
	if p.EvidenceID != digest(e) {
		return graph{}, fmt.Errorf("planning evidence changed: inspect again and reconcile the draft")
	}
	if !identifier.MatchString(p.Batch) || p.Revision < 1 || strings.TrimSpace(p.Target) == "" || !unique(p.Requirements) || len(p.Orders) == 0 {
		return graph{}, fmt.Errorf("require batch, positive revision, target, unique requirements and orders")
	}
	if err := validatePlan(p); err != nil {
		return graph{}, err
	}
	if p.SourceCommit != e.Commit || p.SourceTree != e.Tree {
		return graph{}, fmt.Errorf("plan source commit/tree do not match inspected evidence")
	}
	g := graph{Schema: "legion.workorder.v1", Plan: p, Evidence: e, Owners: map[string]string{}, Ready: []string{}, Waiting: map[string][]string{}, Held: map[string]string{}}
	byID := map[string]*Order{}
	writers := map[string]string{}
	coverage := map[string]bool{}
	for _, id := range p.Requirements {
		coverage[id] = false
	}
	slices.SortFunc(p.Orders, func(a, b Order) int { return strings.Compare(a.ID, b.ID) })
	for i := range p.Orders {
		o := &p.Orders[i]
		if !identifier.MatchString(o.ID) || byID[o.ID] != nil || o.Revision < 1 || strings.TrimSpace(o.Goal) == "" || strings.TrimSpace(o.Check) == "" || len(o.Source) == 0 || len(o.Writes) == 0 || !unique(o.Requirements) {
			return graph{}, fmt.Errorf("%q: require unique ID, positive revision, goal, check, source, writes and mapped requirements", o.ID)
		}
		if err := validateOrder(p, *o); err != nil {
			return graph{}, err
		}
		byID[o.ID] = o
		for _, id := range o.Requirements {
			if _, exists := coverage[id]; !exists {
				return graph{}, fmt.Errorf("%s: unknown requirement %s", o.ID, id)
			}
			coverage[id] = true
		}
		for _, paths := range [][]string{o.Source, o.Writes, o.Reads, o.PinnedReads} {
			slices.Sort(paths)
			for _, path := range paths {
				if !exact(path) {
					return graph{}, fmt.Errorf("%s: require exact repository file path %q", o.ID, path)
				}
			}
		}
		for _, file := range o.Writes {
			k := key(file)
			if owner := writers[k]; owner != "" {
				return graph{}, fmt.Errorf("%s and %s: consolidate %s into one writer", owner, o.ID, file)
			}
			writers[k] = o.ID
			g.Owners[file] = o.ID
		}
		slices.SortFunc(o.After, func(a, b Edge) int { return strings.Compare(a.Order, b.Order) })
	}
	for _, id := range p.Requirements {
		if !coverage[id] {
			return graph{}, fmt.Errorf("uncovered requirement %s", id)
		}
	}
	for file := range writers {
		for i, c := range file {
			if c == '/' && writers[file[:i]] != "" {
				return graph{}, fmt.Errorf("%s: overlapping writer scopes", file)
			}
		}
	}
	for _, o := range p.Orders {
		deps := map[string]bool{}
		for _, a := range o.After {
			parent := byID[a.Order]
			if parent == nil || deps[a.Order] {
				return graph{}, fmt.Errorf("%s: unknown or repeated predecessor %s", o.ID, a.Order)
			}
			if parent.Revision != a.Revision {
				return graph{}, fmt.Errorf("%s: stale predecessor revision for %s", o.ID, a.Order)
			}
			if (a.Milestone != "integrated" && a.Milestone != "landed" && a.Milestone != "qualified") || strings.TrimSpace(a.Reason) == "" {
				return graph{}, fmt.Errorf("%s: require milestone and reason", o.ID)
			}
			deps[a.Order] = true
		}
		for _, file := range o.Reads {
			if id := writers[key(file)]; id != "" && id != o.ID && !deps[id] {
				return graph{}, fmt.Errorf("%s reads %s from producer %s: declare the required milestone or recut", o.ID, file, id)
			}
		}
	}
	// Visit every edge even when its order is held. Cycles cannot be repaired by a receipt.
	active, done := map[string]bool{}, map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if active[id] {
			return fmt.Errorf("dependency cycle at %s", id)
		}
		if done[id] {
			return nil
		}
		active[id] = true
		o := byID[id]
		reason := strings.TrimSpace(o.Hold)
		if reason == "" && p.Contract != nil {
			reason = "contract trace is structural only; no qualified native executable test adapter"
		}
		if reason == "" {
			for _, check := range o.Acceptance {
				if check.Kind == "go-test" {
					reason = "Go test requires a qualified executable adapter; declaration is not execution"
					break
				}
				if requiresExternalProof(check) {
					reason = "acceptance " + check.ID + " requires an independently qualified QA or manual proof route outside the V1 implementation graph"
					break
				}
			}
		}
		if reason == "" && o.QuickCheck != nil && requiresExternalProof(*o.QuickCheck) {
			reason = "quick check " + o.QuickCheck.ID + " requires a qualified route outside the V1 implementation graph"
		}
		if reason == "" && p.Mode == "scratch" {
			reason = ScratchAdmissionProblem(*o)
		}
		if reason == "" && !IsFreshEvidence(e) && strings.TrimSpace(o.Fallback) == "" {
			reason = "review source and record fallback evidence for missing or incomplete planning inputs"
		}
		var waits []string
		for _, edge := range o.After {
			if err := visit(edge.Order); err != nil {
				return err
			}
			if g.Held[edge.Order] != "" && reason == "" {
				reason = "held prerequisite " + edge.Order
			}
			waits = append(waits, edge.Order)
		}
		switch {
		case reason != "":
			g.Held[id] = reason
		case len(waits) > 0:
			g.Waiting[id] = waits
		default:
			g.Ready = append(g.Ready, id)
		}
		delete(active, id)
		done[id] = true
		return nil
	}
	for _, o := range p.Orders {
		if err := visit(o.ID); err != nil {
			return graph{}, err
		}
	}
	slices.Sort(g.Ready)
	g.Digest = digest(g.Plan)
	return g, nil
}
