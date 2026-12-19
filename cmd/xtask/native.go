package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Orthic-Labs/legion/internal/xtask"
)

func printJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet("xtask "+name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// repoRootFlag defaults to the current directory, which is how the package
// scripts and the installer script invoke xtask.
func repoRootFlag(fs *flag.FlagSet) *string {
	return fs.String("repo", ".", "repository root")
}

func runBuildBinaries(args []string) int {
	fs := newFlags("build-binaries")
	repo := repoRootFlag(fs)
	out := fs.String("out", "", "output directory (default <repo>/dist/bin)")
	goos := fs.String("goos", "", "cross-build target operating system")
	goarch := fs.String("goarch", "", "cross-build target architecture")
	static := fs.Bool("static", false, "build without cgo, as the release archives are")
	release := fs.Bool("release", false, "build only cmd/legion, the one program a release signs and ships")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: xtask build-binaries [--repo DIR] [--out DIR] [--goos OS] [--goarch ARCH] [--static] [--release]")
		return 2
	}
	built, err := xtask.BuildBinaries(xtask.BuildOptions{RepoRoot: *repo, OutDir: *out, GOOS: *goos, GOARCH: *goarch, Static: *static, Release: *release}, xtask.RunCommand)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := printJSON(os.Stdout, map[string]any{"status": "complete", "binaries": built}); err != nil {
		return 1
	}
	return 0
}

func runAssemble(args []string) int {
	fs := newFlags("assemble-native-release")
	repo := repoRootFlag(fs)
	binDir := fs.String("bin-dir", "", "directory of built binaries (default <repo>/dist/bin)")
	out := fs.String("out", "", "payload root (default <repo>/dist/native/<platform>-<arch>/legion-<version>)")
	force := fs.Bool("force", false, "replace a previous assembly")
	platform := fs.String("platform", "", "target platform (default: this host)")
	arch := fs.String("architecture", "", "target architecture (default: this host)")
	provenance := fs.String("provenance", "", "runtime provenance (default local-build://...)")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: xtask assemble-native-release [--repo DIR] [--bin-dir DIR] [--out DIR] [--force] [--platform P] [--architecture A] [--provenance P]")
		return 2
	}
	result, err := xtask.AssembleNativeRelease(xtask.AssembleOptions{RepoRoot: *repo, BinDir: *binDir, Out: *out, Force: *force, Platform: *platform, Architecture: *arch, Provenance: *provenance})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := printJSON(os.Stdout, result); err != nil {
		return 1
	}
	return 0
}
