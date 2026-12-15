package main

import (
	"fmt"
	"os"

	"github.com/Orthic-Labs/legion/internal/xtask"
)

func runPluginBranch(args []string) int {
	fs := newFlags("plugin-branch")
	repo := repoRootFlag(fs)
	tree := fs.String("tree", "", "an assembled macOS or Linux release tree (bin, share, plugin)")
	out := fs.String("out", "", "output directory: branch/ (the plugin folder alone), marketplace.json and plugin-branch.json")
	ref := fs.String("ref", xtask.PluginBranchDefaultRef, "the branch the marketplace file points at")
	repository := fs.String("repository", "Orthic-Labs/legion", "the GitHub repository that would hold the branch")
	force := fs.Bool("force", false, "replace a previous output of this command")
	check := fs.Bool("check", false, "verify an output directory against its record")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *out == "" || (!*check && *tree == "") {
		fmt.Fprintln(os.Stderr, "usage: xtask plugin-branch --tree DIR --out DIR [--ref NAME] [--repository OWNER/NAME] [--repo DIR] [--force] | plugin-branch --check --out DIR\nIt writes files on this machine only. It creates no branch, pushes nothing and changes no file of the repository.")
		return 2
	}
	var result xtask.PluginBranchResult
	var err error
	if *check {
		result, err = xtask.VerifyPluginBranch(*out)
	} else {
		result, err = xtask.PluginBranch(xtask.PluginBranchOptions{Repo: *repo, Tree: *tree, Out: *out, Ref: *ref, Repository: *repository, Force: *force})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := printJSON(os.Stdout, result); err != nil {
		return 1
	}
	return 0
}
