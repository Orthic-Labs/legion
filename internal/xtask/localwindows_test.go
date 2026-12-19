package xtask

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type localWindowsFixture struct {
	repo, localAppData, payload string
	calls                       []string
	versionOut, statusOut       string
	installFails                bool
	corruptInstall              bool
}

func newLocalWindowsFixture(t *testing.T) *localWindowsFixture {
	t.Helper()
	f := &localWindowsFixture{repo: newAssembleRepo(t), localAppData: t.TempDir(), versionOut: "1.0.1\n",
		statusOut: `{"kind":"legion-setup-status","status":"detected","registrationStatus":"current"}`}
	for _, rel := range []string{"scripts/release/windows/legion.iss", "scripts/release/windows/activate.ps1"} {
		copyRealRepoFile(t, f.repo, rel)
	}
	for _, name := range []string{"legion", "legion-dev", "xtask"} {
		writeAssembleFile(t, filepath.Join(f.repo, "dist", "bin"), name+".exe", "binary "+name)
	}
	f.payload = filepath.Join(f.repo, "dist", "local-windows", "payload")
	return f
}

func (f *localWindowsFixture) run(t *testing.T) CommandRunner {
	installer := InstallerName("1.0.1", "x86_64")
	return func(dir string, env []string, argv ...string) (string, error) {
		f.calls = append(f.calls, filepath.Base(argv[0])+" "+strings.Join(argv[1:], " "))
		switch {
		case argv[0] == "ISCC.exe":
			writeAssembleFile(t, filepath.Dir(argv[2]), installer, "setup program")
		case filepath.Base(argv[0]) == installer:
			if f.installFails {
				return "Setup was prevented from running", errors.New("exit status 5")
			}
			current := filepath.Join(f.localAppData, "Orthic Labs", "Legion", "current")
			if err := assembleCopyTree(f.payload, current, assembleFilter{}); err != nil {
				t.Fatal(err)
			}
			if f.corruptInstall {
				writeAssembleFile(t, current, "bin/legion.exe", "a different binary")
			}
		case filepath.Base(argv[0]) == "legion.exe" && len(argv) == 2 && argv[1] == "--version":
			return f.versionOut, nil
		case filepath.Base(argv[0]) == "legion.exe" && strings.Join(argv[1:], " ") == "--json setup status":
			return f.statusOut, nil
		default:
			t.Fatalf("unexpected command %v", argv)
		}
		return "", nil
	}
}

func (f *localWindowsFixture) getenv(name string) string {
	if name == "LOCALAPPDATA" {
		return f.localAppData
	}
	return ""
}

func TestLocalWindowsDevelopmentBuildOnlyStopsAtTheInstaller(t *testing.T) {
	f := newLocalWindowsFixture(t)
	res, err := LocalWindowsDevelopment(LocalWindowsOptions{RepoRoot: f.repo, BuildOnly: true, SkipBuild: true, InnoCompiler: "ISCC.exe"}, f.getenv, f.run(t))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "built" || res.Version != "1.0.1" || res.InstallerSHA256 == "" || res.RuntimeSHA256 == "" || res.InstalledExecutable != "" {
		t.Fatalf("result = %+v", res)
	}
	if len(f.calls) != 1 || !strings.HasPrefix(f.calls[0], "ISCC.exe /Qp ") {
		t.Fatalf("calls = %q", f.calls)
	}
	if _, statErr := os.Stat(filepath.Join(f.localAppData, "Orthic Labs")); statErr == nil {
		t.Fatal("a build-only run touched the install location")
	}
}

