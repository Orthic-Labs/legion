package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDescriptorReadsRustMechanismObject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "descriptor.json")
	data := []byte(`{"schemaVersion":1,"kind":"legion-host-descriptor","id":"codex","displayName":"Codex","installOwner":"plugin","surfaces":{"skills":{"fidelity":"strong","mechanism":{"kind":"agent-plugins","path":"~/.codex/skills","table":"plugins","key":"legion"}}}}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	d, err := LoadDescriptor(path)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Surfaces["skills"]
	if s.Mechanism.Kind != "agent-plugins" || s.Mechanism.Path != "~/.codex/skills" || s.Mechanism.Table != "plugins" || s.Mechanism.Key != "legion" {
		t.Fatalf("mechanism was not preserved: %+v", s.Mechanism)
	}
}

func TestDiscoverRequiresSessionEvidence(t *testing.T) {
	clients := Discover(Evidence{Environment: map[string]string{"CLAUDECODE": "1"}})
	for _, c := range clients {
		if c.ID == "claude-code" && c.Detected {
			t.Fatal("incomplete Claude evidence detected")
		}
	}
}

func TestPlanRegistrationRejectsForeignContentAndRollsBackOwned(t *testing.T) {
	c := Client{ID: "codex", Detected: true}
	if _, err := PlanRegistration(c, map[string][]byte{"x": []byte("user")}, map[string][]byte{"x": []byte("new")}); err == nil {
		t.Fatal("foreign content accepted")
	}
	current := map[string][]byte{"x": []byte("# legion old")}
	p, err := PlanRegistration(c, current, map[string][]byte{"x": []byte("# legion new")})
	if err != nil {
		t.Fatal(err)
	}
	current["x"] = []byte("# legion new")
	if err := Rollback(p, current); err != nil {
		t.Fatal(err)
	}
	if string(current["x"]) != "# legion old" {
		t.Fatalf("rollback = %q", current["x"])
	}
}
