package xtask

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// shippingProgram is the one executable a release ships.
const shippingProgram = "legion"

// CommandRunner runs one external command. Production uses RunCommand; tests
// inject a recorder so nothing is built or launched.
type CommandRunner func(dir string, env []string, argv ...string) (string, error)

// RunCommand runs argv in dir with env appended to the process environment and
// returns its combined output.
func RunCommand(dir string, env []string, argv ...string) (string, error) {
	if len(argv) == 0 {
		return "", fmt.Errorf("empty command")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}

// BuildOptions configures BuildBinaries.
type BuildOptions struct {
	RepoRoot string
	OutDir   string // default <repo>/dist/bin
	// GOOS and GOARCH select a cross build; empty builds for the host.
	GOOS   string
	GOARCH string
	Static bool
	// Release builds only cmd/legion, the one program a release ships, so
	// signing and packaging never see xtask or legion-dev.
	Release bool
}

// BuildBinaries compiles every program under cmd/ into OutDir with one `go
// build ./cmd/...`, so the result is the set the assembler expects. With
// Release set it builds only ./cmd/legion. It returns the binary names found
// afterwards. Callers run it only where a build is permitted (the gate); this
// function does not decide that.
func BuildBinaries(opts BuildOptions, run CommandRunner) ([]string, error) {
	repo, err := filepath.Abs(opts.RepoRoot)
	if err != nil || opts.RepoRoot == "" {
		return nil, fmt.Errorf("build-binaries: a repository root is required")
	}
	out := opts.OutDir
	if out == "" {
		out = filepath.Join(repo, "dist", "bin")
	}
	if out, err = filepath.Abs(out); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, err
	}
	suffix := ""
	targetOS := opts.GOOS
	if targetOS == "" {
		targetOS = runtime.GOOS
	}
	if targetOS == "windows" {
		suffix = ".exe"
	}
	var env []string
	if opts.GOOS != "" {
		env = append(env, "GOOS="+opts.GOOS)
	}
	if opts.GOARCH != "" {
		env = append(env, "GOARCH="+opts.GOARCH)
	}
	if opts.Static {
		env = append(env, "CGO_ENABLED=0")
	}
	// A trailing separator makes `go build -o` write one file per main package.
	pattern := "./cmd/..."
	if opts.Release {
		pattern = "./cmd/" + shippingProgram
		if info, err := os.Stat(filepath.Join(repo, "cmd", shippingProgram)); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("build-binaries: cmd/%s is missing from the repository", shippingProgram)
		}
	}
	output, err := run(repo, env, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", out+string(os.PathSeparator), pattern)
	if err != nil {
		return nil, fmt.Errorf("build-binaries: go build failed: %w\n%s", err, strings.TrimSpace(output))
	}
	var names []string
	if opts.Release {
		names = []string{shippingProgram + suffix}
	} else {
		if names, err = assembleExpectedBinaries(repo, suffix); err != nil {
			return nil, err
		}
		names = append(names, assembleBuiltTools(repo, suffix)...)
	}
	var built []string
	for _, name := range names {
		info, err := os.Lstat(filepath.Join(out, name))
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("build-binaries: %s was not produced in %s", name, out)
		}
		built = append(built, name)
	}
	return built, nil
}
