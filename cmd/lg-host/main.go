package main

import (
	"encoding/json"
	"fmt"
	"github.com/Orthic-Labs/legion/internal/host"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: lg-host discover")
		os.Exit(2)
	}
	var value any
	switch os.Args[1] {
	case "discover":
		value = host.Discover(host.EnvironmentEvidence())
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		os.Exit(2)
	}
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(b))
}
