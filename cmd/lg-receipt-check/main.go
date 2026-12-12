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
	resultPath := flags.String("result", "", "optional supplied result fields JSON file")
	providerPath := flags.String("provider-result", "", "optional full ProviderResult JSON file")
	packetFlag, packetDigestFlag := &countedString{}, &countedString{}
	flags.Var(packetFlag, "packet", "optional invocation packet JSON file (with --provider-result)")
	flags.Var(packetDigestFlag, "packet-digest", "independently supplied packet digest, sha256:<hex>")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: lg-receipt-check -receipt <receipt.json> -expected <expected.json> [--result <fields.json> | --provider-result <provider.json> [--packet <packet.json> --packet-digest <sha256:hex>]]")
		return 2
	}
	emptyResult := false
	flags.Visit(func(f *flag.Flag) {
		if (f.Name == "provider-result" || f.Name == "result") && f.Value.String() == "" {
			emptyResult = true
		}
	})
	if emptyResult {
		fmt.Fprintln(stderr, "result file path cannot be empty")
		return 2
	}
	if packetFlag.count > 1 || packetDigestFlag.count > 1 {
		fmt.Fprintln(stderr, "packet flags cannot repeat")
		return 2
	}
	if (packetFlag.count == 1) != (packetDigestFlag.count == 1) {
		fmt.Fprintln(stderr, "--packet and --packet-digest must be supplied together")
		return 2
	}
	packetPath, packetDigest := packetFlag.value, packetDigestFlag.value
	if packetFlag.count == 1 {
		if packetPath == "" || packetDigest == "" {
			fmt.Fprintln(stderr, "packet path and digest cannot be empty")
			return 2
		}
		if *providerPath == "" {
			fmt.Fprintln(stderr, "--packet requires --provider-result")
			return 2
		}
		if samePath(packetPath, *receiptPath) || samePath(packetPath, *expectedPath) || samePath(packetPath, *providerPath) {
			fmt.Fprintln(stderr, "packet must be a separate file")
			return 2
		}
	}
	if *receiptPath == "" || *expectedPath == "" {
		fmt.Fprintln(stderr, "both -receipt and -expected are required")
		return 2
	}
	if *providerPath != "" && (*resultPath != "" || samePath(*providerPath, *receiptPath) || samePath(*providerPath, *expectedPath)) {
		fmt.Fprintln(stderr, "use one result format and separate input files")
		return 2
	}
	if samePath(*receiptPath, *expectedPath) ||
		(*resultPath != "" && (samePath(*resultPath, *receiptPath) || samePath(*resultPath, *expectedPath))) {
		fmt.Fprintln(stderr, "receipt, expectation and result must be separate files")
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
	var result audit.ResultSemantics
	if *resultPath != "" {
		resultData, err := readBounded(*resultPath)
		if err != nil {
			fmt.Fprintf(stderr, "result input rejected: %v\n", err)
			return 1
		}
		if result, err = decodeResult(resultData); err != nil {
			fmt.Fprintln(stderr, "result malformed")
			return 1
		}
	}
	receipt, err := audit.DecodeReasoningReceipt(receiptData)
	if err != nil {
		fmt.Fprintln(stderr, "receipt malformed")
		return 1
	}
	if *providerPath != "" {
		raw, err := readBounded(*providerPath)
		if err != nil {
			fmt.Fprintln(stderr, "provider result input rejected")
			return 1
		}
		if err := audit.CompareProviderResult(raw, receiptData, expected); err != nil {
			fmt.Fprintln(stdout, "provider result: rejected or unsupported (values withheld)")
			printLimits(stdout)
			return 1
		}
		fmt.Fprintln(stdout, "provider result: structural match, result digest computed")
		code := 0
		if packetFlag.count == 1 {
			code = checkPacket(stdout, packetPath, packetDigest, expected.ProviderID)
		}
		printLimits(stdout)
		return code
	}
	code := 0
	if err := audit.BindReasoningReceipt(receipt, expected); err != nil {
		fmt.Fprintf(stdout, "structural binding: mismatch (%d problems, values withheld)\n", problemCount(err))
		code = 1
	} else {
		fmt.Fprintln(stdout, "structural binding: match")
	}
	if *resultPath != "" {
		if err := audit.ValidateReceiptSemantics(receipt, result); err != nil {
			fmt.Fprintf(stdout, "result semantics: mismatch (%d problems, values withheld)\n", problemCount(err))
			code = 1
		} else {
			fmt.Fprintln(stdout, "result semantics: match")
		}
		fmt.Fprintln(stdout, "result digest: supplied, not computed")
	}
	printLimits(stdout)
	return code
}

