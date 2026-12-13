package main

import (
	"github.com/Orthic-Labs/legion/internal/legioncli"
	"os"
)

func main() { os.Exit(legioncli.Run(os.Args[1:], os.Stdout, os.Stderr)) }
