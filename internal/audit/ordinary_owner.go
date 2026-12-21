package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

type capabilityObservation struct {
	Capability, Owner, Expected, Source string
}

// ImportOwnerEvidence accepts a gate-bound matrix only. Without an artifact,
// keep the native provider's explicit unavailability or untrusted candidates.
func ImportOwnerEvidence(root string, plan *NativePlan, p PlannedProvider, gate GateFacts) (ProviderOutcome, bool) {
	switch p.ID {
	case "governance.policy", "governance.capability-ownership", "imported.sarif", "docs.contract":
	default:
		return ProviderOutcome{}, false
	}
	if len(gate.reports[p.ID]) == 0 {
		return ProviderOutcome{}, false
	}
	details := map[string]any{}
	finish := func(gaps []string, found []ToolFinding) (ProviderOutcome, bool) {
		status := "complete"
		if len(gaps) > 0 {
			status = "partial"
		}
		slices.Sort(gaps)
		result := NewProviderResult(p.ID, p.Required, status, len(gaps) == 0, slices.Compact(gaps), nil, details)
		var records []ResultFinding
		for _, f := range uniqueFindingIDs(found) {
			records = append(records, ResultFinding{ID: f.ID, Title: f.Title, Message: f.Message, Severity: f.Severity, Location: f.Location, Evidence: map[string]any{"check": p.ID, "location": f.Location}})
		}
		if len(records) > 0 {
			AttachFindings(result, records)
		}
		return ProviderOutcome{ID: p.ID, Outcome: "finished", Attempts: 1, Result: result}, true
	}
	selection, err := plan.DenominatorPaths(p.ID)
	var inventory inventoryDoc
	if err != nil || json.Unmarshal(plan.Inventory, &inventory) != nil {
		return finish([]string{"owner-scope-unverified"}, nil)
	}
	in := toolPlanInput{Root: root, gate: gate, digests: map[string]string{}, observed: map[string]any{}}
	var expected []string
	for _, f := range inventory.Entries {
		if f.Digest != nil {
			in.digests[f.Path] = *f.Digest
		}
		if selection[f.Path] && (p.ID != "imported.sarif" || sarifInput(f.Path)) && (p.ID != "docs.contract" || docsSource(f.Path)) {
			expected = append(expected, f.Path)
		}
	}
	if len(expected) == 0 {
		return finish([]string{"owner-denominator-zero"}, nil)
	}
	details["targets"] = in.observed
	details["gateCommand"] = gate.Command
	var observations []targetResult
	found, gaps, _ := inspectTargetReports(in, p.ID, expected, func(r targetResult) { observations = append(observations, r) })
	if p.ID == "docs.contract" {
		claims, missing := reconcileDocumentClaims(in, plan, expected, details, observations)
		return finish(append(gaps, missing...), append(found, claims...))
	}
	now := time.Now().UTC()
	owners := map[string]string{}
	seen := map[string]bool{}
	for _, r := range observations {
		switch p.ID {
		case "governance.policy":
			row := r.Policy
			if validPolicy(row, now) != nil || row["policy"] != r.ID || seen[r.ID] {
				gaps = append(gaps, "policy-invalid-or-expired:"+r.ID)
				continue
			}
			seen[r.ID] = true
			in.observe("policy:"+r.ID, row)
			refs := anySlice(row["evidence"])
			if len(refs) == 0 {
				gaps = append(gaps, "policy-evidence-missing:"+r.ID)
				continue
			}
			bound := true
			for _, ref := range refs {
				if r.Inputs[stringValue(ref)] == "" {
					bound = false
				}
			}
			if !bound {
				gaps = append(gaps, "policy-evidence-unbound:"+r.ID)
				continue
			}
			if row["status"] != "verified" {
				found = append(found, repoFinding("policy-unverified", "medium", stringValue(refs[0]), 1, r.ID+" requires "+stringValue(row["disposition"])))
				gaps = append(gaps, "policy-unverified:"+r.ID)
			}
		case "governance.capability-ownership":
			o := r.Ownership
			if o == nil || strings.TrimSpace(o.Capability) == "" || strings.TrimSpace(o.Expected) == "" || strings.TrimSpace(o.Owner) == "" || r.Inputs[o.Source] == "" {
				gaps = append(gaps, "ownership-declaration-invalid:"+r.ID)
				continue
			}
			in.observe("ownership:"+r.ID, o)
			if o.Owner != o.Expected || owners[o.Capability] != "" && owners[o.Capability] != o.Owner {
				found = append(found, repoFinding("ownership-mismatch", "medium", o.Source, 1, "Observed owner conflicts with the declaration for "+o.Capability))
			}
			owners[o.Capability] = o.Owner
		case "imported.sarif":
			if !slices.Contains(expected, r.SARIF) || seen[r.SARIF] {
				gaps = append(gaps, "sarif-unexpected-or-duplicate-report:"+r.ID)
				continue
			}
			seen[r.SARIF] = true
			in.observe("sarif:"+r.ID, r.SARIF)
			records, err := importBoundSARIF(root, r)
			if err != nil {
				gaps = append(gaps, r.SARIF+":"+err.Error())
				continue
			}
			found = append(found, records...)
		}
	}
	if p.ID == "imported.sarif" {
		for _, name := range expected {
			if !seen[name] {
				gaps = append(gaps, "sarif-report-unexamined:"+name)
			}
		}
	}
	return finish(gaps, found)
}

