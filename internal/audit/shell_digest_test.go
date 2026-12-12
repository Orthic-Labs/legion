package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func sumOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestShellCanonicalJSON(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"order and spacing": {` { "z" : 1 , "a" : [ true , null , "x" ] , "m" : { } } `, `{"z":1,"a":[true,null,"x"],"m":{}}`},
		"duplicate key":     {`{"a":1,"b":2,"a":3}`, `{"a":3,"b":2}`},
		"escapes":           {`{"k":"<>&/\u0001\u007f é\b\f\n\r\t\"\\A"}`, "{\"k\":\"<>&/\\u0001\x7f é\\b\\f\\n\\r\\t\\\"\\\\A\"}"},
		"integers":          {`[0,-1,18446744073709551615,-9223372036854775808]`, `[0,-1,18446744073709551615,-9223372036854775808]`},
		"scalar":            {`"x"`, `"x"`},
	}
	for name, c := range cases {
		got, err := ShellCanonicalJSON([]byte(c.in))
		if err != nil || string(got) != c.want {
			t.Errorf("%s: got %q, %v want %q", name, got, err, c.want)
		}
	}
}

func TestShellCanonicalJSONRefuses(t *testing.T) {
	deep := func(n int) string { return strings.Repeat("[", n) + strings.Repeat("]", n) }
	if _, err := ShellCanonicalJSON([]byte(deep(127))); err != nil {
		t.Errorf("depth 127: %v", err)
	}
	cases := map[string]string{
		"empty":          ``,
		"float":          `{"a":1.5}`,
		"whole float":    `{"a":1.0}`,
		"exponent":       `{"a":1e2}`,
		"negative zero":  `{"a":-0}`,
		"uint overflow":  `{"a":18446744073709551616}`,
		"int underflow":  `{"a":-9223372036854775809}`,
		"lone surrogate": `{"a":"\ud800"}`,
		"invalid utf8":   "{\"a\":\"\xff\"}",
		"trailing":       `{"a":1} {}`,
		"too deep":       deep(128),
	}
	for name, in := range cases {
		if _, err := ShellCanonicalJSON([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestShellDigests(t *testing.T) {
	raw := `{"file":"a.sh","line":3,"code":2086,"level":"info","message":"Double quote <x>"}`
	canon := `{"file":"a.sh","line":3,"code":2086,"level":"info","message":"Double quote <x>"}`
	got, err := ShellRawDigest([]byte(" " + raw + "\n"))
	if err != nil || got != sumOf(canon) {
		t.Fatalf("raw digest %q, %v", got, err)
	}
	ev, _ := ShellEvidenceDigest([]byte(raw))
	if ev != got {
		t.Fatal("evidence digest differs from raw digest")
	}
	id, err := ShellCandidateID("sub", 7, got)
	if err != nil || id != sumOf(`["shellcheck","sub",7,"`+got+`"]`) {
		t.Fatalf("candidate id %q, %v", id, err)
	}
	if _, err := ShellCandidateID("", -1, got); err == nil {
		t.Fatal("negative ordinal accepted")
	}
}

func TestVerifyShellDigests(t *testing.T) {
	raw := []byte(`{"file":"a.sh","line":3,"code":2086}`)
	d, _ := ShellRawDigest(raw)
	id, _ := ShellCandidateID("", 2, d)
	ok := ShellDigestAnchor{Raw: raw, RawFindingDigest: d, EvidenceDigest: d, Ordinal: 2, CandidateID: id}
	if m := VerifyShellDigests(ok); m != nil {
		t.Fatalf("good anchor: %v", m)
	}
	bad := map[string]func(*ShellDigestAnchor){
		"raw-digest-differs":      func(a *ShellDigestAnchor) { a.RawFindingDigest = sumOf("x") },
		"evidence-digest-differs": func(a *ShellDigestAnchor) { a.EvidenceDigest = sumOf("x") },
		"candidate-id-differs":    func(a *ShellDigestAnchor) { a.Ordinal = 3 },
		"raw-not-digestible":      func(a *ShellDigestAnchor) { a.Raw = []byte(`{"line":1.5}`) },
	}
	for want, mutate := range bad {
		a := ok
		mutate(&a)
		m := VerifyShellDigests(a)
		if len(m) == 0 || !strings.HasPrefix(m[0], want) {
			t.Errorf("%s: got %v", want, m)
		}
	}
	noID := ok
	noID.CandidateID = ""
	noID.Ordinal = 99
	if m := VerifyShellDigests(noID); m != nil {
		t.Errorf("unset candidate id checked: %v", m)
	}
}
