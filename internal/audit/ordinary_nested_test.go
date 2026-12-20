package audit

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestNestedProjectsSelectTheirChecks(t *testing.T) {
	root := repoFixture(t, map[string]string{
		"hub/src-tauri/tauri.conf.json": "{}",
		"hub/src-tauri/src/main.rs":     "fn main() {}\n",
		"mac/Hub/Package.swift":         "import PackageDescription\n",
		"app/Dockerfile.dev":            "FROM scratch\n",
		"app/.github/workflows/ci.yml":  "name: test\n",
		"app/index.mts":                 "export const n = 1\n",
	})
	plan, err := CompileOrdinaryScope(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"legacy.tauri.capabilities", "legacy.tauri.contract-mirror", "code.apple.targets", "legacy.security.docker", "legacy.security.github-actions-lint", "legacy.quality.types"} {
		if !slices.Contains(plan.Selected, id) {
			t.Errorf("nested project skipped %s", id)
		}
	}
	if !isWorkflow("app/.github/workflows/ci.yml") || isWorkflow("app/workflows/ci.yml") || isWorkflow("app/.github/workflows/ci.txt") {
		t.Fatal("workflow selector and tool inputs disagree")
	}
}

func TestFrameworkManifestBindsWithoutCountingAsSource(t *testing.T) {
	const id = "legacy.framework.major-suite"
	root := repoFixture(t, map[string]string{
		"hub/package.json":  `{"dependencies":{"react":"1"}}`,
		"hub/src/index.tsx": "export const Header = () => <header>Welcome</header>\n",
	})
	plan, err := CompileOrdinaryScope(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	check := func() map[string]any {
		t.Helper()
		out, err := RunCandidateSuite(root, id, plan.ProviderInputs(), plan.Inventory, plan.InventoryDigest)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	res := check()
	coverage, _ := nestedMap(res, "coverage")
	n, _ := numberAny(coverage["examined"])
	if res["complete"] != true || n != 1 {
		t.Fatalf("framework scope lost manifest or counted it as a source: %v", res)
	}
	if err := os.WriteFile(filepath.Join(root, "hub", "package.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if stale := check(); stale["complete"] != false {
		t.Fatal("accepted changed framework manifest")
	}
}

func TestReactEffectAndKeyCandidatesStayWithinManifestScope(t *testing.T) {
	const id = "legacy.framework.major-suite"
	const source = "useEffect(async () => { await read() }, [])\nconst row = <Row key={Math.random()} />\n"
	root := repoFixture(t, map[string]string{
		"hub/package.json":  `{"dependencies":{"react":"1"}}`,
		"hub/app.tsx":       source,
		"hub/clean.tsx":     "useEffect(() => { void read() }, [])\nconst row = <Row key={row.id} />\n",
		"unrelated/app.tsx": source,
	})
	plan, err := CompileOrdinaryScope(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := RunCandidateSuite(root, id, plan.ProviderInputs(), plan.Inventory, plan.InventoryDigest)
	if err != nil || res["complete"] != true || len(anySlice(res["candidates"])) != 2 {
		t.Fatalf("expected both React candidates in the selected package only: %v %v", res, err)
	}
}
