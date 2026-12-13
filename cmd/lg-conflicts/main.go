// Command lg-conflicts is the Go port of bin/lg-conflicts: list, show and resolve conflict blocks.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtools"
)

func main() { os.Exit(lgtools.RunConflicts(os.Args[1:], os.Stdout, os.Stderr)) }
