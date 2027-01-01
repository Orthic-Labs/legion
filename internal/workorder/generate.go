package workorder

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
)

const IntakeSchema = "legion.workorder.intake.v1"

// ApprovedPlan is the small, host-neutral input to Workorder. It contains
// already approved entries; this package groups them but never invents scope
// or closes an issue.
type ApprovedPlan struct {
	Schema       string          `json:"schema"`
	Batch        string          `json:"batch"`
	Revision     int             `json:"revision"`
	Target       string          `json:"target"`
	Host         string          `json:"host"`
	Mode         string          `json:"mode"`
	Authority    string          `json:"authority"`
	SourceCommit string          `json:"source_commit"`
	SourceTree   string          `json:"source_tree"`
	Evidence     Evidence        `json:"evidence"`
	Requirements []string        `json:"requirements,omitempty"`
	Resources    Resources       `json:"resources"`
	Time         TimeBounds      `json:"time"`
	Cost         CostBounds      `json:"cost"`
	Entries      []ApprovedEntry `json:"entries"`
}

// ApprovedEntry maps one or more source issues or requirements to a bounded
// change. Entries with the same Owner are grouped into one order.
type ApprovedEntry struct {
	ID           string        `json:"id"`
	Issue        string        `json:"issue,omitempty"`
	Issues       []string      `json:"issues,omitempty"`
	Requirement  string        `json:"requirement,omitempty"`
	Requirements []string      `json:"requirements,omitempty"`
	Owner        string        `json:"owner"`
	Goal         string        `json:"goal"`
	Scope        string        `json:"scope"`
	NonGoals     []string      `json:"non_goals,omitempty"`
	Base         string        `json:"base,omitempty"`
	Ref          string        `json:"ref,omitempty"`
	Target       string        `json:"target,omitempty"`
	Host         string        `json:"host,omitempty"`
	AllowedFiles []string      `json:"allowed_files,omitempty"`
	Method       Method        `json:"method"`
	Acceptance   []Check       `json:"acceptance,omitempty"`
	QuickCheck   *Check        `json:"quick_check,omitempty"`
	Resources    Resources     `json:"resources"`
	Time         TimeBounds    `json:"time"`
	Cost         CostBounds    `json:"cost"`
	Attempts     AttemptBounds `json:"attempts"`
	Priority     int           `json:"priority"`
	Authority    string        `json:"authority,omitempty"`
	Source       []string      `json:"source,omitempty"`
	Writes       []string      `json:"writes,omitempty"`
	Reads        []string      `json:"reads,omitempty"`
	PinnedReads  []string      `json:"pinned_reads,omitempty"`
	After        []Edge        `json:"after,omitempty"`
	Check        string        `json:"check,omitempty"`
	Hold         string        `json:"hold,omitempty"`
	Fallback     string        `json:"fallback,omitempty"`
}

type GenerationSummary struct {
	Requirements int                 `json:"requirements"`
	Orders       int                 `json:"orders"`
	Ready        int                 `json:"ready"`
	Waiting      int                 `json:"waiting"`
	Held         int                 `json:"held"`
	Blocked      string              `json:"blocked,omitempty"`
	Groups       map[string][]string `json:"groups"`
	Coverage     map[string][]string `json:"coverage"`
	Holds        map[string]string   `json:"holds,omitempty"`
}

// GenerationResult is an auditable planning result. Graph is nil when strict
// graph validation found a conflict; the summary still says exactly why.
type GenerationResult struct {
	Schema    string            `json:"schema"`
	InputHash string            `json:"input_hash"`
	Evidence  Evidence          `json:"evidence"`
	Plan      Plan              `json:"plan"`
	Summary   GenerationSummary `json:"summary"`
	Graph     *Graph            `json:"graph,omitempty"`
}

