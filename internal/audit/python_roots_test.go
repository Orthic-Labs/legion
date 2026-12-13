package audit

import "testing"

func TestDiscoverPythonRootsPreservesNestedRootsAndUnknownConfig(t *testing.T) {
	digest := "sha256:abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	scope := PythonScope{DigestVerified: true, Entries: []PythonEntry{
		{Path: "pyproject.toml", Digest: digest}, {Path: "app/a.py", Digest: digest},
		{Path: "nested/pyproject.toml", Digest: digest}, {Path: "nested/b.py", Digest: digest},
		{Path: "pytest.ini", Digest: digest}, {Path: "requirements-dev.txt", Digest: digest},
	}}
	got := DiscoverPythonRoots(scope, PythonConfigFacts{PytestConfigMentions: map[string]bool{
		"pyproject.toml": false, "nested/pyproject.toml": false,
	}})
	if len(got.Roots) != 2 || got.Roots[0].Directory != "" || got.Roots[1].Directory != "nested" {
		t.Fatalf("roots = %#v", got.Roots)
	}
	if len(got.Roots[0].SourcePaths) != 1 || got.Roots[0].SourcePaths[0] != "app/a.py" {
		t.Fatalf("root sources = %#v", got.Roots[0].SourcePaths)
	}
	if len(got.Environment) != 1 || got.Environment[0].Path != "requirements-dev.txt" {
		t.Fatalf("environment = %#v", got.Environment)
	}
	if len(got.TestConfigs) != 3 || got.TestConfigs[2].Path != "pytest.ini" || got.TestConfigs[2].Known || len(got.Unknown) != 3 {
		t.Fatalf("test config/unknown = %#v / %#v", got.TestConfigs, got.Unknown)
	}
}

func TestDiscoverPythonRootsRequiresSealedDigestsAndNearestSources(t *testing.T) {
	digest := "sha256:abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	scope := PythonScope{DigestVerified: true, Entries: []PythonEntry{
		{Path: "pyproject.toml", Digest: digest},
		{Path: "nested/pyproject.toml", Digest: digest},
		{Path: "nested/deep/good.py", Digest: digest},
		{Path: "nested/deep/bad.py", Digest: "sha256:not-sealed"},
		{Path: "requirements-prod.txt", Digest: digest},
	}}
	got := DiscoverPythonRoots(scope, PythonConfigFacts{
		PytestConfigMentions: map[string]bool{"pyproject.toml": false, "nested/pyproject.toml": false},
		Manifests:            map[string]PythonManifestFacts{"": {}},
	})
	if len(got.Roots) != 2 || len(got.Roots[0].SourcePaths) != 0 || len(got.Roots[1].SourcePaths) != 1 || got.Roots[1].SourcePaths[0] != "nested/deep/good.py" {
		t.Fatalf("nearest sealed sources = %#v", got.Roots)
	}
	if len(got.Environment) != 1 || got.Environment[0].Path != "requirements-prod.txt" {
		t.Fatalf("requirements environment = %#v", got.Environment)
	}
	if len(got.Unknown) != 2 {
		t.Fatalf("unresolved gaps = %#v", got.Unknown)
	}
}

func TestDiscoverPythonRootsDoesNotInventUnverifiedScope(t *testing.T) {
	got := DiscoverPythonRoots(PythonScope{}, PythonConfigFacts{})
	if len(got.Unknown) != 1 || got.Unknown[0] != "python-scope-unverified" || len(got.Roots) != 0 {
		t.Fatalf("got %#v", got)
	}
}

func TestPythonRootsDoNotCrossUnsealedBoundary(t *testing.T) {
	digest := "sha256:abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	got := DiscoverPythonRoots(PythonScope{DigestVerified: true, Entries: []PythonEntry{
		{Path: "pyproject.toml", Digest: digest}, {Path: "child/pyproject.toml"}, {Path: "child/x.py", Digest: digest},
	}}, PythonConfigFacts{})
	if len(got.Roots) != 1 || len(got.Roots[0].SourcePaths) != 0 {
		t.Fatalf("misattributed source: %+v", got)
	}
	for _, gap := range got.Unknown {
		if gap == "python-source-without-root:child/x.py" {
			return
		}
	}
	t.Fatalf("missing source gap: %+v", got)
}
