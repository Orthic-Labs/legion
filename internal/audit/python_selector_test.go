package audit

import (
	"strings"
	"testing"
)

const pyDigest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

func pyEntries(paths ...string) []PythonEntry {
	out := make([]PythonEntry, len(paths))
	for i, p := range paths {
		out[i] = PythonEntry{Path: p, Digest: pyDigest}
	}
	return out
}

func hasGap(gaps []string, want string) bool {
	for _, g := range gaps {
		if g == PythonProviderID+":"+want {
			return true
		}
	}
	return false
}

func TestSelectPythonFilesSortsAndFoldsCase(t *testing.T) {
	got := SelectPythonFiles(pyEntries("b/z.PY", "a.py", "a.pyi", "README", "c/.py"))
	var paths []string
	for _, e := range got {
		paths = append(paths, e.Path)
	}
	if strings.Join(paths, ",") != "a.py,b/z.PY,c/.py" {
		t.Fatalf("selected %v", paths)
	}
}

func TestPythonNestedScopesUseNearestProjectDir(t *testing.T) {
	p := PlanPythonSelection(PythonInputs{Entries: pyEntries(
		"pyproject.toml", "a.py", "svc/setup.py", "svc/x.py", "svc/deep/y.py", "other/z.py")})
	if strings.Join(p.Scopes[""], ",") != "a.py,other/z.py" || strings.Join(p.Scopes["svc"], ",") != "svc/deep/y.py,svc/setup.py,svc/x.py" {
		t.Fatalf("scopes %v", p.Scopes)
	}
}

func TestPythonZeroFilesIsGapAndNotRunnable(t *testing.T) {
	p := PlanPythonSelection(PythonInputs{Entries: pyEntries("main.rs")})
	if p.Runnable || !hasGap(p.Gaps, "python-zero-files-selected") || p.Tools["compile"].Planned {
		t.Fatalf("%+v", p)
	}
}

func TestPythonStageGapBlocksEveryTool(t *testing.T) {
	for name, entries := range map[string][]PythonEntry{
		"empty":     nil,
		"path":      {{Path: "../x.py", Digest: pyDigest}},
		"unsealed":  {{Path: "x.py"}},
		"duplicate": {{Path: "x.py", Digest: pyDigest}, {Path: "x.py", Digest: pyDigest}},
	} {
		p := PlanPythonSelection(PythonInputs{Entries: entries})
		if p.DigestShapesValid || p.Runnable || len(p.Notes) != 1 {
			t.Fatalf("%s: %+v", name, p)
		}
		for _, id := range PythonToolIDs {
			if p.Tools[id].Planned || p.Tools[id].Reason != "python-frozen-input-incomplete" {
				t.Fatalf("%s: tool %s %+v", name, id, p.Tools[id])
			}
		}
	}
}

func TestPythonToolGatingAndExplicitScopeGaps(t *testing.T) {
	bare := PlanPythonSelection(PythonInputs{Entries: pyEntries("a.py")})
	if bare.Tools["lint"].Reason != "no-manifest" || bare.Tools["type"].Reason != "no-config" ||
		bare.Tools["test"].Reason != "no-tests-or-config" ||
		bare.Tools["package"].Reason != "python-package-backend-not-declared" || !bare.Tools["compile"].Planned {
		t.Fatalf("%+v", bare.Tools)
	}
	cfg := PlanPythonSelection(PythonInputs{Entries: pyEntries("ruff.toml", "tests/t.py")})
	if !cfg.Tools["lint"].Planned || !cfg.Tools["type"].Planned || !cfg.Tools["test"].Planned ||
		!hasGap(cfg.Gaps, "lint-scope-unproven") || hasGap(cfg.Gaps, "type-scope-unproven") {
		t.Fatalf("%+v", cfg)
	}
	// Rust matches test prefixes at the repository root only.
	nested := PlanPythonSelection(PythonInputs{Entries: pyEntries("pkg/tests/t.py")})
	if nested.Tools["test"].Planned {
		t.Fatalf("nested tests dir must not plan pytest")
	}
}

func TestPythonUnreadTestConfigIsGapNotGuess(t *testing.T) {
	in := PythonInputs{Entries: pyEntries("a.py", "tox.ini")}
	if p := PlanPythonSelection(in); p.Tools["test"].Planned || !hasGap(p.Gaps, "python-test-config-unread:tox.ini") {
		t.Fatalf("%+v", p)
	}
	in.PytestConfigMentions = map[string]bool{"tox.ini": true}
	if p := PlanPythonSelection(in); !p.Tools["test"].Planned {
		t.Fatalf("%+v", p)
	}
}

func TestPythonPackageRootsCapAndReasons(t *testing.T) {
	paths := []string{"a.py"}
	manifests := map[string]PythonManifestFacts{}
	for _, d := range []string{"d0", "d1", "d2", "d3", "d4", "d5", "d6"} {
		paths = append(paths, d+"/pyproject.toml")
		manifests[d] = PythonManifestFacts{BackendValid: true, StaticMetadataSet: true}
	}
	manifests["d1"] = PythonManifestFacts{Malformed: true}
	manifests["d2"] = PythonManifestFacts{BackendValid: true}
	delete(manifests, "d3")
	p := PlanPythonSelection(PythonInputs{Entries: pyEntries(paths...), Manifests: manifests})
	if strings.Join(p.PackageRootsPlanned, ",") != "d0,d4,d5" {
		t.Fatalf("planned %v", p.PackageRootsPlanned)
	}
	want := map[string]string{
		"d1": "python-package-manifest-malformed",
		"d2": "python-package-declared-backend-or-static-metadata-unavailable",
		"d3": "python-package-manifest-malformed",
		"d6": "python-package-root-limit",
	}
	for d, r := range want {
		if p.PackageRootsUnplanned[d] != r || !hasGap(p.Gaps, "python-package-root-unplanned:"+d) {
			t.Fatalf("%s: %v", d, p.PackageRootsUnplanned)
		}
	}
	found := false
	for _, n := range p.Notes {
		found = found || n == "python-package-root-limit"
	}
	if !found || !p.Tools["package"].Planned {
		t.Fatalf("%+v", p)
	}
}
