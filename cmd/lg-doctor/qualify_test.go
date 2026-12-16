package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestQualifyDrivesTheInstalledLauncherAndTools(t *testing.T) {
	exe, launcherName := "", "lg-hook"
	if runtime.GOOS == "windows" {
		exe, launcherName = ".exe", "lg-hook.cmd"
	}
	for _, tool := range []string{"git", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed: %v", tool, err)
		}
	}
	base := t.TempDir()
	if real, err := filepath.EvalSymlinks(base); err == nil {
		base = real
	}
	current := filepath.Join(base, "Orthic Labs", "Legion", "current")
	home := filepath.Join(base, "home")
	write := func(path, body string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"lg-doctor", "lg-hook", "lg-task", "lg-guard", "lg-verify"} {
		if out, err := exec.Command("go", "build", "-o", filepath.Join(current, "bin", name+exe), "../"+name).CombinedOutput(); err != nil {
			t.Fatalf("go build %s: %v\n%s", name, err, out)
		}
	}
	launcher, err := os.ReadFile(filepath.Join("..", "..", "core", "hooks", launcherName))
	if err != nil {
		t.Fatal(err)
	}
	const identity = `{"schemaVersion":1,"kind":"legion-plugin-release","releaseVersion":"9.9.9","sourceRevision":"0123456789abcdef"}`
	write(filepath.Join(current, "plugin", "core", "hooks", launcherName), string(launcher), 0o755)
	write(filepath.Join(current, "plugin", "legion-release.json"), identity, 0o644)
	write(filepath.Join(current, "share", "legion", "release.json"), identity, 0o644)
	write(filepath.Join(home, ".keep"), "", 0o644)

	cmd := exec.Command(filepath.Join(current, "bin", "lg-doctor"+exe), "qualify", "--json")
	cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "XDG_DATA_HOME="+filepath.Join(home, "data"), "LOCALAPPDATA="+filepath.Join(home, "local"),
		"LEGION_HOME=", "LEGION_PLUGIN_ROOT=", "CLAUDE_PLUGIN_ROOT=", "LEGION_HOOK_OFF=", "TMPDIR="+base, "TEMP="+base, "TMP="+base)
	out, runErr := cmd.Output()
	var report struct {
		Failed     int              `json:"failed"`
		Identities []map[string]any `json:"identities"`
		Cases      []struct {
			Host, Case, Result, Detail string
		} `json:"cases"`
	}
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("not a report: %v (%v)\n%s", err, runErr, out)
	}
	results := map[string]int{}
	for _, c := range report.Cases {
		results[c.Host+" "+c.Result]++
		if runtime.GOOS != "linux" {
			t.Logf("%s %-7s %s: %s", c.Host, c.Result, c.Case, c.Detail)
		}
		if c.Result == "fail" {
			t.Errorf("%s %s: %s", c.Host, c.Case, c.Detail)
		}
	}
	if runErr != nil || report.Failed != 0 {
		t.Fatalf("qualification failed: %v, %d failed", runErr, report.Failed)
	}
	if results["claude pass"] != 26 || results["codex pass"] != 24 || results["codex not-run"] != 1 {
		t.Fatalf("case counts: %v", results)
	}
	if len(report.Identities) != 2 || report.Identities[0]["match"] != "match" || report.Identities[0]["runtime_version"] != "9.9.9" {
		t.Fatalf("identities: %v", report.Identities)
	}
	if left, _ := filepath.Glob(filepath.Join(base, "legion-qualify-*")); len(left) != 0 {
		t.Fatalf("a passing run leaves no fixture behind: %v", left)
	}
}
