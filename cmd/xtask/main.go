package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Orthic-Labs/legion/internal/xtask"
	"os"
)

func main() {
	fs := flag.NewFlagSet("xtask", flag.ContinueOnError)
	manifest := fs.String("manifest", "", "")
	dist := fs.String("dist-dir", "", "")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: xtask verify-release --manifest FILE [--dist-dir DIR]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "verify-release":
		if err := fs.Parse(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if *manifest == "" {
			fmt.Fprintln(os.Stderr, "--manifest is required")
			os.Exit(2)
		}
		r, e := xtask.VerifyManifest(*manifest, *dist)
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(2)
		}
		json.NewEncoder(os.Stdout).Encode(r)
		if !r.Valid {
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "unknown xtask command")
		os.Exit(2)
	}
}
