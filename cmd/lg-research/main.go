package main

import (
	"github.com/Orthic-Labs/legion/internal/research"
	"io"
	"os"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
func run(args []string, out, errOut io.Writer) int {
	return research.RunCLI(args, out, errOut)
}
