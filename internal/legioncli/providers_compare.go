package legioncli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Orthic-Labs/legion/internal/registry"
)

const (
	providersCompareMaxBytes = 16 << 20
	providersSame            = 0
	providersChanged         = 1
	providersInvalid         = 2
)

const providersCompareHelp = `Usage: legion providers compare BEFORE.json AFTER.json

Compares two provider registry inventories and prints the difference as JSON.
This reports catalog metadata only, no Audit verdict.

Exit status:
  0  the inventories are identical
  1  the inventories differ
  2  invalid input or usage
`

// runProvidersCompare diffs two provider registry inventories for `legion providers compare`.
func runProvidersCompare(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(stdout, providersCompareHelp)
		return providersSame
	}
	if len(args) != 2 {
		fmt.Fprintf(stderr, "legion providers compare: expected 2 files, got %d\n\n%s", len(args), providersCompareHelp)
		return providersInvalid
	}
	for _, arg := range args {
		if len(arg) > 1 && arg[0] == '-' {
			fmt.Fprintf(stderr, "legion providers compare: unknown option %q\n\n%s", arg, providersCompareHelp)
			return providersInvalid
		}
	}

	before, err := providersReadBounded(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "legion providers compare: before: %v\n", err)
		return providersInvalid
	}
	after, err := providersReadBounded(args[1])
	if err != nil {
		fmt.Fprintf(stderr, "legion providers compare: after: %v\n", err)
		return providersInvalid
	}

	result, err := registry.Compare(before, after)
	if err != nil {
		fmt.Fprintf(stderr, "legion providers compare: compare: %v\n", err)
		return providersInvalid
	}
	out, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "legion providers compare: encode: %v\n", err)
		return providersInvalid
	}
	out = append(out, '\n')
	if _, err := stdout.Write(out); err != nil {
		fmt.Fprintf(stderr, "legion providers compare: write: %v\n", err)
		return providersInvalid
	}
	if len(result.Added)+len(result.Removed)+len(result.Changed) > 0 {
		return providersChanged
	}
	return providersSame
}

func providersReadBounded(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	if info.Size() > providersCompareMaxBytes {
		return nil, fmt.Errorf("%s: larger than %d bytes", path, providersCompareMaxBytes)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, providersCompareMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > providersCompareMaxBytes {
		return nil, errors.New(path + ": larger than the input limit")
	}
	return data, nil
}
