package xtask

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type recordedCommand struct {
	dir  string
	env  []string
	argv []string
}

func TestBuildBinariesRunsOneGoBuildForEveryCommand(t *testing.T) {
	repo := newAssembleRepo(t)
	out := filepath.Join(t.TempDir(), "bin")
	var got []recordedCommand
	run := func(dir string, env []string, argv ...string) (string, error) {
		got = append(got, recordedCommand{dir, env, argv})
		for _, name := range []string{"legion", "legion-dev", "xtask"} {
			writeAssembleFile(t, out, name+hostSuffix(), "x")
		}
		return "", nil
	}
	built, err := BuildBinaries(BuildOptions{RepoRoot: repo, OutDir: out}, run)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].dir != repo || len(got[0].env) != 0 {
		t.Fatalf("commands = %+v", got)
	}
	want := []string{"go", "build", "-trimpath", "-ldflags=-s -w", "-o", out + string(os.PathSeparator), "./cmd/..."}
	if strings.Join(got[0].argv, "|") != strings.Join(want, "|") {
		t.Fatalf("argv = %q, want %q", got[0].argv, want)
	}
	if strings.Join(built, ",") != "legion"+hostSuffix()+",legion-dev"+hostSuffix()+",xtask"+hostSuffix() {
		t.Fatalf("built = %v", built)
	}
}

func TestBuildBinariesCrossTargetSetsEnvironment(t *testing.T) {
	repo := newAssembleRepo(t)
	out := filepath.Join(t.TempDir(), "bin")
	var env []string
	run := func(dir string, e []string, argv ...string) (string, error) {
		env = e
		for _, name := range []string{"legion", "legion-dev", "xtask"} {
			writeAssembleFile(t, out, name, "x")
		}
		return "", nil
	}
	if _, err := BuildBinaries(BuildOptions{RepoRoot: repo, OutDir: out, GOOS: "linux", GOARCH: "arm64"}, run); err != nil {
		t.Fatal(err)
	}
	if strings.Join(env, ",") != "GOOS=linux,GOARCH=arm64" {
		t.Fatalf("env = %v", env)
	}
}

func TestBuildBinariesFailures(t *testing.T) {
	repo := newAssembleRepo(t)
	out := filepath.Join(t.TempDir(), "bin")
	failing := func(dir string, env []string, argv ...string) (string, error) {
		return "boom: undefined", errors.New("exit status 2")
	}
	if _, err := BuildBinaries(BuildOptions{RepoRoot: repo, OutDir: out}, failing); err == nil || !strings.Contains(err.Error(), "boom: undefined") {
		t.Fatalf("compiler output lost: %v", err)
	}
	incomplete := func(dir string, env []string, argv ...string) (string, error) {
		writeAssembleFile(t, out, "legion"+hostSuffix(), "x")
		return "", nil
	}
	if _, err := BuildBinaries(BuildOptions{RepoRoot: repo, OutDir: out}, incomplete); err == nil || !strings.Contains(err.Error(), "was not produced") {
		t.Fatalf("a missing binary passed: %v", err)
	}
	if _, err := BuildBinaries(BuildOptions{}, failing); err == nil {
		t.Fatal("empty repository root accepted")
	}
}

