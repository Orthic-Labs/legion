package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPythonRequirementPinsCanonicalizeAndRejectAmbiguity(t *testing.T) {
	got, err := ParsePythonRequirementPins("Requests==2.31.0\nfoo_bar==1.2\n# comment\n")
	if err != nil || got["requests"] != "2.31.0" || got["foo-bar"] != "1.2" {
		t.Fatalf("pins = %#v, err = %v", got, err)
	}
	for _, input := range []string{"requests>=1", "requests==01.2", "requests==1.2 # comment", "requests==1\nrequests==2", "bad name==1"} {
		if _, err := ParsePythonRequirementPins(input); err == nil {
			t.Fatalf("accepted invalid pins %q", input)
		}
	}
}

func TestPreparePythonRequirementsBindingVerifiesFrozenInputs(t *testing.T) {
	data := []byte("requests==2.31.0\n")
	selection := PythonRequirementsSelection{Files: []PythonRequirementFile{{Path: "requirements.txt", Digest: PythonRequirementsDigest(data), Bytes: data, Snapshot: "requirements-0.txt", SnapshotDigest: PythonRequirementsDigest(data)}}, InventoryDigest: "inventory", DenominatorDigest: "denominator", SnapshotIdentity: "snapshot"}
	binding, err := PreparePythonRequirementsBinding(selection)
	if err != nil || binding.ExpectedPackages["requests"] != "2.31.0" {
		t.Fatalf("binding = %#v, err = %v", binding, err)
	}
	selection.Files[0].Path = "pyproject.toml"
	if _, err := PreparePythonRequirementsBinding(selection); err == nil {
		t.Fatal("accepted non-requirements input")
	}
}

func TestPreparePythonRequirementsBindingRequiresIdentities(t *testing.T) {
	data := []byte("requests==2.31.0\n")
	file := PythonRequirementFile{Path: "requirements.txt", Digest: PythonRequirementsDigest(data), Bytes: data, Snapshot: "requirements-0.txt", SnapshotDigest: PythonRequirementsDigest(data)}
	for _, selection := range []PythonRequirementsSelection{
		{Files: []PythonRequirementFile{file}, DenominatorDigest: "d", SnapshotIdentity: "s"},
		{Files: []PythonRequirementFile{file}, InventoryDigest: "i", SnapshotIdentity: "s"},
		{Files: []PythonRequirementFile{file}, InventoryDigest: "i", DenominatorDigest: "d"},
		{Files: []PythonRequirementFile{{Path: "../requirements.txt", Digest: file.Digest, Bytes: data, Snapshot: file.Snapshot, SnapshotDigest: file.SnapshotDigest}}, InventoryDigest: "i", DenominatorDigest: "d", SnapshotIdentity: "s"},
	} {
		if _, err := PreparePythonRequirementsBinding(selection); err == nil {
			t.Fatalf("accepted incomplete or unsafe selection: %#v", selection)
		}
	}
}

func TestReadFrozenPythonRequirementsBindsBytesAndRejectsAliases(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "requirements.txt")
	data := []byte("requests==2.31.0\n")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFrozenPythonRequirements(root, "requirements.txt", PythonRequirementsDigest(data))
	if err != nil || string(got) != string(data) {
		t.Fatalf("read = %q, err = %v", got, err)
	}
	for _, relative := range []string{"../requirements.txt", ".\\requirements.txt", "requirements.txt\\..\\requirements.txt", ""} {
		if _, err := ReadFrozenPythonRequirements(root, relative, PythonRequirementsDigest(data)); err == nil || !strings.HasPrefix(err.Error(), "unsafe-input-path:") {
			t.Fatalf("path %q err = %v", relative, err)
		}
	}
	if _, err := ReadFrozenPythonRequirements(root, "requirements.txt", PythonRequirementsDigest([]byte("other"))); err == nil || !strings.HasPrefix(err.Error(), "input-drift:") {
		t.Fatalf("digest mismatch err = %v", err)
	}
}

func TestReconcilePythonRequirementsRequiresExactRows(t *testing.T) {
	binding := PythonRequirementsBinding{ExpectedPackages: map[string]string{"requests": "2.31.0"}}
	clean := []byte(`{"dependencies":[{"name":"requests","version":"2.31.0","vulns":[]}],"fixes":[]}`)
	if count, ok := ReconcilePythonRequirements(binding, clean); !ok || count != 0 {
		t.Fatalf("clean = %d, %v", count, ok)
	}
	vulnerable := []byte(`{"dependencies":[{"name":"requests","version":"2.31.0","vulns":[{"id":"CVE-1","fix_versions":["2.32.0"]}]}],"fixes":[]}`)
	if count, ok := ReconcilePythonRequirements(binding, vulnerable); !ok || count != 1 {
		t.Fatalf("vulnerable = %d, %v", count, ok)
	}
	for _, report := range []string{
		`{"dependencies":[],"fixes":[]}`,
		`{"dependencies":[{"name":"Requests","version":"2.31.0","vulns":[]}],"fixes":[]}`,
		`{"dependencies":[{"name":"requests","version":"2.31.0","skip_reason":"x","vulns":[]}],"fixes":[]}`,
		`{"dependencies":[{"name":"requests","version":"2.31.0","vulns":[{"id":"","fix_versions":[]}]}],"fixes":[]}`,
		`{"dependencies":[{"name":"requests","version":"2.31.0","vulns":[]}],"fixes":[{}]}`,
		`{"dependencies":[{"name":"requests","version":"2.31.0","vulns":null}],"fixes":[]}`,
		`{"dependencies":[{"name":"requests","version":"2.31.0","vulns":[{"id":"CVE-1"}]}],"fixes":[]}`,
		`{"dependencies":[{"name":"requests","version":"2.31.0","vulns":[{"id":"CVE-1","fix_versions":null}]}],"fixes":[]}`,
		`{"dependencies":[{"name":"requests","version":"2.31.0","vulns":[]} ]}`,
		`{"dependencies":[{"name":"requests","version":"2.31.0","vulns":[]}],"fixes":null}`,
	} {
		if _, ok := ReconcilePythonRequirements(binding, []byte(report)); ok {
			t.Fatalf("accepted incomplete report %s", report)
		}
	}
}
