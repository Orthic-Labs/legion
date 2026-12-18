package legioncli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func activateRun(t *testing.T, root string, args ...string) (int, map[string]any, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := runUpdate(append(args, "--root", root), &out, &errOut)
	var got map[string]any
	_ = json.Unmarshal(out.Bytes(), &got)
	return code, got, errOut.String()
}

func activateCalls(t *testing.T, log string) string {
	t.Helper()
	calls, _ := os.ReadFile(log)
	return strings.TrimSpace(string(calls))
}

func TestUpdateActivateRegistersTheTreeInCurrentAndSwapsNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	log := filepath.Join(base, "calls.log")
	t.Setenv("LEGION_UPDATE_TEST_LOG", log)
	t.Setenv("LEGION_HOME", "")
	updateTree(t, filepath.Join(root, "current"), "1.0.6", "1.0.6", false)

	if code, got, errOut := activateRun(t, root, "--activate"); code != 0 || got["status"] != "planned" || got["effects"] != "read-only" || activateCalls(t, log) != "" {
		t.Fatalf("without --confirm it verifies and registers nothing: %d %v %s %q", code, got, errOut, activateCalls(t, log))
	}
	code, got, errOut := activateRun(t, root, "--activate", "--confirm")
	if code != 0 || got["status"] != "applied" || got["effects"] != "applied" {
		t.Fatalf("first activation: %d %v %s", code, got, errOut)
	}
	if calls := activateCalls(t, log); calls != "1.0.6 --json setup install --confirm" {
		t.Fatalf("a first install registers with install: %q", calls)
	}
	entries, _ := os.ReadDir(root)
	var folders []string
	for _, entry := range entries {
		if entry.Name() != updateProfilesName {
			folders = append(folders, entry.Name())
		}
	}
	if strings.Join(folders, ",") != "current" {
		t.Fatalf("activation moves no folder and stages none: %v", folders)
	}

	updateTree(t, filepath.Join(root, "current.previous"), "1.0.5", "1.0.5", false)
	if err := os.WriteFile(log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, got, errOut := activateRun(t, root, "--activate", "--confirm"); code != 0 || got["status"] != "applied" {
		t.Fatalf("activation with a previous release: %d %v %s", code, got, errOut)
	}
	if calls := activateCalls(t, log); calls != "1.0.6 --json setup refresh --confirm" {
		t.Fatalf("with a previous release it refreshes: %q", calls)
	}
	if err := os.WriteFile(log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, got, errOut := activateRun(t, root, "--activate", "--confirm", "--no-hosts"); code != 0 || got["status"] != "applied" || activateCalls(t, log) != "" {
		t.Fatalf("--no-hosts registers no harness: %d %v %s %q", code, got, errOut, activateCalls(t, log))
	}
}

func TestUpdateActivateRefusesWhatIsNotAReleaseAndUndoesAFirstFailedInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	log := filepath.Join(base, "calls.log")
	t.Setenv("LEGION_UPDATE_TEST_LOG", log)
	t.Setenv("LEGION_HOME", "")

	if code, _, errOut := activateRun(t, root, "--activate", "--confirm"); code != 1 || !strings.Contains(errOut, "not a Legion release tree") {
		t.Fatalf("no tree in current: %d %s", code, errOut)
	}
	updateTree(t, filepath.Join(root, "current"), "1.0.6", "1.0.5", false)
	if code, _, errOut := activateRun(t, root, "--activate", "--confirm"); code != 1 || !strings.Contains(errOut, "the tree is mixed") || activateCalls(t, log) != "" {
		t.Fatalf("a mixed tree is refused before any harness is touched: %d %s %q", code, errOut, activateCalls(t, log))
	}

	if err := os.RemoveAll(filepath.Join(root, "current")); err != nil {
		t.Fatal(err)
	}
	updateTree(t, filepath.Join(root, "current"), "1.0.6", "1.0.6", true)
	code, got, errOut := activateRun(t, root, "--activate", "--confirm")
	if code != 1 || got["status"] != "failed" || !strings.Contains(errOut, "lg-install path") {
		t.Fatalf("a failed activation reports failed: %d %v %s", code, got, errOut)
	}
	if _, err := os.Stat(filepath.Join(root, "current")); err != nil {
		t.Fatalf("activation never removes the tree it was asked to register; the caller that swapped it rolls back: %v", err)
	}

	if err := os.RemoveAll(filepath.Join(root, "current")); err != nil {
		t.Fatal(err)
	}
	updateTree(t, filepath.Join(root, "current"), "1.0.6", "1.0.6", false)
	script := "#!/bin/sh\necho \"1.0.6 $*\" >> \"$LEGION_UPDATE_TEST_LOG\"\ncase \"$*\" in *uninstall*) echo '{}';; *) echo '{\"hosts\":[{\"id\":\"claude-code\",\"detected\":true,\"state\":\"stale\",\"installedVersion\":\"0.0.1\"}],\"steps\":[{\"host\":\"claude-code\",\"kind\":\"command\",\"status\":\"applied\"}]}';; esac\n"
	if err := os.WriteFile(filepath.Join(root, "current", "bin", "legion"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	code, got, errOut = activateRun(t, root, "--activate", "--confirm")
	calls := activateCalls(t, log)
	if code != 1 || got["status"] != "failed" || !strings.Contains(errOut, "after registration") {
		t.Fatalf("a harness that does not load the release fails the activation: %d %v %s %q", code, got, errOut, calls)
	}
	if want := "1.0.6 --json setup install --confirm\n1.0.6 --json setup uninstall --client claude-code --confirm"; calls != want {
		t.Fatalf("with nothing installed before, the registration this run began is removed:\n%s\nwant\n%s", calls, want)
	}
	if _, err := os.Stat(filepath.Join(root, "current")); err != nil {
		t.Fatalf("the tree stays in current: %v", err)
	}
}

func TestUpdateActivateFlagsAreExclusive(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Legion")
	for _, args := range [][]string{
		{"--activate", "--from", "x"},
		{"--activate", "--rollback"},
		{"--activate", "--status"},
		{"--activate", "--release", "v1"},
		{"--activate", "--check"},
		{"--activate", "--wait-pid", "5"},
		{"--status", "--confirm"},
		{"--status", "--from", "x"},
	} {
		if code, _, _ := activateRun(t, root, args...); code != 2 {
			t.Errorf("%v exits %d, want 2", args, code)
		}
	}
}

func TestUpdateStatusReportsTheReleaseInCurrent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	t.Setenv("LEGION_HOME", "")
	if code, got, _ := activateRun(t, root, "--status"); code != 1 || got["kind"] != "legion-update-status" || got["status"] != "incomplete" {
		t.Fatalf("nothing installed: %d %v", code, got)
	}
	updateTree(t, filepath.Join(root, "current"), "1.0.6", "1.0.6", false)
	updateTree(t, filepath.Join(root, "current.previous"), "1.0.5", "1.0.5", false)
	code, got, errOut := activateRun(t, root, "--status")
	if code != 0 || got["status"] != "complete" || got["hook"] != "ok" || errOut != "" {
		t.Fatalf("status: %d %v %s", code, got, errOut)
	}
	release, _ := got["release"].(map[string]any)
	programs, _ := got["programs"].(map[string]any)
	previous, _ := got["previous"].(map[string]any)
	if release["releaseVersion"] != "1.0.6" || programs["legion"] != "ok" || programs["lg-hook"] != "ok" || previous["slot"] != "current.previous" {
		t.Fatalf("status fields: %v", got)
	}
	if err := os.Remove(filepath.Join(root, "current", "bin", "lg-hook")); err != nil {
		t.Fatal(err)
	}
	if code, got, _ := activateRun(t, root, "--status"); code != 1 || got["status"] != "incomplete" {
		t.Fatalf("a missing hook program is incomplete: %d %v", code, got)
	}
}

func TestUpdateRollbackFindsTheBootstrapsCurrentPrevious(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	t.Setenv("LEGION_UPDATE_TEST_LOG", filepath.Join(base, "calls.log"))
	t.Setenv("LEGION_HOME", "")
	updateTree(t, filepath.Join(root, "current"), "1.0.6", "1.0.6", false)
	updateTree(t, filepath.Join(root, "current.previous"), "1.0.5", "1.0.5", false)
	if code, got, errOut := activateRun(t, root, "--rollback", "--confirm", "--no-hosts"); code != 0 || got["status"] != "applied" {
		t.Fatalf("rollback: %d %v %s", code, got, errOut)
	}
	current, _ := updateReadIdentity(filepath.Join(root, "current"))
	previous, _ := updateReadIdentity(filepath.Join(root, "current.previous"))
	if current.Version != "1.0.5" || previous.Version != "1.0.6" {
		t.Fatalf("after the rollback current is %q and current.previous is %q", current.Version, previous.Version)
	}
}

func TestUpdateActivateRegistersAPreReleaseVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	t.Setenv("LEGION_UPDATE_TEST_LOG", filepath.Join(base, "calls.log"))
	t.Setenv("LEGION_HOME", "")
	updateTree(t, filepath.Join(root, "current"), "1.0.6-rc.1", "1.0.6-rc.1", false)
	if code, got, errOut := activateRun(t, root, "--activate", "--confirm"); code != 0 || got["status"] != "applied" {
		t.Fatalf("a pre-release activates: %d %v %s", code, got, errOut)
	}
	code, got, _ := activateRun(t, root, "--status")
	release, _ := got["release"].(map[string]any)
	if code != 0 || release["releaseVersion"] != "1.0.6-rc.1" {
		t.Fatalf("status of a pre-release: %d %v", code, got)
	}
}
