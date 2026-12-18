package legioncli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func TestInvalidPlanCannotAuthorizeAnyExecution(t *testing.T) {
	ids, digest, authenticated := frozenAuditProviders(filepath.Join(t.TempDir(), "plan.json"), []byte(`{"providers":["code.python"]}`), []byte("{}"))
	if authenticated || digest != "" || len(ids) != 0 {
		t.Fatal("unsigned plan authorized new provider")
	}
	row := map[string]any{"complete": false}
	runPythonLint(context.Background(), t.TempDir(), []byte("{}"), "invalid", row)
	gaps, _ := row["coverageGaps"].([]string)
	if row["complete"] != false || len(gaps) != 1 || gaps[0] != "python-inventory-rejected" || row["execution"] != nil {
		t.Fatalf("invalid inventory produced execution evidence: %v", row)
	}
}

func TestProviderAuditArgsRequireFrozenInputsOnlyAtExecution(t *testing.T) {
	var diag bytes.Buffer
	root, out, plan, inventory, expected, tool, timeout, code := providerAuditArgs([]string{"--out", "run", "--plan", "plan.json", "--inventory", "inventory.json", "--expected", "expected.json", "--shellcheck", "sc", "--timeout", "2s", "."}, &diag)
	if code != 0 || root != "." || out != "run" || plan != "plan.json" || inventory != "inventory.json" || expected != "expected.json" || tool != "sc" || timeout != 2*time.Second {
		t.Fatalf("args=%q %q %q %q %q %q %s code=%d diag=%s", root, out, plan, inventory, expected, tool, timeout, code, diag.String())
	}
}

func TestProviderAuditArgsRejectUnsupportedOptions(t *testing.T) {
	var diag bytes.Buffer
	if _, _, _, _, _, _, _, code := providerAuditArgs([]string{"--offline", "."}, &diag); code != 2 || !strings.Contains(diag.String(), "unsupported option") {
		t.Fatalf("code=%d diag=%q", code, diag.String())
	}
}

func TestShellResultStatusFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		status, want string
	}{
		{audit.ShellRunMatch, "pass"},
		{audit.ShellRunContradictory, "fail"},
		{audit.ShellRunUnknown, "unproven"},
	} {
		if got := shellResultStatus(audit.ShellRunResult{Status: tc.status}); got != tc.want {
			t.Fatalf("status %q = %q, want %q", tc.status, got, tc.want)
		}
	}
}

func TestJavaScriptAssetScope(t *testing.T) {
	var diag bytes.Buffer
	assets := map[audit.JSLinter]string{}
	path := filepath.Join(t.TempDir(), "biome")
	if _, _, _, _, _, _, _, code := providerAuditArgsWithAssets([]string{"--biome-asset", path}, &diag, assets); code != 0 || assets[audit.JSLinterBiome] != path {
		t.Fatal(diag.String())
	}
	if _, _, _, _, _, _, _, code := providerAuditArgsWithAssets([]string{"--oxlint-asset", "repo-relative.zip"}, &diag, assets); code != 2 {
		t.Fatal("accepted relative tool")
	}
	row := map[string]any{"complete": false}
	runJavaScriptLint(context.Background(), t.TempDir(), []byte("{}"), "invalid", assets, row)
	if row["execution"] != nil || row["complete"] != false || row["coverageGaps"].([]string)[0] != "javascript-inventory-rejected" {
		t.Fatal(row)
	}
}

func TestInventoryReconstructionRequiresPlanAuthentication(t *testing.T) {
	root := t.TempDir()
	data, err := inventoryForSignedPlan(context.Background(), root, filepath.Join(root, "plan.json"), []byte("{}"))
	if data != nil || err == nil {
		t.Fatal("unverified inventory reconstruction")
	}
}

func TestAuditWithoutFlagsWritesAnUnsignedRun(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	code := runAudit([]string{root}, &out, &diag, true)
	var doc map[string]any
	if json.Unmarshal(out.Bytes(), &doc) != nil || code != 2 || doc["kind"] != "legion-audit-ordinary-run" || doc["verdict"] != "UNKNOWN" {
		t.Fatalf("code=%d doc=%q diag=%q", code, out.String(), diag.String())
	}
	run, _ := doc["run"].(string)
	for _, name := range []string{"facts.json", "files.json", "lenses.json", "status.md"} {
		if _, err := os.Stat(filepath.Join(run, name)); err != nil {
			t.Fatalf("run lacks %s: %v", name, err)
		}
	}
	for _, name := range []string{"plan.json", "events.jsonl", "journal-anchor.json", "provider-receipts", "report.json"} {
		if _, err := os.Lstat(filepath.Join(run, name)); err == nil {
			t.Fatalf("an ordinary run wrote %s", name)
		}
	}
}

func TestAuditSubcommandsRequireExplicitRun(t *testing.T) {
	for _, sub := range []string{"continue", "run-reasoning"} {
		var out, diag bytes.Buffer
		if code := runAudit([]string{sub}, &out, &diag, true); code != 2 || out.Len() != 0 || !strings.Contains(diag.String(), "run") {
			t.Fatalf("%s without run: code=%d out=%q diag=%q", sub, code, out.String(), diag.String())
		}
	}
}
