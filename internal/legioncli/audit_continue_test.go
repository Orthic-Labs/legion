package legioncli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditContinueRejectsMissingExplicitInstruction(t *testing.T) {
	var out, errOut bytes.Buffer
	if got := runAuditContinue([]string{"--run", t.TempDir(), "--out", "child"}, &out, &errOut, true); got != 2 || !strings.Contains(errOut.String(), "operator-instruction") {
		t.Fatalf("code=%d stderr=%q", got, errOut.String())
	}
}

func TestAuditContinueRejectsTraversalBeforeReadingParent(t *testing.T) {
	var out, errOut bytes.Buffer
	if got := runAuditContinue([]string{"--run", t.TempDir(), "--out", "..\\child", "--operator-instruction", "resume"}, &out, &errOut, true); got != 2 || !strings.Contains(errOut.String(), "invalid output path") {
		t.Fatalf("code=%d stderr=%q", got, errOut.String())
	}
}

func TestAuditContinueRejectsParentWithoutBudgetStop(t *testing.T) {
	parent := t.TempDir()
	state, _ := json.Marshal(map[string]any{"terminalStatus": "complete"})
	if err := os.WriteFile(filepath.Join(parent, "next-state.json"), state, 0600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if got := runAuditContinue([]string{"--run", parent, "--out", filepath.Join(t.TempDir(), "child"), "--operator-instruction", "resume"}, &out, &errOut, true); got != 1 || !strings.Contains(errOut.String(), "budget-overrun") {
		t.Fatalf("code=%d stderr=%q", got, errOut.String())
	}
}

func TestContinuationRejectsNestedChildAndAllowsSeparateAbsolutePath(t *testing.T) {
	parent := t.TempDir()
	root, err := filepath.EvalSymlinks(parent)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := continuationChild(root, filepath.Join(parent, "child")); err == nil {
		t.Fatal("accepted nested child")
	}
	if _, err := continuationChild(root, filepath.Join(t.TempDir(), "child")); err != nil {
		t.Fatal(err)
	}
}
