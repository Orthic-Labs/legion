package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/Orthic-Labs/legion/internal/xtask"
)

func runSignatureStatus(args []string) int {
	fs := flag.NewFlagSet("signature-status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	goos := fs.String("goos", runtime.GOOS, "the system the programs were built for: darwin or windows")
	catalog := fs.String("catalog", "", "the signed catalog of a release manifest")
	manifest := fs.String("manifest", "", "with --catalog: the release manifest the catalog must list")
	if err := fs.Parse(args); err != nil || (*catalog == "") != (*manifest == "") || (fs.NArg() == 0 && *catalog == "") {
		fmt.Fprintln(os.Stderr, "Usage: xtask signature-status [--goos darwin|windows] PROGRAM...\n       xtask signature-status --catalog FILE --manifest FILE")
		return 2
	}
	found, err := xtask.ReadSignatures(*goos, fs.Args(), *catalog, *manifest)
	if err != nil {
		fmt.Fprintln(os.Stderr, "signature-status:", err)
		return 1
	}
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"schemaVersion": 1, "kind": "legion-signature-status", "files": found}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
