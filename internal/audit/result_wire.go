package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrResultWire marks JSON that Rust's rightkit-evidence-contracts 0.1.1
// ProviderResult (src/provider.rs, #[serde(deny_unknown_fields)]) would refuse.
var ErrResultWire = errors.New("provider result wire is invalid")

// ProviderResultWire is the strictly decoded shape of a Rust ProviderResult.
// It decodes and shape-checks only: no coverage arithmetic, no digest and no
// receipt authentication (other owners).
type ProviderResultWire struct {
	ProviderID  string
	Applicable  bool
	Required    bool
	Status      string // ok | complete | partial | failed | cancelled
	Complete    bool
	Gaps        []string // top-level coverage_gaps
	Degradation []string
	Findings    []FindingRefWire
	// Coverage is the verbatim JSON of the coverage object, nil when the
	// field is absent or null (Rust Option<Coverage>).
	Coverage json.RawMessage
	// HasExecutionReceipt reports details.executionReceipt; ExecutionReceipt is
	// its verbatim JSON.
	HasExecutionReceipt bool
	ExecutionReceipt    json.RawMessage
	// Raw is a copy of the input.
	Raw []byte
	// StrippedRaw is Raw with details.executionReceipt removed, equal in shape
	// to Rust ResponseHost::result_without_receipt serialised: an absent
	// coverage is written as null, because Rust serialises None as null. Member
	// values are byte-verbatim; members are sorted; no insignificant whitespace.
	StrippedRaw []byte
}

// FindingRefWire is Rust FindingRef.
type FindingRefWire struct {
	ID       string
	Severity string
}

var pwTopFields = map[string]bool{
	"schema_version": true, "provider": true, "applicable": true, "required": true,
	"status": true, "complete": true, "coverage": true, "findings": true,
	"coverage_gaps": true, "degradation": true, "details": true,
}

// pwTopRequired is every field except coverage: serde fills a missing
// Option field with None.
var pwTopRequired = []string{
	"schema_version", "provider", "applicable", "required", "status", "complete",
	"findings", "coverage_gaps", "degradation", "details",
}

func pwErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrResultWire, fmt.Sprintf(format, args...))
}

// DecodeProviderResultWire strictly decodes raw as a Rust ProviderResult.
// Field names are exact and case-sensitive snake_case, as the Rust struct has
// no rename_all.
func DecodeProviderResultWire(raw []byte) (*ProviderResultWire, error) {
	if err := pwScanDocument(raw); err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, pwErr("result is not an object")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return nil, pwErr("%v", err)
	}
	for k := range fields {
		if !pwTopFields[k] {
			return nil, pwErr("unknown field %q", k)
		}
	}
	for _, k := range pwTopRequired {
		if _, ok := fields[k]; !ok {
			return nil, pwErr("missing field %q", k)
		}
	}

	out := &ProviderResultWire{Raw: append([]byte(nil), raw...)}
	version, err := pwUint(fields["schema_version"], 32)
	if err != nil || version != 1 {
		return nil, pwErr("schema_version must be 1")
	}
	if out.ProviderID, err = pwID(fields["provider"]); err != nil {
		return nil, pwErr("provider: %v", err)
	}
	if out.Applicable, err = pwBool(fields["applicable"]); err != nil {
		return nil, pwErr("applicable: %v", err)
	}
	if out.Required, err = pwBool(fields["required"]); err != nil {
		return nil, pwErr("required: %v", err)
	}
	if out.Complete, err = pwBool(fields["complete"]); err != nil {
		return nil, pwErr("complete: %v", err)
	}
	status, err := pwString(fields["status"])
	if err != nil {
		return nil, pwErr("status: %v", err)
	}
	switch status {
	case "ok", "complete", "partial", "failed", "cancelled":
		out.Status = status
	default:
		return nil, pwErr("status %q is not a ProviderStatus", status)
	}
	if out.Gaps, err = pwStringArray(fields["coverage_gaps"]); err != nil {
		return nil, pwErr("coverage_gaps: %v", err)
	}
	if out.Degradation, err = pwStringArray(fields["degradation"]); err != nil {
		return nil, pwErr("degradation: %v", err)
	}
	if out.Findings, err = pwFindings(fields["findings"]); err != nil {
		return nil, pwErr("findings: %v", err)
	}

	coverage, hasCoverage := fields["coverage"]
	if hasCoverage && !bytes.Equal(coverage, []byte("null")) {
		if err := pwCoverageShape(coverage); err != nil {
			return nil, pwErr("coverage: %v", err)
		}
		out.Coverage = append(json.RawMessage(nil), coverage...)
	}

	detailsRaw := fields["details"]
	if len(detailsRaw) == 0 || detailsRaw[0] != '{' {
		return nil, pwErr("details must be an object")
	}
	var details map[string]json.RawMessage
	if err := json.Unmarshal(detailsRaw, &details); err != nil {
		return nil, pwErr("details: %v", err)
	}
	if receipt, ok := details["executionReceipt"]; ok {
		out.HasExecutionReceipt = true
		out.ExecutionReceipt = append(json.RawMessage(nil), receipt...)
		delete(details, "executionReceipt")
	}

	stripped := make(map[string]json.RawMessage, len(fields))
	for k, v := range fields {
		stripped[k] = v
	}
	stripped["details"] = pwMarshalObject(details)
	if !hasCoverage {
		stripped["coverage"] = json.RawMessage("null")
	}
	out.StrippedRaw = pwMarshalObject(stripped)
	return out, nil
}

// ValidateEvidenceJSON checks JSON before a command decodes its wire schema.
// Callers must enforce size and field policy separately.
func ValidateEvidenceJSON(raw []byte) error { return pwScanDocument(raw) }

