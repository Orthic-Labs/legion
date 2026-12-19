package xtask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeBuild records the go build argv and writes the files the build would
// produce, so BuildBinaries runs without compiling anything.
func fakeBuild(t *testing.T, produce []string, argvOut *[]string) CommandRunner {
	t.Helper()
	return func(dir string, env []string, argv ...string) (string, error) {
		*argvOut = argv
		out := ""
		for i, a := range argv {
			if a == "-o" && i+1 < len(argv) {
				out = strings.TrimSuffix(argv[i+1], string(os.PathSeparator))
			}
		}
		for _, name := range produce {
			if err := os.WriteFile(filepath.Join(out, name), []byte("bin"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		return "", nil
	}
}

func repoWithPrograms(t *testing.T, programs ...string) string {
	t.Helper()
	repo := t.TempDir()
	for _, p := range programs {
		dir := filepath.Join(repo, "cmd", p)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return repo
}

func TestBuildBinariesReleaseBuildsOnlyTheShippingProgram(t *testing.T) {
	repo := repoWithPrograms(t, "legion", "legion-dev", "xtask")
	out := filepath.Join(t.TempDir(), "bin")
	var argv []string
	built, err := BuildBinaries(BuildOptions{RepoRoot: repo, OutDir: out, GOOS: "windows", GOARCH: "amd64", Static: true, Release: true},
		fakeBuild(t, []string{"legion.exe"}, &argv))
	if err != nil {
		t.Fatal(err)
	}
	if got := argv[len(argv)-1]; got != "./cmd/legion" {
		t.Fatalf("release build target = %q, want ./cmd/legion", got)
	}
	if len(built) != 1 || built[0] != "legion.exe" {
		t.Fatalf("release built = %v, want [legion.exe]", built)
	}
}

func TestBuildBinariesReleaseRefusesAMissingShippingProgram(t *testing.T) {
	repo := repoWithPrograms(t, "legion-dev")
	var argv []string
	_, err := BuildBinaries(BuildOptions{RepoRoot: repo, OutDir: t.TempDir(), Release: true}, fakeBuild(t, nil, &argv))
	if err == nil || !strings.Contains(err.Error(), "cmd/legion is missing") {
		t.Fatalf("error = %v, want cmd/legion missing", err)
	}
	if argv != nil {
		t.Fatalf("go build ran although cmd/legion is missing: %v", argv)
	}
}

func TestBuildBinariesWithoutReleaseKeepsTheFullSet(t *testing.T) {
	repo := repoWithPrograms(t, "legion", "legion-dev", "xtask")
	var argv []string
	built, err := BuildBinaries(BuildOptions{RepoRoot: repo, OutDir: t.TempDir(), GOOS: "linux"},
		fakeBuild(t, []string{"legion", "legion-dev", "xtask"}, &argv))
	if err != nil {
		t.Fatal(err)
	}
	if got := argv[len(argv)-1]; got != "./cmd/..." {
		t.Fatalf("full build target = %q, want ./cmd/...", got)
	}
	if len(built) != 3 {
		t.Fatalf("full built = %v, want three programs", built)
	}
}
