package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// These tests use the helpers in main_test.go (invoke, receiptFields,
// expectedFields, resultFields, writeJSON, writeRaw, mustMarshal). They assert
// exit codes and redaction only, not exact output text.

func TestProviderResultFlagIsExclusiveWithResult(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", receiptFields())
	e := writeJSON(t, dir, "e.json", expectedFields())
	p := writeJSON(t, dir, "p.json", receiptFields())
	res := writeJSON(t, dir, "res.json", resultFields())
	args := []string{"-receipt", r, "-expected", e, "-provider-result", p, "-result", res}
	if code, out := invoke(args...); code != 2 {
		t.Fatalf("mixed flags: code %d: %s", code, out)
	}
}

func TestProviderResultRequiresReceiptAndExpectation(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", receiptFields())
	e := writeJSON(t, dir, "e.json", expectedFields())
	p := writeJSON(t, dir, "p.json", receiptFields())
	for _, args := range [][]string{
		{"-provider-result", p},
		{"-receipt", r, "-provider-result", p},
		{"-expected", e, "-provider-result", p},
	} {
		if code, out := invoke(args...); code != 2 {
			t.Fatalf("%v: code %d: %s", args, code, out)
		}
	}
}

func TestProviderResultPathsMustBeSeparate(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", receiptFields())
	e := writeJSON(t, dir, "e.json", expectedFields())
	// Same file reached through a different spelling must also be refused.
	viaDot := dir + string(filepath.Separator) + "." + string(filepath.Separator) + "r.json"
	eViaDot := dir + string(filepath.Separator) + "." + string(filepath.Separator) + "e.json"
	for _, provider := range []string{r, e, viaDot, eViaDot} {
		if code, out := invoke("-receipt", r, "-expected", e, "-provider-result", provider); code != 2 {
			t.Fatalf("provider %q: code %d: %s", provider, code, out)
		}
	}
}

func TestProviderResultMissingFileDoesNotLeakPath(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", receiptFields())
	e := writeJSON(t, dir, "e.json", expectedFields())
	missing := filepath.Join(dir, "SECRET-missing.json")
	code, out := invoke("-receipt", r, "-expected", e, "-provider-result", missing)
	if code != 1 {
		t.Fatalf("code %d: %s", code, out)
	}
	for _, leak := range []string{"SECRET", dir} {
		if strings.Contains(out, leak) {
			t.Fatalf("output leaks %q: %s", leak, out)
		}
	}
}

func TestProviderResultMalformedFailsClosed(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", receiptFields())
	e := writeJSON(t, dir, "e.json", expectedFields())
	cases := map[string][]byte{
		"not json":   []byte("{not json SECRET-BODY"),
		"trailing":   append(mustMarshal(t, receiptFields()), []byte(` {"SECRET-TAIL":1}`)...),
		"array":      []byte(`[{"SECRET-ITEM":1}]`),
		"empty":      []byte("  \n"),
		"truncated":  []byte(`{"SECRET-KEY":"v`),
		"bare value": []byte(`"SECRET-STRING"`),
	}
	for name, data := range cases {
		p := writeRaw(t, dir, "provider.json", data)
		code, out := invoke("-receipt", r, "-expected", e, "-provider-result", p)
		if code == 0 {
			t.Fatalf("%s: accepted malformed provider result: %s", name, out)
		}
		if strings.Contains(out, "structural match") {
			t.Fatalf("%s: malformed provider result reported a match: %s", name, out)
		}
		for _, leak := range []string{"SECRET", dir} {
			if strings.Contains(out, leak) {
				t.Fatalf("%s: output leaks %q: %s", name, leak, out)
			}
		}
	}
}

func TestProviderResultOversizedFailsClosed(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", receiptFields())
	e := writeJSON(t, dir, "e.json", expectedFields())
	big := writeRaw(t, dir, "big.json", bytes.Repeat([]byte(" "), maxInputBytes+1))
	code, out := invoke("-receipt", r, "-expected", e, "-provider-result", big)
	if code != 1 {
		t.Fatalf("code %d: %s", code, out)
	}
	if strings.Contains(out, dir) || strings.Contains(out, "structural match") {
		t.Fatalf("oversized provider result leaked or matched: %s", out)
	}
}

func TestProviderResultMismatchedFieldsFailClosed(t *testing.T) {
	dir := t.TempDir()
	// Genuine fixture: a full ProviderResult wire with the receipt embedded in
	// details.executionReceipt, matched against the same receipt and expectation.
	r := writeRaw(t, dir, "r.json", []byte(fullVecReceiptJSON()))
	e := writeRaw(t, dir, "e.json", []byte(fullVecExpected))
	wire := fullVecWireJSON()

	// Valid baseline first: without it, a rejection below proves nothing.
	base := writeRaw(t, dir, "base.json", []byte(wire))
	if code, out := invoke("-receipt", r, "-expected", e, "-provider-result", base); code != 0 || !strings.Contains(out, "structural match") {
		t.Fatalf("baseline: code %d: %s", code, out)
	}

	// Each case changes one field of the genuine wire; every one must be refused.
	cases := map[string]string{
		"mismatched provider id (receipt)": fullVecReplace(t, wire, `"providerId":"prov-full"`, `"providerId":"SECRET-PROVIDER-ID"`),
		"mismatched plan digest":           fullVecReplace(t, wire, `"planDigest":"plan-full-digest"`, `"planDigest":"SECRET-PROVIDER-PLAN"`),
		"mismatched denominator count":     fullVecReplace(t, wire, `"denominatorCount":7`, `"denominatorCount":4242`),
		"mismatched provider (result)":     fullVecReplace(t, wire, `"provider":"prov-full"`, `"provider":"SECRET-PROVIDER-ID"`),
	}
	for name, tampered := range cases {
		p := writeRaw(t, dir, "p.json", []byte(tampered))
		code, out := invoke("-receipt", r, "-expected", e, "-provider-result", p)
		if code != 1 {
			t.Fatalf("%s: code %d: %s", name, code, out)
		}
		if !strings.Contains(out, "rejected") || strings.Contains(out, "structural match") {
			t.Fatalf("%s: mismatched provider result not rejected: %s", name, out)
		}
		for _, leak := range []string{"SECRET", "4242", dir} {
			if strings.Contains(out, leak) {
				t.Fatalf("%s: output leaks %q: %s", name, leak, out)
			}
		}
	}
}
