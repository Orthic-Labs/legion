package audit

import "fmt"

// The three verdicts of an ordinary audit.
const (
	VerdictBlock   = "BLOCK"
	VerdictUnknown = "UNKNOWN"
	VerdictPass    = "PASS"
)

// blocksVerdict reports whether a finding of this severity blocks: high and critical do, medium and low are listed only.
func blocksVerdict(severity string) bool { return severityRank(severity) >= severityRank("high") }

func severityRank(s string) int {
	switch s {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	}
	return 1
}

// PreReviewBlockers lists what blocks before any reviewer has run: a failed gate result or a standing high or critical scanner finding.
func PreReviewBlockers(facts OrdinaryFacts) []string {
	var out []string
	for _, row := range facts.Checks {
		if row.Failed {
			out = append(out, row.ID+" failed in the stored gate result")
		}
	}
	for _, f := range facts.Findings {
		if blocksVerdict(f.Severity) {
			out = append(out, fmt.Sprintf("%s finding %s (%s) at %s", f.Check, f.ID, f.Severity, f.Location))
		}
	}
	return out
}

// PreReviewVerdict is BLOCK only when something in PreReviewBlockers blocks, and otherwise UNKNOWN: no file has been read.
func PreReviewVerdict(facts OrdinaryFacts) string {
	if len(PreReviewBlockers(facts)) > 0 {
		return VerdictBlock
	}
	return VerdictUnknown
}
