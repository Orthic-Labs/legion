// Command lg-brand-identity is the Go port of bin/lg-brand-identity and
// tools/brand-identity/color_check.py: contrast, OKLCH and audit checks.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtools"
)

func main() { os.Exit(lgtools.RunBrandIdentity(os.Args[1:], os.Stdout, os.Stderr)) }
