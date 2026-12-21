package audit

import (
	"fmt"
	"strings"
)

// One file can be assigned to several lenses. A single answer adds to the
// distinct file count but cannot discharge the other assignments.
func renderReviewProgress(b *strings.Builder, r *OrdinaryRun) (awaiting, uncertain int) {
	if r.Plan != nil {
		total := 0
		for _, lens := range r.Plan.Lenses {
			total += len(lens.Units)
		}
		fmt.Fprintf(b, "Accepted %d of %d lens assignments. [Review plan](review.json)\n\n", r.AcceptedUnits, total)
	}
	if len(r.Groups) == 0 {
		return
	}
	confirmed, refuted := 0, 0
	for _, g := range r.Groups {
		switch g.Challenge {
		case ChallengeConfirmed:
			confirmed++
		case ChallengeRefuted:
			refuted++
		case ChallengeUncertain:
			uncertain++
		default:
			awaiting++
		}
	}
	fmt.Fprintf(b, "Review groups include %d confirmed, %d refuted, %d uncertain & %d awaiting challenge.\n\n", confirmed, refuted, uncertain, awaiting)
	return
}

// Keep every disposition in its original file. For large runs, include a
// linked example from each outcome instead of thousands of repeated hashes.
func renderDecisionSummary(b *strings.Builder, r *OrdinaryRun) {
	if len(r.Decisions) == 0 && len(r.Pending) == 0 {
		return
	}
	totals := map[string]int{}
	for _, d := range r.Decisions {
		totals[d.Verdict]++
	}
	fmt.Fprintf(b, "\n## Scanner observations\n\n%d independent decisions recorded, %d ready for review. See [sources](checks/observations.json)", len(r.Decisions), len(r.Pending))
	if len(r.Decisions) > 0 {
		fmt.Fprintf(b, " & [decisions](decisions/). Recorded outcomes include %d confirmed, %d refuted & %d uncertain", totals[ChallengeConfirmed], totals[ChallengeRefuted], totals[ChallengeUncertain])
	}
	b.WriteString(".\n\n")
	examples := len(r.Decisions) > 24
	if examples {
		b.WriteString("One example per outcome follows. The decisions folder contains every reason & source anchor.\n\n")
	}
	seen := map[string]bool{}
	for _, d := range r.Decisions {
		if examples && seen[d.Verdict] {
			continue
		}
		seen[d.Verdict] = true
		fmt.Fprintf(b, "- %s %s — %s\n", reportLink(reportText(d.Subject), "decisions/"+decisionFile(d.Subject)), reportText(d.Verdict), reportText(d.Reason))
	}
}

func reportGapReasons(gaps []string) string {
	uncertain := 0
	var reasons []string
	for _, g := range gaps {
		if strings.HasPrefix(g, "uncertain:") {
			uncertain++
			continue
		}
		reasons = append(reasons, g)
	}
	if uncertain > 0 {
		reasons = append(reasons, fmt.Sprintf("%d uncertain observations in the decisions folder", uncertain))
	}
	return strings.Join(reasons, ", ")
}
