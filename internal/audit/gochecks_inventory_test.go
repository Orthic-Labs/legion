package audit

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestRepositoryInventoryProducesReviewableEvidence(t *testing.T) {
	root := repoFixture(t, map[string]string{
		"package.json":                   `{"dependencies":{"express":"4","react":"19"}}`,
		"ui/index.ts":                    `export * from "./App";`,
		"ui/App.tsx":                     "function Card() {\n  if (active) {\n     useEffect(load);\n  }\n}\n",
		"web.js":                         `app.get('/feed', list);`,
		"db/data.sql":                    "CREATE TABLE account(id integer);",
		"nginx.conf":                     "events {} http { server { listen 80; location / { return 204; } } }",
		"phone/App.swift":                "import SwiftUI\nstruct MainApp {}",
		"library.c":                      "int f(void){ return 1; }",
		"src/app.php":                    "<?php echo 'hello';",
		"LICENSE":                        "BSD-2-Clause",
		"artifacts/release.cdx.json":     `{"bomFormat":"CycloneDX","components":[]}`,
		"artifacts/release.intoto.jsonl": `{"predicateType":"https://slsa.dev/provenance/v1","subject":[{"name":"binary"}]}`,
	})
	opts := only()
	for _, s := range inventoryChecks() {
		opts.Applicable[s.Check] = true
	}
	result := RunToolTable(context.Background(), root, frozenOf(t, root), opts)
	for _, s := range inventoryChecks() {
		o := result.Outcomes[s.Check]
		if !o.Active || len(o.Gaps) != 0 || o.Evidence == "" {
			t.Errorf("%s missing %+v", s.Check, o)
			continue
		}
		var out struct{ Observations map[string]any }
		if json.Unmarshal(result.Outputs[o.Evidence], &out) != nil || len(out.Observations) == 0 {
			t.Errorf("no evidence for %s", s.Check)
		}
	}
	for id, want := range map[string]string{"architecture.structure": `"barrel": true`, "legacy.quality.tool-coverage": "code.php-ruby", "framework.backend": "web.js", "framework.data": "db/data.sql", "framework.frontend": "ui/App.tsx", "legacy.apple.platform": "apple.platform-api", "legacy.react.hooks-config": "conditional-hook-candidate"} {
		if !strings.Contains(string(result.Outputs[result.Outcomes[id].Evidence]), want) {
			t.Errorf("%s missing %s", id, want)
		}
	}
}
func TestBuiltInNoInputAndMissingEvidenceAreDistinct(t *testing.T) {
	root := repoFixture(t, map[string]string{"package.json": "{}", "app.js": "const x = 1\n"})
	files := frozenOf(t, root)
	opts := only("code.dotnet", "supply-chain.license-sbom-provenance", "code.javascript")
	writeTree(t, root, map[string]string{"app.js": "const y = 1\n"})
	result := RunToolTable(context.Background(), root, files, opts)
	row, _ := rowFromTool(PlannedProvider{ID: "code.dotnet"}, "script", result.Outcomes["code.dotnet"])
	if row.Status != CheckNA || row.Reason == "" {
		t.Fatalf("no .NET source: %+v", row)
	}
	if o := result.Outcomes["code.javascript"]; !contains(o.Gaps, "input-changed:app.js") {
		t.Fatalf("drift not noticed: %+v", o)
	}
	if o := result.Outcomes["supply-chain.license-sbom-provenance"]; !contains(o.Gaps, "sbom-evidence-missing") || !contains(o.Gaps, "provenance-evidence-missing") {
		t.Fatalf("missing artifacts: %+v", o)
	}
}
