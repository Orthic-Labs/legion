package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"unicode/utf8"
)

// ReasoningReceipt mirrors the Rust struct of the same name in
// native_providers/reasoning/mod.rs. Status follows rightkit-evidence-contracts
// provider.rs. Authentication keeps the
// raw JSON value and is never verified here.
type ReasoningReceipt struct {
	SchemaVersion       uint32
	Kind                string
	ReceiptID           string
	RequestID           string
	ProviderID          string
	Contract            string
	PlanDigest          string
	PlanSignature       string
	RepositoryID        string
	InventoryGeneration string
	InventoryDigest     string
	DenominatorDigest   string
	DenominatorCount    uint64
	ResultDigest        string
	Status              string
	Complete            bool
	Gaps                []string
	Authentication      json.RawMessage
}

var reasoningReceiptFields = []string{
	"schemaVersion", "kind", "receiptId", "requestId", "providerId", "contract",
	"planDigest", "planSignature", "repositoryId", "inventoryGeneration",
	"inventoryDigest", "denominatorDigest", "denominatorCount", "resultDigest",
	"status", "complete", "gaps", "authentication",
}

// DecodeReasoningReceipt strictly decodes one receipt object. It rejects
// unknown, missing, duplicate and case-variant keys, wrong JSON types, null
// for any non-authentication field, invalid UTF-8 and trailing data.
func DecodeReasoningReceipt(data []byte) (ReasoningReceipt, error) {
	var receipt ReasoningReceipt
	if !utf8.Valid(data) {
		return receipt, errors.New("reasoning receipt is not valid UTF-8")
	}
	fields, err := receiptObject(data)
	if err != nil {
		return receipt, err
	}
	known := make(map[string]bool, len(reasoningReceiptFields))
	for _, name := range reasoningReceiptFields {
		known[name] = true
	}
	for name := range fields {
		if !known[name] {
			return receipt, fmt.Errorf("unknown field %q", name)
		}
	}
	for _, name := range reasoningReceiptFields {
		if _, ok := fields[name]; !ok {
			return receipt, fmt.Errorf("missing field %q", name)
		}
	}
	strings := map[string]*string{
		"kind":                &receipt.Kind,
		"receiptId":           &receipt.ReceiptID,
		"requestId":           &receipt.RequestID,
		"providerId":          &receipt.ProviderID,
		"contract":            &receipt.Contract,
		"planDigest":          &receipt.PlanDigest,
		"planSignature":       &receipt.PlanSignature,
		"repositoryId":        &receipt.RepositoryID,
		"inventoryGeneration": &receipt.InventoryGeneration,
		"inventoryDigest":     &receipt.InventoryDigest,
		"denominatorDigest":   &receipt.DenominatorDigest,
		"resultDigest":        &receipt.ResultDigest,
		"status":              &receipt.Status,
	}
	for name, target := range strings {
		value, err := receiptString(fields[name])
		if err != nil {
			return ReasoningReceipt{}, fmt.Errorf("field %q: %w", name, err)
		}
		*target = value
	}
	switch receipt.Status {
	case "ok", "complete", "partial", "failed", "cancelled":
	default:
		return ReasoningReceipt{}, fmt.Errorf("unknown provider status %q", receipt.Status)
	}
	version, err := receiptUint(fields["schemaVersion"], 32)
	if err != nil {
		return ReasoningReceipt{}, fmt.Errorf("field %q: %w", "schemaVersion", err)
	}
	receipt.SchemaVersion = uint32(version)
	if receipt.DenominatorCount, err = receiptUint(fields["denominatorCount"], 64); err != nil {
		return ReasoningReceipt{}, fmt.Errorf("field %q: %w", "denominatorCount", err)
	}
	switch string(fields["complete"]) {
	case "true":
		receipt.Complete = true
	case "false":
	default:
		return ReasoningReceipt{}, fmt.Errorf("field %q: expected boolean", "complete")
	}
	var gaps []json.RawMessage
	if err := receiptArray(fields["gaps"], &gaps); err != nil {
		return ReasoningReceipt{}, fmt.Errorf("field %q: %w", "gaps", err)
	}
	receipt.Gaps = make([]string, 0, len(gaps))
	for index, raw := range gaps {
		gap, err := receiptString(raw)
		if err != nil {
			return ReasoningReceipt{}, fmt.Errorf("field %q item %d: %w", "gaps", index, err)
		}
		receipt.Gaps = append(receipt.Gaps, gap)
	}
	receipt.Authentication = append(json.RawMessage(nil), fields["authentication"]...)
	return receipt, nil
}

func receiptObject(data []byte) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return nil, fmt.Errorf("decode reasoning receipt: %w", err)
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return nil, errors.New("reasoning receipt is not an object")
	}
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("decode reasoning receipt: %w", err)
		}
		name, ok := token.(string)
		if !ok {
			return nil, errors.New("reasoning receipt key is not a string")
		}
		if _, dup := fields[name]; dup {
			return nil, fmt.Errorf("duplicate field %q", name)
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return nil, fmt.Errorf("decode reasoning receipt: %w", err)
		}
		fields[name] = bytes.TrimSpace(raw)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, fmt.Errorf("decode reasoning receipt: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing data after reasoning receipt")
	}
	return fields, nil
}

func receiptString(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", errors.New("expected string")
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", err
	}
	return value, nil
}

func receiptUint(raw json.RawMessage, bits int) (uint64, error) {
	if len(raw) == 0 || raw[0] < '0' || raw[0] > '9' {
		return 0, errors.New("expected unsigned integer")
	}
	value, err := strconv.ParseUint(string(raw), 10, bits)
	if err != nil {
		return 0, errors.New("expected unsigned integer in range")
	}
	return value, nil
}

func receiptArray(raw json.RawMessage, target *[]json.RawMessage) error {
	if len(raw) == 0 || raw[0] != '[' {
		return errors.New("expected array")
	}
	return json.Unmarshal(raw, target)
}
