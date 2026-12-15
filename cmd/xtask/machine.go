package main

import (
	"fmt"
	"os"
	"time"

	"github.com/Orthic-Labs/legion/internal/xtask"
)

func runQualifyMachine(args []string) int {
	fs := newFlags("qualify-machine")
	repo := repoRootFlag(fs)
	work := fs.String("work", "", "scratch folder for the builds and the live session (default: a new temporary folder)")
	install := fs.Bool("install", false, "install the build as this machine's release; without it everything runs under a scratch home")
	report := fs.String("report", "", "also write the report as Markdown to this file")
	wait := fs.Duration("wait", 5*time.Minute, "how long one Claude Code turn may take")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: xtask qualify-machine [--repo DIR] [--work DIR] [--install] [--report FILE] [--wait DURATION]")
		return 2
	}
	result, err := xtask.QualifyMachine(xtask.MachineOptions{RepoRoot: *repo, Work: *work, Install: *install, Wait: *wait, Log: os.Stderr}, xtask.RunCommand)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if *report != "" {
		if err := os.WriteFile(*report, []byte(result.Markdown()), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	if err := printJSON(os.Stdout, result); err != nil {
		return 1
	}
	if result.Failed > 0 {
		return 1
	}
	return 0
}
