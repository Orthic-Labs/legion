package audit

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func realShellRunFixture(t *testing.T, source string) (string, string, []byte, []byte) {
	t.Helper()
	tool, err := exec.LookPath("shellcheck")
	if err != nil {
		t.Fatal("installed shellcheck required")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "script.sh"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	fileDigest := digestBytes([]byte(source))
	invDigest := digestOf(`[1,"repo","gen",[{"dependencies":[],"digest":"` + fileDigest + `","packageScripts":[],"path":"script.sh","sourceFile":true,"symbols":[]}]]`)
	inv := []byte(`{"schemaVersion":1,"repositoryId":"repo","generation":"gen","entries":[{"path":"script.sh","sourceFile":true,"digest":"` + fileDigest + `"}],"digest":"` + invDigest + `"}`)
	den, err := shellDenominatorDigest(inv, ShellDefaultSelector, []string{"script.sh"}, map[string]any{}, map[string]string{}, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	native := `{"schemaVersion":1,"repositoryId":"repo","inventoryGeneration":"gen","inventoryDigest":"` + invDigest + `","providers":[{"id":"security.scanner-shellcheck","version":"test","configuration":{"selector":{"op":"anyExtension","extensions":["sh","bash","ksh","dash"]},"denominatorKind":"selected-scope","runner":{"module":"security.scanner-shellcheck"},"sourceSides":{},"denominatorDigest":"` + den + `","denominatorCount":1}}]}`
	plan := []byte(`{"schemaVersion":1,"kind":"audit-provider-plan","repository":"repo","planDigest":"plan-1","planSignature":null,"binding":{"repositoryRevision":"gen","inventoryDigest":"` + invDigest + `"},"nativePlan":{"schemaVersion":1,"plan":` + native + `,"digest":"plan-1","signature":null}}`)
	return tool, root, inv, plan
}

func TestShellRunRealMatchCleanReport(t *testing.T) {
	tool, root, inv, plan := realShellRunFixture(t, "#!/bin/sh\nprintf '%s\\n' clean\n")
	res, err := RunShellCheck(context.Background(), ShellRunConfig{Root: root, Inventory: inv, Plan: plan, ShellCheck: tool, ExpectedJSON: []byte(`[]`), Timeout: 30 * time.Second})
	if err != nil || res.Status != ShellRunMatch {
		t.Fatalf("clean match failed: %+v %v", res, err)
	}
	if _, err := VerifyShellRunReport(mustShellRunJSON(t, res)); err != nil {
		t.Fatal(err)
	}
}

func TestShellRunRealFileDriftAndCancellation(t *testing.T) {
	tool, root, inv, plan := realShellRunFixture(t, "#!/bin/sh\nprintf '%s\\n' stable\n")
	var parsed map[string]any
	if json.Unmarshal(plan, &parsed) != nil {
		t.Fatal("fixture plan malformed")
	}
	if err := os.WriteFile(filepath.Join(root, "script.sh"), []byte("echo changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RunShellCheck(context.Background(), ShellRunConfig{Root: root, Inventory: inv, Plan: plan, ShellCheck: tool, Timeout: 30 * time.Second}); err == nil {
		t.Fatal("file drift accepted")
	}
	tool, root, inv, plan = realShellRunFixture(t, "#!/bin/sh\nprintf '%s\\n' stable\n")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cancelled, err := RunShellCheck(ctx, ShellRunConfig{Root: root, Inventory: inv, Plan: plan, ShellCheck: tool, Timeout: time.Millisecond})
	if !errors.Is(err, context.Canceled) || cancelled.Status == ShellRunMatch {
		t.Fatalf("cancellation did not stop execution: %+v %v", cancelled, err)
	}
}

func TestShellRunRealContradictoryAndUnknownEvidence(t *testing.T) {
	tool, root, inv, plan := realShellRunFixture(t, "#!/bin/sh\necho $1\n")
	unknown, err := RunShellCheck(context.Background(), ShellRunConfig{Root: root, Inventory: inv, Plan: plan, ShellCheck: tool, Timeout: 30 * time.Second})
	if err != nil || unknown.Status != ShellRunUnknown {
		t.Fatalf("missing expected evidence did not stay unknown: %+v %v", unknown, err)
	}
	if unknown.Findings == 0 || unknown.ExitCode != 1 || unknown.Unresolved != 0 {
		t.Fatalf("expected bound ShellCheck finding, got %+v", unknown)
	}
	if _, err := VerifyShellRunReport(mustShellRunJSON(t, unknown)); err != nil {
		t.Fatal(err)
	}
	bad := []byte("[]")
	contradictory, err := RunShellCheck(context.Background(), ShellRunConfig{Root: root, Inventory: inv, Plan: plan, ShellCheck: tool, ExpectedJSON: bad, Timeout: 30 * time.Second})
	if err != nil || contradictory.Status != ShellRunContradictory {
		t.Fatalf("contradiction not distinguished: %+v %v", contradictory, err)
	}
}

func mustShellRunJSON(t *testing.T, result ShellRunResult) []byte {
	t.Helper()
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestVerifyShellRunReportRealUnknownWithoutExpected(t *testing.T) {
	if _, err := VerifyShellRunReport([]byte(`{"status":"UNKNOWN"}`)); err == nil {
		t.Fatal("unbound unknown report accepted")
	}
}
