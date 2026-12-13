// Command lg-risk is the Go port of bin/lg-risk: heuristic risk tiers for diff hunks.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtools"
)

func main() { os.Exit(lgtools.RunRisk(os.Args[1:], os.Stdout, os.Stderr)) }
