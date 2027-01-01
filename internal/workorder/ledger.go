package workorder

// The planning ledger expresses obligations that cannot be represented as V1
// runnable orders (for example, read-only preparation or held native proof).
// It is NOT an execution graph and carries no admission or completion receipt.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const LedgerSchema = "legion.workorder.ledger.v1"

type Ledger struct {
	Schema       string              `json:"schema"`
	Batch        string              `json:"batch"`
	Revision     int                 `json:"revision"`
	Sources      []LedgerSource      `json:"sources"`
	Requirements []LedgerRequirement `json:"requirements"`
	Records      []LedgerRecord      `json:"records"`
}

type LedgerSource struct {
	Repo       string   `json:"repo"`
	Commit     string   `json:"commit"`
	Graph      string   `json:"graph"`
	Generation string   `json:"generation,omitempty"`
	Coverage   string   `json:"coverage"`
	Fallback   []string `json:"fallback,omitempty"`
}

type LedgerRequirement struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Source string `json:"source"`
}

type LedgerRecord struct {
	ID        string   `json:"id"`
	Revision  int      `json:"revision"`
	Kind      string   `json:"kind"`
	State     string   `json:"state"`
	Repo      string   `json:"repo"`
	Owner     string   `json:"owner"`
	Authority string   `json:"authority"`
	Goal      string   `json:"goal"`
	Consumes  []string `json:"consumes,omitempty"`
	Reads     []string `json:"reads,omitempty"`
	Writes    []string `json:"writes,omitempty"`
	Covers    []string `json:"covers,omitempty"`
	After     []Edge   `json:"after,omitempty"`
	Check     string   `json:"check"`
	Expected  string   `json:"expected"`
	Evidence  string   `json:"evidence"`
	Hold      string   `json:"hold,omitempty"`
	Route     string   `json:"route,omitempty"`
}

type LedgerSummary struct {
	Schema      string            `json:"schema"`
	Digest      string            `json:"digest"`
	Obligations int               `json:"obligations"`
	Records     int               `json:"records"`
	Owners      map[string]string `json:"owners"`
	Coverage    map[string]string `json:"coverage"`
}

func DecodeLedger(data []byte) (Ledger, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var l Ledger
	if err := d.Decode(&l); err != nil {
		return l, err
	}
	if d.Decode(new(any)) != io.EOF {
		return l, fmt.Errorf("unexpected trailing data")
	}
	return l, nil
}

