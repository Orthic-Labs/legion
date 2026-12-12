package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func receiptFields() map[string]any {
	return map[string]any{
		"schemaVersion": 1, "kind": "reasoning", "receiptId": "rcpt-1",
		"requestId": "req-1", "providerId": "prov-1", "contract": "c-1",
		"planDigest": "plan-digest-a", "planSignature": "plan-sig-a",
		"repositoryId": "repo-1", "inventoryGeneration": "gen-1",
		"inventoryDigest": "inv-digest-a", "denominatorDigest": "den-digest-a",
		"denominatorCount": 7, "resultDigest": "res-digest-a", "status": "complete",
		"complete": true, "gaps": []string{}, "authentication": nil,
	}
}

func expectedFields() map[string]any {
	return map[string]any{
		"requestId": "req-1", "providerId": "prov-1", "contract": "c-1",
		"planDigest": "plan-digest-a", "planSignature": "plan-sig-a",
		"repositoryId": "repo-1", "inventoryGeneration": "gen-1",
		"inventoryDigest": "inv-digest-a", "denominatorDigest": "den-digest-a",
		"denominatorCount": 7,
	}
}

func writeJSON(t *testing.T, dir, name string, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return writeRaw(t, dir, name, data)
}

func writeRaw(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func invoke(args ...string) (int, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String() + errOut.String()
}

func TestStructuralMatchReportsUnverified(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", receiptFields())
	e := writeJSON(t, dir, "e.json", expectedFields())
	code, out := invoke("-receipt", r, "-expected", e)
	if code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	for _, want := range []string{"structural binding: match", "authentication: unverified", "execution: unknown", "coverage: unknown"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %q", want, out)
		}
	}
}

func TestMismatchedPlanIsRedacted(t *testing.T) {
	dir := t.TempDir()
	receipt := receiptFields()
	receipt["planDigest"] = "SECRET-RECEIPT-PLAN"
	expected := expectedFields()
	expected["planDigest"] = "SECRET-EXPECTED-PLAN"
	expected["denominatorCount"] = 4242
	r := writeJSON(t, dir, "r.json", receipt)
	e := writeJSON(t, dir, "e.json", expected)
	code, out := invoke("-receipt", r, "-expected", e)
	if code != 1 {
		t.Fatalf("code %d: %s", code, out)
	}
	for _, leak := range []string{"SECRET-RECEIPT-PLAN", "SECRET-EXPECTED-PLAN", "4242", dir, "plan-sig-a", "rcpt-1"} {
		if strings.Contains(out, leak) {
			t.Fatalf("output leaks %q: %s", leak, out)
		}
	}
	for _, want := range []string{"mismatch", "authentication: unverified", "execution: unknown", "coverage: unknown"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %q", want, out)
		}
	}
	if strings.Contains(out, "structural binding: match") {
		t.Fatalf("mismatch reported as match: %s", out)
	}
}

func TestMalformedInputsAreRedacted(t *testing.T) {
	dir := t.TempDir()
	e := writeJSON(t, dir, "e.json", expectedFields())
	r := receiptFields()
	r["LEAKY-FIELD-NAME"] = "x"
	cases := map[string][]byte{
		"not json":      []byte("{not json SECRET-BODY"),
		"unknown field": mustMarshal(t, r),
		"trailing":      append(mustMarshal(t, receiptFields()), []byte(` {"SECRET-TAIL":1}`)...),
		"empty":         []byte("  \n"),
	}
	for name, data := range cases {
		path := writeRaw(t, dir, "bad.json", data)
		code, out := invoke("-receipt", path, "-expected", e)
		if code != 1 {
			t.Fatalf("%s: code %d: %s", name, code, out)
		}
		for _, leak := range []string{"SECRET", "LEAKY", dir} {
			if strings.Contains(out, leak) {
				t.Fatalf("%s: output leaks %q: %s", name, leak, out)
			}
		}
	}
}

func mustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestOversizedInputRejected(t *testing.T) {
	dir := t.TempDir()
	e := writeJSON(t, dir, "e.json", expectedFields())
	big := bytes.Repeat([]byte(" "), maxInputBytes+1)
	r := writeRaw(t, dir, "big.json", big)
	if code, out := invoke("-receipt", r, "-expected", e); code != 1 || !strings.Contains(out, "larger than") {
		t.Fatalf("receipt: code %d: %s", code, out)
	}
	r = writeJSON(t, dir, "r.json", receiptFields())
	bigE := writeRaw(t, dir, "bige.json", big)
	if code, out := invoke("-receipt", r, "-expected", bigE); code != 1 || !strings.Contains(out, "larger than") {
		t.Fatalf("expectation: code %d: %s", code, out)
	}
}

func TestSeparatePathsAreMandatory(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", receiptFields())
	e := writeJSON(t, dir, "e.json", expectedFields())
	for _, args := range [][]string{
		{},
		{"-receipt", r},
		{"-expected", e},
		{"-receipt", r, "-expected", r},
		{"-receipt", r, "-expected", e, "extra"},
		{"-receipt", r, "-expected", e, "-token", "x"},
	} {
		if code, out := invoke(args...); code != 2 {
			t.Fatalf("%v: code %d: %s", args, code, out)
		}
	}
}

func TestExpectationMustBeCompleteAndStrict(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", receiptFields())
	missing := expectedFields()
	delete(missing, "planSignature")
	extra := expectedFields()
	extra["token"] = "x"
	wrongType := expectedFields()
	wrongType["denominatorCount"] = "7"
	cases := map[string][]byte{
		"missing":   mustMarshal(t, missing),
		"extra":     mustMarshal(t, extra),
		"wrongtype": mustMarshal(t, wrongType),
		"duplicate": []byte(strings.Replace(string(mustMarshal(t, expectedFields())), `"contract":"c-1"`, `"contract":"c-1","contract":"c-2"`, 1)),
	}
	for name, data := range cases {
		e := writeRaw(t, dir, "e.json", data)
		if code, out := invoke("-receipt", r, "-expected", e); code != 1 || !strings.Contains(out, "expectation malformed") {
			t.Fatalf("%s: code %d: %s", name, code, out)
		}
	}
}

func semanticReceipt() map[string]any {
	r := receiptFields()
	r["kind"] = "legion-reasoning-receipt"
	return r
}

func resultFields() map[string]any {
	return map[string]any{
		"resultDigest": "res-digest-a", "status": "complete", "complete": true,
		"gaps": []string{}, "requiredGaps": []string{},
	}
}

func TestResultMatchReportsSuppliedDigestAndLimits(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", semanticReceipt())
	e := writeJSON(t, dir, "e.json", expectedFields())
	res := writeJSON(t, dir, "res.json", resultFields())
	code, out := invoke("-receipt", r, "-expected", e, "--result", res)
	if code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	for _, want := range []string{"result semantics: match", "result digest: supplied, not computed", "authentication: unverified", "execution: unknown", "coverage: unknown"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %q", want, out)
		}
	}
	if strings.Contains(strings.ToUpper(out), "PASS") {
		t.Fatalf("output claims pass: %s", out)
	}
}

func TestOmittedResultKeepsPreviousOutput(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", receiptFields())
	e := writeJSON(t, dir, "e.json", expectedFields())
	code, out := invoke("-receipt", r, "-expected", e)
	if code != 0 || strings.Contains(out, "result") {
		t.Fatalf("code %d: %s", code, out)
	}
}

func TestResultMismatchIsRedactedAndFails(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", semanticReceipt())
	e := writeJSON(t, dir, "e.json", expectedFields())
	res := resultFields()
	res["resultDigest"] = "SECRET-OTHER-DIGEST"
	res["complete"] = false
	res["status"] = "partial"
	res["gaps"] = []string{"SECRET-GAP"}
	code, out := invoke("-receipt", r, "-expected", e, "-result", writeJSON(t, dir, "res.json", res))
	if code != 1 || !strings.Contains(out, "result semantics: mismatch") {
		t.Fatalf("code %d: %s", code, out)
	}
	for _, leak := range []string{"SECRET", "res-digest-a", dir} {
		if strings.Contains(out, leak) {
			t.Fatalf("output leaks %q: %s", leak, out)
		}
	}
	if !strings.Contains(out, "unknown") || strings.Contains(out, "result semantics: match") {
		t.Fatalf("bad output: %s", out)
	}
}

