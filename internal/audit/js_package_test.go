package audit

import (
	"errors"
	"testing"
)

func TestParseJSPackageManifestReact(t *testing.T) {
	manifest, err := ParseJSPackageManifest("apps/web", []byte(`{
      "name":"web", "dependencies":{"react":"^18.3.0","react-dom":"^18.3.0"},
      "devDependencies":{"typescript":"^5.0.0"}, "packageManager":"pnpm@9.0.1", "scripts":{"build":"next build"}
    }`))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Dir != "apps/web" || len(manifest.Frameworks) != 2 {
		t.Fatalf("manifest: %+v", manifest)
	}
	if manifest.PackageManager != "pnpm@9.0.1" || manifest.PackageManagerVersion != "9.0.1" || !manifest.PackageManagerProven || !manifest.BuildScriptDeclared || manifest.TestScriptDeclared {
		t.Fatalf("package manager facts: %+v", manifest)
	}
	if manifest.Frameworks[0].Framework != "react" || manifest.Frameworks[0].ManifestRange != "^18.3.0" || manifest.Frameworks[1].Framework != "react-dom" {
		t.Fatalf("framework facts: %+v", manifest.Frameworks)
	}
	if got := JSFrameworkNames(manifest); len(got) != 2 || got[0] != "react" || got[1] != "react-dom" {
		t.Fatalf("framework names: %v", got)
	}
}

func TestParseJSPackageManifestDependencyPrecedence(t *testing.T) {
	manifest, err := ParseJSPackageManifest("", []byte(`{"peerDependencies":{"react":"peer"},"dependencies":{"react":"runtime"}}`))
	if err != nil || len(manifest.Frameworks) != 1 || manifest.Frameworks[0].ManifestRange != "runtime" {
		t.Fatalf("manifest: %+v, err=%v", manifest, err)
	}
}

func TestParseJSPackageManifestRejectsNullRange(t *testing.T) {
	manifest, err := ParseJSPackageManifest("", []byte(`{"dependencies":{"react":null,"next":"^15"}}`))
	if err != nil || len(manifest.Frameworks) != 1 || manifest.Frameworks[0].PackageName != "next" {
		t.Fatalf("manifest: %+v, err=%v", manifest, err)
	}
}

func TestAggregateJSPackageFactsRetainsUnreadableOwner(t *testing.T) {
	selection := JSSelection{Units: []JSUnit{{Dir: "apps/web"}, {Dir: "apps/bad"}}}
	facts := AggregateJSPackageFacts(selection, map[string][]byte{
		"apps/web/package.json": []byte(`{"dependencies":{"react":"^18"},"packageManager":"pnpm@9.0.1"}`),
		"package-lock.json":     []byte(`{"packages":{"node_modules/react":{"version":"18.3.1"}}}`),
		"biome.json":            []byte(`{}`),
	})
	if len(facts) != 2 || facts[1].Dir != "apps/bad" || len(facts[1].SDKGaps) != 1 {
		t.Fatalf("facts: %+v", facts)
	}
	if len(facts[0].Frameworks) != 1 || !facts[0].Frameworks[0].VersionProven || facts[0].Frameworks[0].LockedVersion != "18.3.1" {
		t.Fatalf("framework facts: %+v", facts[0])
	}
	if facts[0].PackageManagerVersion != "9.0.1" || !facts[0].PackageManagerProven || len(facts[0].SDKGaps) != 2 || facts[0].BuildScriptDeclared || facts[0].TestScriptDeclared {
		t.Fatalf("package manager facts: %+v", facts[0])
	}
}

func TestJSPackageManagerDeclarationGapsStaySeparate(t *testing.T) {
	for _, declaration := range []string{"", "npm@9.0.0", "pnpm@^9.0.0", "pnpm@9.0.0+sha512.x", " pnpm@9.0.0"} {
		facts := AggregateJSPackageFacts(JSSelection{Units: []JSUnit{{Dir: "app"}}}, map[string][]byte{
			"app/package.json": []byte(`{"packageManager":"` + declaration + `"}`),
		})[0]
		if facts.PackageManager != declaration || facts.PackageManagerProven || facts.PackageManagerVersion != "" || len(facts.SDKGaps) != 1 || len(facts.Gaps) != 0 {
			t.Fatalf("declaration %q: %+v", declaration, facts)
		}
	}
}

func TestJSPackageScriptsNeedExactPnpmPinAndKeepOnlyBooleans(t *testing.T) {
	for _, tc := range []struct {
		manager string
		wantGap string
	}{
		{manager: "pnpm@9.0.0", wantGap: "javascript-script-missing:test:app"},
		{manager: "npm@9.0.0", wantGap: "javascript-package-manager-unproven:app"},
	} {
		facts := AggregateJSPackageFacts(JSSelection{Units: []JSUnit{{Dir: "app"}}}, map[string][]byte{
			"app/package.json": []byte(`{"packageManager":"` + tc.manager + `","scripts":{"build":"  pnpm build  ","test":42}}`),
		})[0]
		if !facts.BuildScriptDeclared || facts.TestScriptDeclared || len(facts.SDKGaps) != 1 || facts.SDKGaps[0] != tc.wantGap {
			t.Fatalf("manager %q: %+v", tc.manager, facts)
		}
	}
}

func TestParseJSPackageManifestRejectsMalformedAndOversize(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte(`{"dependencies":{"react":"^18"}`),
		[]byte(`{"dependencies":{}} trailing`),
		[]byte(`[]`),
		[]byte(`{"react":1,"react":2}`),
	} {
		if _, err := ParseJSPackageManifest(".", raw); !errors.Is(err, ErrJSPackageManifest) {
			t.Errorf("raw %q: err=%v", raw, err)
		}
	}
	if _, err := ParseJSPackageManifest(".", make([]byte, JSPackageManifestMaxBytes+1)); !errors.Is(err, ErrJSPackageManifestLimit) {
		t.Fatalf("oversize err=%v", err)
	}
}

func TestJSPackageNearestLockPrecedenceAndExactNames(t *testing.T) {
	sel := JSSelection{Units: []JSUnit{{Dir: "apps/team/ui/web"}}}
	files := map[string][]byte{
		"apps/team/ui/web/package.json": []byte(`{"dependencies":{"react":"^18"}}`),
		"apps/pnpm-lock.yaml":           []byte("packages:\n  react-dom@19.0.0:\n  'react@18.3.1(peer@1.0.0)':\n"),
		"apps/package-lock.json":        []byte(`{"packages":{"node_modules/react":{"version":"17.0.2"}}}`),
		"pnpm-lock.yaml":                []byte("react@16.0.0:\n"),
	}
	fact := AggregateJSPackageFacts(sel, files)[0].Frameworks[0]
	if fact.Lockfile != "apps/pnpm-lock.yaml" || !fact.VersionProven || fact.LockedVersion != "18.3.1" {
		t.Fatalf("wrong lock: %+v", fact)
	}
	for _, raw := range [][]byte{nil, []byte("react-dom@18.3.1:\n"), []byte("react@18.0.0:\nreact@18.3.1:\n"), make([]byte, JSPackageManifestMaxBytes+1)} {
		files["apps/pnpm-lock.yaml"] = raw
		fact = AggregateJSPackageFacts(sel, files)[0].Frameworks[0]
		if fact.VersionProven || len(fact.Gaps) != 1 {
			t.Fatalf("unproven lock: %+v", fact)
		}
	}
}
