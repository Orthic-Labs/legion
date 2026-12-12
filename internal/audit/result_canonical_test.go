package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestCanonicalResultJSONSortsAndCompacts(t *testing.T) {
	raw := []byte(" {\"b\" : \"x\\u0001\\n\\u00e9\\/\", \"a\": [1, -2, true, null, {\"z\":18446744073709551615,\"y\":{}}], \"\\u00e9\":0, \"B\":[]} ")
	want := "{\"B\":[],\"a\":[1,-2,true,null,{\"y\":{},\"z\":18446744073709551615}],\"b\":\"x\\u0001\\né/\",\"é\":0}"
	got, err := canonicalResultJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestCanonicalResultDigestIsSha256OfCanonicalBytes(t *testing.T) {
	got, err := canonicalResultDigest([]byte(`{"b":1,"a":2}`))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(`{"a":2,"b":1}`))
	if want := "sha256:" + hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	same, err := canonicalResultDigest([]byte("{\n \"a\":2,\"b\":1}"))
	if err != nil || same != got {
		t.Fatalf("key order or whitespace changed the digest: %v %s", err, same)
	}
}

func TestCanonicalResultJSONMatchesInventoryTuple(t *testing.T) {
	digest := "sha256:abc"
	doc := &inventoryDoc{RepositoryID: "r\"1", Generation: "g\t", Entries: []inventoryEntryDoc{
		{Path: "a.sh", Symbols: []string{"f"}, Dependencies: []string{}, PackageScripts: []string{"x\u0007"}, SourceFile: true, Digest: &digest},
		{Path: "b", Symbols: []string{}, Dependencies: []string{"d"}, PackageScripts: []string{}},
	}}
	raw := `[1,"r\"1","g\t",[` +
		`{"symbols":["f"],"sourceFile":true,"path":"a.sh","packageScripts":["x\u0007"],"digest":"sha256:abc","dependencies":[]},` +
		`{"sourceFile":false,"symbols":[],"path":"b","packageScripts":[],"digest":null,"dependencies":["d"]}]]`
	got, err := canonicalResultJSON([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if want := canonicalInventoryTuple(doc); string(got) != string(want) {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestCanonicalResultJSONRefuses(t *testing.T) {
	deep := strings.Repeat("[", resultCanonMaxDepth+1) + strings.Repeat("]", resultCanonMaxDepth+1)
	cases := map[string]string{
		"overflow":        `{"n":1e400}`,
		"leading zero":    `{"a":01}`,
		"duplicate key":   `{"a":1,"a":2}`,
		"lone high":       `{"a":"\ud800"}`,
		"lone low":        `{"a":"\udc00"}`,
		"lone high key":   `{"\ud800":1}`,
		"trailing data":   `{"a":1} {}`,
		"trailing comma":  `{"a":1,}`,
		"unterminated":    `{"a":[1,2}`,
		"empty":           ``,
		"invalid utf8":    "{\"a\":\"\xff\"}",
		"too deep":        deep,
		"bare word":       `nope`,
		"nonstring key":   `{1:2}`,
		"truncated array": `[1,`,
	}
	for name, raw := range cases {
		if _, err := canonicalResultJSON([]byte(raw)); !errors.Is(err, ErrResultCanonical) {
			t.Errorf("%s: want ErrResultCanonical, got %v", name, err)
		}
		if d, err := canonicalResultDigest([]byte(raw)); err == nil || d != "" {
			t.Errorf("%s: digest must fail closed, got %q %v", name, d, err)
		}
	}
}

func TestCanonicalResultJSONAcceptsBoundaryIntegersAndPairs(t *testing.T) {
	got, err := canonicalResultJSON([]byte(`["\ud83d\ude00",-9223372036854775808,0,"\u007f"]`))
	if err != nil {
		t.Fatal(err)
	}
	if want := "[\"😀\",-9223372036854775808,0,\"\x7f\"]"; string(got) != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if _, err := canonicalResultJSON([]byte(`null`)); err != nil {
		t.Fatal(err)
	}
}

func TestResultFloatFormat(t *testing.T) {
	got, err := canonicalResultJSON([]byte(`[1.5,1.0,1e2,-0,1e-5,1e-6,1e15,1e16,18446744073709551616]`))
	if err != nil || string(got) != `[1.5,1.0,100.0,-0.0,0.00001,1e-6,1000000000000000.0,1e+16,1.8446744073709552e+19]` {
		t.Fatalf("%s %v", got, err)
	}
}
