package legioncli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestRunRegistryCommandsEmitContractKinds(t *testing.T) {
	for _, command := range []string{"status", "providers", "rules", "controls"} {
		var out, err bytes.Buffer
		args := []string{"--json", command}
		if command == "controls" {
			args = append(args, "--registry")
		}
		want := 0
		if command == "status" {
			want = 2
		}
		if code := Run(args, &out, &err); code != want {
			t.Fatalf("%s: code %d: %s", command, code, err.String())
		}
		var v map[string]any
		if e := json.Unmarshal(out.Bytes(), &v); e != nil {
			t.Fatalf("%s: invalid json: %v", command, e)
		}
		if !strings.HasPrefix(v["kind"].(string), "legion-") {
			t.Fatalf("%s: missing kind", command)
		}
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	var out, err bytes.Buffer
	if got := Run([]string{"not-a-command"}, &out, &err); got != 2 {
		t.Fatalf("code=%d", got)
	}
}

func TestRunProvidersProjectsRegistryFacts(t *testing.T) {
	var out, err bytes.Buffer
	if code := Run([]string{"--json", "providers"}, &out, &err); code != 0 {
		t.Fatal(err.String())
	}
	var v struct {
		Providers []map[string]any `json:"providers"`
	}
	if e := json.Unmarshal(out.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	if len(v.Providers) == 0 {
		t.Fatal("empty provider projection")
	}
	found := false
	for _, p := range v.Providers {
		if p["id"] == "architecture.core" {
			found = true
		}
		for _, key := range []string{"id", "role", "phase", "runner", "producesSecurityCandidates"} {
			if _, ok := p[key]; !ok {
				t.Fatalf("missing projected field %s", key)
			}
		}
	}
	if !found {
		t.Fatal("selectable architecture.core provider was dropped")
	}
}

func TestRunKeysRequiresExplicitInit(t *testing.T) {
	var out, err bytes.Buffer
	if code := Run([]string{"keys"}, &out, &err); code != 2 || !strings.Contains(err.String(), "keys init") {
		t.Fatalf("code=%d err=%q", code, err.String())
	}
}

func TestRunRejectsMissingRepositoryRoot(t *testing.T) {
	var out, err bytes.Buffer
	if code := Run([]string{"--json", "languages", "does-not-exist"}, &out, &err); code != 1 {
		t.Fatalf("code=%d err=%q", code, err.String())
	}
}

func TestRunStatusRequiresInstalledBinding(t *testing.T) {
	var out, err bytes.Buffer
	if code := Run([]string{"--json", "status"}, &out, &err); code != 2 {
		t.Fatal(err.String())
	}
	var v map[string]any
	if e := json.Unmarshal(out.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	if v["origin"] != "development" || v["status"] != "failed" || v["native"] != nil || v["gaps"] == nil {
		t.Fatalf("unbound status: %s", out.String())
	}
	if _, ok := v["version"]; !ok {
		t.Fatal("status missing version metadata")
	}
}

func TestRunRejectsUnexpectedRegistryArgument(t *testing.T) {
	var out, err bytes.Buffer
	if code := Run([]string{"providers", "extra"}, &out, &err); code != 2 {
		t.Fatalf("code=%d err=%q", code, err.String())
	}
}

func TestRunDiscoveryTextPrintsRows(t *testing.T) {
	var out, diag bytes.Buffer
	if code := Run([]string{"providers"}, &out, &diag); code != 0 {
		t.Fatal(diag.String())
	}
	for _, row := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		if strings.Count(row, "\t") != 3 || strings.Contains(row, "<nil>") {
			t.Fatalf("invalid provider row %q", row)
		}
	}
	out.Reset()
	if code := Run([]string{"languages", t.TempDir()}, &out, &diag); code != 0 || out.String() != "no recognised language or framework manifest found\n" {
		t.Fatalf("code=%d text=%q diag=%q", code, out.String(), diag.String())
	}
}

func TestAuditAndVerifyNeverAcceptIncompleteEvidence(t *testing.T) {
	for _, cmd := range [][]string{{"audit"}, {"audit", "verify"}} {
		var out, diag bytes.Buffer
		if code := Run(append(cmd, t.TempDir()), &out, &diag); code == 0 {
			t.Fatalf("%v accepted incomplete evidence: %s", cmd, out.String())
		}
	}
}

func TestProviderRegistryIndependentOfInspectedRepository(t *testing.T) {
	t.Setenv("LEGION_ROOT", t.TempDir())
	for _, cmd := range []string{"providers", "rules", "controls"} {
		var out, diag bytes.Buffer
		args := []string{cmd, "--json"}
		if cmd == "controls" {
			args = append(args, "--registry")
		}
		if Run(args, &out, &diag) != 0 {
			t.Fatalf("%s: %s", cmd, diag.String())
		}
		var report map[string]any
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if items, ok := report[cmd].([]any); !ok || len(items) == 0 {
			t.Fatalf("empty registry for %s", cmd)
		}
	}
}

func TestStatusConfigAndUsage(t *testing.T) {
	for _, args := range [][]string{{"status", "--config", "missing.json"}, {"status", "--config=missing.json", "--json"}} {
		var out, diag bytes.Buffer
		if code := Run(args, &out, &diag); code != 2 || !strings.Contains(out.String(), "missing.json") {
			t.Fatalf("%v: %d %s %s", args, code, out.String(), diag.String())
		}
	}
	for _, args := range [][]string{{"status", "--config"}, {"status", "--config="}, {"status", "extra"}, {"status", "--config", "--wrong"}} {
		var out, diag bytes.Buffer
		if code := Run(args, &out, &diag); code != 4 || out.Len() != 0 || diag.Len() == 0 {
			t.Fatalf("bad usage %v: %d", args, code)
		}
	}
}