func sarifInput(name string) bool {
	switch path.Dir(name) {
	case ".", ".sarif", "sarif", "reports":
	default:
		return false
	}
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".sarif") || strings.HasSuffix(lower, ".sarif.json")
}

// One completed invocation per owner cell. The gate binds the producer,
// report bytes and source hashes. Self-attestation alone never reaches here.
func importBoundSARIF(root string, r targetResult) ([]ToolFinding, error) {
	digest := r.Inputs[r.SARIF]
	if digest == "" || len(r.Inputs) < 2 {
		return nil, errors.New("sarif-inputs-missing")
	}
	raw, err := readSealedInput(root, inventoryEntryDoc{Path: r.SARIF, Digest: &digest}, 8<<20)
	var report struct {
		Version string
		Runs    []struct {
			Tool struct {
				Driver struct{ Name, Version, SemanticVersion string }
			}
			Invocations []struct {
				ExecutionSuccessful bool
				ExitCode            *int
			}
			Results []struct {
				RuleID, Level string
				Message       struct{ Text string }
				Locations     []struct {
					PhysicalLocation struct {
						ArtifactLocation struct{ URI, URIBaseID string }
						Region           struct{ StartLine int }
					}
				}
			}
		}
	}
	if err != nil || ValidateEvidenceJSON(raw) != nil || json.Unmarshal(raw, &report) != nil || report.Version != "2.1.0" || len(report.Runs) != 1 {
		return nil, errors.New("sarif-report-invalid")
	}
	run := report.Runs[0]
	driver := run.Tool.Driver
	if driver.Name != r.Tool || driver.Version != r.Version && driver.SemanticVersion != r.Version || len(run.Invocations) != 1 || run.Results == nil {
		return nil, errors.New("sarif-producer-mismatch")
	}
	invocation := run.Invocations[0]
	if !invocation.ExecutionSuccessful || invocation.ExitCode == nil || *invocation.ExitCode != 0 {
		return nil, errors.New("sarif-execution-unverified")
	}
	var found []ToolFinding
	for i, d := range run.Results {
		if strings.TrimSpace(d.RuleID) == "" || strings.TrimSpace(d.Message.Text) == "" || len(d.Locations) == 0 || !slices.Contains([]string{"", "error", "warning", "note", "none"}, d.Level) {
			return nil, fmt.Errorf("sarif-result-invalid:%d", i)
		}
		if d.Level == "" {
			d.Level = "warning"
		}
		for _, loc := range d.Locations {
			p := loc.PhysicalLocation.ArtifactLocation
			line := loc.PhysicalLocation.Region.StartLine
			if p.URIBaseID != "" || !safeReasoningPath(p.URI) || p.URI == r.SARIF || r.Inputs[p.URI] == "" || line < 1 {
				return nil, fmt.Errorf("sarif-location-unbound:%d", i)
			}
			found = append(found, newToolFinding(r.Tool, d.RuleID, d.Level, p.URI, line, d.Message.Text))
		}
	}
	return found, nil
}