func entryRequirements(e ApprovedEntry) []string {
	ids := append([]string{}, e.Issues...)
	ids = append(ids, e.Requirements...)
	if e.Issue != "" {
		ids = append(ids, e.Issue)
	}
	if e.Requirement != "" {
		ids = append(ids, e.Requirement)
	}
	if len(ids) == 0 && e.ID != "" {
		ids = append(ids, e.ID)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func appendUnique(dst []string, values ...string) []string {
	seen := make(map[string]bool, len(dst)+len(values))
	for _, v := range dst {
		seen[v] = true
	}
	for _, v := range values {
		if v != "" && !seen[v] {
			dst = append(dst, v)
			seen[v] = true
		}
	}
	slices.Sort(dst)
	return dst
}

func appendChecks(dst []Check, values ...Check) ([]Check, error) {
	seen := map[string]Check{}
	out := make([]Check, 0, len(dst)+len(values))
	for _, c := range append(append([]Check{}, dst...), values...) {
		if c.ID == "" {
			return nil, fmt.Errorf("acceptance check has no stable ID")
		}
		if prior, ok := seen[c.ID]; ok {
			if prior != c {
				return nil, fmt.Errorf("conflicting acceptance check %s", c.ID)
			}
			continue
		}
		seen[c.ID] = c
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b Check) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

func offlineDefaults(in ApprovedPlan, e ApprovedEntry) (Method, Resources, TimeBounds, CostBounds, AttemptBounds) {
	method := e.Method
	if method.Type == "" {
		method.Type = "offline"
	}
	if method.InputHash == "" {
		method.InputHash = Digest(e)
	}
	r := e.Resources
	t := e.Time
	c := e.Cost
	a := e.Attempts
	if r.CompileSlots == 0 && r.CPUSeconds == 0 && r.MemoryMB == 0 && r.DiskMB == 0 {
		r = in.Resources
	}
	if t.SoftSeconds == 0 && t.HardSeconds == 0 {
		t = in.Time
		if t.SoftSeconds == 0 && t.HardSeconds == 0 {
			t = TimeBounds{SoftSeconds: 1, HardSeconds: 60, NoProgressSeconds: 30}
		}
	}
	if a.MaxAttempts == 0 {
		a.MaxAttempts = 1
	}
	if a.Time.SoftSeconds == 0 && a.Time.HardSeconds == 0 {
		a.Time = t
	}
	if c.Maximum == 0 && c.Estimated == 0 {
		c = in.Cost
	}
	if a.Cost.Maximum == 0 && a.Cost.Estimated == 0 {
		a.Cost = c
	}
	return method, r, t, c, a
}

type orderGroup struct {
	key     string
	owner   string
	entries []ApprovedEntry
}

func groupEntries(entries []ApprovedEntry) ([]orderGroup, error) {
	groups := map[string]*orderGroup{}
	seen := map[string]bool{}
	for _, e := range entries {
		if !identifier.MatchString(e.ID) || seen[e.ID] {
			return nil, fmt.Errorf("entry %q: unique stable ID required", e.ID)
		}
		seen[e.ID] = true
		key := e.Owner
		if key == "" {
			key = "entry:" + e.ID
		}
		g := groups[key]
		if g == nil {
			g = &orderGroup{key: key, owner: e.Owner}
			groups[key] = g
		} else if g.owner != e.Owner {
			return nil, fmt.Errorf("entry %s: conflicting owner grouping", e.ID)
		}
		g.entries = append(g.entries, e)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	out := make([]orderGroup, 0, len(keys))
	for _, key := range keys {
		group := groups[key]
		slices.SortFunc(group.entries, func(a, b ApprovedEntry) int { return strings.Compare(a.ID, b.ID) })
		out = append(out, *group)
	}
	return out, nil
}

func entryOrder(in ApprovedPlan, first ApprovedEntry, id string) Order {
	o := Order{Schema: "legion.workorder.v1", ID: id, Revision: 1, Goal: first.Goal, Scope: first.Scope, Base: first.Base, Ref: first.Ref, Target: first.Target, Host: first.Host, AllowedFiles: append([]string{}, first.AllowedFiles...), Method: first.Method, Acceptance: append([]Check{}, first.Acceptance...), QuickCheck: first.QuickCheck, Resources: first.Resources, Time: first.Time, Cost: first.Cost, Attempts: first.Attempts, Priority: first.Priority, Owner: first.Owner, Authority: first.Authority, Source: append([]string{}, first.Source...), Writes: append([]string{}, first.Writes...), Reads: append([]string{}, first.Reads...), PinnedReads: append([]string{}, first.PinnedReads...), After: append([]Edge{}, first.After...), Check: first.Check, Hold: first.Hold, Fallback: first.Fallback, Requirements: entryRequirements(first), NonGoals: append([]string{}, first.NonGoals...)}
	if o.Goal == "" {
		o.Goal = "Implement approved entries for " + id
	}
	if o.Scope == "" {
		o.Scope = "approved entry scope"
	}
	if o.Base == "" {
		o.Base = in.SourceCommit
	}
	if o.Ref == "" {
		o.Ref = in.SourceCommit
	}
	if o.Target == "" {
		o.Target = in.Target
	}
	if o.Host == "" {
		o.Host = in.Host
	}
	if o.Authority == "" {
		o.Authority = in.Authority
	}
	method, resources, tm, cost, attempts := offlineDefaults(in, first)
	o.Method, o.Resources, o.Time, o.Cost, o.Attempts = method, resources, tm, cost, attempts
	if o.Check == "" {
		o.Check = "frozen acceptance checks"
	}
	if len(o.Writes) > 0 && len(o.AllowedFiles) == 0 {
		o.AllowedFiles = append([]string{}, o.Writes...)
	}
	return o
}

// Consolidating a permanent owner may combine explicitly approved files and
// acceptance, but must never choose between different execution contracts.
func groupOrder(in ApprovedPlan, g orderGroup) (Order, error) {
	id := g.key
	if g.owner == "" {
		id = strings.TrimPrefix(id, "entry:")
	}
	o := entryOrder(in, g.entries[0], id)
	var err error
	o.Acceptance, err = appendChecks(nil, o.Acceptance...)
	if err != nil {
		return Order{}, fmt.Errorf("%s: %w", id, err)
	}
	first := g.entries[0]
	for _, e := range g.entries[1:] {
		next := entryOrder(in, e, id)
		// An explicit method digest identifies actual execution input. Never
		// combine different inputs. Two omitted defaults can bind the entire
		// normalized group rather than only the first entry.
		if next.Method.Type != o.Method.Type ||
			(first.Method.InputHash == "") != (e.Method.InputHash == "") ||
			first.Method.InputHash != "" && next.Method.InputHash != o.Method.InputHash ||
			next.Base != o.Base || next.Ref != o.Ref || next.Target != o.Target ||
			next.Host != o.Host || next.Authority != o.Authority || next.Resources != o.Resources ||
			next.Time != o.Time || next.Cost != o.Cost || next.Attempts != o.Attempts ||
			next.Priority != o.Priority || next.Fallback != o.Fallback ||
			!sameCheck(next.QuickCheck, o.QuickCheck) {
			return Order{}, fmt.Errorf("%s: incompatible execution contract in entry %s; reconcile before grouping", id, e.ID)
		}
		o.Scope = appendDistinct(o.Scope, next.Scope)
		o.Goal = appendDistinct(o.Goal, next.Goal)
		o.Check = appendDistinct(o.Check, next.Check)
		o.Requirements = appendUnique(o.Requirements, next.Requirements...)
		o.NonGoals = appendUnique(o.NonGoals, next.NonGoals...)
		o.Source = appendUnique(o.Source, next.Source...)
		o.Writes = appendUnique(o.Writes, next.Writes...)
		o.Reads = appendUnique(o.Reads, next.Reads...)
		o.PinnedReads = appendUnique(o.PinnedReads, next.PinnedReads...)
		o.AllowedFiles = appendUnique(o.AllowedFiles, next.AllowedFiles...)
		o.Acceptance, err = appendChecks(o.Acceptance, next.Acceptance...)
		if err != nil {
			return Order{}, fmt.Errorf("%s: %w", id, err)
		}
		o.After = append(o.After, next.After...)
		o.Hold = appendDistinct(o.Hold, next.Hold)
	}
	if len(g.entries) > 1 && first.Method.InputHash == "" {
		o.Method.InputHash = Digest(g.entries)
	}
	if g.owner == "" {
		o.Hold = appendReason(o.Hold, "missing owner; grouping cannot be verified")
	}
	for _, e := range g.entries {
		if len(e.Source) == 0 {
			o.Hold = appendReason(o.Hold, "missing source coverage for "+e.ID)
		}
		if len(e.Writes) == 0 {
			o.Hold = appendReason(o.Hold, "missing write scope for "+e.ID)
		}
		if len(e.Acceptance) == 0 {
			o.Hold = appendReason(o.Hold, "missing frozen acceptance checks for "+e.ID)
		}
	}
	return o, nil
}

func sameCheck(a, b *Check) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func appendDistinct(old, value string) string {
	if value == "" || old == value {
		return old
	}
	if old == "" {
		return value
	}
	return old + "; " + value
}

func appendReason(old, reason string) string {
	if strings.TrimSpace(reason) == "" {
		return old
	}
	if old == "" {
		return reason
	}
	if strings.Contains(old, reason) {
		return old
	}
	return old + "; " + reason
}

func Generate(in ApprovedPlan) (GenerationResult, error) {
	if in.Schema != IntakeSchema {
		return GenerationResult{}, fmt.Errorf("unsupported intake schema %q; want %s", in.Schema, IntakeSchema)
	}
	if !identifier.MatchString(in.Batch) || in.Revision < 1 || !identifier.MatchString(in.Target) || !identifier.MatchString(in.Host) || !identifier.MatchString(in.Mode) || !identifier.MatchString(in.Authority) || len(in.Entries) == 0 {
		return GenerationResult{}, fmt.Errorf("intake requires batch, revision, target, host, mode, authority and entries")
	}
	if in.SourceCommit == "" {
		in.SourceCommit = in.Evidence.Commit
	}
	if in.SourceTree == "" {
		in.SourceTree = in.Evidence.Tree
	}
	if in.SourceCommit != in.Evidence.Commit || in.SourceTree != in.Evidence.Tree || !sourcePattern.MatchString(in.SourceCommit) || !sourcePattern.MatchString(in.SourceTree) {
		return GenerationResult{}, fmt.Errorf("intake source commit/tree must match evidence")
	}
	groups, err := groupEntries(in.Entries)
	if err != nil {
		return GenerationResult{}, err
	}
	requirements := append([]string{}, in.Requirements...)
	for _, e := range in.Entries {
		requirements = appendUnique(requirements, entryRequirements(e)...)
	}
	if !unique(requirements) {
		return GenerationResult{}, fmt.Errorf("intake requirements must be unique identifiers")
	}
	orders := make([]Order, 0, len(groups))
	for _, g := range groups {
		order, err := groupOrder(in, g)
		if err != nil {
			return GenerationResult{}, err
		}
		orders = append(orders, order)
	}
	for i := range orders {
		for j := range orders {
			if i == j {
				continue
			}
			for _, read := range orders[i].Reads {
				if slices.ContainsFunc(orders[j].Writes, func(write string) bool { return key(write) == key(read) }) {
					orders[i].After = append(orders[i].After, Edge{Order: orders[j].ID, Revision: orders[j].Revision, Milestone: "integrated", Reason: "reads producer output"})
				}
			}
		}
	}
	for i := range orders {
		orders[i].After = uniqueEdges(orders[i].After)
	}
	for i := range orders {
		for j := i + 1; j < len(orders); j++ {
			for _, a := range orders[i].Writes {
				if slices.ContainsFunc(orders[j].Writes, func(b string) bool { return key(a) == key(b) }) {
					reason := "overlapping write scope with " + orders[j].ID
					orders[i].Hold = appendReason(orders[i].Hold, reason)
					orders[j].Hold = appendReason(orders[j].Hold, "overlapping write scope with "+orders[i].ID)
				}
			}
		}
	}
	planTime := in.Time
	if planTime.SoftSeconds == 0 && planTime.HardSeconds == 0 {
		planTime = TimeBounds{SoftSeconds: 1, HardSeconds: 60, NoProgressSeconds: 30}
	}
	p := Plan{Schema: "legion.workorder.v1", Batch: in.Batch, Revision: in.Revision, Target: in.Target, Host: in.Host, Mode: in.Mode, Authority: in.Authority, SourceCommit: in.SourceCommit, SourceTree: in.SourceTree, Resources: in.Resources, Time: in.Time, Cost: in.Cost, Requirements: requirements, Orders: orders, EvidenceID: digest(in.Evidence)}
	p.Time = planTime
	result := GenerationResult{Schema: IntakeSchema, InputHash: Digest(in), Evidence: in.Evidence, Plan: p, Summary: GenerationSummary{Groups: map[string][]string{}, Coverage: map[string][]string{}, Holds: map[string]string{}}}
	for _, g := range groups {
		ids := make([]string, 0, len(g.entries))
		for _, e := range g.entries {
			ids = append(ids, e.ID)
		}
		result.Summary.Groups[g.key] = ids
	}
	for _, o := range orders {
		for _, req := range o.Requirements {
			result.Summary.Coverage[req] = appendUnique(result.Summary.Coverage[req], o.ID)
		}
		if o.Hold != "" {
			result.Summary.Holds[o.ID] = o.Hold
		}
	}
	g, freezeErr := freeze(p, in.Evidence)
	if freezeErr != nil {
		result.Summary.Blocked = freezeErr.Error()
		result.Summary.Held = len(orders)
	} else {
		result.Graph = &g
		result.Summary.Ready = len(g.Ready)
		result.Summary.Waiting = len(g.Waiting)
		result.Summary.Held = len(g.Held)
	}
	result.Summary.Requirements = len(requirements)
	result.Summary.Orders = len(orders)
	return result, nil
}

func uniqueEdges(edges []Edge) []Edge {
	seen := map[string]int{}
	out := make([]Edge, 0, len(edges))
	for _, e := range edges {
		key := fmt.Sprintf("%s:%d:%s", e.Order, e.Revision, e.Milestone)
		if index, ok := seen[key]; ok {
			out[index].Reason = appendDistinct(out[index].Reason, e.Reason)
		} else {
			seen[key] = len(out)
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b Edge) int { return strings.Compare(a.Order, b.Order) })
	return out
}

func DecodeApprovedPlan(data []byte) (ApprovedPlan, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var in ApprovedPlan
	if err := dec.Decode(&in); err != nil {
		return in, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return in, fmt.Errorf("unexpected trailing data")
	}
	return in, nil
}
