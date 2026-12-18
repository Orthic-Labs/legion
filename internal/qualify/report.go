package qualify

import (
	"fmt"
	"os"
	"strings"
)

type System struct {
	Label    string
	Document map[string]any
}

type scenarioRow struct {
	System       string
	ID           any
	Q            any
	Status       any
	Runs         int
	NegativeRuns int
	Fail         int
	NotRun       int
	Outcome      any
}

func LoadDocument(file string) (map[string]any, error) {
	v, err := LoadJSON(file)
	if err != nil {
		return nil, err
	}
	doc, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: not a JSON object", file)
	}
	return doc, nil
}

func scenarioRows(label string, document map[string]any) []scenarioRow {
	var rows []scenarioRow
	for _, entry := range listOf(document, "scenarios") {
		item, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		counts := mapOf(item, "counts")
		outcome, has := item["outcome"]
		if !has {
			outcome = ""
		}
		rows = append(rows, scenarioRow{System: label, ID: item["id"], Q: item["q"], Status: item["status"],
			Runs: intOf(counts["runs"], 0), NegativeRuns: intOf(counts["negative_runs"], 0),
			Fail: intOf(counts["fail"], 0), NotRun: intOf(counts["not_run"], 0), Outcome: outcome})
	}
	return rows
}

func Overall(scenarios []scenarioRow, latencies []map[string]any) string {
	var statuses []any
	for _, row := range scenarios {
		statuses = append(statuses, row.Status)
	}
	for _, item := range latencies {
		statuses = append(statuses, item["status"])
	}
	if len(statuses) == 0 {
		return NotRun
	}
	allPass := true
	for _, status := range statuses {
		if status == Fail {
			return Fail
		}
		if status != Pass {
			allPass = false
		}
	}
	if allPass {
		return Pass
	}
	return NotRun
}

func cell(v any) string {
	return strings.NewReplacer("|", "\\|", "\n", " ").Replace(pyStr(v))
}

func valueOr(m map[string]any, key string, def any) any {
	if v, ok := m[key]; ok {
		return v
	}
	return def
}

func hookCell(item map[string]any) any {
	if v, ok := item["hook"]; ok {
		return v
	}
	return valueOr(item, "python", "-")
}

func Render(systems []System, latencies []map[string]any) (string, string) {
	var scenarios []scenarioRow
	for _, system := range systems {
		scenarios = append(scenarios, scenarioRows(system.Label, system.Document)...)
	}
	verdict := Overall(scenarios, latencies)
	lines := []string{"# Legion 1.0.1 qualification report", "",
		"Verdict: **" + verdict + "**", "",
		"A scenario or host that is not-run is not verified. Only a pass seen in this run counts.", "",
		"## Scenarios", "",
		"| System | Scenario | Q | Status | Runs | Negative runs | Fail | Not run | Outcome |",
		"| --- | --- | --- | --- | ---: | ---: | ---: | ---: | --- |"}
	for _, row := range scenarios {
		lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s | %d | %d | %d | %d | %s |",
			cell(row.System), cell(row.ID), cell(row.Q), cell(row.Status), row.Runs, row.NegativeRuns,
			row.Fail, row.NotRun, cell(row.Outcome)))
	}
	lines = append(lines, "", "## Summary by system", "",
		"| System | Scenarios | Pass | Fail | Not run | Negative share |",
		"| --- | ---: | ---: | ---: | ---: | ---: |")
	for _, system := range systems {
		summary := mapOf(system.Document, "summary")
		lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s | %s | %s |", cell(system.Label),
			pyStr(valueOr(summary, "scenarios", 0)), pyStr(valueOr(summary, "pass", 0)),
			pyStr(valueOr(summary, "fail", 0)), pyStr(valueOr(summary, "not_run", 0)),
			pyStr(valueOr(summary, "negative_share", 0))))
	}
	lines = append(lines, "", "## Hook latency (C12)", "",
		"| Host | Status | Highest event p95 (ms, limit 150) | Stop max (ms, limit 2000) | Hook | Reason |",
		"| --- | --- | ---: | ---: | --- | --- |")
	for _, item := range latencies {
		lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s | %s | %s |", cell(item["host"]), cell(item["status"]),
			cell(valueOr(item, "highest_event_p95_ms", "-")), cell(valueOr(item, "stop_max_ms", "-")),
			cell(hookCell(item)), cell(valueOr(item, "reason", "-"))))
	}
	lines = append(lines, "")
	var failing []scenarioRow
	for _, row := range scenarios {
		if row.Fail != 0 {
			failing = append(failing, row)
		}
	}
	if len(failing) > 0 {
		lines = append(lines, "## Failures", "")
		for _, row := range failing {
			lines = append(lines, fmt.Sprintf("- %s %s: %d failing run(s)", pyStr(row.System), pyStr(row.ID), row.Fail))
		}
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n") + "\n", verdict
}

func WriteText(file, text string) error {
	return os.WriteFile(file, []byte(text), 0o644)
}
