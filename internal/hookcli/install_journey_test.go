package hookcli

import (
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/hooks"
)

type installed struct {
	t       *testing.T
	base    string
	home    string
	project string
	hookBin string
	fakeBin string
	marker  string
}

func newInstalled(t *testing.T) *installed {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX launcher; the Windows launcher runs on the Dell")
	}
	for _, tool := range []string{"git", "sh", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed: %v", tool, err)
		}
	}
	in := &installed{t: t, base: t.TempDir()}
	in.home = filepath.Join(in.base, "home")
	in.project = filepath.Join(in.base, "project")
	in.fakeBin = filepath.Join(in.base, "fakebin")
	in.marker = filepath.Join(in.base, "python-ran")
	in.hookBin = filepath.Join(in.base, "built", "legion")
	for _, dir := range []string{in.home, in.project, in.fakeBin} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("go", "build", "-o", in.hookBin, "../../cmd/legion").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, name := range []string{"py", "python", "python3"} {
		in.file(filepath.Join(in.fakeBin, name), "#!/bin/sh\nif [ \"$1\" = -c ] || [ \"$2\" = -c ]; then exit 0; fi\nprintf ran > \""+in.marker+"\"\n", 0o755)
	}
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "start"}} {
		if out, err := exec.Command("git", append([]string{"-C", in.project}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return in
}

func (in *installed) file(path, body string, mode os.FileMode) {
	in.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		in.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		in.t.Fatal(err)
	}
}

func (in *installed) identity(version, revision string) string {
	raw, _ := json.Marshal(map[string]any{"schemaVersion": 1, "releaseVersion": version, "sourceRevision": revision})
	return string(raw)
}

func (in *installed) install(root, version, revision string, withHook bool) string {
	in.t.Helper()
	current := filepath.Join(root, "current")
	in.file(filepath.Join(current, "share", "legion", "release.json"), in.identity(version, revision), 0o644)
	if withHook {
		raw, err := os.ReadFile(in.hookBin)
		if err != nil {
			in.t.Fatal(err)
		}
		in.file(filepath.Join(current, "bin", "legion"), string(raw), 0o755)
	}
	return current
}

func (in *installed) plugin(dir, version, revision string) string {
	in.t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "core", "hooks", "legion-hook"))
	if err != nil {
		in.t.Fatal(err)
	}
	in.file(filepath.Join(dir, "core", "hooks", "legion-hook"), string(raw), 0o755)
	in.file(filepath.Join(dir, "core", "hooks", "run.py"), "raise SystemExit(0)\n", 0o644)
	if version != "" {
		in.file(filepath.Join(dir, hooks.PluginIdentityFile), in.identity(version, revision), 0o644)
	}
	return filepath.Join(dir, "core", "hooks", "legion-hook")
}

