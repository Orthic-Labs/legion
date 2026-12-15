package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/xtask"
)

func runPackageRelease(args []string) int {
	fs := newFlags("package-release")
	repo := repoRootFlag(fs)
	out := fs.String("out", "", "output directory (default <repo>/dist/release/legion-<version>)")
	targets := fs.String("targets", "", "comma-separated os/arch list (default: darwin/arm64,windows/amd64,linux/amd64,linux/arm64)")
	force := fs.Bool("force", false, "replace a previous release in the output directory")
	check := fs.Bool("check", false, "verify the archives already in the output directory against their record")
	signed := fs.String("signed", "", "comma-separated os/arch=DIR list of already built and signed programs to package in place of a build")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: xtask package-release [--repo DIR] [--out DIR] [--targets os/arch,...] [--signed os/arch=DIR,...] [--force] | package-release --check [--repo DIR] [--out DIR]")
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
	prebuilt := map[string]string{}
	for _, item := range strings.Split(*signed, ",") {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		key, dir, ok := strings.Cut(item, "=")
		if !ok || key == "" || dir == "" {
			fmt.Fprintln(os.Stderr, "package-release: --signed takes os/arch=DIR")
			return 2
		}
		prebuilt[key] = dir
	}
	result, err := xtask.PackageReleaseArchives(xtask.ArchiveOptions{RepoRoot: *repo, Out: *out, Targets: list, Force: *force, Epoch: epoch, Signed: prebuilt}, xtask.RunCommand)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := printJSON(os.Stdout, result); err != nil {
		return 1
	}
	return 0
}
