package devcli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunGateToolDispatch(t *testing.T) {
	var out, errOut bytes.Buffer
	if _, handled := RunGateTool(nil, &out, &errOut); handled {
		t.Fatal("no arguments are not a gate tool")
	}
	if _, handled := RunGateTool([]string{"check-retirements"}, &out, &errOut); handled {
		t.Fatal("an existing devcli command must stay with Run")
	}
	if _, handled := RunGateTool([]string{"no-such-tool"}, &out, &errOut); handled {
		t.Fatal("an unknown command is not handled here")
	}
	for _, name := range []string{
		"check-budgets", "check-ledger", "contract-tests", "generate-adapters", "python-lint",
		"frozen-paths", "skill-manifest", "skill-package", "skill-journey", "board-evidence",
	} {
		if _, ok := gateToolCommands[name]; !ok {
			t.Errorf("%s is not registered", name)
		}
		if !strings.Contains(GateToolUsage(), name) {
			t.Errorf("%s is missing from the usage text", name)
		}
	}
}

func TestRunGateToolBudgetsThroughRepoFlag(t *testing.T) {
	dir := t.TempDir()
	skill := filepath.Join(dir, "skill-library", "library", "core", "big", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skill), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skill, []byte("---\nname: big\n---\n"+strings.Repeat("x", 7000)), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code, handled := RunGateTool([]string{"check-budgets", "--repo", dir}, &out, &errOut)
	if !handled || code != 1 || !strings.Contains(errOut.String(), "library/core/big/SKILL.md: body 7000 bytes, limit 6144") {
		t.Fatalf("handled %v code %d stderr %q", handled, code, errOut.String())
	}
	code, _ = RunGateTool([]string{"frozen-paths"}, &out, &errOut)
	if code != 2 {
		t.Fatalf("frozen-paths without a subcommand must exit 2, got %d", code)
	}
}
