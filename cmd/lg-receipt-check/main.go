package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"unicode/utf8"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const maxInputBytes = 1 << 20

var expectedStrings = []string{
	"requestId", "providerId", "repositoryId", "contract", "planDigest",
	"planSignature", "inventoryGeneration", "inventoryDigest", "denominatorDigest",
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("lg-receipt-check", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	receiptPath := flags.String("receipt", "", "reasoning receipt JSON file")
	expectedPath := flags.String("expected", "", "independently supplied expectation JSON file")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: lg-receipt-check -receipt <receipt.json> -expected <expected.json>")
		return 2
	}
	if *receiptPath == "" || *expectedPath == "" {
		fmt.Fprintln(stderr, "both -receipt and -expected are required")
		return 2
	}
	if samePath(*receiptPath, *expectedPath) {
		fmt.Fprintln(stderr, "receipt and expectation must be separate files")
		return 2
	}
	receiptData, err := readBounded(*receiptPath)
	if err != nil {
		fmt.Fprintf(stderr, "receipt input rejected: %v\n", err)
		return 1
	}
	expectedData, err := readBounded(*expectedPath)
	if err != nil {
		fmt.Fprintf(stderr, "expectation input rejected: %v\n", err)
		return 1
	}
	expected, err := decodeExpectation(expectedData)
	if err != nil {
		fmt.Fprintln(stderr, "expectation malformed")
		return 1
	}
	receipt, err := audit.DecodeReasoningReceipt(receiptData)
	if err != nil {
		fmt.Fprintln(stderr, "receipt malformed")
		return 1
	}
	if err := audit.BindReasoningReceipt(receipt, expected); err != nil {
		fmt.Fprintf(stdout, "structural binding: mismatch (%d problems, values withheld)\n", problemCount(err))
		printLimits(stdout)
		return 1
	}
	fmt.Fprintln(stdout, "structural binding: match")
	printLimits(stdout)
	return 0
}

func printLimits(out io.Writer) {
	fmt.Fprintln(out, "authentication: unverified")
	fmt.Fprintln(out, "execution: unknown")
	fmt.Fprintln(out, "coverage: unknown")
}

func problemCount(err error) int {
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		return len(joined.Unwrap())
	}
	return 1
}

func samePath(a, b string) bool {
	if a == b {
		return true
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

func readBounded(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open file")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxInputBytes+1))
	if err != nil {
		return nil, errors.New("cannot read file")
	}
	if len(data) > maxInputBytes {
		return nil, fmt.Errorf("larger than %d bytes", maxInputBytes)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("empty file")
	}
	return data, nil
}

func decodeExpectation(data []byte) (audit.ReceiptExpectation, error) {
	var expected audit.ReceiptExpectation
	if !utf8.Valid(data) {
		return expected, errors.New("invalid UTF-8")
	}
	fields, err := expectationObject(data)
	if err != nil {
		return expected, err
	}
	if len(fields) != len(expectedStrings)+1 {
		return expected, errors.New("unexpected field set")
	}
	targets := map[string]*string{
		"requestId":           &expected.RequestID,
		"providerId":          &expected.ProviderID,
		"repositoryId":        &expected.RepositoryID,
		"contract":            &expected.Contract,
		"planDigest":          &expected.PlanDigest,
		"planSignature":       &expected.PlanSignature,
		"inventoryGeneration": &expected.InventoryGeneration,
		"inventoryDigest":     &expected.InventoryDigest,
		"denominatorDigest":   &expected.DenominatorDigest,
	}
	for _, name := range expectedStrings {
		raw, ok := fields[name]
		if !ok || len(raw) == 0 || raw[0] != '"' {
			return expected, errors.New("bad string field")
		}
		if err := json.Unmarshal(raw, targets[name]); err != nil {
			return expected, errors.New("bad string field")
		}
	}
	raw, ok := fields["denominatorCount"]
	if !ok || len(raw) == 0 || raw[0] < '0' || raw[0] > '9' {
		return expected, errors.New("bad count field")
	}
	if expected.DenominatorCount, err = strconv.ParseUint(string(raw), 10, 64); err != nil {
		return expected, errors.New("bad count field")
	}
	return expected, nil
}

func expectationObject(data []byte) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return nil, errors.New("not an object")
	}
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name, ok := token.(string)
		if !ok {
			return nil, errors.New("bad key")
		}
		if _, dup := fields[name]; dup {
			return nil, errors.New("duplicate field")
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return nil, err
		}
		fields[name] = bytes.TrimSpace(raw)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing data")
	}
	return fields, nil
}