// pwScanDocument refuses what serde_json refuses or silently merges before
// any field decoding: invalid UTF-8, lone surrogate escapes, duplicate object
// keys at any depth, nesting over 128, trailing data.
func pwScanDocument(raw []byte) error {
	if !utf8.Valid(raw) {
		return pwErr("invalid UTF-8")
	}
	if err := rejectUnpairedEscapes(raw); err != nil {
		return pwErr("%v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return pwErr("%v", err)
	}
	if err := pwScanValue(dec, tok, 1); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return pwErr("trailing data")
	}
	return nil
}

func pwScanValue(dec *json.Decoder, tok json.Token, depth int) error {
	if depth > resultCanonMaxDepth {
		return pwErr("nesting exceeds %d", resultCanonMaxDepth)
	}
	if n, ok := tok.(json.Number); ok {
		if _, err := n.Float64(); err != nil {
			return pwErr("number outside finite range")
		}
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '[':
		for dec.More() {
			t, err := dec.Token()
			if err != nil {
				return pwErr("%v", err)
			}
			if err := pwScanValue(dec, t, depth+1); err != nil {
				return err
			}
		}
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return pwErr("%v", err)
			}
			key, isString := kt.(string)
			if !isString {
				return pwErr("non-string key")
			}
			if seen[key] {
				return pwErr("duplicate key %q", key)
			}
			seen[key] = true
			vt, err := dec.Token()
			if err != nil {
				return pwErr("%v", err)
			}
			if err := pwScanValue(dec, vt, depth+1); err != nil {
				return err
			}
		}
	default:
		return pwErr("unexpected delimiter %v", delim)
	}
	if _, err := dec.Token(); err != nil {
		return pwErr("%v", err)
	}
	return nil
}

func pwBool(raw json.RawMessage) (bool, error) {
	switch string(raw) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, errors.New("not a boolean")
}

func pwString(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", errors.New("not a string")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", err
	}
	return s, nil
}

// pwID mirrors rightkit id_type!: non-blank, no control characters.
func pwID(raw json.RawMessage) (string, error) {
	s, err := pwString(raw)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(s) == "" || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", errors.New("must be non-empty UTF-8 without control characters")
	}
	return s, nil
}

// pwUint accepts only a plain base-10 unsigned integer, as serde_json does for
// u32/u64 (fractions, exponents, signs and strings are refused).
func pwUint(raw json.RawMessage, bits int) (uint64, error) {
	if len(raw) == 0 || raw[0] < '0' || raw[0] > '9' {
		return 0, errors.New("not an unsigned integer")
	}
	return strconv.ParseUint(string(raw), 10, bits)
}

func pwStringArray(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || raw[0] != '[' {
		return nil, errors.New("not an array")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(items))
	for i, item := range items {
		s, err := pwString(item)
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", i, err)
		}
		out = append(out, s)
	}
	return out, nil
}

func pwObject(raw json.RawMessage, allowed []string) (map[string]json.RawMessage, error) {
	if len(raw) == 0 || raw[0] != '{' {
		return nil, errors.New("not an object")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(allowed))
	for _, k := range allowed {
		known[k] = true
	}
	for k := range m {
		if !known[k] {
			return nil, fmt.Errorf("unknown field %q", k)
		}
	}
	for _, k := range allowed {
		if _, ok := m[k]; !ok {
			return nil, fmt.Errorf("missing field %q", k)
		}
	}
	return m, nil
}

func pwFindings(raw json.RawMessage) ([]FindingRefWire, error) {
	if len(raw) == 0 || raw[0] != '[' {
		return nil, errors.New("not an array")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	out := make([]FindingRefWire, 0, len(items))
	for i, item := range items {
		m, err := pwObject(item, []string{"id", "severity"})
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", i, err)
		}
		id, err := pwID(m["id"])
		if err != nil {
			return nil, fmt.Errorf("item %d id: %w", i, err)
		}
		severity, err := pwString(m["severity"])
		if err != nil {
			return nil, fmt.Errorf("item %d severity: %w", i, err)
		}
		out = append(out, FindingRefWire{ID: id, Severity: severity})
	}
	return out, nil
}

// pwCoverageShape checks only the Rust Coverage struct shape. It does not
// judge completeness or the denominator.
func pwCoverageShape(raw json.RawMessage) error {
	m, err := pwObject(raw, []string{"denominator_digest", "expected", "examined", "gaps"})
	if err != nil {
		return err
	}
	if _, err := pwString(m["denominator_digest"]); err != nil {
		return fmt.Errorf("denominator_digest: %w", err)
	}
	if _, err := pwUint(m["expected"], 64); err != nil {
		return fmt.Errorf("expected: %w", err)
	}
	if _, err := pwUint(m["examined"], 64); err != nil {
		return fmt.Errorf("examined: %w", err)
	}
	if _, err := pwStringArray(m["gaps"]); err != nil {
		return fmt.Errorf("gaps: %w", err)
	}
	return nil
}

// pwMarshalObject writes members sorted by key with verbatim values. It avoids
// json.Marshal on RawMessage, which would HTML-escape the values.
func pwMarshalObject(m map[string]json.RawMessage) json.RawMessage {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out bytes.Buffer
	out.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			out.WriteByte(',')
		}
		var kb bytes.Buffer
		enc := json.NewEncoder(&kb)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(k)
		out.Write(bytes.TrimRight(kb.Bytes(), "\n"))
		out.WriteByte(':')
		out.Write(m[k])
	}
	out.WriteByte('}')
	return out.Bytes()
}
