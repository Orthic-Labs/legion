// Command lg-hunks is the Go port of bin/lg-hunks: list, show and stage diff hunks.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtools"
)

func main() { os.Exit(lgtools.RunHunks(os.Args[1:], os.Stdout, os.Stderr)) }
