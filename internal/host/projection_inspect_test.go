package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestInspectPiProjectionBindsOwnershipScopeAndGeneration(t *testing.T) {
	dir := realTempDir(t)
	t.Setenv("LEGION_STATE_ROOT", filepath.Join(dir, "native"))
	state := filepath.Join(dir, "isolated")
	source := filepath.Join(dir, "source")
	target := filepath.Join(state, "skills")
	in := ClientProjectionInput{ClientID: "pi", Projection: "skills-only", Origin: "development", StateRoot: state, TargetRoot: target, SourceRoot: source, SkillIDs: []string{"one"}, ExplicitOnly: true, Generation: "v2"}
	writeProjectionTestFile(t, source, "one/SKILL.md", []byte("release"))
	writeProjectionTestFile(t, source, "other/SKILL.md", []byte("foreign"))
	if _, err := InspectClientProjection(in); err == nil {
		t.Fatal("missing ownership marker accepted")
	}
	writeProjectionTestFile(t, state, ".legion-owned", []byte(setupOwnershipMarker))
	observe := func(want string) {
		result, err := InspectClientProjection(in)
		if err != nil || result["state"] != want || len(result["files"].([]string)) != 1 {
			t.Fatalf("want %s got %v %v", want, result, err)
		}
	}
	observe("stale")
	writeProjectionTestFile(t, target, "one/SKILL.md", []byte("user"))
	observe("foreign")
	ledger := ProjectionLedger{SchemaVersion: 1, Owner: ProjectionLedgerOwner, ClientID: "pi", Projection: "skills-only", Origin: "development", TargetRoot: target, Generation: "v1", Files: map[string]string{"one/SKILL.md": DigestBytes([]byte("release"))}}
	put := func() {
		raw, err := json.Marshal(ledger)
		if err != nil {
			t.Fatal(err)
		}
		writeProjectionTestFile(t, state, "integrations/projections/pi.json", raw)
	}
	put()
	observe("stale")
	writeProjectionTestFile(t, target, "one/SKILL.md", []byte("release"))
	observe("stale")
	ledger.Generation = "v2"
	put()
	observe("current")
	if data, err := os.ReadFile(filepath.Join(target, "one", "SKILL.md")); err != nil || string(data) != "release" {
		t.Fatal("inspection changed target")
	}
}

func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
