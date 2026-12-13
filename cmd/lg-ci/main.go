// Command lg-ci is the Go port of bin/lg-ci: the latest failed CI run of the
// current branch, with each failed job's log, excerpt and classification.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtools"
)

func main() { os.Exit(lgtools.RunCI(os.Args[1:], os.Stdout, os.Stderr, lgtools.CIDeps{})) }
