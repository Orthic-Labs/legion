package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Sources mirrored here:
//   engine/crates/legion-audit/src/native_providers/security/common.rs digest and digest_json 4-12
//   engine/crates/legion-audit/src/native_providers/security/scanners.rs normalize 381, 412 and 417
//   engine/Cargo.toml:32 serde_json with preserve_order

// ShellDigestLimitations lists what the shell digest helpers do not prove.
var ShellDigestLimitations = []string{
	"a match proves only that the persisted digest agrees with the persisted raw record, not that ShellCheck ran",
	"the evidence digest is the rawFindingDigest repeated in evidence[0], Rust has no separate evidence hash",
	"floats, exponents, -0 and integers outside int64 and uint64 are refused because ryu formatting is not modelled",
	"the 127 level nesting limit mirrors serde_json recursion_limit and is not cross-checked against Rust output",
}

const (
	shellDigestMaxDepth = 127
	shellToolName       = "shellcheck"
)

var errShellDigestNumber = errors.New("number is not a plain int64 or uint64 integer")

// ShellCanonicalJSON re-serialises raw exactly like serde_json::to_string over
// a preserve_order Value: compact, keys in first-seen order with a duplicate
// key keeping its first position and last value, only quotes, backslashes and
// control characters escaped. It refuses input serde_json would reject or that
// needs float formatting.
func ShellCanonicalJSON(raw []byte) ([]byte, error) {
	if len(raw) == 0 || !json.Valid(raw) || !utf8.Valid(raw) {
		return nil, errors.New("raw is not valid UTF-8 JSON")
	}
	if err := rejectUnpairedEscapes(raw); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	out, err := shellCanonValue(dec, 0)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing data after raw record")
	}
	return out, nil
}

func shellCanonValue(dec *json.Decoder, depth int) ([]byte, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case nil:
		return []byte("null"), nil
	case bool:
		return []byte(strconv.FormatBool(t)), nil
	case string:
		return shellQuote(t), nil
	case json.Number:
		return shellCanonNumber(t.String())
	case json.Delim:
		if depth+1 > shellDigestMaxDepth {
			return nil, errors.New("raw nesting exceeds the serde_json recursion limit")
		}
		if t == '[' {
			return shellCanonArray(dec, depth+1)
		}
		return shellCanonObject(dec, depth+1)
	}
	return nil, fmt.Errorf("unexpected token %v", tok)
}

func shellCanonArray(dec *json.Decoder, depth int) ([]byte, error) {
	out := []byte{'['}
	for dec.More() {
		v, err := shellCanonValue(dec, depth)
		if err != nil {
			return nil, err
		}
		if len(out) > 1 {
			out = append(out, ',')
		}
		out = append(out, v...)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return append(out, ']'), nil
}

func shellCanonObject(dec *json.Decoder, depth int) ([]byte, error) {
	var keys []string
	vals := map[string][]byte{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := kt.(string)
		if !ok {
			return nil, errors.New("object key is not a string")
		}
		v, err := shellCanonValue(dec, depth)
		if err != nil {
			return nil, err
		}
		if _, seen := vals[key]; !seen {
			keys = append(keys, key)
		}
		vals[key] = v
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	out := []byte{'{'}
	for i, k := range keys {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, shellQuote(k)...)
		out = append(out, ':')
		out = append(out, vals[k]...)
	}
	return append(out, '}'), nil
}

func shellCanonNumber(s string) ([]byte, error) {
	if strings.ContainsAny(s, ".eE") || s == "-0" {
		return nil, errShellDigestNumber
	}
	if strings.HasPrefix(s, "-") {
		if _, err := strconv.ParseInt(s, 10, 64); err != nil {
			return nil, errShellDigestNumber
		}
	} else if _, err := strconv.ParseUint(s, 10, 64); err != nil {
		return nil, errShellDigestNumber
	}
	return []byte(s), nil
}

func shellQuote(s string) []byte {
	const hexDigits = "0123456789abcdef"
	out := make([]byte, 0, len(s)+2)
	out = append(out, '"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			out = append(out, '\\', '"')
		case c == '\\':
			out = append(out, '\\', '\\')
		case c == '\b':
			out = append(out, '\\', 'b')
		case c == '\f':
			out = append(out, '\\', 'f')
		case c == '\n':
			out = append(out, '\\', 'n')
		case c == '\r':
			out = append(out, '\\', 'r')
		case c == '\t':
			out = append(out, '\\', 't')
		case c < 0x20:
			out = append(out, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&15])
		default:
			out = append(out, c)
		}
	}
	return append(out, '"')
}

func shellSHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ShellRawDigest is digest_json(raw) for one ShellCheck record: the value of
// rawFindingDigest in source, evidence[0] and the ledger row.
func ShellRawDigest(raw []byte) (string, error) {
	canon, err := ShellCanonicalJSON(raw)
	if err != nil {
		return "", err
	}
	return shellSHA256(canon), nil
}

// ShellEvidenceDigest is the digest persisted as evidence[0].rawFindingDigest.
// Rust computes it once and repeats it, so it equals ShellRawDigest.
func ShellEvidenceDigest(raw []byte) (string, error) {
	return ShellRawDigest(raw)
}

// ShellCandidateID is digest_json([tool, base, ordinal, rawFindingDigest]) with
// tool fixed to shellcheck. base is the legacy base prefix, empty when unused.
func ShellCandidateID(base string, ordinal int, rawFindingDigest string) (string, error) {
	if ordinal < 0 {
		return "", errors.New("ordinal is negative")
	}
	var b []byte
	b = append(b, '[')
	b = append(b, shellQuote(shellToolName)...)
	b = append(b, ',')
	b = append(b, shellQuote(base)...)
	b = append(b, ',')
	b = strconv.AppendInt(b, int64(ordinal), 10)
	b = append(b, ',')
	b = append(b, shellQuote(rawFindingDigest)...)
	b = append(b, ']')
	return shellSHA256(b), nil
}

// ShellDigestAnchor is the persisted digest fields of one candidate. Raw is
// source.raw, RawFindingDigest is source.rawFindingDigest, EvidenceDigest is
// evidence[0].rawFindingDigest and CandidateID is id.
type ShellDigestAnchor struct {
	Raw              json.RawMessage
	RawFindingDigest string
	EvidenceDigest   string
	Base             string
	Ordinal          int
	CandidateID      string
}

// VerifyShellDigests re-derives every persisted digest from Raw and returns one
// message per disagreement, or nil when all agree. CandidateID is checked only
// when set. A derivation failure is returned as the sole message.
func VerifyShellDigests(a ShellDigestAnchor) []string {
	want, err := ShellRawDigest(a.Raw)
	if err != nil {
		return []string{"raw-not-digestible: " + err.Error()}
	}
	var out []string
	if a.RawFindingDigest != want {
		out = append(out, "raw-digest-differs")
	}
	if a.EvidenceDigest != want {
		out = append(out, "evidence-digest-differs")
	}
	if a.CandidateID != "" {
		id, err := ShellCandidateID(a.Base, a.Ordinal, want)
		if err != nil {
			out = append(out, "candidate-id-underivable: "+err.Error())
		} else if a.CandidateID != id {
			out = append(out, "candidate-id-differs")
		}
	}
	return out
}
