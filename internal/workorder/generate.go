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

func appendChecks(dst []Check, values ...Check) []Check {
	seen := map[string]bool{}
	for _, c := range dst {
		seen[c.ID] = true
	}
	for _, c := range values {
		if c.ID != "" && !seen[c.ID] {
			dst = append(dst, c)
			seen[c.ID] = true
		}
	}
	slices.SortFunc(dst, func(a, b Check) int { return strings.Compare(a.ID, b.ID) })
	return dst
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
	for _, e := range entries {
		if !identifier.MatchString(e.ID) {
			return nil, fmt.Errorf("entry %q: stable ID required", e.ID)
		}
		key := e.Owner
		if key == "" {
			key = "entry:" + e.ID
		}
		g := groups[key]
		if g == nil {
			g = &orderGroup{key: key, owner: e.Owner}
			groups[key] = g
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
		out = append(out, *groups[key])
	}
	return out, nil
}

func groupOrder(in ApprovedPlan, g orderGroup) Order {
	first := g.entries[0]
	id := g.key
	if strings.HasPrefix(id, "entry:") {
		id = strings.TrimPrefix(id, "entry:")
	}
	o := Order{Schema: "legion.workorder.v1", ID: id, Revision: 1, Goal: first.Goal, Scope: first.Scope, Base: first.Base, Ref: first.Ref, Target: first.Target, Host: first.Host, AllowedFiles: append([]string{}, first.AllowedFiles...), Method: first.Method, Acceptance: append([]Check{}, first.Acceptance...), QuickCheck: first.QuickCheck, Resources: first.Resources, Time: first.Time, Cost: first.Cost, Attempts: first.Attempts, Priority: first.Priority, Owner: g.owner, Authority: first.Authority, Source: append([]string{}, first.Source...), Writes: append([]string{}, first.Writes...), Reads: append([]string{}, first.Reads...), After: append([]Edge{}, first.After...), Check: first.Check, Hold: first.Hold, Fallback: first.Fallback, Requirements: entryRequirements(first), NonGoals: append([]string{}, first.NonGoals...)}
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
		o.Check = "manual acceptance evidence"
	}
	if len(o.Acceptance) == 0 {
		o.Acceptance = []Check{{ID: id + "-acceptance", Kind: "manual", Target: o.Target, Manual: true}}
	}
	if len(o.Writes) > 0 && len(o.AllowedFiles) == 0 {
		o.AllowedFiles = append([]string{}, o.Writes...)
	}
	for _, e := range g.entries[1:] {
		o.Requirements = appendUnique(o.Requirements, entryRequirements(e)...)
		o.NonGoals = appendUnique(o.NonGoals, e.NonGoals...)
		o.Source = appendUnique(o.Source, e.Source...)
		o.Writes = appendUnique(o.Writes, e.Writes...)
		o.Reads = appendUnique(o.Reads, e.Reads...)
		o.AllowedFiles = appendUnique(o.AllowedFiles, e.AllowedFiles...)
		o.Acceptance = appendChecks(o.Acceptance, e.Acceptance...)
		o.After = append(o.After, e.After...)
		if e.Goal != "" && !strings.Contains(o.Goal, e.Goal) {
			o.Goal += "; " + e.Goal
		}
		if e.Hold != "" {
			o.Hold = appendReason(o.Hold, e.Hold)
		}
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
		if len(e.Acceptance) == 0 && e.Check == "" {
			o.Hold = appendReason(o.Hold, "missing acceptance evidence for "+e.ID)
		}
	}
	return o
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
		orders = append(orders, groupOrder(in, g))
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
	seen := map[string]bool{}
	out := make([]Edge, 0, len(edges))
	for _, e := range edges {
		key := fmt.Sprintf("%s:%d:%s", e.Order, e.Revision, e.Milestone)
		if !seen[key] {
			seen[key] = true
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
