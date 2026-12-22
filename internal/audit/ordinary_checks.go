package audit

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// The three states a check can end in. There is no fourth: a check that did not run is a GAP.
const (
	CheckChecked = "CHECKED"
	CheckNA      = "NA"
	CheckGap     = "GAP"
)

// Placeholders that renderers replace with the folder and the run folder.
const (
	FolderToken = "<folder>"
	RunToken    = "<run>"
)

// CheckRow is one line of the status table: one check, one state.
type CheckRow struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Required bool     `json:"required"`
	Status   string   `json:"status"`
	Reason   string   `json:"reason,omitempty"`
	Gaps     []string `json:"gaps,omitempty"`
	Files    int      `json:"files"`
	Findings int      `json:"findings"`
	Failed   bool     `json:"failed,omitempty"`
	Evidence string   `json:"evidence,omitempty"`
	Rerun    string   `json:"rerun,omitempty"`
	Close    string   `json:"close,omitempty"`
}

// ToolFinding is one finding a scanner reported.
type ToolFinding struct {
	Check    string `json:"check"`
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Message  string `json:"message"`
	Location string `json:"location"`
}

// ToolRecord says which tool ran for a check, which command, how it ended and where its output is.
type ToolRecord struct {
	Inputs    []string `json:"inputs,omitempty"`
	Directory string   `json:"directory,omitempty"`
	Check     string   `json:"check"`
	Name      string   `json:"name"`
	Status    string   `json:"status"`
	Version   string   `json:"version,omitempty"`
	// Skipped counts copies earlier on PATH that could not state a usable version.
	Skipped  int      `json:"skippedCopies,omitempty"`
	Command  []string `json:"command"`
	ExitCode *int     `json:"exitCode"`
	Output   string   `json:"output,omitempty"`
}

// OrdinaryCheckInput is everything the status table is built from.
type OrdinaryCheckInput struct {
	Plan     *NativePlan
	Outcomes []ProviderOutcome
	Extras   [][]string
	Evidence map[string]string
	Gate     map[string]CheckRow
	GateOn   bool
	Tools    map[string]ToolOutcome
}

// GapNoGoCode is the gap of a check that nothing in Go runs yet.
const GapNoGoCode = "no-go-code-yet"

var gateProviders = map[string]string{"legacy.quality.build": "gate.build", "legacy.quality.test": "gate.tests"}

// BuildCheckRows returns one row per selectable registry check and fails when a check is neither planned nor excluded.
func BuildCheckRows(in OrdinaryCheckInput) ([]CheckRow, []ToolFinding, error) {
	specs, err := LoadNativeDefaultProviderSpecs()
	if err != nil {
		return nil, nil, err
	}
	if len(in.Outcomes) != len(in.Plan.Providers) || len(in.Extras) != len(in.Plan.Providers) {
		return nil, nil, fmt.Errorf("every planned check needs exactly one outcome")
	}
	planned := map[string]int{}
	for i, p := range in.Plan.Providers {
		if _, dup := planned[p.ID]; dup {
			return nil, nil, fmt.Errorf("check %s is planned twice", p.ID)
		}
		planned[p.ID] = i
	}
	excluded := map[string]string{}
	for _, e := range in.Plan.Excluded {
		id, _ := e["id"].(string)
		reason := exclusionReason(e)
		if _, dup := planned[id]; dup {
			return nil, nil, fmt.Errorf("check %s is both planned and excluded", id)
		}
		if _, dup := excluded[id]; dup {
			return nil, nil, fmt.Errorf("check %s is excluded twice", id)
		}
		excluded[id] = reason
	}
	rows := make([]CheckRow, 0, len(specs))
	var findings []ToolFinding
	for _, spec := range specs {
		if !spec.Selectable {
			continue
		}
		kind := checkKind(spec)
		if reason, ok := excluded[spec.ID]; ok {
			rows = append(rows, CheckRow{ID: spec.ID, Kind: kind, Required: specRequired(spec), Status: CheckNA, Reason: reason})
			continue
		}
		i, ok := planned[spec.ID]
		if !ok {
			return nil, nil, fmt.Errorf("check %s is neither planned nor excluded", spec.ID)
		}
		p := in.Plan.Providers[i]
		if gateID, ok := gateProviders[spec.ID]; ok {
			rows = append(rows, gateBackedRow(p, kind, gateID, in))
			continue
		}
		if in.GateOn && spec.ID == "legacy.quality.lint" {
			rows = append(rows, gateBackedRow(p, kind, "gate.preflight", in))
			continue
		}
		if o, ok := in.Tools[spec.ID]; ok {
			row, found := rowFromTool(p, kind, o)
			rows = append(rows, row)
			findings = append(findings, found...)
			continue
		}
		row, found := rowFromOutcome(p, kind, in.Outcomes[i], in.Extras[i], in.Evidence[spec.ID])
		rows = append(rows, row)
		findings = append(findings, found...)
	}
	for _, id := range SourceCoverageChecks() {
		o, ok := in.Tools[id]
		if !ok {
			return nil, nil, fmt.Errorf("missing source accounting for %s", id)
		}
		row, found := rowFromTool(PlannedProvider{ID: id, Required: true, DenominatorCount: o.Files}, "source", o)
		rows = append(rows, row)
		findings = append(findings, found...)
	}
	for _, id := range GoToolChecks {
		o := in.Tools[id]
		if !o.Active {
			rows = append(rows, CheckRow{ID: id, Kind: "tool", Status: CheckNA, Reason: "no go.mod in this repository"})
			continue
		}
		row, found := rowFromTool(PlannedProvider{ID: id, DenominatorCount: o.Files}, "tool", o)
		rows = append(rows, row)
		findings = append(findings, found...)
	}
	for i := range rows {
		if rows[i].Status == CheckGap && notSuppliedOnly(rows[i].Gaps) {
			rows[i].Required = false
		}
	}
	for i := range findings {
		findings[i] = capTestFinding(findings[i])
	}
	return rows, findings, nil
}

