package productstatus

import (
	"encoding/json"
	"github.com/Orthic-Labs/legion/internal/env"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStatusReadsBoundRuntimeAndFailsOnDrift(t *testing.T) {
	dir := t.TempDir()
	write := func(path, data string) string {
		t.Helper()
		path = filepath.Join(dir, path)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	manifest := validManifest(t)
	manifest.ReleaseVersion = Version
	manifest.Runtime.SHA256, err = fileDigest(exe)
	if err != nil {
		t.Fatal(err)
	}
	index := `{"schemaVersion":1,"bundles":[{"id":"inspect","source":"inspect.md"}]}`
	write("index.json", index)
	manifest.CapabilityCatalogSHA256 = stringsDigest(index)
	write("schema", "x")
	write("assets", "x")
	serialized, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	write("release.json", string(serialized))
	config := write("composition.json", `{"schemaVersion":1,"kind":"legion-m1-composition","catalogRoot":".","catalogIndexPath":"index.json","releaseManifestPath":"release.json","releaseBinding":{"runtimeProvenance":"release","catalogPath":"index.json","mcpToolSchemaPath":"schema","declarativeAssetsPath":"assets","declarativeAssetsKind":"file"},"providers":[{"id":"core"}],"policyPack":`+validPolicy+`}`)
	report := Status(config)
	native, ok := report["native"].(object)
	if !ok || native["capabilityCount"] != 1 || report["origin"] != "development" || report["status"] != "unknown" || native["sliceStatus"] != "complete" {
		t.Fatalf("unexpected status: %v", report)
	}
	for _, path := range []string{"schema", "assets", "index.json", "release.json"} {
		before, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		write(path, "changed")
		report = Status(config)
		if report["status"] != "failed" || report["native"] != nil || report["gaps"] == nil {
			t.Fatalf("accepted changed %s: %v", path, report)
		}
		write(path, string(before))
	}
}

func TestScopeDoesNotGateEntireCapability(t *testing.T) {
	e := env.New(map[string]string{"PRESENT": "1"})
	global := object{"id": "z", "probe": object{"kind": "env", "env": "PRESENT"}}
	scoped := object{"id": "missing", "scope": "other", "probe": object{"kind": "env", "env": "ABSENT"}}
	report := capabilityReport([]object{
		{"canonicalId": "first", "hostRequirementDetails": []any{global}, "scopedRequirementDetails": []any{scoped}},
		{"canonicalId": "second", "hostRequirementDetails": []any{global, object{"id": "a"}}},
	}, e)
	caps := report["capabilities"].([]object)
	host := report["hostRequirements"].([]object)
	if len(host) != 2 || host[0]["id"] != "a" || host[0]["available"] != nil || report["availability"] != "unknown" || report["degradedCount"] != 2 || caps[0]["degraded"] != true || caps[0]["availability"] != "available" {
		t.Fatal(report)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if probeAvailability(object{"kind": "command-any", "commands": []any{"", exe}}, e) != "available" || probeAvailability(object{"kind": "path", "path": exe}, e) != "available" {
		t.Fatal("current executable is not visible")
	}
}

func TestStrictPolicyRejectsAmbiguousFields(t *testing.T) {
	for _, v := range []string{
		validPolicy + "{}",
		strings.Replace(validPolicy, `"version":1`, `"version":1,"version":1`, 1),
		strings.Replace(validPolicy, `"version":1`, `"Version":1`, 1),
		strings.Replace(validPolicy, `"delegable":false`, `"delegable":null`, 1),
		strings.Replace(validPolicy, `"effects":[]`, `"effects":["UNKNOWN"]`, 1),
		strings.Replace(validPolicy, `"predicate":{`, `"predicate":{"operations":["invalid"],`, 1),
	} {
		if validatePolicy(json.RawMessage(v)) == nil {
			t.Fatalf("accepted invalid policy %s", v)
		}
	}
	if err := validatePolicy(json.RawMessage(strings.Replace(validPolicy, `,"note":null`, "", 1))); err != nil {
		t.Fatal(err)
	}
}

func TestAliasBoundToAssets(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "alias.json")
	if err := os.WriteFile(outside, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if checkAlias(dir, "directory", outside) == nil {
		t.Fatal("alias outside assets accepted")
	}
	if err := checkAlias(outside, "file", outside); err != nil {
		t.Fatal(err)
	}
}
