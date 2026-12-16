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
	notarized := fs.String("notarization", "", "comma-separated os/arch=FILE list of Apple's notarization answers for the signed macOS programs")
	qualified := fs.String("qualification", "", "comma-separated list of qualification reports to carry in the release")
	compact := fs.Bool("compact", false, "write each archive as a .tar.xz with the xz program, and no .tar.gz or .zip")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: xtask package-release [--repo DIR] [--out DIR] [--targets os/arch,...] [--signed os/arch=DIR,...] [--notarization os/arch=FILE,...] [--qualification FILE,...] [--compact] [--force] | package-release --check [--repo DIR] [--out DIR]")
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
	pairs := func(flag, value string) (map[string]string, bool) {
		found := map[string]string{}
		for _, item := range strings.Split(value, ",") {
			if item = strings.TrimSpace(item); item == "" {
				continue
			}
			key, path, ok := strings.Cut(item, "=")
			if !ok || key == "" || path == "" {
				fmt.Fprintf(os.Stderr, "package-release: --%s takes os/arch=PATH\n", flag)
				return nil, false
			}
			found[key] = path
		}
		return found, true
	}
	prebuilt, ok := pairs("signed", *signed)
	if !ok {
		return 2
	}
	answers, ok := pairs("notarization", *notarized)
	if !ok {
		return 2
	}
	var reports []string
	for _, item := range strings.Split(*qualified, ",") {
		if item = strings.TrimSpace(item); item != "" {
			reports = append(reports, item)
		}
	}
	builder, invocation := "", ""
	if os.Getenv("GITHUB_ACTIONS") == "true" && os.Getenv("GITHUB_WORKFLOW_REF") != "" {
		builder = "https://github.com/" + os.Getenv("GITHUB_WORKFLOW_REF")
		invocation = os.Getenv("GITHUB_SERVER_URL") + "/" + os.Getenv("GITHUB_REPOSITORY") + "/actions/runs/" + os.Getenv("GITHUB_RUN_ID") + "/attempts/" + os.Getenv("GITHUB_RUN_ATTEMPT")
	}
	result, err := xtask.PackageReleaseArchives(xtask.ArchiveOptions{RepoRoot: *repo, Out: *out, Targets: list, Force: *force, Epoch: epoch, Signed: prebuilt,
		Notarization: answers, Qualification: reports, Builder: builder, Invocation: invocation, Compact: *compact}, xtask.RunCommand)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := printJSON(os.Stdout, result); err != nil {
		return 1
	}
	return 0
}
