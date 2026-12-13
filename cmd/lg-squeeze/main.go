// Command lg-squeeze is the Go port of bin/lg-squeeze: squeezes stdin to a size limit.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtools"
)

func main() { os.Exit(lgtools.RunSqueeze(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
