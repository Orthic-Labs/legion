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