// notSuppliedOnly reports a GAP whose every cause is an optional outside input nobody supplied: a gate report no
// step produces, a visual spec, SARIF, policy records, an SBOM or provenance, or a framework the repository does not use. Such a row stays a visible GAP but
// is not required, so a repository that never asked for that evidence can still reach PASS.
func notSuppliedOnly(gaps []string) bool {
	primary := false
	for _, g := range gaps {
		switch {
		case strings.HasPrefix(g, "gate-report-missing:"), strings.HasPrefix(g, "unavailable:artifact-not-produced:"),
			g == "unavailable:visual-spec-not-supplied", g == "imported-sarif-not-supplied",
			g == "sbom-evidence-missing", g == "provenance-evidence-missing", g == "framework-no-family-detected":
			primary = true
		case g == "imported-sarif-execution-unverified", g == "policy-denominator-zero",
			g == "python-compile-result-required", g == "python-test-result-required":
			// These accompany an input that was not supplied; alone they are a real gap.
		default:
			return false
		}
	}
	return primary
}

// Gaps of the tool table that no command closes.
const (
	GapToolHeld    = "tool-held-by-design"
	GapNoToolInput = "tool-table-has-no-input"
)

func rowFromTool(p PlannedProvider, kind string, o ToolOutcome) (CheckRow, []ToolFinding) {
	row := CheckRow{ID: p.ID, Kind: kind, Required: p.Required, Files: p.DenominatorCount, Evidence: o.Evidence, Findings: len(o.Findings)}
	if !o.Active && o.NoMatch {
		row.Status, row.Reason, row.Files = CheckNA, o.Reason, 0
		return row, nil
	}
	if len(o.Gaps) == 0 {
		row.Status = CheckChecked
		return row, o.Findings
	}
	row.Status, row.Gaps, row.Reason, row.Close = CheckGap, o.Gaps, o.Reason, o.Close
	if contains(o.Gaps, GapNoToolInput) {
		// The tool has nothing to read here and no command closes that: shown, but it cannot hold a PASS.
		row.Required = false
	}
	if !contains(o.Gaps, GapToolHeld) && !contains(o.Gaps, GapNoToolInput) {
		row.Rerun = "legion audit " + FolderToken
		if row.Close == "" {
			row.Close = toolRecovery(row.ID, row.Gaps)
		}
	}
	return row, o.Findings
}

func checkKind(spec ProviderSpec) string {
	var runner struct{ Kind string }
	_ = json.Unmarshal(spec.Runner, &runner)
	switch runner.Kind {
	case "legacy-check":
		return "tool"
	case "reasoning-contract":
		return "reviewer"
	}
	return "script"
}

func exclusionReason(e map[string]any) string {
	switch e["kind"] {
	case "empty-denominator":
		return "no file in this repository matches the check's selector"
	case "conditional-lens-not-triggered":
		return "the lens's trigger did not fire: " + fmt.Sprint(e["reason"])
	}
	return fmt.Sprint(e["reason"])
}

func gateBackedRow(p PlannedProvider, kind, gateID string, in OrdinaryCheckInput) CheckRow {
	row := CheckRow{ID: p.ID, Kind: kind, Required: p.Required, Files: p.DenominatorCount, Evidence: "facts.json#gate"}
	if !in.GateOn {
		row.Status, row.Gaps = CheckGap, []string{"no-gate-configured"}
		row.Rerun = "legion audit " + FolderToken
		row.Close = "configure the gate and run gate build " + FolderToken + " --workspace <name> for each workspace, then rerun the audit"
		return row
	}
	g, ok := in.Gate[gateID]
	if !ok {
		row.Status, row.Gaps = CheckGap, []string{"gate-result-missing"}
		row.Rerun = "legion audit " + FolderToken
		return row
	}
	row.Status, row.Reason, row.Gaps, row.Failed = g.Status, g.Reason, g.Gaps, g.Failed
	row.Rerun, row.Close = g.Rerun, g.Close
	return row
}

