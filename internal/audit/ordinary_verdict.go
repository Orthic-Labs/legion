package audit

// The three verdicts of an ordinary audit.
const (
	VerdictBlock   = "BLOCK"
	VerdictUnknown = "UNKNOWN"
	VerdictPass    = "PASS"
)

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

// PreReviewVerdict is BLOCK for a standing scanner finding or a failed gate result, and otherwise UNKNOWN.
func PreReviewVerdict(facts OrdinaryFacts) string {
	for _, row := range facts.Checks {
		if row.Failed {
			return VerdictBlock
		}
	}
	for _, f := range facts.Findings {
		if severityRank(f.Severity) >= severityRank("medium") {
			return VerdictBlock
		}
	}
	return VerdictUnknown
}