func ValidateLedger(l Ledger) (LedgerSummary, error) {
	s := LedgerSummary{Schema: "legion.workorder.ledger-check.v1", Owners: map[string]string{}, Coverage: map[string]string{}}
	bad := func(format string, args ...any) (LedgerSummary, error) {
		return LedgerSummary{}, fmt.Errorf(format, args...)
	}
	nonempty := func(v string) bool { return strings.TrimSpace(v) != "" }
	if l.Schema != LedgerSchema || !identifier.MatchString(l.Batch) || l.Revision < 1 || len(l.Sources) == 0 || len(l.Records) == 0 || len(l.Requirements) == 0 {
		return bad("require ledger schema, batch, revision, sources, requirements and records")
	}
	src := map[string]LedgerSource{}
	for _, v := range l.Sources {
		if !identifier.MatchString(v.Repo) || src[v.Repo].Repo != "" || !sourcePattern.MatchString(v.Commit) || !nonempty(v.Coverage) {
			return bad("invalid or duplicate source %q", v.Repo)
		}
		switch v.Graph {
		case "fresh":
			if !nonempty(v.Generation) {
				return bad("%s: fresh graph requires generation", v.Repo)
			}
		case "stale", "incomplete", "unavailable", "disabled", "unsupported", "not-applicable":
		default:
			return bad("%s: unknown graph observation", v.Repo)
		}
		for _, p := range v.Fallback {
			if !exact(p) {
				return bad("%s: inexact fallback path %q", v.Repo, p)
			}
		}
		src[v.Repo] = v
	}
	req := map[string]bool{}
	for _, v := range l.Requirements {
		if !identifier.MatchString(v.ID) || req[v.ID] || !nonempty(v.Text) || !nonempty(v.Source) {
			return bad("invalid or duplicate requirement %q", v.ID)
		}
		req[v.ID] = true
	}
	records := map[string]LedgerRecord{}
	writers := map[string]string{}
	for _, v := range l.Records {
		if !identifier.MatchString(v.ID) || records[v.ID].ID != "" || v.Revision < 1 || src[v.Repo].Repo == "" || !identifier.MatchString(v.Owner) || !identifier.MatchString(v.Authority) || !nonempty(v.Goal) || !nonempty(v.Check) || !nonempty(v.Expected) || !nonempty(v.Evidence) {
			return bad("incomplete or duplicate record %q", v.ID)
		}
		switch v.State {
		case "ready":
			if nonempty(v.Hold) || len(v.After) > 0 {
				return bad("%s: ready cannot have a hold or unmet predecessor", v.ID)
			}
		case "waiting":
			if len(v.After) == 0 || nonempty(v.Hold) {
				return bad("%s: waiting requires predecessor and no hold", v.ID)
			}
		case "held":
			if !nonempty(v.Hold) {
				return bad("%s: held requires release condition", v.ID)
			}
		default:
			return bad("%s: unknown planning state", v.ID)
		}
		switch v.Kind {
		case "prepare":
			if len(v.Writes) > 0 || len(v.Covers) > 0 {
				return bad("%s: read-only preparation cannot reserve writes or prove requirements", v.ID)
			}
		case "implementation":
			if len(v.Writes) == 0 {
				return bad("%s: implementation requires exact writes", v.ID)
			}
		case "journey-proof", "native-proof", "release-proof":
			if len(v.Writes) > 0 || v.State != "held" {
				return bad("%s: target proof must be a separate held, write-free record", v.ID)
			}
			if v.Kind == "journey-proof" {
				switch v.Route {
				case "dev", "engine", "native", "mobile", "web", "package", "sdk", "unavailable":
				default:
					return bad("%s: journey proof requires a declared QA surface or unavailable route", v.ID)
				}
			}
		default:
			return bad("%s: unknown record kind", v.ID)
		}
		if len(v.Covers) > 0 && v.Owner == v.Authority {
			return bad("%s: acceptance authority must be independent of owner", v.ID)
		}
		if v.Kind == "implementation" && v.State == "ready" && src[v.Repo].Graph != "fresh" && len(src[v.Repo].Fallback) == 0 {
			return bad("%s: unavailable or incomplete graph requires source fallback or hold", v.ID)
		}
		for _, path := range append(append(append([]string{}, v.Reads...), v.Writes...), v.Consumes...) {
			if !exact(path) {
				return bad("%s: inexact repository path %q", v.ID, path)
			}
		}
		for _, path := range v.Writes {
			k := key(v.Repo) + ":" + key(path)
			if prior := writers[k]; prior != "" {
				return bad("%s: %s already reserved by %s; consolidate edits", v.ID, path, prior)
			}
			writers[k] = v.ID
			s.Owners[v.Repo+":"+path] = v.Owner
		}
		for _, id := range v.Covers {
			if !req[id] || s.Coverage[id] != "" {
				return bad("%s: unknown or multiply proven requirement %q", v.ID, id)
			}
			s.Coverage[id] = v.ID
		}
		records[v.ID] = v
	}
	for id := range req {
		if s.Coverage[id] == "" {
			return bad("uncovered obligation %s", id)
		}
	}
	for path := range writers {
		for i, c := range path {
			if c == '/' && writers[path[:i]] != "" {
				return bad("overlapping file reservations: %s", path)
			}
		}
	}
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
		v := records[id]
		seen := map[string]bool{}
		for _, e := range v.After {
			parent := records[e.Order]
			if parent.ID == "" || parent.Revision != e.Revision || seen[e.Order] || !nonempty(e.Reason) {
				return fmt.Errorf("%s: unknown, stale or repeated predecessor %s", id, e.Order)
			}
			seen[e.Order] = true
			switch parent.Kind {
			case "prepare":
				if e.Milestone != "prepared" {
					return fmt.Errorf("%s: preparation has only prepared milestone", id)
				}
			case "implementation":
				if e.Milestone != "integrated" && e.Milestone != "landed" {
					return fmt.Errorf("%s: implementation milestone must be integrated or landed", id)
				}
			default:
				if e.Milestone != "qualified" {
					return fmt.Errorf("%s: proof milestone must be qualified", id)
				}
			}
			if err := visit(e.Order); err != nil {
				return err
			}
		}
		for _, path := range v.Consumes {
			w := writers[key(v.Repo)+":"+key(path)]
			if w == "" || w == id || !seen[w] {
				return fmt.Errorf("%s: consumed write %s lacks milestone dependency", id, path)
			}
		}
		delete(active, id)
		done[id] = true
		return nil
	}
	for id := range records {
		if err := visit(id); err != nil {
			return LedgerSummary{}, err
		}
	}
	s.Digest = Digest(l)
	s.Obligations = len(l.Requirements)
	s.Records = len(l.Records)
	return s, nil
}
