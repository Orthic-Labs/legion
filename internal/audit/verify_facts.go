package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// ErrProviderFacts identifies facts that cannot be reconciled to one frozen
// provider plan. Plan-signature authentication is deliberately separate.
var ErrProviderFacts = errors.New("provider facts reconciliation failed")

// VerifyProviderFacts checks that provider reconciliation is an exact,
// one-to-one projection of plan.providers. It does not authenticate a plan
// signature; callers must perform that operation independently.
func VerifyProviderFacts(factsRaw, planRaw []byte) error {
	facts, err := decodeVerifyDocument(factsRaw)
	if err != nil {
		return fmt.Errorf("%w: facts: %v", ErrProviderFacts, err)
	}
	plan, err := decodeVerifyDocument(planRaw)
	if err != nil {
		return fmt.Errorf("%w: plan: %v", ErrProviderFacts, err)
	}
	if facts["kind"] != "audit-facts" {
		return fmt.Errorf("%w: facts.kind must be audit-facts", ErrProviderFacts)
	}
	if plan["schemaVersion"] != json.Number("1") || plan["kind"] != "audit-provider-plan" {
		return fmt.Errorf("%w: plan must be schemaVersion 1 audit-provider-plan", ErrProviderFacts)
	}
	reconciliation, ok := facts["provider_reconciliation"].(map[string]any)
	if !ok {
		return fmt.Errorf("%w: provider_reconciliation is missing", ErrProviderFacts)
	}
	results, ok := reconciliation["providerResults"].([]any)
	if !ok {
		return fmt.Errorf("%w: providerResults must be an array", ErrProviderFacts)
	}
	planned, ok := plan["providers"].([]any)
	if !ok || len(planned) == 0 {
		return fmt.Errorf("%w: plan.providers must be a non-empty array", ErrProviderFacts)
	}

	plannedIDs := make(map[string]struct{}, len(planned))
	for i, raw := range planned {
		id, ok := raw.(string)
		if !ok || id == "" {
			return fmt.Errorf("%w: plan.providers[%d] must be a non-empty string", ErrProviderFacts, i)
		}
		if _, exists := plannedIDs[id]; exists {
			return fmt.Errorf("%w: duplicate planned provider %q", ErrProviderFacts, id)
		}
		plannedIDs[id] = struct{}{}
	}

	checks, ok := facts["checks"].([]any)
	if !ok || len(checks) != len(planned) {
		return fmt.Errorf("%w: checks must cover frozen providers", ErrProviderFacts)
	}
	statuses := map[string]string{}
	for _, c := range checks {
		row, _ := c.(map[string]any)
		id, _ := row["check"].(string)
		status, _ := row["status"].(string)
		if _, exists := plannedIDs[id]; !exists || statuses[id] != "" {
			return fmt.Errorf("%w: duplicate or unplanned check", ErrProviderFacts)
		}
		switch status {
		case "pass", "partial", "fail", "skipped":
		default:
			return fmt.Errorf("%w: invalid check status", ErrProviderFacts)
		}
		statuses[id] = status
	}

	seen := make(map[string]struct{}, len(results))
	for i, raw := range results {
		row, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: providerResults[%d] must be an object", ErrProviderFacts, i)
		}
		id, ok := row["provider"].(string)
		if !ok || id == "" {
			return fmt.Errorf("%w: providerResults[%d].provider is required", ErrProviderFacts, i)
		}
		if _, exists := seen[id]; exists {
			return fmt.Errorf("%w: duplicate provider fact %q", ErrProviderFacts, id)
		}
		if status, ok := row["status"].(string); !ok || status != statuses[id] {
			return fmt.Errorf("%w: inconsistent provider status", ErrProviderFacts)
		}
		if _, ok := row["complete"].(bool); !ok {
			return fmt.Errorf("%w: missing provider completeness", ErrProviderFacts)
		}
		seen[id] = struct{}{}
		if _, bound := plannedIDs[id]; !bound {
			return fmt.Errorf("%w: provider fact %q is not bound to plan", ErrProviderFacts, id)
		}
	}
	if len(seen) != len(plannedIDs) {
		for id := range plannedIDs {
			if _, present := seen[id]; !present {
				return fmt.Errorf("%w: missing provider fact %q", ErrProviderFacts, id)
			}
		}
	}
	if err := verifyFactsPlanBinding(facts, plan); err != nil {
		return fmt.Errorf("%w: %v", ErrProviderFacts, err)
	}
	return nil
}

func decodeVerifyDocument(raw []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(raw)) == 0 || !json.Valid(raw) {
		return nil, errors.New("invalid JSON")
	}
	if err := ValidateEvidenceJSON(raw); err != nil {
		return nil, fmt.Errorf("wire validation: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value map[string]any
	if err := dec.Decode(&value); err != nil || value == nil {
		return nil, errors.New("document must be an object")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing JSON")
	}
	return value, nil
}

func verifyFactsPlanBinding(facts, plan map[string]any) error {
	fp, ok := facts["plan"].(map[string]any)
	if !ok {
		return errors.New("facts.plan is missing")
	}
	seal, ok := plan["seal"].(map[string]any)
	if !ok || seal["digest"] == nil {
		return errors.New("plan.seal.digest is missing")
	}
	fseal, ok := fp["seal"].(map[string]any)
	if !ok || fseal["digest"] != seal["digest"] {
		return errors.New("facts.plan seal differs from plan seal")
	}
	binding, ok := plan["binding"].(map[string]any)
	revision, revisionOK := binding["repositoryRevision"].(string)
	if !ok || !revisionOK || revision == "" {
		return errors.New("plan.binding.repositoryRevision is missing")
	}
	fbinding, ok := fp["binding"].(map[string]any)
	if !ok || fbinding["repositoryRevision"] != binding["repositoryRevision"] {
		return errors.New("facts.plan binding differs from plan binding")
	}
	return nil
}
