package audit

import (
	"strings"
	"testing"
)

func TestNativeDefaultProviderRegistrySelection(t *testing.T) {
	all, err := LoadNativeDefaultProviderSpecs()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 100 {
		t.Fatalf("provider count %d", len(all))
	}
	selected, err := SelectProviderSpecs(all, []string{"architecture.core", "code.javascript"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 2 || selected[0].ID != "architecture.core" || selected[1].ID != "code.javascript" {
		t.Fatalf("selected %+v", selected)
	}
	skipped, err := SelectProviderSpecs(all, nil, []string{"architecture.core"})
	if err != nil || len(skipped) != len(all)-1 {
		t.Fatalf("skip-only: got %d, err=%v", len(skipped), err)
	}
	for _, p := range skipped {
		if p.ID == "architecture.core" {
			t.Fatal("skipped provider selected")
		}
	}
	if _, err := SelectProviderSpecs(all, []string{"missing"}, nil); err == nil || !strings.Contains(err.Error(), "unknown provider") {
		t.Fatalf("error %v", err)
	}
}

func TestProviderRegistryRejectsDuplicateID(t *testing.T) {
	data := []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[{"schemaVersion":2,"family":"x","id":"x","providerVersion":"1","role":"deterministic","phase":"source","selector":{"op":"always"},"runner":{"kind":"runtime-script"}},{"schemaVersion":2,"family":"x","id":"x","providerVersion":"1","role":"deterministic","phase":"source","selector":{"op":"always"},"runner":{"kind":"runtime-script"}}]}`)
	if _, err := LoadProviderSpecs(data); err == nil {
		t.Fatal("duplicate accepted")
	}
}

func TestRegistryDefaultsToSelectableAndRejectsMalformedContracts(t *testing.T) {
	raw := `{"schemaVersion":2,"kind":"legion-provider-registry","providers":[{"schemaVersion":2,"family":"x","id":"x","providerVersion":"1","role":"deterministic","phase":"source","selector":{"op":"always"},"runner":{"kind":"runtime-script"}}]}`
	all, err := LoadProviderSpecs([]byte(raw))
	if err != nil || len(all) != 1 || !all[0].Selectable {
		t.Fatalf("default selection %+v %v", all, err)
	}
	for _, malformed := range []string{strings.Replace(raw, "always", "", 1), strings.Replace(raw, "runtime-script", "unknown", 1)} {
		if _, err := LoadProviderSpecs([]byte(malformed)); err == nil {
			t.Fatal("accepted malformed contract")
		}
	}
}