func (in *installed) start(launcher string, extra ...string) (string, string) {
	in.t.Helper()
	_ = os.Remove(in.marker)
	payload, _ := json.Marshal(map[string]any{"session_id": "install", "cwd": in.project, "hook_event_name": "SessionStart", "source": "startup"})
	cmd := exec.Command("sh", launcher, "claude", "session_start")
	cmd.Dir = in.project
	cmd.Stdin = strings.NewReader(string(payload))
	// No background update check: it is detached, outlives the hook and writes
	// into the test's directories while they are removed.
	cmd.Env = append([]string{"HOME=" + in.home, "PATH=" + in.fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"), "LEGION_UPDATE_CHECK=off"}, extra...)
	var out, diag strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &diag
	if err := cmd.Run(); err != nil {
		in.t.Fatalf("%s: %v\n%s", launcher, err, diag.String())
	}
	return out.String(), diag.String()
}

func (in *installed) pythonRan() bool {
	_, err := os.Stat(in.marker)
	return err == nil
}

func (in *installed) lastIdentity() hooks.HookIdentity {
	in.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(in.project, ".git", "legion", "state.db")+stateWaits)
	if err != nil {
		in.t.Fatal(err)
	}
	defer db.Close()
	var raw string
	if err := db.QueryRow("SELECT data_json FROM events WHERE kind = 'hook_identity' ORDER BY id DESC LIMIT 1").Scan(&raw); err != nil {
		in.t.Fatalf("no hook_identity row: %v", err)
	}
	var id hooks.HookIdentity
	if err := json.Unmarshal([]byte(raw), &id); err != nil {
		in.t.Fatal(err)
	}
	return id
}

func TestInstalledPluginRunsTheInstalledGoHook(t *testing.T) {
	in := newInstalled(t)
	revA, revB := strings.Repeat("a", 40), strings.Repeat("b", 40)
	xdg := filepath.Join(in.base, "data")
	fixedRoot := filepath.Join(xdg, "Orthic Labs", "Legion")
	fixed := in.install(fixedRoot, "1.0.11", revA, true)
	inPlace := in.plugin(filepath.Join(fixed, "plugin"), "1.0.11", revA)
	cached := in.plugin(filepath.Join(in.home, ".claude", "plugins", "cache", "legion", "1.0.11"), "1.0.11", revA)
	sameExe := func(got, wantCurrent string) bool {
		want, err := filepath.EvalSymlinks(filepath.Join(wantCurrent, "bin", "legion"))
		return err == nil && got == filepath.ToSlash(want)
	}

	out, _ := in.start(inPlace)
	id := in.lastIdentity()
	if !strings.Contains(out, "[legion]") || in.pythonRan() || !sameExe(id.Exe, fixed) || id.Match != "match" || strings.Contains(out, "version mismatch") {
		t.Fatalf("plugin loaded in place: python=%v identity=%+v out=%s", in.pythonRan(), id, out)
	}
	if id.RuntimeVersion != "1.0.11" || id.RuntimeRevision != revA || id.PluginRevision != revA {
		t.Fatalf("identity = %+v", id)
	}

	out, _ = in.start(cached, "XDG_DATA_HOME="+xdg)
	id = in.lastIdentity()
	if !strings.Contains(out, "[legion]") || in.pythonRan() || !sameExe(id.Exe, fixed) || id.Match != "match" {
		t.Fatalf("plugin copied into a harness cache: python=%v identity=%+v out=%s", in.pythonRan(), id, out)
	}
	wantRoot, _ := filepath.EvalSymlinks(filepath.Dir(filepath.Dir(filepath.Dir(cached))))
	gotRoot, _ := filepath.EvalSymlinks(filepath.FromSlash(id.PluginRoot))
	if gotRoot != wantRoot {
		t.Fatalf("plugin root = %s, want %s", gotRoot, wantRoot)
	}

	otherRoot := filepath.Join(in.base, "other")
	other := in.install(otherRoot, "1.0.11", revB, true)
	out, _ = in.start(cached, "XDG_DATA_HOME="+xdg, "LEGION_HOME="+otherRoot)
	id = in.lastIdentity()
	if !sameExe(id.Exe, other) || id.Match != "mismatch" || strings.Count(out, "version mismatch") != 1 ||
		!strings.Contains(out, "legion 1.0.11 (aaaaaaaaaaaa)") || !strings.Contains(out, "legion 1.0.11 (bbbbbbbbbbbb)") {
		t.Fatalf("LEGION_HOME must win and the mismatch must be reported once: identity=%+v out=%s", id, out)
	}

	out, diag := in.start(cached, "LEGION_HOME="+filepath.Join(in.base, "nowhere"))
	if !strings.Contains(out, "No Legion hook can run on this machine (no-install-at-LEGION_HOME)") || in.pythonRan() || !strings.Contains(diag, "Legion checks nothing") {
		t.Fatalf("LEGION_HOME with no install: python=%v out=%s", in.pythonRan(), out)
	}

	checkout := in.plugin(filepath.Join(in.base, "checkout"), "", "")
	out, _ = in.start(checkout, "XDG_DATA_HOME="+xdg)
	id = in.lastIdentity()
	if in.pythonRan() || id.Match != "plugin-unidentified" || !strings.Contains(out, "carries no release identity") {
		t.Fatalf("a checkout beside an install runs the installed hook and says so: python=%v identity=%+v out=%s", in.pythonRan(), id, out)
	}
}

func TestAnInstallNeverFallsBackToPython(t *testing.T) {
	in := newInstalled(t)
	rev := strings.Repeat("c", 40)
	xdg := filepath.Join(in.base, "data")
	fixedRoot := filepath.Join(xdg, "Orthic Labs", "Legion")
	cached := in.plugin(filepath.Join(in.home, ".codex", "plugins", "legion"), "1.0.11", rev)

	out, diag := in.start(cached, "XDG_DATA_HOME="+xdg)
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, "Legion itself is not installed on this machine") || !strings.Contains(out, "curl -fsSL https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh | sh") || diag != "" || in.pythonRan() {
		t.Fatalf("an assembled plugin with no runtime prints the one install line: python=%v out=%q diag=%q", in.pythonRan(), out, diag)
	}
	out, _ = in.start(cached, "XDG_DATA_HOME="+xdg, "OS=Windows_NT")
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, "install.ps1") || strings.Contains(out, "install.sh") {
		t.Fatalf("on Windows the line names the PowerShell installer: %q", out)
	}
	other := exec.Command("sh", cached, "claude", "pre_tool")
	other.Dir = in.project
	other.Stdin = strings.NewReader(`{"session_id":"install","hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"true"}}`)
	other.Env = []string{"HOME=" + in.home, "PATH=" + os.Getenv("PATH"), "XDG_DATA_HOME=" + xdg}
	if said, err := other.CombinedOutput(); err != nil || len(said) != 0 {
		t.Fatalf("with no runtime every other event does nothing: %v %q", err, said)
	}
	if _, err := os.Stat(filepath.Join(in.home, ".legion")); err == nil {
		t.Fatal("with no runtime the launcher wrote into the home directory")
	}

	current := in.install(fixedRoot, "1.0.11", rev, false)
	out, _ = in.start(cached, "XDG_DATA_HOME="+xdg)
	if !strings.Contains(out, "(no-native-hook)") || in.pythonRan() {
		t.Fatalf("an install record with no hook program: python=%v out=%s", in.pythonRan(), out)
	}

	in.file(filepath.Join(current, "bin", "legion"), "not a program\n", 0o644)
	out, _ = in.start(cached, "XDG_DATA_HOME="+xdg)
	if !strings.Contains(out, "(native-hook-will-not-start)") || in.pythonRan() {
		t.Fatalf("a hook program that will not start: python=%v out=%s", in.pythonRan(), out)
	}
	log, err := os.ReadFile(filepath.Join(in.home, ".legion", "hook-errors.log"))
	if err != nil || strings.Contains(string(log), "no-runtime") || !strings.Contains(string(log), "no-native-hook claude session_start") || !strings.Contains(string(log), "native-hook-will-not-start claude session_start") {
		t.Fatalf("hook-errors.log = %q (%v)", log, err)
	}

	checkout := in.plugin(filepath.Join(in.base, "checkout"), "", "")
	out, _ = in.start(checkout, "XDG_DATA_HOME="+filepath.Join(in.base, "empty"))
	if in.pythonRan() || !strings.Contains(out, "(no-install)") {
		t.Fatalf("a development checkout with no install record runs no Python and says no hook can run: python=%v out=%s", in.pythonRan(), out)
	}
	for _, host := range []string{"agy", "muse", "coderight"} {
		cmd := exec.Command("sh", cached, host, "pre_tool")
		cmd.Dir = in.project
		cmd.Stdin = strings.NewReader(`{}`)
		cmd.Env = []string{"HOME=" + in.home, "PATH=" + in.fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"), "XDG_DATA_HOME=" + xdg}
		_ = os.Remove(in.marker)
		if said, err := cmd.CombinedOutput(); err != nil || in.pythonRan() || strings.Contains(string(said), "run.py") {
			t.Fatalf("%s goes to the native hook like claude and codex, never to Python: %v %q", host, err, said)
		}
		if log, err := os.ReadFile(filepath.Join(in.home, ".legion", "hook-errors.log")); err != nil || !strings.Contains(string(log), "native-hook-will-not-start "+host+" pre_tool") {
			t.Fatalf("%s did not reach the native hook program: hook-errors.log = %q (%v)", host, log, err)
		}
	}
}

