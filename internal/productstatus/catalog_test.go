package productstatus

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCatalogOrdersAndNormalizesEntries(t *testing.T) {
	root := t.TempDir()
	index := filepath.Join(root, "index.json")
	if err := os.WriteFile(index, []byte(`{"schemaVersion":2,"generatedFrom":[],"bundles":[{"id":"z","source":"z.md"},{"id":"a","source":"temp/../a.md","manifest":"./bundle.json","hostRequirementDetails":[],"scopedRequirementDetails":[]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := loadCatalog(root, filepath.Base(index), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := stringValue(entries[0]["canonicalId"]); got != "a" {
		t.Fatalf("first canonicalId = %q", got)
	}
	if entries[0]["source"] != "a.md" || entries[0]["manifest"] != "bundle.json" {
		t.Fatal(entries[0])
	}
	if _, ok := entries[0]["hostRequirementDetails"]; !ok {
		t.Fatal("missing hostRequirementDetails")
	}
}

func TestLoadCatalogInstalledChecksBodies(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("body"), 0o600); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(root, "index.json")
	if err := os.WriteFile(index, []byte(`{"schemaVersion":1,"bundles":[{"id":"a","source":"a.md"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCatalog(root, filepath.Base(index), "", true); err != nil {
		t.Fatal(err)
	}
}

func TestValidateAliasesRejectsCyclesAndUnknownTargets(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "aliases.json")
	ids := map[string]struct{}{"known": {}}
	if err := os.WriteFile(path, []byte(`{"schemaVersion":1,"aliases":{"/one":"/two","/two":"/one"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateAliases(path, ids); err == nil {
		t.Fatal("cycle accepted")
	}
	if err := os.WriteFile(path, []byte(`{"schemaVersion":1,"aliases":{"/one":"/missing"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateAliases(path, ids); err == nil {
		t.Fatal("unknown target accepted")
	}
}

func TestRejectUnsafeCatalog(t *testing.T) {
	root := t.TempDir()
	for _, body := range []string{
		`{"id":"x","source":"../escape"}`,
		`{"id":"x","source":"missing","manifest":"../escape"}`,
		`{"id":"x","source":"x"},{"id":"z","source":"sub/../x"}`,
		`{"id":"x","source":"x","hostRequirementDetails":[{"id":"same"},{"id":"same"}]}`,
		`{"id":"x","source":"x","scopedRequirementDetails":[{"id":"r"}]}`,
	} {
		if err := os.WriteFile(filepath.Join(root, "index.json"), []byte(`{"schemaVersion":1,"bundles":[`+body+`]}`), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadCatalog(root, "index.json", "", false); err == nil {
			t.Fatalf("accepted %s", body)
		}
	}
}
