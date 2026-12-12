package audit

import (
	"errors"
	"strings"
	"testing"
)

const pwValid = `{"schema_version":1,"provider":"p.one","applicable":true,"required":true,` +
	`"status":"partial","complete":false,` +
	`"coverage":{"denominator_digest":"sha256:ab","expected":3,"examined":2,"gaps":["g1"]},` +
	`"findings":[{"id":"f1","severity":"high"}],"coverage_gaps":["g1"],"degradation":[],` +
	`"details":{"executionReceipt":{"x":1},"a":"<b>&"}}`

func pwMutate(t *testing.T, old, repl string) string {
	t.Helper()
	if !strings.Contains(pwValid, old) {
		t.Fatalf("fixture lacks %q", old)
	}
	return strings.Replace(pwValid, old, repl, 1)
}

func TestDecodeProviderResultWireValid(t *testing.T) {
	got, err := DecodeProviderResultWire([]byte(pwValid))
	if err != nil {
		t.Fatal(err)
	}
	if got.ProviderID != "p.one" || got.Status != "partial" || got.Complete ||
		!got.Applicable || !got.Required {
		t.Fatalf("scalars: %+v", got)
	}
	if len(got.Gaps) != 1 || got.Gaps[0] != "g1" || len(got.Degradation) != 0 {
		t.Fatalf("gaps/degradation: %+v", got)
	}
	if len(got.Findings) != 1 || got.Findings[0] != (FindingRefWire{ID: "f1", Severity: "high"}) {
		t.Fatalf("findings: %+v", got.Findings)
	}
	wantCov := `{"denominator_digest":"sha256:ab","expected":3,"examined":2,"gaps":["g1"]}`
	if string(got.Coverage) != wantCov {
		t.Fatalf("coverage not verbatim: %s", got.Coverage)
	}
	if !got.HasExecutionReceipt || string(got.ExecutionReceipt) != `{"x":1}` {
		t.Fatalf("receipt: %v %s", got.HasExecutionReceipt, got.ExecutionReceipt)
	}
	if strings.Contains(string(got.StrippedRaw), "executionReceipt") {
		t.Fatalf("receipt not stripped: %s", got.StrippedRaw)
	}
	if !strings.Contains(string(got.StrippedRaw), `"details":{"a":"<b>&"}`) {
		t.Fatalf("details value not verbatim: %s", got.StrippedRaw)
	}
	if string(got.Raw) != pwValid {
		t.Fatal("Raw is not the input")
	}
	// The stripped document must itself decode and carry no receipt.
	again, err := DecodeProviderResultWire(got.StrippedRaw)
	if err != nil || again.HasExecutionReceipt {
		t.Fatalf("stripped redecode: %v %+v", err, again)
	}
}