func TestTheWindowsLauncherKeepsCRLFLineEndings(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "core", "hooks", "legion-hook.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if lines := strings.Count(text, "\n"); lines == 0 || lines != strings.Count(text, "\r\n") {
		t.Fatalf("core/hooks/legion-hook.cmd has %d line ends and %d of them are CRLF; cmd.exe loses its labels in a file with bare line feeds", lines, strings.Count(text, "\r\n"))
	}
	for _, label := range []string{":in_place", ":run_native", ":missing"} {
		if !strings.Contains(text, "\r\n"+label+"\r\n") {
			t.Fatalf("core/hooks/legion-hook.cmd has no label %s on a line of its own", label)
		}
	}
	if strings.Contains(text, "run.py") || strings.Contains(text, "python") {
		t.Fatal("core/hooks/legion-hook.cmd still falls back to Python")
	}
	if strings.Count(text, "releases/latest/download/install.ps1") != 1 || strings.Contains(text, "LG_WHY=no-runtime") {
		t.Fatal("core/hooks/legion-hook.cmd does not carry the one install line for a plugin with no Legion installed")
	}
}

func TestTheLauncherPicksTheHookProgramByTheReleaseIdentity(t *testing.T) {
	in := newInstalled(t)
	xdg := filepath.Join(in.base, "data")
	root := filepath.Join(xdg, "Orthic Labs", "Legion")
	launcher := in.plugin(filepath.Join(in.base, "cache", "legion", "plugin-copy"), "", "")
	for _, c := range []struct {
		name, version string
		earlier, one  bool // bin holds lg-hook; bin holds a legion with a hook subcommand
		want          string
	}{
		{"1.0.9 with its lg-hook", "1.0.9", true, true, "earlier-hook"},
		{"1.0.9 whose lg-hook is gone fails open", "1.0.9", false, true, "(no-native-hook)"},
		{"1.0.10 with an lg-hook left in bin", "1.0.10", true, true, "one-program-hook"},
		{"1.0.10-rc.1 with an lg-hook left in bin", "1.0.10-rc.1", true, true, "one-program-hook"},
		{"0.0.0 of one program", "0.0.0", false, true, "one-program-hook"},
		{"0.0.0 with an lg-hook", "0.0.0", true, true, "earlier-hook"},
		{"no identity value, one program", "", false, true, "one-program-hook"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := os.RemoveAll(root); err != nil {
				t.Fatal(err)
			}
			release := filepath.Join(root, "current", "share", "legion", "release.json")
			if c.version == "" {
				in.file(release, "{}", 0o644)
			} else {
				in.file(release, in.identity(c.version, strings.Repeat("a", 40)), 0o644)
			}
			if c.one {
				in.file(filepath.Join(root, "current", "bin", "legion"), "#!/bin/sh\necho one-program-hook\n", 0o755)
			}
			if c.earlier {
				in.file(filepath.Join(root, "current", "bin", "lg-hook"), "#!/bin/sh\necho earlier-hook\n", 0o755)
			}
			out, _ := in.start(launcher, "XDG_DATA_HOME="+xdg)
			if !strings.Contains(out, c.want) || in.pythonRan() {
				t.Fatalf("want %q, python=%v, got: %s", c.want, in.pythonRan(), out)
			}
		})
	}
}
