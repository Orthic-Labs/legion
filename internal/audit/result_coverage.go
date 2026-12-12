package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ResultCoverage mirrors Coverage in rightkit-evidence-contracts 0.1.1
// (src/provider.rs). Its JSON keys are snake_case (no rename_all), all four are
// required and unknown keys are refused (deny_unknown_fields).
type ResultCoverage struct {
	DenominatorDigest string
	Expected          uint64
	Examined          uint64
	Gaps              []string
}

// Complete requires expected > 0, no gaps and examined == expected. This is
// stricter than the contract's examined >= expected: the Rust native executor
// (execution.rs:1416-1426) rejects overcount, so exact equality is required.
func (c ResultCoverage) Complete() bool {
	return c.Expected > 0 && len(c.Gaps) == 0 && c.Examined == c.Expected
}

// CoverageExpectation is the denominator the caller derived independently of the
// result (its own digest and item count). This package computes neither.
type CoverageExpectation struct {
	DenominatorDigest string
	Expected          uint64
}

// DecodeResultCoverage strictly decodes the raw JSON of ProviderResult.coverage.
// An empty input or JSON null is Option::None and returns present=false. Any
// other value must be an object with exactly denominator_digest (string),
// expected and examined (non-negative integers fitting u64) and gaps (array of
// strings); duplicate keys, unknown keys, missing keys, wrong types, invalid
// UTF-8 and trailing data are errors.
func DecodeResultCoverage(raw []byte) (cov ResultCoverage, present bool, err error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return ResultCoverage{}, false, nil
	}
	if !utf8.Valid(raw) {
		return ResultCoverage{}, true, errors.New("coverage is not valid UTF-8")
	}
	if err := rejectUnpairedEscapes(raw); err != nil {
		return ResultCoverage{}, true, fmt.Errorf("coverage has invalid escape: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return ResultCoverage{}, true, fmt.Errorf("decode coverage: %w", err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return ResultCoverage{}, true, errors.New("coverage is not an object or null")
	}
	fields := map[string]json.RawMessage{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return ResultCoverage{}, true, fmt.Errorf("decode coverage: %w", err)
		}
		key, ok := kt.(string)
		if !ok {
			return ResultCoverage{}, true, errors.New("coverage key is not a string")
		}
		switch key {
		case "denominator_digest", "expected", "examined", "gaps":
		default:
			return ResultCoverage{}, true, fmt.Errorf("coverage has unknown field %q", key)
		}
		if _, dup := fields[key]; dup {
			return ResultCoverage{}, true, fmt.Errorf("coverage has duplicate field %q", key)
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return ResultCoverage{}, true, fmt.Errorf("decode coverage field %q: %w", key, err)
		}
		fields[key] = bytes.TrimSpace(val)
	}
	if _, err := dec.Token(); err != nil {
		return ResultCoverage{}, true, fmt.Errorf("decode coverage: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return ResultCoverage{}, true, errors.New("trailing data after coverage")
	}
	for _, key := range []string{"denominator_digest", "expected", "examined", "gaps"} {
		if _, ok := fields[key]; !ok {
			return ResultCoverage{}, true, fmt.Errorf("coverage is missing field %q", key)
		}
	}
	dg := fields["denominator_digest"]
	if len(dg) == 0 || dg[0] != '"' || json.Unmarshal(dg, &cov.DenominatorDigest) != nil {
		return ResultCoverage{}, true, errors.New("coverage denominator_digest is not a string")
	}
	if cov.Expected, err = coverageUint(fields["expected"]); err != nil {
		return ResultCoverage{}, true, fmt.Errorf("coverage expected: %w", err)
	}
	if cov.Examined, err = coverageUint(fields["examined"]); err != nil {
		return ResultCoverage{}, true, fmt.Errorf("coverage examined: %w", err)
	}
	gaps := fields["gaps"]
	if len(gaps) == 0 || gaps[0] != '[' {
		return ResultCoverage{}, true, errors.New("coverage gaps is not an array")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(gaps, &items); err != nil {
		return ResultCoverage{}, true, fmt.Errorf("coverage gaps: %w", err)
	}
	cov.Gaps = make([]string, 0, len(items))
	for i, item := range items {
		item = bytes.TrimSpace(item)
		var gap string
		if len(item) == 0 || item[0] != '"' || json.Unmarshal(item, &gap) != nil {
			return ResultCoverage{}, true, fmt.Errorf("coverage gaps item %d is not a string", i)
		}
		cov.Gaps = append(cov.Gaps, gap)
	}
	return cov, true, nil
}

func coverageUint(raw json.RawMessage) (uint64, error) {
	if len(raw) == 0 || raw[0] < '0' || raw[0] > '9' {
		return 0, errors.New("expected unsigned integer")
	}
	v, err := strconv.ParseUint(string(raw), 10, 64)
	if err != nil {
		return 0, errors.New("expected unsigned integer in u64 range")
	}
	return v, nil
}

// ValidateResultCoverage checks a ProviderResult's raw coverage against the
// result's own fields and an independently derived denominator. It reports
// every problem and returns nil only when all hold:
//
//   - the coverage decodes strictly (see DecodeResultCoverage);
//   - complete requires status "ok" or "complete", no coverageGaps, present
//     coverage that is Complete(), and a non-zero expected count (the Rust
//     ProviderResult::validate rule);
//   - when coverage is present it binds exactly: a non-blank expectation digest
//     equal to coverage.denominator_digest, and expectation.Expected equal to
//     coverage.expected. Complete results always need a present coverage, so
//     always get this binding. An incomplete result with no coverage has
//     nothing to bind and passes this check, which proves no coverage.
//
// Limits: structural only. It does not compute or verify the denominator
// digest or count, prove that any item was examined, authenticate the result,
// or check findings, receipts or the other ProviderResult fields. nil is not
// evidence of execution.
func ValidateResultCoverage(rawCoverage []byte, complete bool, status string, resultGaps []string, want CoverageExpectation) error {
	var problems []error
	cov, present, err := DecodeResultCoverage(rawCoverage)
	if err != nil {
		problems = append(problems, err)
		present = false
	}
	if complete {
		if status != "ok" && status != "complete" {
			problems = append(problems, fmt.Errorf("complete result has status %q", status))
		}
		if len(resultGaps) > 0 {
			problems = append(problems, fmt.Errorf("complete result has coverage gaps: %v", resultGaps))
		}
		switch {
		case err != nil:
		case !present:
			problems = append(problems, errors.New("complete result has no coverage"))
		case !cov.Complete():
			problems = append(problems, errors.New("complete requires proven coverage: expected > 0, no gaps and examined == expected"))
		}
	}
	if present {
		if cov.Examined > cov.Expected {
			problems = append(problems, fmt.Errorf("coverage examined %d exceeds expected %d", cov.Examined, cov.Expected))
		}
		switch {
		case strings.TrimSpace(want.DenominatorDigest) == "":
			problems = append(problems, errors.New("expected denominator digest is blank"))
		case strings.TrimSpace(cov.DenominatorDigest) == "":
			problems = append(problems, errors.New("coverage denominator digest is blank"))
		case cov.DenominatorDigest != want.DenominatorDigest:
			problems = append(problems, errors.New("coverage denominator digest does not match expected"))
		}
		if complete && want.Expected == 0 {
			problems = append(problems, errors.New("expected denominator count is zero for a complete result"))
		}
		if cov.Expected != want.Expected {
			problems = append(problems, fmt.Errorf("coverage expected %d does not match denominator count %d", cov.Expected, want.Expected))
		}
	}
	return errors.Join(problems...)
}
