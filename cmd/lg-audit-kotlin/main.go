package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const (
	maxInputBytes = 64 << 20
	schemaVersion = 1
	kindName      = "legion-audit-kotlin"
	claimText     = "counts only: inventory digest match does not prove Kotlin tooling ran, no typed evidence, coverage unknown, no PASS verdict"
)

const usageText = `Usage: lg-audit-kotlin --inventory <file> --digest <sha256:hex>

Offline check of a frozen inventory against an independently supplied digest, then
a count of its entries and of entry digests sealed as 'sha256:' plus 64 lowercase hex.
Nothing is executed and no typed claim is made.

Output is JSON counts only. Coverage is always unknown. A matching digest proves the
canonical inventory contents only.

Exit status: 0 on success, 2 on invalid arguments, unreadable input or rejected data.
`

type output struct {
	SchemaVersion  int    `json:"schemaVersion"`
	Kind           string `json:"kind"`
	Claim          string `json:"claim"`
	Coverage       string `json:"coverage"`
	DigestVerified bool   `json:"digestVerified"`
	Entries        int    `json:"entries"`
	SealedDigests  int    `json:"sealedDigests"`
	UnsealedPaths  int    `json:"unsealedPaths"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Fprint(stdout, usageText)
		return 0
	}
	fs := flag.NewFlagSet("lg-audit-kotlin", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	inventoryPath := fs.String("inventory", "", "")
	digest := fs.String("digest", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *inventoryPath == "" || *digest == "" {
		return fail(stderr, "--inventory and --digest are required, no other arguments (run with --help)")
	}
	inventory, err := readLimited(*inventoryPath)
	if err != nil {
		return fail(stderr, "inventory file "+err.Error())
	}
	scope, err := audit.KotlinScopeFor(inventory, *digest)
	if err != nil {
		return fail(stderr, redact(err))
	}
	sealed := 0
	for _, e := range scope.Entries {
		if sealedDigest(e.Digest) {
			sealed++
		}
	}
	out := output{
		SchemaVersion:  schemaVersion,
		Kind:           kindName,
		Claim:          claimText,
		Coverage:       "unknown",
		DigestVerified: scope.DigestVerified,
		Entries:        len(scope.Entries),
		SealedDigests:  sealed,
		UnsealedPaths:  len(scope.Entries) - sealed,
	}
	enc, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fail(stderr, "encode failed")
	}
	if _, err := stdout.Write(append(enc, '\n')); err != nil {
		return fail(stderr, "write failed")
	}
	return 0
}

// sealedDigest mirrors the Kotlin selector's seal form: 'sha256:' plus 64 lowercase hex.
func sealedDigest(d string) bool {
	const prefix = "sha256:"
	if len(d) != len(prefix)+64 || d[:len(prefix)] != prefix {
		return false
	}
	for _, c := range d[len(prefix):] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func fail(stderr io.Writer, msg string) int {
	fmt.Fprintf(stderr, "lg-audit-kotlin: %s\n", msg)
	return 2
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot be opened")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxInputBytes+1))
	if err != nil {
		return nil, errors.New("cannot be read")
	}
	if len(raw) > maxInputBytes {
		return nil, errors.New("exceeds 64 MiB")
	}
	return raw, nil
}

// redact reports only the error class, never wrapped detail that could carry paths.
func redact(err error) string {
	for _, known := range []error{audit.ErrInventoryDigest, audit.ErrShellInventory} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "rejected"
}
