package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// Coverage modes accepted by --coverage and Audit profiles accepted by --profile.
var (
	CoverageModes = []string{"auto", "exhaustive", "risk-sampled"}
	AuditProfiles = []string{"pre-pr", "repository", "release", "standard"}
)

// Native execution policy frozen into every plan. The Go build resolves the
// few external tools it runs (ShellCheck, Ruff, Biome, Oxlint) itself; no host
// owner-admission policy file is consulted, so owner admission is recorded as
// unavailable rather than claimed.
var NativeExecutionPolicy = map[string]any{
	"externalProcesses": "direct-resolution",
	"ownerAdmission":    "unavailable",
	"effectiveMode":     "go-native-direct",
}

// NativePlanRequest is the caller's frozen choice of coverage.
type NativePlanRequest struct {
	Root     string
	Only     []string
	Skip     []string
	Coverage string
	Profile  string
}

// PlannedProvider is one provider slot frozen into the signed plan.
type PlannedProvider struct {
	ID                string
	Role              string
	Runner            string
	Required          bool
	DenominatorDigest string
	DenominatorCount  int
	Lens              string
	PendingHost       bool
	Executable        bool
	Selector          any
}

// NativePlan is a compiled, sealed plan plus the frozen inventory it binds.
type NativePlan struct {
	providerInputs  []byte
	Request         NativePlanRequest
	Inventory       []byte
	Repository      string
	Generation      string
	InventoryDigest string
	Sealed          SealedPlan
	Key             []byte
	RunID           string
	Providers       []PlannedProvider
	Applicable      []string
	Selected        []string
	Excluded        []map[string]any
}

// ValidCoverageMode and ValidAuditProfile report whether the value is accepted.
func ValidCoverageMode(mode string) bool { return containsText(CoverageModes, mode) }
func ValidAuditProfile(p string) bool    { return containsText(AuditProfiles, p) }

// CompileNativePlan freezes one inventory generation, evaluates the declarative
// provider registry against it, applies --only/--skip before the plan freezes
// and seals the result with a fresh per-run key. The key is not persisted
// here; the caller persists it with PersistPlanKey once it is ready to write
// the run, so a refused run leaves no key behind.
func CompileNativePlan(ctx context.Context, req NativePlanRequest) (*NativePlan, error) {
	return compileProviderScope(ctx, req, true)
}

// CompileOrdinaryScope shares the registry and inventory selectors with the
// release reader. It neither creates a signing key nor seals a plan.
func CompileOrdinaryScope(ctx context.Context, root string) (*NativePlan, error) {
	return compileProviderScope(ctx, NativePlanRequest{Root: root}, false)
}

// ProviderInputs supplies just the selected provider configurations to readers.
// A reader of an old signed run receives the original envelope.
func (n *NativePlan) ProviderInputs() []byte {
	if n.providerInputs != nil {
		return n.providerInputs
	}
	return n.Sealed.Raw
}

