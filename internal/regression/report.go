package regression

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Row is one case in the report.
type Row struct {
	ID         string `json:"id"`
	Platform   string `json:"platform"`
	Trigger    string `json:"trigger"`
	State      string `json:"state"`
	Why        string `json:"why,omitempty"`
	Impact     string `json:"impact"`
	Recurrence int    `json:"recurrence"`
	Evidence   string `json:"evidence,omitempty"`
}

// Report is the coverage of one register at one revision.
type Report struct {
	Schema      int            `json:"schema"`
	Project     string         `json:"project"`
	Version     string         `json:"version"`
	Denominator string         `json:"denominator"`
	Current     string         `json:"current"`
	Target      int            `json:"target_percent"`
	Total       int            `json:"total"`
	Required    int            `json:"required"`
	Direct      int            `json:"direct"`
	Gap         int            `json:"gap"`
	Met         bool           `json:"met"`
	Baseline    *int           `json:"baseline_direct,omitempty"`
	Counts      map[string]int `json:"counts"`
	Rows        []Row          `json:"cases"`
	Excluded    []Aside        `json:"excluded"`
	Unknown     []Aside        `json:"unknown"`
}

func measure(dir string, r Register, results Results, current string, target int) Report {
	total := len(r.Cases)
	out := Report{Schema: 1, Project: r.Project, Version: r.Version, Denominator: r.Frozen, Current: current,
		Target: target, Total: total, Required: (total*target + 99) / 100, Counts: map[string]int{},
		Excluded: r.Excluded, Unknown: r.Unknown}
	for _, c := range r.Cases {
		state, why := classify(dir, c, results.Cases[c.ID], current)
		row := Row{ID: c.ID, Platform: c.Platform, Trigger: c.Trigger, State: state, Why: why, Impact: c.Impact, Recurrence: c.Recurrence}
		if state == "direct" {
			row.Evidence = results.Cases[c.ID].Runs["broken"].Evidence
		}
		out.Counts[state]++
		out.Rows = append(out.Rows, row)
	}
	out.Direct = out.Counts["direct"]
	out.Gap = max(0, out.Required-out.Direct)
	out.Met = total > 0 && out.Gap == 0
	// The next case to cover comes first.
	slices.SortStableFunc(out.Rows, func(a, b Row) int {
		return cmp.Or(
			cmp.Compare(boolInt(a.State == "direct"), boolInt(b.State == "direct")),
			cmp.Compare(slices.Index(impacts, a.Impact), slices.Index(impacts, b.Impact)),
			cmp.Compare(b.Recurrence, a.Recurrence),
			cmp.Compare(a.ID, b.ID))
	})
	return out
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func cell(text string) string {
	return strings.NewReplacer("|", `\|`, "\r", " ", "\n", " ", "<", "&lt;").Replace(text)
}

func (r Report) markdown() string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("# Regression coverage: %s\n", cell(r.Project))
	if r.Total == 0 {
		line("**Unmeasured.** The register has no reproducible case.\n")
	} else {
		verdict := "Target met."
		if !r.Met {
			verdict = fmt.Sprintf("%d more needed.", r.Gap)
		}
		line("**%d of %d known reproducible failures are caught directly (%.1f%%).** The target is %d of %d (%d%%, rounded up). %s\n",
			r.Direct, r.Total, float64(r.Direct)*100/float64(r.Total), r.Required, r.Total, r.Target, verdict)
	}
	line("- Revision: `%s`", r.Current)
	line("- Register: `%s`", r.Denominator)
	if r.Baseline != nil {
		line("- Baseline: %d direct; change %+d", *r.Baseline, r.Direct-*r.Baseline)
	}
	line("- Outside the count: %d excluded, %d unknown\n", len(r.Excluded), len(r.Unknown))
	line("Direct credit requires the named failure on the broken revision and measured passes on the fixed and current revisions. Imported history receives no credit. Required-path enforcement needs separate evidence.\n")
	line("| Group | Cases |\n|---|---|")
	for _, state := range states {
		line("| %s | %d |", state, r.Counts[state])
	}
	line("\n| Case | Platform | Failure | Group | Why or evidence | Impact | Times seen |\n|---|---|---|---|---|---|---|")
	for _, row := range r.Rows {
		line("| %s | %s | %s | %s | %s | %s | %d |", row.ID, row.Platform, cell(row.Trigger), row.State, cell(row.Why+row.Evidence), row.Impact, row.Recurrence)
	}
	for _, group := range []struct {
		name string
		rows []Aside
	}{{"Excluded", r.Excluded}, {"Unknown", r.Unknown}} {
		if len(group.rows) > 0 {
			line("\n## %s\n", group.name)
			for _, a := range group.rows {
				line("- %s: %s", a.ID, cell(a.Reason))
			}
		}
	}
	line("\nThis measures the checks. It does not approve a release.")
	return b.String()
}
