package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func digestOf(canonical string) string {
	sum := sha256.Sum256([]byte(canonical))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestInventoryTupleBytes(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{
			"defaults filled and keys sorted",
			`{"entries":[{"sourceFile":true,"path":"a.go","digest":"sha256:ab"},{"path":"x"}],"generation":"g","digest":"DIGEST","repositoryId":"r","schemaVersion":1}`,
			`[1,"r","g",[` +
				`{"dependencies":[],"digest":"sha256:ab","packageScripts":[],"path":"a.go","sourceFile":true,"symbols":[]},` +
				`{"dependencies":[],"digest":null,"packageScripts":[],"path":"x","sourceFile":false,"symbols":[]}]]`,
		},
		{
			"explicit lists and null digest",
			`{"schemaVersion":1,"repositoryId":"r","generation":"g","digest":"DIGEST","entries":[{"path":"package.json","symbols":["s"],"dependencies":["a","b"],"packageScripts":["build"],"sourceFile":false,"digest":null}]}`,
			`[1,"r","g",[{"dependencies":["a","b"],"digest":null,"packageScripts":["build"],"path":"package.json","sourceFile":false,"symbols":["s"]}]]`,
		},
		{
			"empty entries",
			`{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[],"digest":"DIGEST"}`,
			`[1,"r","g",[]]`,
		},
		{
			"whitespace ignored",
			" {\n\t\"schemaVersion\" : 1 , \"repositoryId\":\"r\",\"generation\":\"g\",\"entries\":[ ],\"digest\":\"DIGEST\"}\n",
			`[1,"r","g",[]]`,
		},
		{
			"raw unicode and no html or line separator escapes",
			"{\"schemaVersion\":1,\"repositoryId\":\"ré\U0001F600  <>&/\",\"generation\":\"g\",\"entries\":[],\"digest\":\"DIGEST\"}",
			"[1,\"ré\U0001F600  <>&/\",\"g\",[]]",
		},
		{
			"escaped unicode normalizes",
			`{"schemaVersion":1,"repositoryId":"ré😀 <&\/","generation":"g","entries":[],"digest":"DIGEST"}`,
			"[1,\"ré\U0001F600 <&/\",\"g\",[]]",
		},
		{
			"control escapes",
			`{"schemaVersion":1,"repositoryId":"\u0001\u001F\n\t\b\f\r\"\\\u007f","generation":"g","entries":[],"digest":"DIGEST"}`,
			"[1,\"\\u0001\\u001f\\n\\t\\b\\f\\r\\\"\\\\\u007f\",\"g\",[]]",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := strings.ReplaceAll(tc.in, "DIGEST", digestOf(tc.want))
			if err := verifyInventoryDigest([]byte(in), digestOf(tc.want)); err != nil {
				t.Fatalf("verify: %v", err)
			}
		})
	}
}

func TestInventoryEscapedAndRawAgree(t *testing.T) {
	raw := "{\"schemaVersion\":1,\"repositoryId\":\"é\U0001F600\",\"generation\":\"g\",\"entries\":[{\"path\":\"é.go\"}],\"digest\":\"D\"}"
	esc := `{"schemaVersion":1,"repositoryId":"\u00e9\ud83d\ude00","generation":"g","entries":[{"path":"é.go"}],"digest":"D"}`
	want := digestOf("[1,\"é\U0001F600\",\"g\",[{\"dependencies\":[],\"digest\":null,\"packageScripts\":[],\"path\":\"é.go\",\"sourceFile\":false,\"symbols\":[]}]]")
	for name, in := range map[string]string{"raw": raw, "escaped": esc} {
		in = strings.Replace(in, `"D"`, `"`+want+`"`, 1)
		if err := verifyInventoryDigest([]byte(in), want); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestVerifyInventoryDigestTamper(t *testing.T) {
	canonical := `[1,"r","g",[{"dependencies":["a"],"digest":"sha256:ab","packageScripts":[],"path":"a.go","sourceFile":true,"symbols":[]}]]`
	good := digestOf(canonical)
	build := func(repo, gen, path, dep, entryDigest, envDigest string) string {
		return `{"schemaVersion":1,"repositoryId":"` + repo + `","generation":"` + gen +
			`","entries":[{"path":"` + path + `","dependencies":["` + dep + `"],"sourceFile":true,"digest":"` + entryDigest +
			`"}],"digest":"` + envDigest + `"}`
	}
	if err := verifyInventoryDigest([]byte(build("r", "g", "a.go", "a", "sha256:ab", good)), good); err != nil {
		t.Fatalf("baseline: %v", err)
	}
	cases := map[string]string{
		"repository":    build("r2", "g", "a.go", "a", "sha256:ab", good),
		"generation":    build("r", "g2", "a.go", "a", "sha256:ab", good),
		"path":          build("r", "g", "b.go", "a", "sha256:ab", good),
		"dependency":    build("r", "g", "a.go", "b", "sha256:ab", good),
		"entry digest":  build("r", "g", "a.go", "a", "sha256:ac", good),
		"envelope only": build("r", "g", "a.go", "a", "sha256:ab", digestOf("x")),
		"empty digest":  build("r", "g", "a.go", "a", "sha256:ab", ""),
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			err := verifyInventoryDigest([]byte(in), good)
			if !errors.Is(err, ErrInventoryDigest) {
				t.Fatalf("got %v, want ErrInventoryDigest", err)
			}
		})
	}
}