// countedString is a flag value that records how many times it was set.
type countedString struct {
	value string
	count int
}

func (c *countedString) String() string {
	if c == nil {
		return ""
	}
	return c.value
}

func (c *countedString) Set(v string) error {
	c.value = v
	c.count++
	return nil
}

// checkPacket binds the packet to the expected provider and the independently
// supplied digest. Structural only: it cannot prove the packet belongs to the
// request, nor signature or authentication. Any gap rejects, even on a
// complete result; only the count is printed, never packet content.
func checkPacket(stdout io.Writer, path, digest, providerID string) int {
	raw, err := readBounded(path)
	if err != nil {
		fmt.Fprintln(stdout, "packet binding: input rejected (values withheld)")
		return 1
	}
	bound, err := audit.BindPacket(raw, audit.PacketExpectation{ProviderID: providerID, Digest: digest})
	if err != nil {
		fmt.Fprintln(stdout, "packet binding: rejected (values withheld)")
		return 1
	}
	if len(bound.Gaps) > 0 {
		fmt.Fprintf(stdout, "packet binding: rejected, %d gaps (values withheld)\n", len(bound.Gaps))
		return 1
	}
	fmt.Fprintln(stdout, "packet binding: structural match, 0 gaps; request linkage, signature and authentication not proven")
	return 0
}

var resultStrings = []string{"resultDigest", "status"}

// decodeResult strictly decodes the caller-supplied result fields: exactly
// resultDigest, status, complete, gaps and requiredGaps. It rejects missing,
// unknown, duplicate and null fields, wrong types, invalid UTF-8 and trailing data.
func decodeResult(data []byte) (audit.ResultSemantics, error) {
	var result audit.ResultSemantics
	if !utf8.Valid(data) {
		return result, errors.New("invalid UTF-8")
	}
	fields, err := expectationObject(data)
	if err != nil {
		return result, err
	}
	if len(fields) != 5 {
		return result, errors.New("unexpected field set")
	}
	targets := map[string]*string{"resultDigest": &result.ResultDigest, "status": &result.Status}
	for _, name := range resultStrings {
		raw, ok := fields[name]
		if !ok || len(raw) == 0 || raw[0] != '"' {
			return audit.ResultSemantics{}, errors.New("bad string field")
		}
		if err := json.Unmarshal(raw, targets[name]); err != nil {
			return audit.ResultSemantics{}, errors.New("bad string field")
		}
	}
	switch string(fields["complete"]) {
	case "true":
		result.Complete = true
	case "false":
	default:
		return audit.ResultSemantics{}, errors.New("bad boolean field")
	}
	if result.Gaps, err = decodeStringList(fields["gaps"]); err != nil {
		return audit.ResultSemantics{}, err
	}
	if result.RequiredGaps, err = decodeStringList(fields["requiredGaps"]); err != nil {
		return audit.ResultSemantics{}, err
	}
	return result, nil
}

func decodeStringList(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || raw[0] != '[' {
		return nil, errors.New("bad list field")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, errors.New("bad list field")
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if len(item) == 0 || item[0] != '"' {
			return nil, errors.New("bad list item")
		}
		var value string
		if err := json.Unmarshal(item, &value); err != nil {
			return nil, errors.New("bad list item")
		}
		out = append(out, value)
	}
	return out, nil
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
