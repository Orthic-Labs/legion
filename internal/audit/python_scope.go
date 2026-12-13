package audit

import (
	"fmt"
	"sort"
)

// PythonScopeLimitations lists what a PythonScope result does not prove.
var PythonScopeLimitations = []string{
	"entries are copied from a frozen inventory whose bytes match both its envelope digest and an independently supplied digest; the caller must authenticate that supplied digest",
	"entry digests are passed through unchanged: only a 'sha256:' plus 64 lowercase hex value counts as sealed, so sha1, oversize and missing digests surface as stage gaps and nothing is synthesized",
	"ordinary inventory entries carry content SHA-256, oversize entries carry a Git blob identity; this adapter reads no files and does not verify file bytes",
	"pytest-config mentions and pyproject facts are caller-supplied and unverified; a fact the caller did not supply is listed in MissingFacts and never guessed",
	"selection, nested scopes and tool decisions are a plan only: nothing here proves python, ruff, mypy, pytest or build ran, and no coverage claim is made",
}

// PythonScope is the frozen Python input derived from a digest-bound inventory.
// Entries holds every inventory entry in inventory order; PlanPythonSelection
// itself selects .py files, so no selection decision is made here.
type PythonScope struct {
	RepositoryID    string
	Generation      string
	InventoryDigest string
	Entries         []PythonEntry
	DigestVerified  bool
}

// PythonConfigFacts is the only caller input besides the inventory: facts the
// caller learned by reading config files. It carries no entries.
type PythonConfigFacts struct {
	PytestConfigMentions map[string]bool
	Manifests            map[string]PythonManifestFacts
}

// PythonScopeFor verifies the inventory against expectedInventoryDigest and maps
// each entry's path and digest to a PythonEntry. A missing digest becomes "" so
// the stage check reports it. Any structural or digest doubt returns an error
// and a zero scope.
func PythonScopeFor(inventory []byte, expectedInventoryDigest string) (PythonScope, error) {
	if err := verifyInventoryDigest(inventory, expectedInventoryDigest); err != nil {
		return PythonScope{}, err
	}
	inv, err := parseShellInventory(inventory)
	if err != nil {
		return PythonScope{}, err
	}
	out := PythonScope{
		RepositoryID:    inv.scope.RepositoryID,
		Generation:      inv.scope.Generation,
		InventoryDigest: inv.scope.InventoryDigest,
		Entries:         make([]PythonEntry, 0, len(inv.entries)),
		DigestVerified:  true,
	}
	for _, e := range inv.entries {
		d := ""
		if e.digest != nil {
			d = *e.digest
		}
		out.Entries = append(out.Entries, PythonEntry{Path: e.path, Digest: d})
	}
	return out, nil
}

// PythonMissingFacts names every config fact the inventory implies but the
// caller did not supply: pytest-config files without a mention fact and
// pyproject.toml directories without manifest facts. Sorted, de-duplicated.
func PythonMissingFacts(entries []PythonEntry, facts PythonConfigFacts) []string {
	var missing []string
	for _, e := range entries {
		if pythonPytestConfigFiles[kotlinNameOf(e.Path)] {
			if _, ok := facts.PytestConfigMentions[e.Path]; !ok {
				missing = append(missing, "pytest-config-mention:"+e.Path)
			}
		}
	}
	for _, d := range pythonDirsNamed(entries, func(n string) bool { return n == "pyproject.toml" }) {
		if _, ok := facts.Manifests[d]; !ok {
			missing = append(missing, "pyproject-manifest:"+d)
		}
	}
	sort.Strings(missing)
	out := missing[:0]
	for i, m := range missing {
		if i == 0 || m != missing[i-1] {
			out = append(out, m)
		}
	}
	return out
}

// PlanPythonFromInventory binds PythonScopeFor to PlanPythonSelection. Entries
// come only from the verified inventory; the caller supplies config facts.
func PlanPythonFromInventory(inventory []byte, expectedInventoryDigest string, facts PythonConfigFacts) (PythonScope, PythonPlan, []string, error) {
	scope, err := PythonScopeFor(inventory, expectedInventoryDigest)
	if err != nil {
		return PythonScope{}, PythonPlan{}, nil, fmt.Errorf("python scope: %w", err)
	}
	plan := PlanPythonSelection(PythonInputs{
		Entries:              scope.Entries,
		PytestConfigMentions: facts.PytestConfigMentions,
		Manifests:            facts.Manifests,
	})
	return scope, plan, PythonMissingFacts(scope.Entries, facts), nil
}

// AuditPythonFromInventory authenticates inventory, plans Python selection and
// discovers package/environment/test evidence from that same frozen scope.
// It performs no file reads, digest verification beyond PythonScopeFor, or
// execution claims.
func AuditPythonFromInventory(inventory []byte, expectedInventoryDigest string, facts PythonConfigFacts) (PythonScope, PythonPlan, PythonRootDiscovery, error) {
	scope, plan, _, err := PlanPythonFromInventory(inventory, expectedInventoryDigest, facts)
	if err != nil {
		return PythonScope{}, PythonPlan{}, PythonRootDiscovery{}, err
	}
	return scope, plan, DiscoverPythonRoots(scope, facts), nil
}