func TestLocalWindowsDevelopmentInstallsAndChecksWhatLanded(t *testing.T) {
	f := newLocalWindowsFixture(t)
	res, err := LocalWindowsDevelopment(LocalWindowsOptions{RepoRoot: f.repo, SkipBuild: true, InnoCompiler: "ISCC.exe"}, f.getenv, f.run(t))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "installed" || res.InstalledVersion != "1.0.1" || res.RegistrationStatus != "current" || !strings.HasSuffix(res.InstalledExecutable, filepath.Join("current", "bin", "legion.exe")) {
		t.Fatalf("result = %+v", res)
	}
	want := []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/SP-"}
	installerCall := f.calls[1]
	for _, w := range want {
		if !strings.Contains(installerCall, w) {
			t.Errorf("installer call %q lacks %s", installerCall, w)
		}
	}
}

func TestLocalWindowsDevelopmentBuildsBeforeAssembling(t *testing.T) {
	f := newLocalWindowsFixture(t)
	var compiled []string
	base := f.run(t)
	run := func(dir string, env []string, argv ...string) (string, error) {
		if argv[0] == "go" {
			compiled = append(compiled, strings.Join(argv, " ")+" env="+strings.Join(env, ","))
			return "", nil // dist/bin already holds the binaries the fake build "produced"
		}
		return base(dir, env, argv...)
	}
	if _, err := LocalWindowsDevelopment(LocalWindowsOptions{RepoRoot: f.repo, BuildOnly: true, InnoCompiler: "ISCC.exe"}, f.getenv, run); err != nil {
		t.Fatal(err)
	}
	if len(compiled) != 1 || !strings.Contains(compiled[0], "./cmd/...") || !strings.HasSuffix(compiled[0], "env=GOOS=windows,GOARCH=amd64") {
		t.Fatalf("build = %q", compiled)
	}
}

func TestLocalWindowsDevelopmentRefusals(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(f *localWindowsFixture)
		opts   LocalWindowsOptions
		want   string
		status string
	}{
		{"no repository", func(f *localWindowsFixture) {}, LocalWindowsOptions{}, "repository root is required", ""},
		{"install without LOCALAPPDATA", func(f *localWindowsFixture) { f.localAppData = "" }, LocalWindowsOptions{SkipBuild: true, InnoCompiler: "ISCC.exe"}, "LOCALAPPDATA is required", ""},
		{"installer fails", func(f *localWindowsFixture) { f.installFails = true }, LocalWindowsOptions{SkipBuild: true, InnoCompiler: "ISCC.exe"}, "Setup was prevented from running", "built"},
		{"installed binary differs", func(f *localWindowsFixture) { f.corruptInstall = true }, LocalWindowsOptions{SkipBuild: true, InnoCompiler: "ISCC.exe"}, "differs from the payload", "built"},
		{"installed version differs", func(f *localWindowsFixture) { f.versionOut = "0.9.0\n" }, LocalWindowsOptions{SkipBuild: true, InnoCompiler: "ISCC.exe"}, `installed version "0.9.0"`, "built"},
		{"status is not setup status JSON", func(f *localWindowsFixture) { f.statusOut = "not json" }, LocalWindowsOptions{SkipBuild: true, InnoCompiler: "ISCC.exe"}, "not legion-setup-status JSON", "built"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newLocalWindowsFixture(t)
			tc.mutate(f)
			opts := tc.opts
			if opts.RepoRoot == "" && tc.name != "no repository" {
				opts.RepoRoot = f.repo
			}
			res, err := LocalWindowsDevelopment(opts, f.getenv, f.run(t))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if res.Status != tc.status {
				t.Fatalf("status = %q, want %q (a failed install must still report how far it got)", res.Status, tc.status)
			}
		})
	}
}

func TestLocalWindowsDevelopmentReportsIncompleteRegistration(t *testing.T) {
	f := newLocalWindowsFixture(t)
	f.statusOut = `{"kind":"legion-setup-status","registrationStatus":"incomplete"}`
	res, err := LocalWindowsDevelopment(LocalWindowsOptions{RepoRoot: f.repo, SkipBuild: true, InnoCompiler: "ISCC.exe"}, f.getenv, f.run(t))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "installed-registration-incomplete" || res.RegistrationStatus != "incomplete" {
		t.Fatalf("result = %+v", res)
	}
}
