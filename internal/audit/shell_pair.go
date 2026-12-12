package audit

import (
	"encoding/json"
	"sort"
)

// ShellPairLimitations lists what a CompareShellPairs result does not prove.
var ShellPairLimitations = []string{
	"a clean pair proves only that persisted source.raw records agree with the supplied report records by digest, not that ShellCheck ran, covered the files or that the report is the run's real stdout",
	"completeness is relative to the supplied persisted list: the caller must supply every candidate of the same run, a partial list reports the rest as missing",
	"only raw digests are compared, path, line, rule and candidate ids are checked by CompareShellAnchor and VerifyShellDigests",
	"digests inherit the ShellDigestLimitations: floats, exponents, -0 and out of range integers are non-digestible, not different",
	"records that differ only by whitespace or escaping canonicalise equal and match; key order is part of the digest, so reordered keys are different",
}

const (
	ShellPairMatch         = "match"
	ShellPairDifferent     = "different"
	ShellPairNonDigestible = "non-digestible"
	ShellPairMissing       = "missing"
	ShellPairDuplicate     = "duplicate"
	ShellPairExtra         = "extra"
)

// ShellPersistedRaw is one persisted source.raw with its source.recordOrdinal.
type ShellPersistedRaw struct {
	Ordinal int
	Raw     json.RawMessage
}

// ShellPairEntry is the outcome for one ordinal. ReportDigest and PersistedDigest
// are empty when that side is absent or non-digestible. Detail names the side
// ("report", "persisted" or "both") for non-digestible and duplicate entries.
type ShellPairEntry struct {
	Ordinal         int
	Status          string
	ReportDigest    string
	PersistedDigest string
	Detail          string
}

// ShellPairResult lists one entry per ordinal seen on either side, ascending.
// Complete is true only when every entry is a match; two empty sides are
// complete, which proves nothing about ShellCheck having run.
type ShellPairResult struct {
	Entries  []ShellPairEntry
	Complete bool
}

// Count returns how many entries carry status.
func (r ShellPairResult) Count(status string) int {
	n := 0
	for _, e := range r.Entries {
		if e.Status == status {
			n++
		}
	}
	return n
}

// CompareShellPairs pairs report.Records with persisted by ordinal and compares
// ShellRawDigest of each side. A duplicate ordinal on either side is reported
// once as duplicate and not compared. A negative persisted ordinal is extra.
// Precedence per ordinal: duplicate, missing, extra, non-digestible, then
// different or match. It is pure and never certifies that ShellCheck ran.
func CompareShellPairs(report ShellReport, persisted []ShellPersistedRaw) ShellPairResult {
	rep := map[int]*shellPairSide{}
	per := map[int]*shellPairSide{}
	for _, rec := range report.Records {
		s := rep[rec.Ordinal]
		if s == nil {
			s = &shellPairSide{}
			rep[rec.Ordinal] = s
		}
		s.raws = append(s.raws, rec.Raw)
	}
	for _, p := range persisted {
		s := per[p.Ordinal]
		if s == nil {
			s = &shellPairSide{}
			per[p.Ordinal] = s
		}
		s.raws = append(s.raws, p.Raw)
	}
	seen := map[int]bool{}
	var ordinals []int
	for o := range rep {
		seen[o] = true
		ordinals = append(ordinals, o)
	}
	for o := range per {
		if !seen[o] {
			ordinals = append(ordinals, o)
		}
	}
	sort.Ints(ordinals)

	res := ShellPairResult{Entries: make([]ShellPairEntry, 0, len(ordinals))}
	for _, o := range ordinals {
		r, p := rep[o], per[o]
		e := ShellPairEntry{Ordinal: o}
		switch {
		case (r != nil && len(r.raws) > 1) || (p != nil && len(p.raws) > 1):
			e.Status = ShellPairDuplicate
			e.Detail = duplicateSide(r, p)
		case p == nil:
			e.Status = ShellPairMissing
			e.Detail = "persisted"
		case r == nil || o < 0:
			e.Status = ShellPairExtra
			e.Detail = "persisted"
		default:
			rd, rerr := ShellRawDigest(r.raws[0])
			pd, perr := ShellRawDigest(p.raws[0])
			if rerr == nil {
				e.ReportDigest = rd
			}
			if perr == nil {
				e.PersistedDigest = pd
			}
			switch {
			case rerr != nil || perr != nil:
				e.Status = ShellPairNonDigestible
				e.Detail = nonDigestibleSide(rerr != nil, perr != nil)
			case rd != pd:
				e.Status = ShellPairDifferent
			default:
				e.Status = ShellPairMatch
			}
		}
		res.Entries = append(res.Entries, e)
	}
	res.Complete = true
	for _, e := range res.Entries {
		if e.Status != ShellPairMatch {
			res.Complete = false
			break
		}
	}
	return res
}

func duplicateSide(r, p *shellPairSide) string {
	rd := r != nil && len(r.raws) > 1
	pd := p != nil && len(p.raws) > 1
	switch {
	case rd && pd:
		return "both"
	case rd:
		return "report"
	}
	return "persisted"
}

type shellPairSide struct {
	raws []json.RawMessage
}

func nonDigestibleSide(report, persisted bool) string {
	switch {
	case report && persisted:
		return "both"
	case report:
		return "report"
	}
	return "persisted"
}
