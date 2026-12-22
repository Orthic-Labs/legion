package lgtask

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Orthic-Labs/legion/internal/testkit"
)

// The two hosts share nothing, so each qualifies in its own folder at the same time.
func TestQualifyDrivesTheInstalledLauncherAndTools(t *testing.T) {
	for host, want := range map[string]map[string]int{"claude": {"claude pass": 26}, "codex": {"codex pass": 24, "codex not-run": 1}} {
		t.Run(host, func(t *testing.T) {
			t.Parallel()
			qualifyInstalled(t, host, want)
		})
	}
}

func qualifyInstalled(t *testing.T, host string, want map[string]int) {
	exe, launcherName := "", "legion-hook"
	if runtime.GOOS == "windows" {
		exe, launcherName = ".exe", "legion-hook.cmd"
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
	testkit.CopyProgram(t, filepath.Join(current, "bin", "legion"+exe))
	launcher, err := os.ReadFile(filepath.Join("..", "..", "core", "hooks", launcherName))
	if err != nil {
		t.Fatal(err)
	}
	const identity = `{"schemaVersion":1,"kind":"legion-plugin-release","releaseVersion":"9.9.9","sourceRevision":"0123456789abcdef"}`
	write(filepath.Join(current, "plugin", "core", "hooks", launcherName), string(launcher), 0o755)
	write(filepath.Join(current, "plugin", "legion-release.json"), identity, 0o644)
	write(filepath.Join(current, "share", "legion", "release.json"), identity, 0o644)
	write(filepath.Join(home, ".keep"), "", 0o644)

	cmd := exec.Command(filepath.Join(current, "bin", "legion"+exe), "doctor", "qualify", "--host", host, "--json")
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
	if !maps.Equal(results, want) {
		t.Fatalf("case counts: %v, want %v", results, want)
	}
	if len(report.Identities) != 1 || report.Identities[0]["match"] != "match" || report.Identities[0]["runtime_version"] != "9.9.9" {
		t.Fatalf("identities: %v", report.Identities)
	}
	if left, _ := filepath.Glob(filepath.Join(base, "legion-qualify-*")); len(left) != 0 {
		t.Fatalf("a passing run leaves no fixture behind: %v", left)
	}
}
