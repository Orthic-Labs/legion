package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Orthic-Labs/legion/internal/xtask"
)

func runPublicationGate(args []string) int {
	fs := newFlags("publication-gate")
	repo := repoRootFlag(fs)
	dir := fs.String("dir", "", "the direct-release folder: release-manifest.json, its release-manifest.cat, checksums.json and every archive, SBOM and provenance file the manifest names; without it only the policy and the contract are read")
	channels := fs.String("channels", "", "comma-separated channels of release/publication-policy.json that this publication uses")
	list := fs.Bool("list", false, "print the names of the required files, one a line, in place of the JSON report")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || strings.TrimSpace(*channels) == "" {
		fmt.Fprintln(os.Stderr, "usage: xtask publication-gate --channels NAME[,NAME...] [--dir RELEASE_DIR] [--list] [--repo DIR]")
		return 2
	}
	var names []string
	for _, name := range strings.Split(*channels, ",") {
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	gate, err := xtask.CheckPublication(*repo, *dir, names)
	if err != nil {
		fmt.Fprintln(os.Stderr, "publication-gate:", err)
		return 1
	}
	if !*list {
		if err := printJSON(os.Stdout, gate); err != nil {
			return 1
		}
	}
	if !gate.Allowed {
		for _, problem := range gate.Problems {
			fmt.Fprintln(os.Stderr, "publication-gate:", problem)
		}
		fmt.Fprintln(os.Stderr, "publication-gate: nothing may be published")
		return 1
	}
	if *list {
		for _, file := range gate.Files {
			fmt.Println(file)
		}
	}
	return 0
}
