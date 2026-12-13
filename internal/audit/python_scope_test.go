package audit

import (
	"errors"
	"sort"
	"strings"
	"testing"
)

func sortedPythonInventory(t *testing.T, entries []inventoryEntryDoc) ([]byte, string) {
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return kotlinScopeInventory(t, entries)
}

func TestPythonScopePreservesEntriesAndNestedRoots(t *testing.T) {
	good := "sha256:" + strings.Repeat("a", 64)
	sha1 := "sha1:" + strings.Repeat("b", 40)
	inv, digest := sortedPythonInventory(t, []inventoryEntryDoc{
		{Path: "pyproject.toml", Digest: &good},
		{Path: "top.py", Digest: &good},
		{Path: "pkg/pyproject.toml", Digest: &good},
		{Path: "pkg/a.py", Digest: &good},
		{Path: "pkg/sub/pyproject.toml", Digest: &good},
		{Path: "pkg/sub/b.py", Digest: &good},
		{Path: "tests/test_x.py", Digest: &good},
		{Path: "README.md", Digest: &sha1},
		{Path: "pkg/c.py"},
	})
	scope, err := PythonScopeFor(inv, digest)
	if err != nil {
		t.Fatal(err)
	}
	if !scope.DigestVerified || scope.RepositoryID != "repo" || scope.Generation != "g1" || scope.InventoryDigest != digest {
		t.Fatalf("scope header: %+v", scope)
	}
	byPath := map[string]string{}
	for _, e := range scope.Entries {
		byPath[e.Path] = e.Digest
	}
	unsealed, present := byPath["pkg/c.py"]
	if len(scope.Entries) != 9 || byPath["README.md"] != sha1 || !present || unsealed != "" {
		t.Fatalf("entries not preserved verbatim: %+v", scope.Entries)
	}

	// Unsealed entries block the frozen stage input; nothing is synthesized.
	_, plan, missing, err := PlanPythonFromInventory(inv, digest, PythonConfigFacts{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.DigestShapesValid || plan.Runnable {
		t.Fatalf("unsealed entries must block: %+v", plan)
	}
	if !strings.Contains(strings.Join(plan.Gaps, "|"), "python-frozen-digest-or-duplicate") {
		t.Fatalf("missing stage gap: %v", plan.Gaps)
	}
	if plan.Tools["compile"].Reason != pythonReasonFrozenInput {
		t.Fatalf("compile decision: %+v", plan.Tools["compile"])
	}
	wantMissing := []string{
		"pyproject-manifest:", "pyproject-manifest:pkg", "pyproject-manifest:pkg/sub",
		"pytest-config-mention:pkg/pyproject.toml", "pytest-config-mention:pkg/sub/pyproject.toml", "pytest-config-mention:pyproject.toml",
	}
	if strings.Join(missing, "|") != strings.Join(wantMissing, "|") {
		t.Fatalf("missing facts: %v", missing)
	}
}

func TestPythonScopeNestedScopesAndMissingFactGaps(t *testing.T) {
	good := "sha256:" + strings.Repeat("c", 64)
	inv, digest := sortedPythonInventory(t, []inventoryEntryDoc{
		{Path: "pyproject.toml", Digest: &good},
		{Path: "top.py", Digest: &good},
		{Path: "pkg/pyproject.toml", Digest: &good},
		{Path: "pkg/a.py", Digest: &good},
		{Path: "pkg/sub/pyproject.toml", Digest: &good},
		{Path: "pkg/sub/b.py", Digest: &good},
		{Path: "tox.ini", Digest: &good},
	})
	facts := PythonConfigFacts{PytestConfigMentions: map[string]bool{
		"pyproject.toml": false, "pkg/pyproject.toml": false, "pkg/sub/pyproject.toml": false,
	}, Manifests: map[string]PythonManifestFacts{
		"":    {BackendValid: true, StaticMetadataSet: true},
		"pkg": {Malformed: true},
	}}
	_, plan, missing, err := PlanPythonFromInventory(inv, digest, facts)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.DigestShapesValid || !plan.Runnable {
		t.Fatalf("plan: %+v", plan)
	}
	if got := plan.Scopes[""]; len(got) != 1 || got[0] != "top.py" {
		t.Fatalf("root scope: %v", got)
	}
	if got := plan.Scopes["pkg"]; len(got) != 1 || got[0] != "pkg/a.py" {
		t.Fatalf("pkg scope: %v", got)
	}
	if got := plan.Scopes["pkg/sub"]; len(got) != 1 || got[0] != "pkg/sub/b.py" {
		t.Fatalf("nested scope: %v", got)
	}
	if len(plan.PackageRootsPlanned) != 1 || plan.PackageRootsPlanned[0] != "" {
		t.Fatalf("planned roots: %v", plan.PackageRootsPlanned)
	}
	if plan.PackageRootsUnplanned["pkg"] != pythonReasonMalformed || plan.PackageRootsUnplanned["pkg/sub"] != pythonReasonMalformed {
		t.Fatalf("unplanned roots: %v", plan.PackageRootsUnplanned)
	}
	if plan.Tools["test"].Planned {
		t.Fatalf("test must not be planned without a mention fact: %+v", plan.Tools["test"])
	}
	joined := strings.Join(plan.Gaps, "|")
	for _, g := range []string{"code.python:python-test-config-unread:tox.ini", "code.python:python-package-root-unplanned:pkg/sub"} {
		if !strings.Contains(joined, g) {
			t.Fatalf("missing gap %s in %v", g, plan.Gaps)
		}
	}
	if strings.Join(missing, "|") != "pyproject-manifest:pkg/sub|pytest-config-mention:tox.ini" {
		t.Fatalf("missing facts: %v", missing)
	}

	// Supplying the mention turns the tests on and clears that missing fact.
	facts.PytestConfigMentions["tox.ini"] = true
	_, plan, missing, err = PlanPythonFromInventory(inv, digest, facts)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Tools["test"].Planned || len(missing) != 1 || missing[0] != "pyproject-manifest:pkg/sub" {
		t.Fatalf("after mention: %+v %v", plan.Tools["test"], missing)
	}
}

func TestPythonScopeIgnoresCallerFactsForUnknownPaths(t *testing.T) {
	good := "sha256:" + strings.Repeat("d", 64)
	inv, digest := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "a.py", Digest: &good}})
	facts := PythonConfigFacts{
		PytestConfigMentions: map[string]bool{"injected/pytest.ini": true},
		Manifests:            map[string]PythonManifestFacts{"injected": {BackendValid: true, StaticMetadataSet: true}},
	}
	scope, plan, missing, err := PlanPythonFromInventory(inv, digest, facts)
	if err != nil {
		t.Fatal(err)
	}
	if len(scope.Entries) != 1 || len(plan.Selected) != 1 || plan.Selected[0] != "a.py" {
		t.Fatalf("facts must not add entries: %+v %+v", scope, plan)
	}
	if plan.Tools["test"].Planned || len(plan.PackageRootsPlanned) != 0 || len(missing) != 0 {
		t.Fatalf("injected facts leaked: %+v %v", plan, missing)
	}
}

