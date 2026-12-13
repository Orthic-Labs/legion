package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ErrResultCanonical marks raw result JSON that cannot be canonicalised to the
// same bytes as Rust's rightkit-evidence-contracts canonical_digest.
var ErrResultCanonical = errors.New("result json is not canonicalisable")

// resultCanonMaxDepth matches serde_json's default recursion limit.
const resultCanonMaxDepth = 128

// canonicalResultDigest returns "sha256:<hex>" over canonicalResultJSON(raw),
// matching Rust canonical_digest for the same document.
func canonicalResultDigest(raw []byte) (string, error) {
	out, err := canonicalResultJSON(raw)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(out)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func canonicalResultJSON(raw []byte) ([]byte, error) {
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("%w: invalid UTF-8", ErrResultCanonical)
	}
	if err := rejectUnpairedEscapes(raw); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrResultCanonical, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrResultCanonical, err)
	}
	out, err := canonResultValue(dec, tok, 1)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: trailing data", ErrResultCanonical)
	}
	return out, nil
}

func canonResultValue(dec *json.Decoder, tok json.Token, depth int) ([]byte, error) {
	if depth > resultCanonMaxDepth {
		return nil, fmt.Errorf("%w: nesting exceeds %d", ErrResultCanonical, resultCanonMaxDepth)
	}
	switch t := tok.(type) {
	case nil:
		return []byte("null"), nil
	case bool:
		return strconv.AppendBool(nil, t), nil
	case string:
		return appendCanonString(nil, t), nil
	case json.Number:
		return canonResultNumber(t)
	case json.Delim:
		if t == '[' {
			return canonResultArray(dec, depth)
		}
		if t == '{' {
			return canonResultObject(dec, depth)
		}
	}
	return nil, fmt.Errorf("%w: unexpected token %v", ErrResultCanonical, tok)
}

func canonResultNumber(n json.Number) ([]byte, error) {
	s := n.String()
	if s != "-0" {
		if _, err := strconv.ParseUint(s, 10, 64); err == nil {
			return []byte(s), nil
		}
		if _, err := strconv.ParseInt(s, 10, 64); err == nil {
			return []byte(s), nil
		}
	}
	f, err := n.Float64()
	if err != nil {
		return nil, fmt.Errorf("%w: number outside finite f64 range", ErrResultCanonical)
	}
	mantissa, exponent, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
	exp, err := strconv.Atoi(exponent)
	if err != nil {
		return nil, ErrResultCanonical
	}
	if exp < -5 || exp > 15 {
		return []byte(fmt.Sprintf("%se%+d", mantissa, exp)), nil
	}
	value := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(value, ".") {
		value += ".0"
	}
	return []byte(value), nil
}

func canonResultArray(dec *json.Decoder, depth int) ([]byte, error) {
	out := []byte{'['}
	first := true
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrResultCanonical, err)
		}
		item, err := canonResultValue(dec, tok, depth+1)
		if err != nil {
			return nil, err
		}
		if !first {
			out = append(out, ',')
		}
		first = false
		out = append(out, item...)
	}
	if _, err := dec.Token(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrResultCanonical, err)
	}
	return append(out, ']'), nil
}

func canonResultObject(dec *json.Decoder, depth int) ([]byte, error) {
	members := map[string][]byte{}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrResultCanonical, err)
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("%w: non-string key", ErrResultCanonical)
		}
		if _, dup := members[key]; dup {
			return nil, fmt.Errorf("%w: duplicate key %q", ErrResultCanonical, key)
		}
		valTok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrResultCanonical, err)
		}
		val, err := canonResultValue(dec, valTok, depth+1)
		if err != nil {
			return nil, err
		}
		members[key] = val
	}
	if _, err := dec.Token(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrResultCanonical, err)
	}
	keys := make([]string, 0, len(members))
	for k := range members {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := []byte{'{'}
	for i, k := range keys {
		if i > 0 {
			out = append(out, ',')
		}
		out = appendCanonString(out, k)
		out = append(out, ':')
		out = append(out, members[k]...)
	}
	return append(out, '}'), nil
}

// CanonicalEvidenceDigest computes the RightKit canonical digest of an
// unambiguous evidence document, including sealed remediation plans.
func CanonicalEvidenceDigest(raw []byte) (string, error) {
	if err := ValidateEvidenceJSON(raw); err != nil {
		return "", err
	}
	return canonicalResultDigest(raw)
}