func TestFindInnoCompiler(t *testing.T) {
	envOf := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	existsIn := func(paths ...string) func(string) bool {
		return func(p string) bool {
			for _, x := range paths {
				if p == x {
					return true
				}
			}
			return false
		}
	}
	noPath := func(string) (string, error) { return "", errors.New("not found") }
	local := filepath.Join("C:", "Users", "u", "AppData", "Local")
	tests := []struct {
		name   string
		env    map[string]string
		exists []string
		path   func(string) (string, error)
		want   string
		fail   bool
	}{
		{"explicit override wins", map[string]string{"INNO_SETUP_PATH": "X/ISCC.exe", "LOCALAPPDATA": local}, []string{"X/ISCC.exe", filepath.Join(local, "Programs", "Inno", "ISCC.exe")}, noPath, "X/ISCC.exe", false},
		{"per-user install", map[string]string{"LOCALAPPDATA": local}, []string{filepath.Join(local, "Programs", "Inno", "ISCC.exe")}, noPath, filepath.Join(local, "Programs", "Inno", "ISCC.exe"), false},
		{"program files", map[string]string{"ProgramFiles": "P"}, []string{filepath.Join("P", "Inno Setup 6", "ISCC.exe")}, noPath, filepath.Join("P", "Inno Setup 6", "ISCC.exe"), false},
		{"path lookup", map[string]string{}, nil, func(string) (string, error) { return "found/iscc.exe", nil }, "found/iscc.exe", false},
		{"nothing", map[string]string{"INNO_SETUP_PATH": "gone"}, nil, noPath, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := FindInnoCompiler(envOf(tc.env), existsIn(tc.exists...), tc.path)
			if (err != nil) != tc.fail || got != tc.want {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestRenderInnoTemplate(t *testing.T) {
	abs := func(parts ...string) string { return filepath.Join(append([]string{t.TempDir()}, parts...)...) }
	const template = "v=@@VERSION@@ a=@@ACTIVATION_SCRIPT@@ s=@@SOURCE_ROOT@@ o=@@OUTPUT_ROOT@@ n=@@SETUP_NAME@@ d=@@DEVELOPMENT_INSTALL@@"
	src, out, act := abs("src"), abs("out"), abs("activate.ps1")
	got, err := RenderInnoTemplate(template, act, src, out, "1.0.1", "x86_64", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"v=1.0.1", "a=" + act, "s=" + src, "o=" + out, "n=Legion-1.0.1-windows-x86_64-setup ", "d=1"} {
		if !strings.Contains(got+" ", want) {
			t.Errorf("rendered text lacks %q: %s", want, got)
		}
	}
	if release, _ := RenderInnoTemplate(template, act, src, out, "1.0.1", "x86_64", false); !strings.HasSuffix(release, "d=0") {
		t.Errorf("a release installer must not be a development install: %s", release)
	}
	for name, call := range map[string]func() error{
		"relative source": func() error {
			_, e := RenderInnoTemplate(template, act, "rel", out, "1.0.1", "x86_64", false)
			return e
		},
		"quote in output": func() error {
			_, e := RenderInnoTemplate(template, act, src, out+`"x`, "1.0.1", "x86_64", false)
			return e
		},
		"newline in source": func() error {
			_, e := RenderInnoTemplate(template, act, src+"\nx", out, "1.0.1", "x86_64", false)
			return e
		},
		"bad version":      func() error { _, e := RenderInnoTemplate(template, act, src, out, "1.0", "x86_64", false); return e },
		"bad architecture": func() error { _, e := RenderInnoTemplate(template, act, src, out, "1.0.1", "x/86", false); return e },
		"unknown placeholder": func() error {
			_, e := RenderInnoTemplate(template+" @@UNKNOWN@@", act, src, out, "1.0.1", "x86_64", false)
			return e
		},
	} {
		if call() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func newInstallerPayload(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, rel := range []string{"bin/legion.exe", "plugin/.claude-plugin/plugin.json", "share/legion/x", ".claude-plugin/marketplace.json", ".agents/plugins/marketplace.json"} {
		writeAssembleFile(t, root, rel, "x")
	}
	writeAssembleFile(t, root, "share/legion/release.json", `{"releaseVersion":"1.0.1","runtime":{"platform":"windows","architecture":"x86_64"}}`)
	return root
}

func TestPackageWindowsInstallerRendersAndRunsCompiler(t *testing.T) {
	repo := t.TempDir()
	for _, rel := range []string{"scripts/release/windows/legion.iss", "scripts/release/windows/activate.ps1"} {
		copyRealRepoFile(t, repo, rel)
	}
	payload := newInstallerPayload(t)
	output := filepath.Join(t.TempDir(), "installer")
	var got []recordedCommand
	run := func(dir string, env []string, argv ...string) (string, error) {
		got = append(got, recordedCommand{dir, env, argv})
		writeAssembleFile(t, output, InstallerName("1.0.1", "x86_64"), "setup program")
		return "", nil
	}
	res, err := PackageWindowsInstaller(repo, InstallerOptions{InputRoot: payload, OutputRoot: output, Development: true, InnoCompiler: "ISCC.exe"}, func(string) string { return "" }, run)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "unsigned" || res.Version != "1.0.1" || !res.Development || res.SizeBytes != int64(len("setup program")) || len(res.SHA256) != 64 {
		t.Fatalf("result = %+v", res)
	}
	if len(got) != 1 || got[0].argv[0] != "ISCC.exe" || got[0].argv[1] != "/Qp" || !strings.HasSuffix(got[0].argv[2], "legion-1.0.1.iss") {
		t.Fatalf("compiler command = %+v", got)
	}
	script, err := os.ReadFile(got[0].argv[2])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`#define ProductVersion "1.0.1"`, "#define DevelopmentInstall 1", `#define SetupName "Legion-1.0.1-windows-x86_64-setup"`, payload} {
		if !strings.Contains(string(script), want) {
			t.Errorf("rendered script lacks %q", want)
		}
	}
	if strings.Contains(string(script), "@@") {
		t.Error("rendered script keeps a placeholder")
	}
}

func TestPackageWindowsInstallerRefusals(t *testing.T) {
	repo := t.TempDir()
	for _, rel := range []string{"scripts/release/windows/legion.iss", "scripts/release/windows/activate.ps1"} {
		copyRealRepoFile(t, repo, rel)
	}
	noRun := func(dir string, env []string, argv ...string) (string, error) {
		t.Fatal("the compiler must not run")
		return "", nil
	}
	noEnv := func(string) string { return "" }
	tests := []struct {
		name   string
		mutate func(t *testing.T, payload, output string) InstallerOptions
		want   string
	}{
		{"missing input", func(t *testing.T, payload, output string) InstallerOptions {
			return InstallerOptions{OutputRoot: output}
		}, "required"},
		{"output inside payload", func(t *testing.T, payload, output string) InstallerOptions {
			return InstallerOptions{InputRoot: payload, OutputRoot: filepath.Join(payload, "out"), InnoCompiler: "x"}
		}, "inside the payload"},
		{"payload lacks a directory", func(t *testing.T, payload, output string) InstallerOptions {
			os.RemoveAll(filepath.Join(payload, "plugin"))
			return InstallerOptions{InputRoot: payload, OutputRoot: output, InnoCompiler: "x"}
		}, "plugin"},
		{"payload lacks the executable", func(t *testing.T, payload, output string) InstallerOptions {
			os.Remove(filepath.Join(payload, "bin", "legion.exe"))
			return InstallerOptions{InputRoot: payload, OutputRoot: output, InnoCompiler: "x"}
		}, "bin/legion.exe"},
		{"not a windows release", func(t *testing.T, payload, output string) InstallerOptions {
			writeAssembleFile(t, payload, "share/legion/release.json", `{"releaseVersion":"1.0.1","runtime":{"platform":"macos","architecture":"aarch64"}}`)
			return InstallerOptions{InputRoot: payload, OutputRoot: output, InnoCompiler: "x"}
		}, "not a Windows release"},
		{"no compiler found", func(t *testing.T, payload, output string) InstallerOptions {
			return InstallerOptions{InputRoot: payload, OutputRoot: output}
		}, "ISCC.exe"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			payload := newInstallerPayload(t)
			output := filepath.Join(t.TempDir(), "installer")
			_, err := PackageWindowsInstaller(repo, tc.mutate(t, payload, output), noEnv, noRun)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	t.Run("compiler failure carries its output", func(t *testing.T) {
		payload := newInstallerPayload(t)
		failing := func(dir string, env []string, argv ...string) (string, error) {
			return "Error on line 9", errors.New("exit 2")
		}
		_, err := PackageWindowsInstaller(repo, InstallerOptions{InputRoot: payload, OutputRoot: filepath.Join(t.TempDir(), "o"), InnoCompiler: "x"}, noEnv, failing)
		if err == nil || !strings.Contains(err.Error(), "Error on line 9") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("compiler that writes nothing fails", func(t *testing.T) {
		payload := newInstallerPayload(t)
		silent := func(dir string, env []string, argv ...string) (string, error) { return "", nil }
		_, err := PackageWindowsInstaller(repo, InstallerOptions{InputRoot: payload, OutputRoot: filepath.Join(t.TempDir(), "o"), InnoCompiler: "x"}, noEnv, silent)
		if err == nil || !strings.Contains(err.Error(), "did not produce") {
			t.Fatalf("err = %v", err)
		}
	})
}
