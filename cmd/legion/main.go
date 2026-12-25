package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/legioncli"
	"github.com/Orthic-Labs/legion/internal/state"
)

func main() {
	state.FullSpeed()
	os.Exit(legioncli.RunRecorded(os.Args[1:], os.Stdout, os.Stderr))
}
