package legioncli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunSetupStatusUsesHostEvidence(t *testing.T) {
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "session")
	var out, diag bytes.Buffer
	if code := runSetup([]string{"status"}, &out, &diag, true); code != 0 {
		t.Fatalf("code=%d: %s", code, diag.String())
	}
	var got struct {
		Kind    string       `json:"kind"`
		Status  string       `json:"status"`
		Clients []hostClient `json:"clients"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Kind != "legion-setup-status" || got.Status != "detected" {
		t.Fatalf("unexpected status: %+v", got)
	}
}

func TestRunSetupPreviewIsReadOnly(t *testing.T) {
	var out, diag bytes.Buffer
	if code := runSetup([]string{"preview", "--confirm"}, &out, &diag, true); code != 2 {
		t.Fatal("preview accepted confirmation")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, ".claude.json")
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if code := runSetup([]string{"preview", "--action", "repair", "--client", "claude-code", "--claude-config", file, "--plugin-root", dir}, &out, &diag, true); code != 0 {
		t.Fatalf("code=%d: %s", code, diag.String())
	}
	var got struct {
		Kind    string `json:"kind"`
		Effects string `json:"effects"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file + ".legion-backup"); !os.IsNotExist(err) {
		t.Fatal("preview created backup")
	}
	if !strings.Contains(out.String(), "plan_digest") || !strings.Contains(out.String(), "mutations") {
		t.Fatal(out.String())
	}
	if got.Kind != "legion-setup-preview" || got.Effects != "read-only" {
		t.Fatalf("unexpected preview: %+v", got)
	}
}

func TestRunSetupCapabilitiesRejectsUndetectedClient(t *testing.T) {
	t.Setenv("CLAUDECODE", "")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	path := filepath.Join(t.TempDir(), "descriptor.json")
	if err := os.WriteFile(path, []byte(`{"schemaVersion":1,"kind":"legion-host-descriptor","id":"claude-code","displayName":"Claude Code","installOwner":"plugin","surfaces":{"skills":{"fidelity":"strong","mechanism":{"kind":"plugin"}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := runSetup([]string{"capabilities", "--client", "claude-code", "--descriptor", path}, &out, &diag, true); code != 1 || !strings.Contains(diag.String(), "not detected") {
		t.Fatalf("code=%d diag=%q", code, diag.String())
	}
}

func TestRunSetupRefusesMutations(t *testing.T) {
	var out, diag bytes.Buffer
	if code := runSetup([]string{"apply"}, &out, &diag, true); code != 2 || !strings.Contains(diag.String(), "unsupported effect") {
		t.Fatalf("code=%d diag=%q", code, diag.String())
	}
}

type hostClient struct {
	ID string `json:"id"`
}
