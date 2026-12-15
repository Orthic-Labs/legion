package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/Orthic-Labs/legion/internal/xtask"
)

func runPackageRelease(args []string) int {
	fs := newFlags("package-release")
	repo := repoRootFlag(fs)
	out := fs.String("out", "", "output directory (default <repo>/dist/release/legion-<version>)")
	targets := fs.String("targets", "", "comma-separated os/arch list (default: darwin/arm64,windows/amd64,linux/amd64,linux/arm64)")
	force := fs.Bool("force", false, "replace a previous release in the output directory")
	check := fs.Bool("check", false, "verify the archives already in the output directory against their record")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: xtask package-release [--repo DIR] [--out DIR] [--targets os/arch,...] [--force] | package-release --check [--repo DIR] [--out DIR]")
		return 2
	}
	if *check {
		folder := *out
		if folder == "" {
			var err error
			if folder, err = xtask.DefaultReleaseOutput(*repo); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
		result, err := xtask.VerifyReleaseArchives(folder)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if err := printJSON(os.Stdout, result); err != nil {
			return 1
		}
		return 0
	}
	list, err := xtask.ParseReleaseTargets(*targets)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	var epoch int64
	if value := os.Getenv("SOURCE_DATE_EPOCH"); value != "" {
		if epoch, err = strconv.ParseInt(value, 10, 64); err != nil || epoch <= 0 {
			fmt.Fprintln(os.Stderr, "package-release: SOURCE_DATE_EPOCH is not a positive number of seconds")
			return 2
		}
	}
	result, err := xtask.PackageReleaseArchives(xtask.ArchiveOptions{RepoRoot: *repo, Out: *out, Targets: list, Force: *force, Epoch: epoch}, xtask.RunCommand)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := printJSON(os.Stdout, result); err != nil {
		return 1
	}
	return 0
}
