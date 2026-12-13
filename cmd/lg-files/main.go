// Command lg-files is the Go port of bin/lg-files: a JSONL shortlist of code files for a query.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtools"
)

func main() { os.Exit(lgtools.RunFiles(os.Args[1:], os.Stdout, os.Stderr)) }
