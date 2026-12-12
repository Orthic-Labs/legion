package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const shellRegistryProviderID = "security.scanner-shellcheck"

var shellRegistryWant = []string{"a.sh", "b/run.BASH", "c.dash", "d.ksh", "e.bash"}

func loadShellRegistrySelector(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "src", "registry", "providers.json"))
	if err != nil {
		t.Fatal(err)
	}
	var reg struct {
		Providers []struct {
			ID       string          `json:"id"`
			Selector json.RawMessage `json:"selector"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(data, &reg); err != nil {
		t.Fatal(err)
	}
	for _, p := range reg.Providers {
		if p.ID == shellRegistryProviderID {
			return p.Selector
		}
	}
	t.Fatalf("provider %s not in registry", shellRegistryProviderID)
	return nil
}

func registryShellInv() []byte {
	big := `{"path":"big.sh","digest":"oversize:33554433:sha1:` + strings.Repeat("a", 40) + `"}`
	return []byte(`{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[` +
		`{"path":".bash"},{"path":"a.sh"},{"path":"b/run.BASH"},` + big + `,` +
		`{"path":"c.dash"},{"path":"d.ksh"},{"path":"e.bash"},{"path":"f.zsh"},` +
		`{"path":"g.py"},{"path":"h.sh.bak"},{"path":"noext"}],"digest":"d"}`)
}

func TestShellRegistrySelectorMatchesScope(t *testing.T) {
	sel := loadShellRegistrySelector(t)
	var fromRegistry, fromConst any
	if err := json.Unmarshal(sel, &fromRegistry); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(ShellDefaultSelector, &fromConst); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromRegistry, fromConst) {
		t.Fatalf("registry selector %s differs from ShellDefaultSelector %s", sel, ShellDefaultSelector)
	}
	got, err := ShellScopeFor(registryShellInv(), sel)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Paths, shellRegistryWant) {
		t.Fatalf("paths %v want %v", got.Paths, shellRegistryWant)
	}
	if !reflect.DeepEqual(got.Oversize, []string{"big.sh"}) {
		t.Fatalf("oversize %v", got.Oversize)
	}
}

func TestShellRegistrySelectorNegativeControl(t *testing.T) {
	narrowed, err := json.Marshal(map[string]any{"op": "anyExtension", "extensions": []string{"sh"}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := ShellScopeFor(registryShellInv(), narrowed)
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(got.Paths, shellRegistryWant) {
		t.Fatalf("narrowed selector matched registry scope %v", got.Paths)
	}
}
