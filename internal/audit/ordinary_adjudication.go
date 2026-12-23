package audit

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// applyObservationReview overlays decisions. It never edits the scanner results,
// closes unrelated gaps, or treats an unanswered observation as a negative.
func applyObservationReview(run string, r *OrdinaryRun) error {
	set, links, err := observationInputs(run, r)
	if err != nil {
		return err
	}
	stored, err := readDecisions(run)
	if err != nil {
		return err
	}
	rows := map[string]*CheckRow{}
	for i := range r.Rows {
		rows[r.Rows[i].ID] = &r.Rows[i]
	}
	var accepted []ObservationTask
	resolve := func(task ObservationTask) (ObservationDecision, bool) {
		d, ok := stored[task.Subject]
		if !ok {
			r.Pending = append(r.Pending, task)
			return d, false
		}
		delete(stored, task.Subject)
		r.Decisions = append(r.Decisions, d)
		accepted = append(accepted, task)
		return d, d.Verdict != ChallengeUncertain
	}
	observed := map[string]Observation{}
	resolved := map[string]ObservationDecision{}
	counts, settled, confirmed := map[string]int{}, map[string]int{}, map[string]int{}
	byRule := map[string][]Observation{}
	variants := map[string]bool{}
	pendingPolicy := 0
	for _, o := range set.Items {
		observed[o.ID] = o
		counts[o.Provider]++
		policy := policyObservation(o)
		if policy {
			byRule[o.Rule] = append(byRule[o.Rule], o)
		}
		d, ok := resolve(taskWithInputs("observation", []Observation{o}, nil, set))
		if !ok {
			if policy {
				pendingPolicy++
			}
			continue
		}
		resolved[o.ID] = d
		settled[o.Provider]++
		if d.Verdict != ChallengeConfirmed {
			continue
		}
		if policy {
			variants[o.Rule] = true
		}
		confirmed[o.Provider]++
		r.Facts.Findings = append(r.Facts.Findings, ToolFinding{Check: o.Provider, ID: o.ID, Title: o.Rule, Severity: o.Severity, Message: d.Reason, Location: fmt.Sprintf("%s:%d", o.Path, o.Line)})
	}
	for _, id := range candidateSuites {
		row := rows[id]
		if row == nil || counts[id] == 0 {
			continue
		}
		row.Findings += confirmed[id]
		if set.Missing[id] > 0 || settled[id] != counts[id] {
			continue
		}
		original := fmt.Sprintf("candidates-unadjudicated:%s:%d", id, counts[id])
		if !slices.Contains(row.Gaps, original) {
			continue
		}
		row.Gaps = slices.DeleteFunc(slices.Clone(row.Gaps), func(g string) bool { return g == original })
		if len(row.Gaps) == 0 {
			reviewChecked(row, row.Evidence)
		} else {
			row.Close = "restore the missing upstream evidence and rerun legion audit " + FolderToken
		}
	}
	if row := rows[candidateCheck]; row != nil && row.Status == CheckGap && pendingPolicy == 0 && !slices.Contains(row.Gaps, "candidate-input-incomplete") {
		reviewChecked(row, "decisions/")
	}
	if row := rows[chainCheck]; row != nil && row.Status == CheckGap && !slices.Contains(row.Gaps, "model-or-relationship-evidence-incomplete") {
		complete := true
		if len(links) == 0 {
			_, complete = resolve(taskWithInputs(chainCheck, []Observation{}, nil, set))
		}
		for _, link := range links {
			var items []Observation
			var prior []ObservationDecision
			for _, id := range link.Members {
				if d, ok := resolved[id]; ok {
					items = append(items, observed[id])
					prior = append(prior, d)
				}
			}
			if len(items) != len(link.Members) {
				complete = false
				continue
			}
			if _, ok := resolve(taskWithInputs(chainCheck, items, prior, set)); !ok {
				complete = false
			}
		}
		if complete {
			reviewChecked(row, "decisions/")
		}
	}
	// Confirmed policy findings from a host lens also need separate follow-up.
	// Use the existing source and cause, never infer unobserved occurrences.
	digests := map[string]string{}
	for _, f := range r.Files.Judged() {
		digests[f.Path] = f.Digest
	}
	for _, g := range r.Groups {
		if g.Challenge != ChallengeConfirmed {
			continue
		}
		for _, m := range g.Members {
			if m.Lens != "reasoning.security" {
				continue
			}
			digest := digests[g.Path]
			if strings.HasPrefix(g.Path, depVirtualPrefix) && r.Plan != nil {
				if digest, err = r.Plan.groupDependency(run, g.FindingGroup, g.Path); err != nil {
					return err
				}
			}
			key := "review/" + g.Cause
			o := Observation{ID: g.Digest, SourceID: g.ID, Provider: m.Lens, Path: g.Path, Line: int(m.Line), Rule: key, Severity: m.Severity, Claim: m.Claim, SourceDigest: digest}
			byRule[key] = append(byRule[key], o)
			resolved[o.ID] = ObservationDecision{Subject: g.ID, InputDigest: g.Digest, Reviewer: m.Lens, Verdict: g.Challenge, Reason: g.Reason}
			variants[key] = true
			break
		}
	}
	if row := rows[variantCheck]; row != nil && len(variants) > 0 {
		row.Required = true
		row.Files = 0
		var keys []string
		for key := range variants {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		complete := true
		for _, key := range keys {
			items := byRule[key]
			row.Files += len(items)
			var prior []ObservationDecision
			for _, o := range items {
				if d, ok := resolved[o.ID]; ok {
					prior = append(prior, d)
				}
			}
			if len(prior) != len(items) {
				complete = false
				continue
			}
			if _, ok := resolve(taskWithInputs(variantCheck, items, prior, set)); !ok {
				complete = false
			}
		}
		if complete {
			reviewChecked(row, "decisions/")
		} else {
			requireReview(row, fmt.Sprintf("follow-up-required:%d", len(variants)))
		}
	}
	if len(stored) > 0 {
		return fmt.Errorf("%d decisions do not belong to the current observations", len(stored))
	}
	if len(accepted) == 0 {
		return nil
	}
	root, err := OrdinaryRoot(run)
	if err != nil {
		return err
	}
	src, err := decisionSources(root, r, accepted)
	if err != nil {
		return err
	}
	for i, d := range r.Decisions {
		if err := validateDecision(accepted[i], d, src); err != nil {
			return fmt.Errorf("invalid decision %s: %w", d.Subject, err)
		}
		if d.Verdict == ChallengeUncertain {
			id := accepted[i].Stage
			if id == "observation" {
				id = accepted[i].Items[0].Provider
			}
			if row := rows[id]; row != nil {
				row.Gaps = append(slices.Clone(row.Gaps), "uncertain:"+strings.TrimSpace(d.Subject))
				row.Close = "review the unresolved evidence on a fresh run of legion audit " + FolderToken
			}
		}
	}
	return nil
}