// ExecutedOutputs returns the result of every check that ran, keyed by the run-relative file that holds it.
func ExecutedOutputs(plan *NativePlan, outcomes []ProviderOutcome) (map[string][]byte, error) {
	out := map[string][]byte{}
	for i, p := range plan.Providers {
		if !ranInGo(p) {
			continue
		}
		raw, err := json.MarshalIndent(normalizeResultMap(outcomes[i].Result), "", "  ")
		if err != nil {
			return nil, err
		}
		out[executedOutputName(p.ID)] = append(raw, '\n')
	}
	return out, nil
}

func ranInGo(p PlannedProvider) bool { return p.Executable && !p.PendingHost }

func executedOutputName(id string) string { return "checks/" + id + ".json" }

func rowFromOutcome(p PlannedProvider, kind string, o ProviderOutcome, extras []string, evidence string) (CheckRow, []ToolFinding) {
	if evidence == "" && ranInGo(p) {
		evidence = executedOutputName(p.ID)
	}
	row := CheckRow{ID: p.ID, Kind: kind, Required: p.Required, Files: p.DenominatorCount, Evidence: evidence}
	if !p.Executable && !p.PendingHost {
		row.Status, row.Gaps, row.Evidence = CheckGap, []string{GapNoGoCode}, ""
		row.Reason = "no Go code runs this check yet; audit recovery plan step 4 ports it"
		return row, nil
	}
	result := normalizeResultMap(o.Result)
	gaps := map[string]bool{}
	for _, g := range stringSlice(result["coverage_gaps"]) {
		gaps[g] = true
	}
	for _, g := range stringSlice(result["degradation"]) {
		gaps[g] = true
	}
	for _, g := range extras {
		gaps[g] = true
	}
	if o.Outcome == "failed" {
		gaps["provider-failed"] = true
	}
	if result["applicable"] == false {
		gaps["provider-reported-not-applicable"] = true
	}
	status, _ := result["status"].(string)
	if !(result["complete"] == true && (status == "complete" || status == "ok")) && len(gaps) == 0 {
		gaps["provider-incomplete"] = true
	}
	found := toolFindingsOf(p.ID, result)
	row.Findings = len(found)
	if len(gaps) == 0 {
		row.Status = CheckChecked
		return row, found
	}
	row.Status = CheckGap
	row.Gaps = sortedSet(gaps)
	if details, ok := result["details"].(map[string]any); ok {
		if note, ok := details["note"].(string); ok && note != "" {
			row.Reason = truncateReason(note)
		}
	}
	row.Rerun = "legion audit " + FolderToken
	if kind == "reviewer" {
		row.Rerun = "legion audit units " + RunToken + " --lens " + p.ID
	}
	if p.ID == visualProviderID {
		row.Rerun = "legion audit " + FolderToken + " --visual-spec <spec.json>"
		row.Close = "supply captures & approved baselines for each expected case, then run " + row.Rerun
	}
	for _, g := range row.Gaps {
		if advice := GapAdvice(g); advice != "" {
			row.Close = advice
			break
		}
	}
	return row, found
}

func truncateReason(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		return string(r[:200]) + "..."
	}
	return s
}

// A rerun alone cannot repair a missing input. Name the evidence the next
// attempt needs without directing the audit to execute a project script.
func toolRecovery(id string, gaps []string) string {
	step := ""
	for _, g := range gaps {
		switch {
		case strings.HasPrefix(g, "node-modules-missing:"):
			step = "restore the installed dependency tree matching each package and lockfile"
		case strings.HasPrefix(g, "no-lockfile:"):
			step = "supply each selected package's matching lockfile"
		case strings.HasPrefix(g, "nginx-"):
			step = "resolve the recorded include, syntax or scope problem in the Nginx inputs"
		case g == "trivy-unexamined-inputs":
			step = "compare Trivy targets with the recorded input list, account for unsupported configuration files"
		case strings.HasSuffix(g, "-output-unreadable"):
			step = "check the saved scanner output and provide a complete report in the supported format"
		case strings.Contains(g, "-exit-") || strings.HasSuffix(g, "-timeout"):
			step = "inspect the failing invocation and its saved output, then resolve the tool error"
		}
		if step != "" {
			break
		}
	}
	if id == "supply-chain.license-sbom-provenance" {
		step = "supply the license, SPDX or CycloneDX inventory and provenance for this tree"
	}
	if step == "" {
		return ""
	}
	return step + " and rerun legion audit " + FolderToken
}