func TestDecodeProviderResultWireAbsentCoverageBecomesNull(t *testing.T) {
	doc := pwMutate(t,
		`"coverage":{"denominator_digest":"sha256:ab","expected":3,"examined":2,"gaps":["g1"]},`, ``)
	got, err := DecodeProviderResultWire([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if got.Coverage != nil {
		t.Fatalf("coverage should be nil: %s", got.Coverage)
	}
	if !strings.Contains(string(got.StrippedRaw), `"coverage":null`) {
		t.Fatalf("Rust serialises None as null: %s", got.StrippedRaw)
	}
	if strings.Contains(doc, `"coverage":null`) {
		t.Fatal("fixture should omit coverage")
	}
}

func TestDecodeProviderResultWireNullCoverageAndNoReceipt(t *testing.T) {
	doc := pwMutate(t,
		`"coverage":{"denominator_digest":"sha256:ab","expected":3,"examined":2,"gaps":["g1"]}`,
		`"coverage":null`)
	doc = strings.Replace(doc, `"executionReceipt":{"x":1},`, ``, 1)
	got, err := DecodeProviderResultWire([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if got.Coverage != nil || got.HasExecutionReceipt {
		t.Fatalf("unexpected: %+v", got)
	}
}

func TestDecodeProviderResultWireRejects(t *testing.T) {
	cov := `"coverage":{"denominator_digest":"sha256:ab","expected":3,"examined":2,"gaps":["g1"]}`
	cases := map[string]string{
		"unknown top field":     pwMutate(t, `"complete":false,`, `"complete":false,"extra":1,`),
		"camelCase field":       pwMutate(t, `"coverage_gaps"`, `"coverageGaps"`),
		"case differs":          pwMutate(t, `"provider"`, `"Provider"`),
		"missing required":      pwMutate(t, `"degradation":[],`, ``),
		"duplicate top key":     pwMutate(t, `"complete":false,`, `"complete":false,"complete":true,`),
		"duplicate nested key":  pwMutate(t, `"a":"<b>&"`, `"a":"x","a":"y"`),
		"version 2":             pwMutate(t, `"schema_version":1`, `"schema_version":2`),
		"version float":         pwMutate(t, `"schema_version":1`, `"schema_version":1.0`),
		"version string":        pwMutate(t, `"schema_version":1`, `"schema_version":"1"`),
		"status case":           pwMutate(t, `"partial"`, `"Partial"`),
		"status unknown":        pwMutate(t, `"partial"`, `"done"`),
		"provider blank":        pwMutate(t, `"p.one"`, `"  "`),
		"provider control":      pwMutate(t, `"p.one"`, `"p\u0007"`),
		"provider not string":   pwMutate(t, `"p.one"`, `7`),
		"applicable string":     pwMutate(t, `"applicable":true`, `"applicable":"true"`),
		"complete null":         pwMutate(t, `"complete":false`, `"complete":null`),
		"finding extra field":   pwMutate(t, `"severity":"high"`, `"severity":"high","x":1`),
		"finding missing id":    pwMutate(t, `"id":"f1",`, ``),
		"finding blank id":      pwMutate(t, `"id":"f1"`, `"id":""`),
		"gaps not strings":      pwMutate(t, `"coverage_gaps":["g1"]`, `"coverage_gaps":[1]`),
		"degradation null":      pwMutate(t, `"degradation":[]`, `"degradation":null`),
		"coverage extra field":  pwMutate(t, `"gaps":["g1"]}`, `"gaps":["g1"],"x":1}`),
		"coverage camelCase":    pwMutate(t, `"denominator_digest"`, `"denominatorDigest"`),
		"coverage negative":     pwMutate(t, `"expected":3`, `"expected":-1`),
		"coverage fraction":     pwMutate(t, `"examined":2`, `"examined":2.0`),
		"coverage exponent":     pwMutate(t, `"expected":3`, `"expected":3e0`),
		"coverage overflow":     pwMutate(t, `"expected":3`, `"expected":18446744073709551616`),
		"coverage not object":   pwMutate(t, cov, `"coverage":[]`),
		"details null":          pwMutate(t, `"details":{`, `"details":null,"d2":{`),
		"details array":         strings.Replace(pwValid, `"details":{"executionReceipt":{"x":1},"a":"<b>&"}`, `"details":[]`, 1),
		"trailing data":         pwValid + ` {}`,
		"not an object":         `[]`,
		"null document":         `null`,
		"empty":                 ``,
		"lone surrogate":        pwMutate(t, `"a":"<b>&"`, `"a":"\ud800"`),
		"invalid utf8":          pwMutate(t, `"a":"<b>&"`, "\"a\":\"\xff\""),
		"truncated":             pwValid[:len(pwValid)-3],
		"nesting over 128":      pwMutate(t, `"a":"<b>&"`, `"a":`+strings.Repeat("[", 130)+strings.Repeat("]", 130)),
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := DecodeProviderResultWire([]byte(doc))
			if err == nil {
				t.Fatalf("accepted: %+v", got)
			}
			if !errors.Is(err, ErrResultWire) {
				t.Fatalf("error not ErrResultWire: %v", err)
			}
		})
	}
}

func TestDecodeProviderResultWireAllStatuses(t *testing.T) {
	for _, s := range []string{"ok", "complete", "partial", "failed", "cancelled"} {
		doc := pwMutate(t, `"partial"`, `"`+s+`"`)
		got, err := DecodeProviderResultWire([]byte(doc))
		if err != nil || got.Status != s {
			t.Fatalf("%s: %v %+v", s, err, got)
		}
	}
}

// Wire decoding must not judge coverage semantics (other owner): a result that
// claims complete over a gap still decodes.
func TestDecodeProviderResultWireDoesNotJudgeCoverage(t *testing.T) {
	doc := pwMutate(t, `"complete":false`, `"complete":true`)
	got, err := DecodeProviderResultWire([]byte(doc))
	if err != nil || !got.Complete || len(got.Gaps) != 1 {
		t.Fatalf("%v %+v", err, got)
	}
}