func TestPythonScopeRejectsTamperingAndMalformed(t *testing.T) {
	good := "sha256:" + strings.Repeat("e", 64)
	inv, digest := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "a.py", Digest: &good}})

	wrong := "sha256:" + strings.Repeat("0", 64)
	scope, err := PythonScopeFor(inv, wrong)
	if !errors.Is(err, ErrInventoryDigest) || scope.DigestVerified || len(scope.Entries) != 0 {
		t.Fatalf("wrong expected digest: %v %+v", err, scope)
	}

	tampered := []byte(strings.Replace(string(inv), `"a.py"`, `"b.py"`, 1))
	if string(tampered) == string(inv) {
		t.Fatal("tamper fixture did not change bytes")
	}
	scope, plan, missing, err := PlanPythonFromInventory(tampered, digest, PythonConfigFacts{})
	if err == nil || !errors.Is(err, ErrInventoryDigest) {
		t.Fatalf("tampered path must fail digest: %v", err)
	}
	if scope.DigestVerified || len(scope.Entries) != 0 || len(plan.Selected) != 0 || missing != nil {
		t.Fatalf("tampered input must yield zero results: %+v %+v %v", scope, plan, missing)
	}

	if _, err := PythonScopeFor([]byte(`{}`), digest); err == nil {
		t.Fatal("malformed inventory must fail")
	}
}

func TestAuditPythonFromInventoryEndToEnd(t *testing.T) {
	files := map[string][]byte{"pyproject.toml": []byte("[project]"), "pkg/app.py": []byte("pass"), "requirements.txt": {}}
	manifest, source, requirements := blobContentDigest(files["pyproject.toml"]), blobContentDigest(files["pkg/app.py"]), blobContentDigest(files["requirements.txt"])
	inv, digest := sortedPythonInventory(t, []inventoryEntryDoc{
		{Path: "pyproject.toml", Digest: &manifest},
		{Path: "pkg/app.py", Digest: &source},
		{Path: "requirements.txt", Digest: &requirements},
	})
	scope, plan, discovery, err := AuditPythonFromInventory(inv, digest, PythonConfigFacts{Manifests: map[string]PythonManifestFacts{"": {BackendValid: true, StaticMetadataSet: true}}})
	if err != nil || !scope.DigestVerified || !plan.Runnable {
		t.Fatalf("audit result: scope=%+v plan=%+v err=%v", scope, plan, err)
	}
	if _, err := stagePythonBytes(scope, files); err != nil {
		t.Fatal(err)
	}
	files["pkg/app.py"] = []byte("changed")
	if _, err := stagePythonBytes(scope, files); !errors.Is(err, ErrPythonStageDigest) {
		t.Fatalf("changed bytes: %v", err)
	}
	if len(discovery.Roots) != 1 || len(discovery.Roots[0].SourcePaths) != 1 || discovery.Roots[0].SourcePaths[0] != "pkg/app.py" || len(discovery.Environment) != 1 {
		t.Fatalf("discovery: %+v", discovery)
	}
}

func TestAuditPythonFromInventoryReportsMissingFacts(t *testing.T) {
	good := "sha256:" + strings.Repeat("1", 64)
	inv, digest := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "pyproject.toml", Digest: &good}, {Path: "pytest.ini", Digest: &good}})
	_, _, discovery, err := AuditPythonFromInventory(inv, digest, PythonConfigFacts{})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(discovery.Unknown, "|")
	for _, want := range []string{"pyproject-manifest:", "pytest-config-mention:pytest.ini"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %v", want, discovery.Unknown)
		}
	}
}

func TestAuditPythonFromInventoryRejectsTampering(t *testing.T) {
	good := "sha256:" + strings.Repeat("2", 64)
	inv, digest := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "a.py", Digest: &good}})
	tampered := []byte(strings.Replace(string(inv), `"a.py"`, `"b.py"`, 1))
	scope, plan, discovery, err := AuditPythonFromInventory(tampered, digest, PythonConfigFacts{})
	if !errors.Is(err, ErrInventoryDigest) || scope.DigestVerified || len(plan.Selected) != 0 || len(discovery.Roots) != 0 {
		t.Fatalf("tampered result: scope=%+v plan=%+v discovery=%+v err=%v", scope, plan, discovery, err)
	}
}
