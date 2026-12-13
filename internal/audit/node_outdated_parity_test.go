package audit

import "testing"

// Rust legacy_checks::node_outdated::package_name accepts valid npm scopes
// while rejecting malformed scope/name boundaries.
func TestNodeOutdatedScopedPackageParity(t *testing.T) {
	manifest := map[string]any{
		"dependencies": map[string]any{
			"@scope/pkg":      "1.2.3",
			"@scope/pkg.tool": "2.0.0",
			"@scope//bad":     "1.0.0",
		},
	}
	expected, gaps := NodeOutdatedDeclarations(manifest)
	if len(expected) != 2 || expected["@scope/pkg"] != "1.2.3" || expected["@scope/pkg.tool"] != "2.0.0" {
		t.Fatalf("scoped declarations = %#v", expected)
	}
	if len(gaps) != 1 || gaps[0] != "npm-outdated-declaration-unsupported:dependencies:@scope//bad" {
		t.Fatalf("scoped declaration gaps = %#v", gaps)
	}
}
