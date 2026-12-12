package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Orthic-Labs/legion/internal/registry"
)

const (
	maxInputBytes = 16 << 20
	exitSame      = 0
	exitChanged   = 1
	exitInvalid   = 2
)

const helpText = `Usage: lg-compare-providers BEFORE.json AFTER.json

Compares two provider registry inventories and prints the difference as JSON.
This reports catalog metadata only, no Audit verdict.

Exit status:
  0  the inventories are identical
  1  the inventories differ
  2  invalid input or usage
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(stdout, helpText)
		return exitSame
	}
	if len(args) != 2 {
		fmt.Fprintf(stderr, "lg-compare-providers: expected 2 files, got %d\n\n%s", len(args), helpText)
		return exitInvalid
	}
	for _, arg := range args {
		if len(arg) > 1 && arg[0] == '-' {
			fmt.Fprintf(stderr, "lg-compare-providers: unknown option %q\n\n%s", arg, helpText)
			return exitInvalid
		}
	}

	before, err := readBounded(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "lg-compare-providers: before: %v\n", err)
		return exitInvalid
	}
	after, err := readBounded(args[1])
	if err != nil {
		fmt.Fprintf(stderr, "lg-compare-providers: after: %v\n", err)
		return exitInvalid
	}

	result, err := registry.Compare(before, after)
	if err != nil {
		fmt.Fprintf(stderr, "lg-compare-providers: compare: %v\n", err)
		return exitInvalid
	}
	out, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "lg-compare-providers: encode: %v\n", err)
		return exitInvalid
	}
	out = append(out, '\n')
	if _, err := stdout.Write(out); err != nil {
		fmt.Fprintf(stderr, "lg-compare-providers: write: %v\n", err)
		return exitInvalid
	}
	if len(result.Added)+len(result.Removed)+len(result.Changed) > 0 {
		return exitChanged
	}
	return exitSame
}

func readBounded(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	if info.Size() > maxInputBytes {
		return nil, fmt.Errorf("%s: larger than %d bytes", path, maxInputBytes)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxInputBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxInputBytes {
		return nil, errors.New(path + ": larger than the input limit")
	}
	return data, nil
}