// GapAdvice names the step that closes a gap, or returns "" when no command closes it yet.
func GapAdvice(gap string) string {
	switch {
	case gap == "docs-claim-authority-unverified", strings.HasPrefix(gap, "docs-without-verified-authority:"):
		return "supply audit/docs.contract.json from the gate with each document, baseline and consumer quote, then rerun legion audit " + FolderToken
	case gap == "code.python:python-zero-files-selected":
		return "supply the Python source for the selected project or account for the unsupported inputs, then rerun legion audit " + FolderToken
	case gap == "shellcheck-tool-unavailable":
		return "install ShellCheck (brew install shellcheck, apt install shellcheck or scoop install shellcheck), then rerun: legion audit " + FolderToken
	case gap == "ruff-tool-unavailable":
		return "install Ruff (pipx install ruff or brew install ruff), then rerun: legion audit " + FolderToken
	case gap == "gate-report-missing:code.python", strings.HasPrefix(gap, "python-") && strings.HasSuffix(gap, "-result-required"):
		return "export audit/code.python.json from the gate with each required phase and environment, then rerun legion audit " + FolderToken
	case gap == "policy-denominator-zero", gap == "unavailable:artifact-not-produced:governance.policy":
		return "supply verified policy records with owner, evidence and expiry, then rerun legion audit " + FolderToken
	case gap == "ownership-scan-declaration-missing":
		return "supply the host ownership declaration and its scan evidence, then rerun legion audit " + FolderToken
	case strings.HasPrefix(gap, "imported-sarif-"):
		return "supply a SARIF 2.1.0 report under reports/ with producer and scope evidence, then rerun legion audit " + FolderToken
	case gap == "biome-asset-unavailable":
		return LinterFetchCommand + ", then rerun: legion audit " + FolderToken
	case gap == "oxlint-asset-unavailable":
		return LinterFetchCommand + ", then rerun: legion audit " + FolderToken
	case strings.HasPrefix(gap, "reasoning-lens-pending-host:"):
		return "run /audit, or: legion audit units " + RunToken + " --lens " + strings.TrimPrefix(gap, "reasoning-lens-pending-host:")
	}
	return ""
}

func normalizeResultMap(in map[string]any) map[string]any {
	raw, err := json.Marshal(in)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func toolFindingsOf(check string, result map[string]any) []ToolFinding {
	refs, _ := result["findings"].([]any)
	details, _ := result["details"].(map[string]any)
	titles, _ := details["findingTitles"].(map[string]any)
	messages, _ := details["findingMessages"].(map[string]any)
	locations, _ := details["findingLocations"].(map[string]any)
	var out []ToolFinding
	for _, raw := range refs {
		ref, _ := raw.(map[string]any)
		id, _ := ref["id"].(string)
		if id == "" {
			continue
		}
		f := ToolFinding{Check: check, ID: id, Severity: NormalizeSeverity(fmt.Sprint(ref["severity"]))}
		f.Title, _ = titles[id].(string)
		f.Message, _ = messages[id].(string)
		if locs, ok := locations[id].([]any); ok && len(locs) > 0 {
			f.Location, _ = locs[0].(string)
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// NormalizeSeverity maps a scanner's or reviewer's severity word to high, medium or low.
func NormalizeSeverity(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical", "high", "error":
		return "high"
	case "medium", "warning", "warn", "moderate":
		return "medium"
	}
	return "low"
}

// CheckCounts counts rows by status.
func CheckCounts(rows []CheckRow) map[string]int {
	out := map[string]int{CheckChecked: 0, CheckNA: 0, CheckGap: 0}
	for _, r := range rows {
		out[r.Status]++
	}
	return out
}

// RenderStatusTable renders rows as a Markdown table with the folder and run folder filled in.
func RenderStatusTable(rows []CheckRow, folder, run string) string {
	var b strings.Builder
	b.WriteString("| Check | Kind | State | Why | Command |\n|---|---|---|---|---|\n")
	for _, r := range rows {
		why := strings.Join(r.Gaps, ", ")
		if r.Reason != "" {
			if why != "" {
				why += ": "
			}
			why += r.Reason
		}
		if r.Failed {
			why = strings.TrimSpace("failed. " + why)
		}
		cmd := r.Close
		if cmd == "" && r.Status == CheckGap {
			cmd = r.Rerun
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s |\n", r.ID, r.Kind, r.Status, tableCell(Fill(why, folder, run)), tableCell(Fill(cmd, folder, run)))
	}
	return b.String()
}

// Fill replaces the folder and run placeholders.
func Fill(s, folder, run string) string {
	return strings.NewReplacer(FolderToken, folder, RunToken, run).Replace(s)
}

func tableCell(s string) string {
	return reportText(s)
}
