package audit

import (
	"slices"
	"testing"
)

func TestCauseDecisionsBindOriginalGroupsAndStayWithinOneFile(t *testing.T) {
	groups := GroupFindings([]ReviewRecord{{Lens: "reasoning.correctness", Unit: "u1", Findings: []ReviewFinding{
		{ID: "a", Path: "a.go", Cause: "bad default", Severity: "low", Claim: "default value ignored"},
		{ID: "b", Path: "a.go", Cause: "fallback value lost", Severity: "critical", Claim: "ignores fallback"},
		{ID: "c", Path: "b.go", Cause: "bad default", Severity: "critical", Claim: "ignores fallback"},
	}}})
	a, b, c := groups[0].Digest, groups[1].Digest, groups[2].Digest
	decision := func(digests ...string) causeMerge {
		return causeMerge{Digests: digests, Cause: "lost default", Reason: "Both use the same fallback."}
	}
	base := func() causeDecisions {
		return causeDecisions{SchemaVersion: 1, Kind: "legion-audit-grouping", FilesDigest: "tree", Reviewer: "host", Merges: []causeMerge{decision(a, b)}}
	}
	apply := func(d causeDecisions) []FindingGroup {
		t.Helper()
		out, err := applyCauses(groups, "tree", objectBytes(d))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	d := base()
	out := apply(d)
	d.Merges[0] = decision(b, a)
	reversed := apply(d)
	if len(out) != 2 || out[0].Digest != reversed[0].Digest || !slices.Equal(out[0].MergedFrom, []string{a, b}) || out[0].Severity != "critical" || out[1].Digest != c {
		t.Fatalf("unstable group identities or severity: %+v", out)
	}
	for name, change := range map[string]func(*causeDecisions){
		"wrong tree":           func(d *causeDecisions) { d.FilesDigest = "old" },
		"wrong type":           func(d *causeDecisions) { d.Kind = "legion-audit-groups" },
		"unknown version":      func(d *causeDecisions) { d.SchemaVersion = 2 },
		"missing reviewer":     func(d *causeDecisions) { d.Reviewer = " " },
		"empty":                func(d *causeDecisions) { d.Merges = nil },
		"one group":            func(d *causeDecisions) { d.Merges[0] = decision(a) },
		"same label elsewhere": func(d *causeDecisions) { d.Merges[0] = decision(a, c) },
		"repeated":             func(d *causeDecisions) { d.Merges[0] = decision(a, a) },
		"overlap":              func(d *causeDecisions) { d.Merges = append(d.Merges, decision(b, a)) },
		"stale":                func(d *causeDecisions) { d.Merges[0] = decision(a, "changed") },
		"missing reason":       func(d *causeDecisions) { d.Merges[0].Reason = " " },
		"missing cause":        func(d *causeDecisions) { d.Merges[0].Cause = " " },
	} {
		t.Run(name, func(t *testing.T) {
			bad := base()
			change(&bad)
			if _, err := applyCauses(groups, "tree", objectBytes(bad)); err == nil {
				t.Fatal("invalid merge accepted")
			}
		})
	}
}
