package main

import (
	"github.com/Orthic-Labs/legion/internal/devcli"
	"os"
)

func main() { os.Exit(devcli.Run(os.Args[1:], os.Stdout, os.Stderr)) }