func TestVerifyInventoryDigestExpectedMismatch(t *testing.T) {
	good := digestOf(`[1,"r","g",[]]`)
	in := `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[],"digest":"` + good + `"}`
	if err := verifyInventoryDigest([]byte(in), good); err != nil {
		t.Fatalf("baseline: %v", err)
	}
	other := digestOf("other")
	for name, expected := range map[string]string{
		"other":     other,
		"empty":     "",
		"no prefix": strings.TrimPrefix(good, "sha256:"),
		"uppercase": "sha256:" + strings.ToUpper(strings.TrimPrefix(good, "sha256:")),
	} {
		t.Run(name, func(t *testing.T) {
			if err := verifyInventoryDigest([]byte(in), expected); !errors.Is(err, ErrInventoryDigest) {
				t.Fatalf("got %v, want ErrInventoryDigest", err)
			}
		})
	}
	forged := strings.Replace(in, good, other, 1)
	if err := verifyInventoryDigest([]byte(forged), other); !errors.Is(err, ErrInventoryDigest) {
		t.Fatalf("self-consistent forged digest accepted: %v", err)
	}
}

func TestVerifyInventoryDigestRejectsMalformed(t *testing.T) {
	const tail = `"generation":"g","entries":[],"digest":"d"}`
	cases := map[string]string{
		"empty":                "",
		"not object":           `[]`,
		"unknown envelope":     `{"schemaVersion":1,"repositoryId":"r",` + tail[:len(tail)-1] + `,"extra":1}`,
		"unknown entry":        `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"a","extra":1}],"digest":"d"}`,
		"missing digest":       `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[]}`,
		"missing entries":      `{"schemaVersion":1,"repositoryId":"r","generation":"g","digest":"d"}`,
		"schema 2":             `{"schemaVersion":2,"repositoryId":"r",` + tail,
		"schema float":         `{"schemaVersion":1.0,"repositoryId":"r",` + tail,
		"schema string":        `{"schemaVersion":"1","repositoryId":"r",` + tail,
		"blank repository":     `{"schemaVersion":1,"repositoryId":" ",` + tail,
		"digest null":          `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[],"digest":null}`,
		"duplicate envelope":   `{"schemaVersion":1,"repositoryId":"r",` + tail[:len(tail)-1] + `,"digest":"e"}`,
		"duplicate entry key":  `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"a","path":"b"}],"digest":"d"}`,
		"missing path":         `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{}],"digest":"d"}`,
		"non canonical path":   `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"a/../b"}],"digest":"d"}`,
		"unsorted entries":     `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"b"},{"path":"a"}],"digest":"d"}`,
		"duplicate paths":      `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"a"},{"path":"a"}],"digest":"d"}`,
		"unsorted list":        `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"a","symbols":["b","a"]}],"digest":"d"}`,
		"symbols null":         `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"a","symbols":null}],"digest":"d"}`,
		"dependency number":    `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"a","dependencies":[1]}],"digest":"d"}`,
		"sourceFile string":    `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"a","sourceFile":"true"}],"digest":"d"}`,
		"entry digest number":  `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"a","digest":1}],"digest":"d"}`,
		"trailing data":        `{"schemaVersion":1,"repositoryId":"r",` + tail + ` {}`,
		"truncated":            `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[`,
		"invalid utf8":         "{\"schemaVersion\":1,\"repositoryId\":\"\xff\"," + tail,
		"lone high surrogate":  `{"schemaVersion":1,"repositoryId":"\ud800",` + tail,
		"lone low surrogate":   `{"schemaVersion":1,"repositoryId":"\udc00",` + tail,
		"high then non low":    `{"schemaVersion":1,"repositoryId":"\ud800A",` + tail,
		"high then high":       `{"schemaVersion":1,"repositoryId":"\ud800\ud800",` + tail,
		"high then plain":      `{"schemaVersion":1,"repositoryId":"\ud800A",` + tail,
		"reversed pair":        `{"schemaVersion":1,"repositoryId":"\ude00\ud83d",` + tail,
		"lone surrogate key":   `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"a","\ud800":1}],"digest":"d"}`,
		"lone surrogate entry": `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[{"path":"a\udc00"}],"digest":"d"}`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if err := verifyInventoryDigest([]byte(in), digestOf(in)); err == nil {
				t.Fatalf("accepted %q", in)
			}
		})
	}
}

func TestEscapedBackslashBeforeUIsNotAnEscape(t *testing.T) {
	canonical := `[1,"a\\ud800","g",[]]`
	want := digestOf(canonical)
	in := `{"schemaVersion":1,"repositoryId":"a\\ud800","generation":"g","entries":[],"digest":"` + want + `"}`
	if err := verifyInventoryDigest([]byte(in), want); err != nil {
		t.Fatalf("escaped backslash rejected: %v", err)
	}
}
