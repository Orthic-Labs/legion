package audit

import (
	"reflect"
	"testing"
)

func TestParseNodeOutdatedJSONRejectsDuplicateAndTrailing(t *testing.T) {
	if _, err := ParseNodeOutdatedJSON([]byte(`{"a":1,"a":2}`)); err == nil {
		t.Fatal("duplicate key accepted")
	}
	if _, err := ParseNodeOutdatedJSON([]byte(`{"a":1} x`)); err == nil {
		t.Fatal("trailing data accepted")
	}
	value, err := ParseNodeOutdatedJSON([]byte(`{"dependencies":{"pkg":"1.2.3"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := value.(map[string]any); !ok {
		t.Fatalf("type = %T", value)
	}
}

func TestNodeOutdatedDeclarationsAndConfiguration(t *testing.T) {
	manifest := map[string]any{
		"dependencies":    map[string]any{"pkg": "1.2.3", "bad": "^1.0.0"},
		"devDependencies": map[string]any{"pkg": "1.2.4"},
		"packageManager":  "pnpm@9.0.0", "workspaces": []any{"apps/*"},
	}
	expected, gaps := NodeOutdatedDeclarations(manifest)
	if len(expected) != 0 || !reflect.DeepEqual(gaps, []string{"npm-outdated-declaration-unsupported:dependencies:bad", "npm-outdated-declaration-conflict:pkg", "npm-outdated-nonempty-dependencies-unproven"}) {
		t.Fatalf("declarations = %#v, gaps = %#v", expected, gaps)
	}
	config := NodeOutdatedConfiguration(manifest, map[string]bool{"pnpm-lock.yaml": true, ".npmrc": true})
	want := []string{"npm-outdated-manager-unsupported", "npm-outdated-manager-lock-unsupported:pnpm-lock.yaml", "npm-outdated-configuration-unsupported:workspaces", "npm-outdated-project-config-unsupported:.npmrc"}
	if !reflect.DeepEqual(config, want) {
		t.Fatalf("config = %#v", config)
	}
}

func TestNodeOutdatedRowsAndReconcile(t *testing.T) {
	expected := map[string]string{"pkg": "1.2.3", "same": "2.0.0"}
	report, gaps := NodeOutdatedRows(map[string]any{
		"pkg":  map[string]any{"current": "1.2.3", "wanted": "1.2.3", "latest": "1.3.0"},
		"same": map[string]any{"current": "2.0.0", "wanted": "2.0.0", "latest": "2.0.0"},
	}, expected)
	if !reflect.DeepEqual(gaps, []string{"npm-outdated-unchanged-row:same"}) {
		t.Fatalf("gaps = %#v", gaps)
	}
	out := ReconcileNodeOutdated(expected, map[string]string{"pkg": "1.2.3", "same": "2.0.0"}, map[string]string{"pkg": "1.3.0", "same": "2.0.0"}, report)
	if len(out.Gaps) != 0 || len(out.Dependencies) != 2 || !out.Dependencies[0].Changed {
		t.Fatalf("reconcile = %#v", out)
	}
	if _, ok := NodeOutdatedInstalled(map[string]any{"dependencies": map[string]any{"pkg": map[string]any{"version": "1.2.3"}}}, "pkg"); !ok {
		t.Fatal("valid installed evidence rejected")
	}
	if _, ok := NodeOutdatedRegistryVersion(map[string]any{"name": "pkg", "version": "1.3.0"}, "pkg", "", false); !ok {
		t.Fatal("valid registry evidence rejected")
	}
}

func TestNodeOutdatedNullErrorIsFailure(t *testing.T) {
	installed := map[string]any{"error": nil, "dependencies": map[string]any{"dep": map[string]any{"version": "1.2.3"}}}
	if _, ok := NodeOutdatedInstalled(installed, "dep"); ok {
		t.Fatal("accepted null installation error")
	}
	row := map[string]any{"name": "dep", "version": "1.2.3", "error": nil}
	if _, ok := NodeOutdatedRegistryVersion(row, "dep", "1.2.3", true); ok {
		t.Fatal("accepted null registry error")
	}
	if _, gaps := NodeOutdatedRows(map[string]any{"error": nil}, nil); !contains(gaps, "npm-outdated-report-invalid") {
		t.Fatal("accepted null report error")
	}
}
