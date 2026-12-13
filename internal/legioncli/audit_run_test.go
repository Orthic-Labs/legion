package legioncli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func TestInvalidPlanCannotAuthorizePythonExecution(t *testing.T) {
	ids, digest, authenticated := frozenAuditProviders(filepath.Join(t.TempDir(), "plan.json"), []byte(`{"providers":["code.python"]}`), []byte("{}"))
	if authenticated || digest != "" || len(ids) != 1 || ids[0] != "security.scanner-shellcheck" {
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
