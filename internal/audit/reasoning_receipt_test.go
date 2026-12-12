package audit

import (
	"strings"
	"testing"
)

const validReceipt = `{"schemaVersion":1,"kind":"legion-reasoning-receipt","receiptId":"r1","requestId":"q1","providerId":"reasoning.naming","contract":"c","planDigest":"sha256:a","planSignature":"s","repositoryId":"repo","inventoryGeneration":"g","inventoryDigest":"sha256:b","denominatorDigest":"sha256:c","denominatorCount":18446744073709551615,"resultDigest":"sha256:d","status":"complete","complete":false,"gaps":["x","y"],"authentication":null}`

func TestDecodeReasoningReceiptValid(t *testing.T) {
	receipt, err := DecodeReasoningReceipt([]byte(validReceipt))
	if err != nil {
		t.Fatal(err)
	}
	if receipt.SchemaVersion != 1 || receipt.ReceiptID != "r1" || receipt.DenominatorCount != 18446744073709551615 ||
		receipt.Status != "complete" || receipt.Complete || len(receipt.Gaps) != 2 || string(receipt.Authentication) != "null" {
		t.Fatalf("unexpected receipt %+v", receipt)
	}
}

func TestDecodeReasoningReceiptEmptyGapsAndObjectAuth(t *testing.T) {
	input := strings.Replace(validReceipt, `"gaps":["x","y"],"authentication":null`, `"gaps":[],"authentication":{"mac":"ab"}`, 1)
	receipt, err := DecodeReasoningReceipt([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Gaps == nil || len(receipt.Gaps) != 0 || string(receipt.Authentication) != `{"mac":"ab"}` {
		t.Fatalf("unexpected receipt %+v", receipt)
	}
}

func TestDecodeReasoningReceiptRejects(t *testing.T) {
	cases := map[string]string{
		"unknown field":       strings.Replace(validReceipt, `"gaps"`, `"extra":1,"gaps"`, 1),
		"missing field":       strings.Replace(validReceipt, `"kind":"legion-reasoning-receipt",`, ``, 1),
		"missing auth":        strings.Replace(validReceipt, `,"authentication":null`, ``, 1),
		"duplicate field":     strings.Replace(validReceipt, `"kind"`, `"requestId":"q2","kind"`, 1),
		"case variant key":    strings.Replace(validReceipt, `"schemaVersion"`, `"SchemaVersion"`, 1),
		"snake case key":      strings.Replace(validReceipt, `"receiptId"`, `"receipt_id"`, 1),
		"null string":         strings.Replace(validReceipt, `"kind":"legion-reasoning-receipt"`, `"kind":null`, 1),
		"number as string":    strings.Replace(validReceipt, `"contract":"c"`, `"contract":1`, 1),
		"string version":      strings.Replace(validReceipt, `"schemaVersion":1`, `"schemaVersion":"1"`, 1),
		"float version":       strings.Replace(validReceipt, `"schemaVersion":1`, `"schemaVersion":1.0`, 1),
		"version overflow":    strings.Replace(validReceipt, `"schemaVersion":1`, `"schemaVersion":4294967296`, 1),
		"negative count":      strings.Replace(validReceipt, `18446744073709551615`, `-1`, 1),
		"count overflow":      strings.Replace(validReceipt, `18446744073709551615`, `18446744073709551616`, 1),
		"exponent count":      strings.Replace(validReceipt, `18446744073709551615`, `1e2`, 1),
		"string bool":         strings.Replace(validReceipt, `"complete":false`, `"complete":"false"`, 1),
		"null bool":           strings.Replace(validReceipt, `"complete":false`, `"complete":null`, 1),
		"null gaps":           strings.Replace(validReceipt, `["x","y"]`, `null`, 1),
		"non-string gap":      strings.Replace(validReceipt, `["x","y"]`, `["x",2]`, 1),
		"null gap":            strings.Replace(validReceipt, `["x","y"]`, `["x",null]`, 1),
		"trailing data":       validReceipt + ` {}`,
		"not an object":       `[]`,
		"empty input":         ``,
		"truncated":           validReceipt[:len(validReceipt)-1],
		"invalid utf8":        strings.Replace(validReceipt, `"repo"`, "\"\xff\"", 1),
		"null document":       `null`,
		"unknown status":      strings.Replace(validReceipt, `"status":"complete"`, `"status":"passed"`, 1),
		"status as number":    strings.Replace(validReceipt, `"status":"complete"`, `"status":1`, 1),
		"duplicate with auth": strings.Replace(validReceipt, `"authentication":null`, `"authentication":null,"authentication":{}`, 1),
	}
	for name, input := range cases {
		if _, err := DecodeReasoningReceipt([]byte(input)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
