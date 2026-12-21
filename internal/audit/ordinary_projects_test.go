package audit

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestNestedTypeScriptProjectsUseOwnConfigAndProveInclusion(t *testing.T) {
	paths := []string{"hub/tsconfig.json", "hub/src/index.tsx", "hub/worker/tsconfig.json", "hub/worker/index.ts", "standalone.ts"}
	in := toolPlanInput{Paths: paths, Has: map[string]bool{}}
	for _, p := range paths {
		in.Has[p] = true
	}
	invs, gaps := planTypescript(in)
	if len(gaps) != 0 || len(invs) != 3 || invs[0].Dir != "hub" || invs[1].Dir != "hub/worker" || !slices.Equal(invs[0].Expected, []string{paths[1]}) || !slices.Equal(invs[1].Expected, []string{paths[3]}) || !slices.Equal(invs[2].Files, []string{paths[4]}) {
		t.Fatalf("%+v %v", invs, gaps)
	}
	for _, arg := range []string{"--noEmit", "--listFiles", "--tsBuildInfoFile"} {
		if !slices.Contains(invs[0].Args, arg) {
			t.Fatalf("missing flag %s", arg)
		}
	}
	read := ToolReadInput{Root: t.TempDir(), Inv: invs[0]}
	if _, g := typescriptCoverage(read, nil); len(g) != 1 {
		t.Fatalf("missing compiler input passed: %v", g)
	}
	read.Stdout = []byte(filepath.Join(read.Root, paths[1]) + "\r\n")
	if _, g := typescriptCoverage(read, nil); len(g) != 0 {
		t.Fatalf("compiler input missing: %v", g)
	}
	if _, g := typescriptCoverage(read, []ToolFinding{{Title: "TS2307"}}); len(g) != 1 {
		t.Fatalf("missing types passed: %v", g)
	}
}

func TestManifestOnlyCatalogueDoesNotRequireALockfile(t *testing.T) {
	root := t.TempDir()
	tree := map[string]string{"package.json": `{"name":"root","devDependencies":{"web":"1"}}`, "meta/package.json": `{"name":"catalogue","version":"1"}`, "bad/package.json": `{`, "app/package.json": `{}`, "app/pnpm-lock.yaml": "lockfileVersion: '9.0'"}
	writeTree(t, root, tree)
	in := toolPlanInput{Root: root, Has: map[string]bool{}, digests: map[string]string{}}
	for p, v := range tree {
		in.Paths = append(in.Paths, p)
		in.Has[p] = true
		in.digests[p] = bytesDigest([]byte(v))
	}
	if got := in.dependencyDirs(); !slices.Equal(got, []string{"", "app", "bad"}) {
		t.Fatal(got)
	}
	inv, gaps := planNodeAudit(in)
	if len(inv) != 1 || inv[0].Dir != "app" || len(gaps) != 2 {
		t.Fatalf("%+v %v", inv, gaps)
	}
}

func TestTSProjectFallbackCoversOnlyMissingFiles(t *testing.T) {
	root := t.TempDir()
	inv := ToolInvocation{Dir: "ui", Expected: []string{"ui/src/app.tsx", "ui/vite.config.ts"}, Args: []string{"--noEmit", "--listFiles", "-p", "."}}
	first := ToolReadInput{Root: root, Inv: inv, Stdout: []byte(filepath.Join(root, "ui", "src", "app.tsx") + "\n")}
	extra := extraTSProject(first, missingTSInputs(first))
	if !slices.Equal(extra.Expected, []string{"ui/vite.config.ts"}) || extra.RuleName != "tsconfig.json" || inv.Args[len(inv.Args)-1] != "." || !slices.Contains(extra.Args, toolRulesFile) {
		t.Fatalf("second pass: %+v", extra)
	}
	second := ToolReadInput{Root: root, Inv: extra, Stdout: []byte(filepath.Join(root, "ui", "vite.config.ts") + "\n")}
	if _, gap := typescriptCoverage(second, nil); len(gap) != 0 {
		t.Fatal(gap)
	}
}
