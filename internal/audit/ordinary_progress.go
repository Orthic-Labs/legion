package audit

import (
	"fmt"
	"sort"
	"strings"
)

// SecurityTopic counts how the assigned security units answered one topic. A
// topic nobody assessed is not the same as one a reviewer ruled out.
type SecurityTopic struct {
	ID                                   string
	Units                                int
	Assessed, NotApplicable, NotAssessed int
}

func securityTopics(plan *ReviewPlan, records []ReviewRecord) []SecurityTopic {
	if plan == nil {
		return nil
	}
	var out []SecurityTopic
	for _, l := range plan.Lenses {
		if l.ID != "reasoning.security" {
			continue
		}
		for _, question := range l.Questions {
			id, _, ok := strings.Cut(question, " — ")
			if !ok || !strings.HasPrefix(id, "security.") {
				continue
			}
			topic := SecurityTopic{ID: id, Units: len(l.Units)}
			for _, rec := range records {
				note := strings.ToLower(strings.TrimSpace(rec.Topics[id]))
				switch {
				case rec.Lens != l.ID || note == "" || strings.HasPrefix(note, "not assessed"):
				case strings.HasPrefix(note, "not applicable"):
					topic.NotApplicable++
				default:
					topic.Assessed++
				}
			}
			topic.NotAssessed = topic.Units - topic.Assessed - topic.NotApplicable
			out = append(out, topic)
		}
	}
	return out
}

func renderSecurityTopics(b *strings.Builder, topics []SecurityTopic) {
	if len(topics) == 0 {
		return
	}
	var open, ruledOut []string
	silent := 0
	for _, t := range topics {
		if t.NotAssessed == t.Units {
			silent++
		}
		if t.NotAssessed > 0 {
			open = append(open, fmt.Sprintf("%s %d of %d", reportCode(t.ID), t.NotAssessed, t.Units))
		}
		if t.NotApplicable > 0 {
			ruledOut = append(ruledOut, fmt.Sprintf("%s %d of %d", reportCode(t.ID), t.NotApplicable, t.Units))
		}
	}
	switch {
	case silent == len(topics):
		fmt.Fprintf(b, "Security topics not assessed: all %d, because no accepted unit records an assessment.\n\n", len(topics))
	case len(open) > 0:
		fmt.Fprintf(b, "Security topics not assessed, by assigned units: %s.\n\n", strings.Join(open, ", "))
	}
	if len(ruledOut) > 0 {
		fmt.Fprintf(b, "Security topics a reviewer called not applicable, by assigned units: %s.\n\n", strings.Join(ruledOut, ", "))
	}
}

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

// renderLensCoverage states per lens what was assigned and read, so no line
// implies that every lens read every file.
func renderLensCoverage(b *strings.Builder, r *OrdinaryRun) {
	if r.Plan == nil || len(r.Lenses) == 0 {
		return
	}
	b.WriteString("## Lens coverage\n\nEach lens is given only the files assigned to it. A file given to one lens is not given to the others, and a file in an accepted packet is not proof that anything in it was checked.\n\n")
	for _, c := range r.Lenses {
		if !c.Planned {
			fmt.Fprintf(b, "- %s: not planned. %d in-scope files are assigned to no unit of this lens.\n", reportCode(c.Lens), c.NotAssigned)
			continue
		}
		fmt.Fprintf(b, "- %s: %d of %d assigned units accepted, %d of %d assigned files in accepted packets", reportCode(c.Lens), c.AcceptedUnits, c.AssignedUnits, c.FilesInAccepted, c.AssignedFiles)
		if c.NotAssigned > 0 {
			fmt.Fprintf(b, ", %d in-scope files not assigned to it", c.NotAssigned)
		}
		if c.RequiredGap {
			b.WriteString(", required GAP")
		}
		b.WriteString(".\n")
	}
	switch g := r.Plan.GuideSource; {
	case g == nil:
		b.WriteString("\nGuides: this plan was frozen before lens guidance was packaged, so reviewers received no frozen guides.\n\n")
	case g.Limitation != "":
		fmt.Fprintf(b, "\nGuides: not delivered. %s.\n\n", reportText(g.Limitation))
	default:
		fmt.Fprintf(b, "\nGuides: frozen from audit skill %s as bounded excerpts with the digest of each guide, in %s.\n\n", reportText(g.Version), reportLink("invocations", "invocations/"))
	}
	limited := map[string]int{}
	for _, ref := range r.Plan.Invocations {
		for _, id := range ref.OmittedGuides {
			limited[id]++
		}
	}
	if len(limited) > 0 {
		var parts []string
		for id, n := range limited {
			parts = append(parts, fmt.Sprintf("%s in %d", reportCode(id), n))
		}
		sort.Strings(parts)
		fmt.Fprintf(b, "Matching guides left out by the limit of %d for each assignment, by assignments: %s. Guides are optional, so this blocks nothing.\n\n", maxInvocationGuides, strings.Join(parts, ", "))
	}
	if len(r.Plan.Dependencies) == 0 {
		return
	}
	b.WriteString("Dependency surface, counted apart from the app's files. Source that was read is local source inspected as a lead; its provenance says how far it is trusted, and none of it is shown to be the package Cargo.lock locks. A package that is not available is a recorded limitation, not a finding, and a lens that needed it to judge an effect stays a GAP.\n\n")
	for _, d := range r.Plan.Dependencies {
		if d.Available {
			fmt.Fprintf(b, "- %s: local source inspected, %d files in reviewer context; provenance %s: %s.\n", reportCode(d.label()), d.Included, reportCode(d.Provenance), reportText(provenanceNote(d.Provenance)))
		} else {
			fmt.Fprintf(b, "- %s: not available. %s.\n", reportCode(d.label()), reportText(d.Limitation))
		}
	}
	b.WriteString("\n")
}

// renderCommandLedger separates what ran from what was imported or only proposed.
func renderCommandLedger(b *strings.Builder, r *OrdinaryRun) {
	g := r.Facts.Gate
	if !g.Configured && !g.Stored && len(r.Facts.Tools) == 0 {
		return
	}
	b.WriteString("## Commands & imported evidence\n\n")
	switch {
	case g.Stored:
		fmt.Fprintf(b, "- Gate: stored result imported for tree %s, tests %s. %s\n", reportCode(g.Tree), reportText(g.TestsStatus), reportText(g.Note))
	case g.Configured:
		b.WriteString("- Gate: configured, with no stored result for this tree. Nothing is inferred from the absence.\n")
	default:
		b.WriteString("- Gate: not configured.\n")
	}
	for _, t := range r.Facts.Tools {
		fmt.Fprintf(b, "- %s, %s: %s", reportCode(t.Check), reportText(t.Name), reportText(t.Status))
		if t.Version != "" {
			fmt.Fprintf(b, ", version %s", reportText(t.Version))
		}
		if len(t.Command) > 0 && t.ExitCode != nil {
			fmt.Fprintf(b, ", executed %s, exit %d", reportCode(strings.Join(t.Command, " ")), *t.ExitCode)
		} else {
			b.WriteString(", not executed")
		}
		if t.Output != "" {
			b.WriteString(", " + reportLink("output", t.Output))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}
