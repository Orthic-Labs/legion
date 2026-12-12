package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// The literals below are written by hand in canonical order: object keys sorted
// bytewise at every level, compact, no insignificant whitespace. The expected
// resultDigest is the stdlib SHA-256 of fullVecStripped itself, so the test does
// not use the package's canonicaliser to produce its expectation.

// fullVecStripped is the ProviderResult with details.executionReceipt removed.
const fullVecStripped = `{"applicable":true,"complete":true,"coverage":{"denominator_digest":"den-digest-full","examined":7,"expected":7,"gaps":[]},"coverage_gaps":[],"degradation":[],"details":{},"findings":[],"provider":"prov-full","required":true,"schema_version":1,"status":"complete"}`

// fullVecReceipt is a reasoning receipt with kind legion-reasoning-receipt, the
// value Rust's receipt kind requires. @DIGEST@ is filled from fullVecStripped.
const fullVecReceipt = `{"schemaVersion":1,"kind":"legion-reasoning-receipt","receiptId":"rcpt-full-1","requestId":"req-full-1","providerId":"prov-full","contract":"contract-full","planDigest":"plan-full-digest","planSignature":"plan-full-signature","repositoryId":"repo-full","inventoryGeneration":"gen-full","inventoryDigest":"inv-full-digest","denominatorDigest":"den-digest-full","denominatorCount":7,"resultDigest":"@DIGEST@","status":"complete","complete":true,"gaps":[],"authentication":null}`

// fullVecExpected is the independently supplied expectation for the receipt above.
const fullVecExpected = `{"requestId":"req-full-1","providerId":"prov-full","repositoryId":"repo-full","contract":"contract-full","planDigest":"plan-full-digest","planSignature":"plan-full-signature","inventoryGeneration":"gen-full","inventoryDigest":"inv-full-digest","denominatorDigest":"den-digest-full","denominatorCount":7}`

// fullVecWire is the full raw ProviderResult: the stripped result plus
// details.executionReceipt holding the receipt verbatim. @RECEIPT@ is filled
// from fullVecReceipt.
const fullVecWire = `{"applicable":true,"complete":true,"coverage":{"denominator_digest":"den-digest-full","examined":7,"expected":7,"gaps":[]},"coverage_gaps":[],"degradation":[],"details":{"executionReceipt":@RECEIPT@},"findings":[],"provider":"prov-full","required":true,"schema_version":1,"status":"complete"}`

func fullVecReceiptJSON() string {
	sum := sha256.Sum256([]byte(fullVecStripped))
	return strings.Replace(fullVecReceipt, "@DIGEST@", "sha256:"+hex.EncodeToString(sum[:]), 1)
}

func fullVecWireJSON() string {
	return strings.Replace(fullVecWire, "@RECEIPT@", fullVecReceiptJSON(), 1)
}

func fullVecReplace(t *testing.T, s, old, repl string) string {
	t.Helper()
	if !strings.Contains(s, old) {
		t.Fatalf("tamper target %q not found in wire", old)
	}
	return strings.Replace(s, old, repl, 1)
}

func TestFullRawWireWithEmbeddedReceiptMatchesStdlibDigest(t *testing.T) {
	dir := t.TempDir()
	r := writeRaw(t, dir, "r.json", []byte(fullVecReceiptJSON()))
	e := writeRaw(t, dir, "e.json", []byte(fullVecExpected))
	p := writeRaw(t, dir, "p.json", []byte(fullVecWireJSON()))
	code, out := invoke("-receipt", r, "-expected", e, "-provider-result", p)
	if code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	for _, want := range []string{"provider result: structural match, result digest computed", "authentication: unverified", "execution: unknown", "coverage: unknown"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %q", want, out)
		}
	}
	if strings.Contains(out, "rejected") {
		t.Fatalf("valid full wire rejected: %s", out)
	}
}

func TestFullRawWireTamperedDetailsIsRejected(t *testing.T) {
	dir := t.TempDir()
	r := writeRaw(t, dir, "r.json", []byte(fullVecReceiptJSON()))
	e := writeRaw(t, dir, "e.json", []byte(fullVecExpected))
	base := fullVecWireJSON()
	cases := map[string]string{
		// A non-receipt detail member stays in the stripped result, so the digest no longer matches.
		"extra detail member": fullVecReplace(t, base, `"details":{"executionReceipt":`, `"details":{"TAMPER-MARK":"x","executionReceipt":`),
		// The embedded receipt no longer equals the supplied receipt.
		"embedded receipt id": fullVecReplace(t, base, `"receiptId":"rcpt-full-1"`, `"receiptId":"rcpt-full-2"`),
	}
	for name, tampered := range cases {
		p := writeRaw(t, dir, "p.json", []byte(tampered))
		code, out := invoke("-receipt", r, "-expected", e, "-provider-result", p)
		if code != 1 {
			t.Fatalf("%s: code %d: %s", name, code, out)
		}
		if !strings.Contains(out, "rejected") || strings.Contains(out, "structural match") {
			t.Fatalf("%s: tampered details not rejected: %s", name, out)
		}
		for _, leak := range []string{"TAMPER-MARK", "rcpt-full-2", dir} {
			if strings.Contains(out, leak) {
				t.Fatalf("%s: output leaks %q: %s", name, leak, out)
			}
		}
	}
}
