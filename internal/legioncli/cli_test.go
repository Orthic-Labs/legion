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
		if code := Run([]string{"--json", command}, &out, &err); code != 0 {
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

func TestRunUnsupportedCommandFailsExplicitly(t *testing.T) {
	var out, err bytes.Buffer
	if code := Run([]string{"keys"}, &out, &err); code != 2 || !strings.Contains(err.String(), "unsupported") {
		t.Fatalf("code=%d err=%q", code, err.String())
	}
}

func TestRunRejectsMissingRepositoryRoot(t *testing.T) {
	var out, err bytes.Buffer
	if code := Run([]string{"--json", "languages", "does-not-exist"}, &out, &err); code != 1 {
		t.Fatalf("code=%d err=%q", code, err.String())
	}
}

func TestRunStatusUsesBuildMetadataField(t *testing.T) {
	var out, err bytes.Buffer
	if code := Run([]string{"--json", "status"}, &out, &err); code != 0 {
		t.Fatal(err.String())
	}
	var v map[string]any
	if e := json.Unmarshal(out.Bytes(), &v); e != nil {
		t.Fatal(e)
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

func TestRunProviderTextUsesContractEnvelope(t *testing.T) {
	var out, err bytes.Buffer
	if code := Run([]string{"providers"}, &out, &err); code != 0 {
		t.Fatal(err.String())
	}
	var v map[string]any
	if e := json.Unmarshal(out.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	if v["json"] != false {
		t.Fatalf("unexpected text envelope: %#v", v)
	}
	if _, ok := v["text"].([]any); !ok {
		t.Fatalf("missing text rows: %#v", v)
	}
}

func TestAuditAndVerifyNeverAcceptIncompleteEvidence(t *testing.T) {
	for _, cmd := range []string{"audit", "verify"} {
		var out, diag bytes.Buffer
		if code := Run([]string{cmd, t.TempDir()}, &out, &diag); code == 0 {
			t.Fatalf("%s accepted incomplete evidence: %s", cmd, out.String())
		}
	}
}
