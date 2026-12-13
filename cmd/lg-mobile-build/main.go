// Command lg-mobile-build is the Go port of bin/lg-mobile-build: preflight and the mobilebuildmcp launcher.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtools"
)

func main() { os.Exit(lgtools.RunMobile(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
