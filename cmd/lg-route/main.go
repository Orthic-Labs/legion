// Command lg-route is the Go port of bin/lg-route: the router decision for one prompt.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtools"
)

func main() { os.Exit(lgtools.RunRoute(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
