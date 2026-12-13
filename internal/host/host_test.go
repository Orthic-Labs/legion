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
	old := ownedBlock(t, c.ID, "old")
	next := ownedBlock(t, c.ID, "new")
	current := map[string][]byte{"x": old}
	p, err := PlanRegistration(c, current, map[string][]byte{"x": next})
	if err != nil {
		t.Fatal(err)
	}
	current["x"] = next
	if err := Rollback(p, current); err != nil {
		t.Fatal(err)
	}
	if string(current["x"]) != string(old) {
		t.Fatalf("rollback = %q", current["x"])
	}
}

func ownedBlock(t *testing.T, owner, payload string) []byte {
	t.Helper()
	mark, err := NewOwnershipMark(owner, "g1", []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	return []byte(mark.Marker() + "\n" + payload + "\n<!-- /legion-owned -->")
}

func TestRollbackRemovesNewOwnedPath(t *testing.T) {
	c := Client{ID: "codex"}
	p, err := PlanRegistration(c, nil, map[string][]byte{"x": ownedBlock(t, c.ID, "new")})
	if err != nil {
		t.Fatal(err)
	}
	current := map[string][]byte{"x": p.Mutations[0].Bytes}
	if err := Rollback(p, current); err != nil {
		t.Fatal(err)
	}
	if _, ok := current["x"]; ok {
		t.Fatal("new path survived rollback")
	}
}

func TestPlanRegistrationRejectsUnsafePath(t *testing.T) {
	if _, err := PlanRegistration(Client{ID: "codex"}, nil, map[string][]byte{"../x": []byte("x")}); err == nil {
		t.Fatal("unsafe path accepted")
	}
}

func TestRegistrationPreservesMixedContentAndPreflightsRollback(t *testing.T) {
	c := Client{ID: "codex"}
	block := ownedBlock(t, c.ID, "new")
	if _, err := PlanRegistration(c, map[string][]byte{"a": append([]byte("user"), block...)}, map[string][]byte{"a": block}); err == nil {
		t.Fatal("mixed file considered replaceable")
	}
	plan, err := PlanRegistration(c, nil, map[string][]byte{"a": block, "b": block})
	if err != nil {
		t.Fatal(err)
	}
	current := map[string][]byte{"a": block, "b": []byte("user")}
	if Rollback(plan, current) == nil || current["a"] == nil {
		t.Fatal("partially rolled back after conflict")
	}
}
