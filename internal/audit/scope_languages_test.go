package audit

import (
	"slices"
	"testing"
)

func TestClassifyAuditGivesInventorySourceALanguageScope(t *testing.T) {
	paths := []string{"App.swift", "Widget.kt", "build.gradle.kts", "native/api.h", "native/impl.cpp", "scripts/deploy.sh", "web/index.html", "main.go", "README.md", "Makefile", "styles.css"}
	base, err := Classify(paths)
	if err != nil {
		t.Fatal(err)
	}
	// Classify is unchanged: the new scope is a superset, not a rewrite.
	for _, p := range []string{"App.swift", "scripts/deploy.sh", "web/index.html"} {
		if !slices.Contains(base.Unclassified, p) {
			t.Fatalf("Classify must keep %s unclassified for its existing consumers", p)
		}
	}
	scope, err := ClassifyAudit(paths)
	if err != nil {
		t.Fatal(err)
	}
	if scope.Total != len(paths) || scope.Classified+len(scope.Unclassified) != scope.Total {
		t.Fatalf("totals drifted: %+v", scope.Scope)
	}
	for _, p := range []string{"App.swift", "Widget.kt", "build.gradle.kts", "native/api.h", "native/impl.cpp", "scripts/deploy.sh", "web/index.html"} {
		if slices.Contains(scope.Unclassified, p) {
			t.Errorf("%s is inventory source but stayed unclassified", p)
		}
	}
	for _, p := range []string{"README.md", "Makefile", "styles.css"} {
		if !slices.Contains(scope.Unclassified, p) {
			t.Errorf("%s is not source and must stay unclassified", p)
		}
	}
	byName := map[string]LanguageScope{}
	for _, l := range scope.Languages {
		byName[l.Language] = l
	}
	for name, files := range map[string][]string{
		"swift": {"App.swift"}, "kotlin": {"Widget.kt", "build.gradle.kts"},
		"c-cpp": {"native/api.h", "native/impl.cpp"}, "shell": {"scripts/deploy.sh"}, "html": {"web/index.html"},
	} {
		got, ok := byName[name]
		if !ok || !slices.Equal(got.Files, sortedCopy(files)) {
			t.Errorf("%s files = %v, want %v", name, got.Files, files)
		}
		if len(got.Lenses) == 0 {
			t.Errorf("%s has no reasoning lenses assigned", name)
		}
	}
	if shell := byName["shell"]; shell.Status != LanguageExecutable || !slices.Contains(shell.ExecutableProviders, "security.scanner-shellcheck") {
		t.Errorf("shell must be backed by the ShellCheck provider: %+v", shell)
	}
	if slices.Contains(scope.InventoryOnly, "shell") {
		t.Error("an executable language was reported inventory-only")
	}
	for _, name := range scope.InventoryOnly {
		if byName[name].Status == LanguageExecutable {
			t.Errorf("%s is listed inventory-only but has an executor", name)
		}
	}
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return out
}