func compileProviderScope(ctx context.Context, req NativePlanRequest, sign bool) (*NativePlan, error) {
	if req.Coverage == "" {
		req.Coverage = "auto"
	}
	if req.Profile == "" {
		req.Profile = "repository"
	}
	if !ValidCoverageMode(req.Coverage) {
		return nil, fmt.Errorf("--coverage must be one of %v", CoverageModes)
	}
	if !ValidAuditProfile(req.Profile) {
		return nil, fmt.Errorf("--profile must be one of %v", AuditProfiles)
	}
	registry, err := LoadNativeDefaultProviderSpecs()
	if err != nil {
		return nil, err
	}
	known := map[string]ProviderSpec{}
	for _, spec := range registry {
		if spec.Selectable {
			known[spec.ID] = spec
		}
	}
	for _, id := range append(append([]string{}, req.Only...), req.Skip...) {
		if _, ok := known[id]; !ok {
			return nil, fmt.Errorf("%w: unknown provider %q", ErrProviderSelection, id)
		}
	}
	raw, selection, err := ObserveProviderScope(ctx, req.Root, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot establish provider scope: %w", err)
	}
	var inventory inventoryDoc
	if err := json.Unmarshal(raw, &inventory); err != nil {
		return nil, fmt.Errorf("cannot read frozen inventory: %w", err)
	}
	if len(inventory.Entries) == 0 {
		return nil, errors.New("repository has no files")
	}
	rows, _ := selection["providers"].([]map[string]any)
	if len(rows) == 0 {
		return nil, errors.New("provider registry selected no providers")
	}
	excluded := []map[string]any{}
	if conditional, ok := selection["excludedConditionalProviders"].([]map[string]any); ok {
		for _, row := range conditional {
			excluded = append(excluded, map[string]any{"id": row["id"], "reason": fmt.Sprint(row["reason"]), "kind": "conditional-lens-not-triggered"})
		}
	}
	type candidate struct {
		spec PlannedProvider
		row  map[string]any
	}
	applicable := []candidate{}
	for _, row := range rows {
		id, _ := row["id"].(string)
		spec, ok := known[id]
		if !ok {
			return nil, fmt.Errorf("planned provider %q is not in the registry", id)
		}
		count, _ := row["denominatorCount"].(int)
		digest, _ := row["denominatorDigest"].(string)
		if count == 0 || !canonicalDigest(digest) {
			excluded = append(excluded, map[string]any{"id": id, "reason": "empty-denominator", "kind": "empty-denominator"})
			continue
		}
		selector, err := roundTripJSON(row["selector"])
		if err != nil {
			return nil, fmt.Errorf("provider %q selector is not encodable: %w", id, err)
		}
		row["selector"] = selector
		var runner struct{ Kind string }
		_ = json.Unmarshal(spec.Runner, &runner)
		lens, _ := LensIDForProvider(id)
		applicable = append(applicable, candidate{row: row, spec: PlannedProvider{
			ID: id, Role: spec.Role, Runner: runner.Kind, Required: specRequired(spec),
			DenominatorDigest: digest, DenominatorCount: count, Lens: lens,
			PendingHost: runner.Kind == "reasoning-contract" && reasoningPacketProviders[id],
			Executable:  nativeExecutableProviders[id], Selector: row["selector"],
		}})
	}
	if len(applicable) == 0 {
		return nil, errors.New("no provider is applicable to this repository")
	}
	applicableIDs := make([]string, 0, len(applicable))
	byID := map[string]candidate{}
	for _, item := range applicable {
		applicableIDs = append(applicableIDs, item.spec.ID)
		byID[item.spec.ID] = item
	}
	for _, id := range req.Only {
		if _, ok := byID[id]; !ok {
			return nil, fmt.Errorf("%w: provider %q is not applicable to this repository", ErrProviderSelection, id)
		}
	}
	wanted := map[string]bool{}
	for _, id := range req.Only {
		wanted[id] = true
	}
	skipped := map[string]bool{}
	for _, id := range req.Skip {
		skipped[id] = true
	}
	plan := &NativePlan{Request: req, Inventory: raw, Repository: inventory.RepositoryID, Generation: inventory.Generation, InventoryDigest: inventory.Digest, Applicable: applicableIDs, Excluded: excluded}
	slots := []map[string]any{}
	for _, item := range applicable {
		id := item.spec.ID
		if (len(req.Only) > 0 && !wanted[id]) || skipped[id] {
			continue
		}
		plan.Providers = append(plan.Providers, item.spec)
		plan.Selected = append(plan.Selected, id)
		spec := known[id]
		dependsOn := spec.DependsOn
		if dependsOn == nil {
			dependsOn = []string{}
		}
		runner, err := roundTripJSON(spec.Runner)
		if err != nil {
			return nil, fmt.Errorf("provider %q runner is not encodable: %w", id, err)
		}
		slots = append(slots, map[string]any{
			"id": id, "providerVersion": spec.ProviderVersion, "version": spec.ProviderVersion, "family": spec.Family, "role": spec.Role, "phase": spec.Phase,
			"kind": item.spec.Runner, "required": item.spec.Required, "dependsOn": dependsOn,
			"selector": item.row["selector"],
			"configuration": map[string]any{
				"selector": item.row["selector"], "denominatorDigest": item.spec.DenominatorDigest, "denominatorCount": item.spec.DenominatorCount,
				"denominatorKind": spec.DenominatorKind, "runner": runner, "sourceSides": map[string]any{},
			},
		})
	}
	if len(slots) == 0 {
		return nil, fmt.Errorf("%w: selection produced empty plan", ErrProviderSelection)
	}
	if !sign {
		// These existing readers use the same nested selectors on both paths.
		// A selection is process-local and contains no seal or release metadata.
		scope := map[string]any{"inventoryDigest": inventory.Digest, "providers": slots}
		plan.providerInputs, err = json.Marshal(map[string]any{"nativePlan": map[string]any{"plan": scope}})
		if err != nil {
			return nil, err
		}
		return plan, nil
	}
	only, skip := append([]string{}, req.Only...), append([]string{}, req.Skip...)
	sort.Strings(only)
	sort.Strings(skip)
	excludedIDs := []string{}
	for _, id := range applicableIDs {
		if !containsText(plan.Selected, id) {
			excludedIDs = append(excludedIDs, id)
		}
	}
	bounds := map[string]any{
		selectionScopeBound: map[string]any{
			"schemaVersion": 1, "only": only, "skip": skip, "scopeMode": "whole-repo", "scopeType": "repo",
			"base": nil, "baseCommit": nil, "dir": nil,
			"selectedProviderIds": plan.Selected, "universeProviderIds": applicableIDs,
		},
		"coverage":            map[string]any{"requested": req.Coverage, "lensSelection": "unplanned-pending-host"},
		"requestedProfile":    req.Profile,
		"executionPolicy":     NativeExecutionPolicy,
		"applicableProviders": applicableIDs,
		"excludedApplicable":  excludedIDs,
		"excludedProviders":   excluded,
		"triggerEvidence":     selection["triggerEvidence"],
	}
	key, runID, err := NewPlanKey()
	if err != nil {
		return nil, err
	}
	sealed, err := SealNativePlan(SealedPlanInput{Repository: inventory.RepositoryID, Generation: inventory.Generation, InventoryDigest: inventory.Digest, Providers: slots, Bounds: bounds, Key: key, RunID: runID})
	if err != nil {
		clear(key)
		return nil, err
	}
	plan.Sealed, plan.Key, plan.RunID = sealed, key, runID
	return plan, nil
}

// specRequired reads execution.required from the registry; absent means true.
func specRequired(spec ProviderSpec) bool {
	var execution struct {
		Required *bool `json:"required"`
	}
	if len(spec.Execution) == 0 || json.Unmarshal(spec.Execution, &execution) != nil || execution.Required == nil {
		return true
	}
	return *execution.Required
}

// DenominatorPaths re-evaluates a planned provider's frozen selector against
// the frozen inventory and returns its exact path set. It fails when the
// recomputed count differs from the frozen count.
func (n *NativePlan) DenominatorPaths(id string) (map[string]bool, error) {
	for _, p := range n.Providers {
		if p.ID == id {
			return frozenProviderPaths(n.Inventory, n.InventoryDigest, map[string]any{"selector": p.Selector, "denominatorCount": p.DenominatorCount, "denominatorDigest": p.DenominatorDigest})
		}
	}
	return nil, fmt.Errorf("provider %q is not planned", id)
}

func roundTripJSON(v any) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}
