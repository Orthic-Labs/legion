package audit

import (
	"encoding/json"
	"errors"
	"strings"
)

var ErrShellObservation = errors.New("invalid ShellCheck report evidence")

// ShellObservation keeps report claims distinct from independently decoded
// plan data. Counts cannot establish membership of the examined path set.
type ShellObservation struct {
	RepositoryID, PlanDigest, PlanSignature, InventoryDigest, InventoryGeneration string
	Coverage                                                                      ResultCoverage
	Details, Candidates                                                           json.RawMessage
	CoverageGaps, LossLedger, SelectionLedger                                     []json.RawMessage
	AnalysisExpected, AnalysisExamined                                            uint64
	ProviderComplete                                                              bool
	ProviderGaps, Degradations                                                    int
}

// ParseShellObservation follows the flattened Report extension. scannerEvidence
// is producer input and is never recovered by searching arbitrary subtrees.
func ParseShellObservation(raw []byte) (ShellObservation, error) {
	var out ShellObservation
	if ValidateEvidenceJSON(raw) != nil {
		return out, ErrShellObservation
	}
	root, ok := shellObject(raw)
	if !ok {
		return out, ErrShellObservation
	}
	v, err := pwUint(root["schema_version"], 32)
	if err != nil || (v != 1 && v != 2) {
		return out, ErrShellObservation
	}
	targets, err := pwStringArray(root["targets"])
	if err != nil || len(targets) != 1 || strings.TrimSpace(targets[0]) == "" {
		return out, ErrShellObservation
	}
	out.RepositoryID = targets[0]
	claims, ok := shellObject(root["claims"])
	if !ok {
		return ShellObservation{}, ErrShellObservation
	}
	for key, dst := range map[string]*string{"planDigest": &out.PlanDigest, "inventoryDigest": &out.InventoryDigest, "inventoryGeneration": &out.InventoryGeneration} {
		*dst, err = pwString(claims[key])
		if err != nil || strings.TrimSpace(*dst) == "" {
			return ShellObservation{}, ErrShellObservation
		}
	}
	// AuditExecution.plan_signature is Option<String>. An explicit null
	// identifies an unsigned plan; an absent claim is a malformed report.
	if string(claims["planSignature"]) != "null" {
		out.PlanSignature, err = pwString(claims["planSignature"])
		if err != nil || strings.TrimSpace(out.PlanSignature) == "" {
			return ShellObservation{}, ErrShellObservation
		}
	}
	var rows []json.RawMessage
	if json.Unmarshal(root["providerResults"], &rows) != nil {
		return ShellObservation{}, ErrShellObservation
	}
	var result json.RawMessage
	for _, rawRow := range rows {
		row, err := pwObject(rawRow, []string{"provider", "result", "skipped"})
		if err != nil {
			return ShellObservation{}, ErrShellObservation
		}
		id, err := pwID(row["provider"])
		if err != nil {
			return ShellObservation{}, ErrShellObservation
		}
		fields, ok := shellObject(row["result"])
		if !ok {
			return ShellObservation{}, ErrShellObservation
		}
		inner, err := pwID(fields["provider"])
		if err != nil || inner != id {
			return ShellObservation{}, ErrShellObservation
		}
		if id != shellPlanProviderID {
			continue
		}
		skipped, err := pwBool(row["skipped"])
		if result != nil || err != nil || skipped {
			return ShellObservation{}, ErrShellObservation
		}
		result = row["result"]
		out.Details = fields["details"]
	}
	if result == nil {
		return ShellObservation{}, ErrShellObservation
	}
	wire, err := DecodeProviderResultWire(result)
	if err != nil {
		return ShellObservation{}, ErrShellObservation
	}
	cov, present, err := DecodeResultCoverage(wire.Coverage)
	if err != nil || !present {
		return ShellObservation{}, ErrShellObservation
	}
	out.Coverage = cov
	out.ProviderComplete = wire.Complete && wire.Applicable && (wire.Status == "complete" || wire.Status == "ok")
	out.ProviderGaps = len(wire.Gaps)
	out.Degradations = len(wire.Degradation)
	details, ok := shellObject(out.Details)
	if !ok {
		return ShellObservation{}, ErrShellObservation
	}
	analysis, ok := shellObject(details["analysis"])
	if !ok {
		return ShellObservation{}, ErrShellObservation
	}
	den, ok := shellObject(analysis["denominator"])
	if !ok {
		return ShellObservation{}, ErrShellObservation
	}
	if out.AnalysisExpected, err = pwUint(den["expected"], 64); err != nil {
		return ShellObservation{}, ErrShellObservation
	}
	if out.AnalysisExamined, err = pwUint(den["examined"], 64); err != nil {
		return ShellObservation{}, ErrShellObservation
	}
	for key, dst := range map[string]*[]json.RawMessage{"coverageGaps": &out.CoverageGaps, "selectionLedger": &out.SelectionLedger, "lossLedger": &out.LossLedger} {
		if json.Unmarshal(analysis[key], dst) != nil || *dst == nil {
			return ShellObservation{}, ErrShellObservation
		}
		for _, entry := range *dst {
			if _, ok := shellObject(entry); !ok {
				return ShellObservation{}, ErrShellObservation
			}
		}
	}
	out.Candidates = details["candidates"]
	var candidates []json.RawMessage
	if json.Unmarshal(out.Candidates, &candidates) != nil || candidates == nil {
		return ShellObservation{}, ErrShellObservation
	}
	return out, nil
}

func (o ShellObservation) BoundTo(plan ShellPlan) bool {
	return plan.ProviderID == shellPlanProviderID && o.RepositoryID != "" && o.RepositoryID == plan.RepositoryID &&
		o.PlanDigest != "" && o.PlanDigest == plan.PlanDigest && o.PlanSignature == plan.PlanSignature &&
		o.InventoryGeneration != "" && o.InventoryGeneration == plan.InventoryGeneration && o.InventoryDigest != "" && o.InventoryDigest == plan.InventoryDigest &&
		o.Coverage.DenominatorDigest != "" && o.Coverage.DenominatorDigest == plan.DenominatorDigest
}