func TestResultMustBeStrict(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", semanticReceipt())
	e := writeJSON(t, dir, "e.json", expectedFields())
	drop := func(name string) map[string]any {
		v := resultFields()
		delete(v, name)
		return v
	}
	with := func(name string, value any) map[string]any {
		v := resultFields()
		v[name] = value
		return v
	}
	good := string(mustMarshal(t, resultFields()))
	cases := map[string][]byte{
		"missing digest":  mustMarshal(t, drop("resultDigest")),
		"missing gaps":    mustMarshal(t, drop("gaps")),
		"missing req":     mustMarshal(t, drop("requiredGaps")),
		"null digest":     mustMarshal(t, with("resultDigest", nil)),
		"null status":     mustMarshal(t, with("status", nil)),
		"null complete":   mustMarshal(t, with("complete", nil)),
		"null gaps":       mustMarshal(t, with("gaps", nil)),
		"null req":        mustMarshal(t, with("requiredGaps", nil)),
		"null gap item":   []byte(strings.Replace(good, `"gaps":[]`, `"gaps":[null]`, 1)),
		"number gap item": []byte(strings.Replace(good, `"gaps":[]`, `"gaps":[1]`, 1)),
		"string complete": mustMarshal(t, with("complete", "true")),
		"extra field":     mustMarshal(t, with("token", "SECRET-X")),
		"duplicate":       []byte(strings.Replace(good, `"status":"complete"`, `"status":"complete","status":"ok"`, 1)),
		"trailing":        append([]byte(good), []byte(` {"SECRET-TAIL":1}`)...),
		"not json":        []byte("{SECRET-BODY"),
		"array":           []byte("[]"),
		"empty":           []byte(" \n"),
	}
	for name, data := range cases {
		res := writeRaw(t, dir, "res.json", data)
		code, out := invoke("-receipt", r, "-expected", e, "-result", res)
		if code != 1 {
			t.Fatalf("%s: code %d: %s", name, code, out)
		}
		for _, leak := range []string{"SECRET", dir} {
			if strings.Contains(out, leak) {
				t.Fatalf("%s: output leaks %q: %s", name, leak, out)
			}
		}
		if strings.Contains(out, "result semantics") || strings.Contains(out, "structural binding") {
			t.Fatalf("%s: malformed result produced a verdict: %s", name, out)
		}
	}
}

func TestResultPathRulesAndMissingFile(t *testing.T) {
	dir := t.TempDir()
	r := writeJSON(t, dir, "r.json", semanticReceipt())
	e := writeJSON(t, dir, "e.json", expectedFields())
	if code, out := invoke("-receipt", r, "-expected", e, "-result", r); code != 2 {
		t.Fatalf("same as receipt: code %d: %s", code, out)
	}
	if code, out := invoke("-receipt", r, "-expected", e, "-result", e); code != 2 {
		t.Fatalf("same as expectation: code %d: %s", code, out)
	}
	code, out := invoke("-receipt", r, "-expected", e, "-result", filepath.Join(dir, "SECRET-missing.json"))
	if code != 1 || strings.Contains(out, "SECRET") || strings.Contains(out, dir) {
		t.Fatalf("code %d: %s", code, out)
	}
}

func TestMissingFileDoesNotLeakPath(t *testing.T) {
	dir := t.TempDir()
	e := writeJSON(t, dir, "e.json", expectedFields())
	code, out := invoke("-receipt", filepath.Join(dir, "SECRET-missing.json"), "-expected", e)
	if code != 1 || strings.Contains(out, "SECRET") || strings.Contains(out, dir) {
		t.Fatalf("code %d: %s", code, out)
	}
}
