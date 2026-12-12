package audit

import "fmt"

// KotlinScopeLimitations lists what a KotlinScope result does not prove.
var KotlinScopeLimitations = []string{
	"entries are copied from a frozen inventory whose bytes match both its envelope digest and an independently supplied digest; the caller must authenticate that supplied digest",
	"entry digests are passed through unchanged: only a 'sha256:' plus 64 lowercase hex value counts as sealed by the Kotlin selector, so sha1, oversize and missing digests surface as unsealed gaps and nothing is synthesized",
	"ordinary inventory entries carry content SHA-256, oversize entries carry a Git blob identity; this adapter reads no files and does not verify file bytes",
	"exclusions, tool pin and typed evidence are caller-supplied; this adapter authorizes none of them and makes no typed evidence, execution or coverage claim",
}

// KotlinScope is the frozen Kotlin input derived from a digest-bound inventory.
// Entries holds every inventory entry in inventory order; the Kotlin selector
// itself filters kt/kts, so no selection decision is made here.
type KotlinScope struct {
	RepositoryID    string
	Generation      string
	InventoryDigest string
	Entries         []KotlinEntry
	DigestVerified  bool
}

// KotlinScopeFor verifies the inventory against expectedInventoryDigest and maps
// each entry's path and digest to a KotlinEntry. A missing digest becomes "" (so
// the selector reports it unsealed). Any structural or digest doubt returns an
// error and a zero scope.
func KotlinScopeFor(inventory []byte, expectedInventoryDigest string) (KotlinScope, error) {
	if err := verifyInventoryDigest(inventory, expectedInventoryDigest); err != nil {
		return KotlinScope{}, err
	}
	inv, err := parseShellInventory(inventory)
	if err != nil {
		return KotlinScope{}, err
	}
	out := KotlinScope{
		RepositoryID:    inv.scope.RepositoryID,
		Generation:      inv.scope.Generation,
		InventoryDigest: inv.scope.InventoryDigest,
		Entries:         make([]KotlinEntry, 0, len(inv.entries)),
		DigestVerified:  true,
	}
	for _, e := range inv.entries {
		d := ""
		if e.digest != nil {
			d = *e.digest
		}
		out.Entries = append(out.Entries, KotlinEntry{Path: e.path, Digest: d})
	}
	return out, nil
}

// PlanKotlinSourceFromInventory binds KotlinScopeFor to PlanKotlinSource.
func PlanKotlinSourceFromInventory(inventory []byte, expectedInventoryDigest string, pin KotlinToolPin, exclusions []KotlinExclusion) (KotlinScope, KotlinSelectorResult, error) {
	scope, err := KotlinScopeFor(inventory, expectedInventoryDigest)
	if err != nil {
		return KotlinScope{}, KotlinSelectorResult{}, fmt.Errorf("kotlin scope: %w", err)
	}
	return scope, PlanKotlinSource(scope.Entries, pin, exclusions), nil
}
