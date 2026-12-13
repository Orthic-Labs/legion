package audit

import "sort"

// ShellPathComparison separates missing evidence from contradictions. The
// consumer must fingerprint paths before emitting any diagnostics.
type ShellPathComparison struct {
	MissingApplicable, MissingExamined, MissingDigests                          []string
	UnexpectedApplicable, UnexpectedExamined, UnexpectedDigests, ChangedDigests []string
	CountMismatch                                                               bool
}

func (c ShellPathComparison) Differs() bool {
	return c.CountMismatch || len(c.UnexpectedApplicable)+len(c.UnexpectedExamined)+len(c.UnexpectedDigests)+len(c.ChangedDigests) > 0
}

// CompareShellPaths requires an inventory-bound plan and a validated selection
// ledger. A deleted source is classified as examined, never sent to the tool.
// Missing evidence alone cannot establish a difference or successful execution.
func CompareShellPaths(plan ShellPlan, obs ShellObservation, paths ShellPathEvidence) (ShellPathComparison, error) {
	if _, err := CompareShellSelection(plan, obs); err != nil || plan.sourceDigests == nil || uint64(len(plan.Selected)) != plan.DenominatorCount {
		return ShellPathComparison{}, ErrShellSelection
	}
	c := ShellPathComparison{CountMismatch: uint64(len(paths.Examined)) != obs.AnalysisExamined || obs.AnalysisExamined != obs.Coverage.Examined}
	selected, inputs := map[string]bool{}, map[string]bool{}
	for _, p := range plan.Selected {
		selected[p] = true
		if _, base := plan.baseDigests[p]; !base {
			inputs[p] = true
		}
	}
	for _, p := range paths.Examined {
		if !selected[p] {
			c.UnexpectedExamined = append(c.UnexpectedExamined, p)
		}
		delete(selected, p)
	}
	for _, p := range paths.Applicable {
		if !inputs[p] {
			c.UnexpectedApplicable = append(c.UnexpectedApplicable, p)
		}
		delete(inputs, p)
	}
	for _, p := range plan.Selected {
		if selected[p] {
			c.MissingExamined = append(c.MissingExamined, p)
		}
		if inputs[p] {
			c.MissingApplicable = append(c.MissingApplicable, p)
		}
		if _, base := plan.baseDigests[p]; base {
			continue
		}
		expected, actual := plan.sourceDigests[p], paths.SourceDigests[p]
		if actual == "" || expected == "" {
			c.MissingDigests = append(c.MissingDigests, p)
		} else if actual != expected {
			c.ChangedDigests = append(c.ChangedDigests, p)
		}
	}
	applicable := map[string]bool{}
	for _, p := range paths.Applicable {
		applicable[p] = true
	}
	for p := range paths.SourceDigests {
		if !applicable[p] {
			c.UnexpectedDigests = append(c.UnexpectedDigests, p)
		}
	}
	sort.Strings(c.UnexpectedDigests)
	sort.Strings(c.UnexpectedExamined)
	sort.Strings(c.UnexpectedApplicable)
	return c, nil
}
