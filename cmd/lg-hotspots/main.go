// Command lg-hotspots is the Go port of bin/lg-hotspots: churn and co-change hotspots.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtools"
)

func main() { os.Exit(lgtools.RunHotspots(os.Args[1:], os.Stdout, os.Stderr)) }
