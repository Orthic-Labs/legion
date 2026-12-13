package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/Orthic-Labs/legion/src/registry"
)

// ProviderSpec is the native plan compiler's provider identity and routing
// contract. Selector and Runner retain canonical JSON so future registry
// fields survive selection without being inferred by Go.
type ProviderSpec struct {
	SchemaVersion    int             `json:"schemaVersion"`
	LensIDs          []string        `json:"lensIds"`
	DependsOn        []string        `json:"dependsOn"`
	Consumes         []string        `json:"consumes"`
	Produces         []string        `json:"produces"`
	DenominatorKind  string          `json:"denominatorKind"`
	HostCapabilities []string        `json:"hostCapabilities"`
	Execution        json.RawMessage `json:"execution"`
	Reasoning        json.RawMessage `json:"reasoning"`
	Benchmark        json.RawMessage `json:"benchmark"`
	CleanClaim       string          `json:"cleanClaim"`
	ControlIDs       []string        `json:"controlIds"`
	Scopes           []string        `json:"scopes"`
	ID               string          `json:"id"`
	ProviderVersion  string          `json:"providerVersion"`
	Family           string          `json:"family"`
	Role             string          `json:"role"`
	Phase            string          `json:"phase"`
	Selectable       bool            `json:"selectable"`
	Selector         json.RawMessage `json:"selector"`
	Runner           json.RawMessage `json:"runner"`
}

func (p *ProviderSpec) UnmarshalJSON(raw []byte) error {
	type wire ProviderSpec
	decoded := wire{Selectable: true}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	*p = ProviderSpec(decoded)
	return nil
}

var (
	ErrProviderRegistry  = errors.New("provider registry invalid")
	ErrProviderSelection = errors.New("provider selection invalid")
)

// LoadProviderSpecs parses canonical src/registry/providers.json bytes.
// Non-selectable entries remain identifiable but are excluded from native
// default selection, matching Rust's adapt_provider_v2_registry.
func LoadProviderSpecs(data []byte) ([]ProviderSpec, error) {
	var doc struct {
		SchemaVersion int            `json:"schemaVersion"`
		Kind          string         `json:"kind"`
		Providers     []ProviderSpec `json:"providers"`
	}
	if ValidateEvidenceJSON(data) != nil {
		return nil, ErrProviderRegistry
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrProviderRegistry, err)
	}
	if doc.SchemaVersion != 2 || doc.Kind != "legion-provider-registry" || len(doc.Providers) == 0 {
		return nil, fmt.Errorf("%w: expected schemaVersion=2 kind=legion-provider-registry with providers", ErrProviderRegistry)
	}
	seen := make(map[string]struct{}, len(doc.Providers))
	checks := make(map[string]bool)
	for i := range doc.Providers {
		p := &doc.Providers[i]
		if p.SchemaVersion != 2 || p.Family == "" || p.ID == "" || p.ProviderVersion == "" || p.Role == "" || p.Phase == "" || len(p.Selector) == 0 || len(p.Runner) == 0 {
			return nil, fmt.Errorf("%w: provider %d is incomplete", ErrProviderRegistry, i)
		}
		var selector struct{ Op string }
		var runner struct{ Kind, Check string }
		if json.Unmarshal(p.Selector, &selector) != nil || selector.Op == "" || json.Unmarshal(p.Runner, &runner) != nil {
			return nil, fmt.Errorf("%w: malformed selector or runner for %q", ErrProviderRegistry, p.ID)
		}
		switch runner.Kind {
		case "runtime-script", "reasoning-contract":
		case "legacy-check":
			if runner.Check == "" || checks[runner.Check] {
				return nil, fmt.Errorf("%w: missing or duplicate legacy check for %q", ErrProviderRegistry, p.ID)
			}
			checks[runner.Check] = true
		default:
			return nil, fmt.Errorf("%w: unknown runner for %q", ErrProviderRegistry, p.ID)
		}
		if _, ok := seen[p.ID]; ok {
			return nil, fmt.Errorf("%w: duplicate provider %q", ErrProviderRegistry, p.ID)
		}
		seen[p.ID] = struct{}{}
	}
	return append([]ProviderSpec(nil), doc.Providers...), nil
}

// LoadNativeDefaultProviderSpecs uses only the embedded release registry.
func LoadNativeDefaultProviderSpecs() ([]ProviderSpec, error) {
	data, err := fs.ReadFile(registrydata.Files(), "providers.json")
	if err != nil {
		return nil, fmt.Errorf("%w: read canonical registry: %v", ErrProviderRegistry, err)
	}
	return LoadProviderSpecs(data)
}

// SelectProviderSpecs applies CLI-equivalent --only/--skip filtering in input
// order. With no --only, selectable defaults form the native plan universe.
func SelectProviderSpecs(universe []ProviderSpec, only, skip []string) ([]ProviderSpec, error) {
	byID := make(map[string]ProviderSpec, len(universe))
	for _, p := range universe {
		if !p.Selectable {
			continue
		}
		if p.ID == "" {
			return nil, fmt.Errorf("%w: empty provider id", ErrProviderSelection)
		}
		if _, dup := byID[p.ID]; dup {
			return nil, fmt.Errorf("%w: duplicate provider %q", ErrProviderSelection, p.ID)
		}
		byID[p.ID] = p
	}
	for _, id := range append(append([]string{}, only...), skip...) {
		if _, ok := byID[id]; !ok {
			return nil, fmt.Errorf("%w: unknown provider %q", ErrProviderSelection, id)
		}
	}
	wanted := map[string]bool{}
	if len(only) > 0 {
		for _, id := range only {
			wanted[id] = true
		}
	}
	excluded := map[string]bool{}
	for _, id := range skip {
		excluded[id] = true
	}
	selected := make([]ProviderSpec, 0, len(universe))
	for _, p := range universe {
		if !p.Selectable || (len(only) > 0 && !wanted[p.ID]) || excluded[p.ID] {
			continue
		}
		selected = append(selected, p)
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("%w: selection produced empty plan", ErrProviderSelection)
	}
	return selected, nil
}
