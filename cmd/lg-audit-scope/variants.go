package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func reconcileGoVariants(scope audit.Scope, raw []byte, revision string) ([]audit.GoGap, error) {
	if strings.TrimSpace(revision) == "" || strings.TrimSpace(revision) != revision {
		return nil, errors.New("audit: go variants: revision must be a non-blank trimmed string")
	}
	expected, observed, err := decodeGoVariants(raw)
	if err != nil {
		return nil, err
	}
	return audit.ReconcileGoModules(scope.Go, expected, observed, revision), nil
}

func decodeGoVariants(raw []byte) ([]audit.GoVariant, []audit.GoObservation, error) {
	if !utf8.Valid(raw) {
		return nil, nil, errors.New("go variants input is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := expectDelim(dec, '{'); err != nil {
		return nil, nil, fmt.Errorf("audit: go variants: %w", err)
	}
	var expected []audit.GoVariant
	var observed []audit.GoObservation
	seen := make(map[string]struct{}, 2)
	for dec.More() {
		key, err := readKey(dec, seen)
		if err != nil {
			return nil, nil, fmt.Errorf("audit: go variants: %w", err)
		}
		switch key {
		case "expected":
			recs, err := decodeRecords(dec, false)
			if err != nil {
				return nil, nil, fmt.Errorf("audit: go variants expected: %w", err)
			}
			expected = make([]audit.GoVariant, len(recs))
			for i, r := range recs {
				expected[i] = r.GoVariant
			}
		case "observed":
			recs, err := decodeRecords(dec, true)
			if err != nil {
				return nil, nil, fmt.Errorf("audit: go variants observed: %w", err)
			}
			observed = recs
		default:
			return nil, nil, fmt.Errorf("audit: go variants: unknown key %q", key)
		}
	}
	if err := expectDelim(dec, '}'); err != nil {
		return nil, nil, fmt.Errorf("audit: go variants: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("audit: go variants: trailing data")
	}
	if _, ok := seen["expected"]; !ok {
		return nil, nil, errors.New("audit: go variants: missing expected")
	}
	if _, ok := seen["observed"]; !ok {
		return nil, nil, errors.New("audit: go variants: missing observed")
	}
	return expected, observed, nil
}

func readKey(dec *json.Decoder, seen map[string]struct{}) (string, error) {
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	key, ok := tok.(string)
	if !ok {
		return "", fmt.Errorf("want key, got %v", tok)
	}
	if _, dup := seen[key]; dup {
		return "", fmt.Errorf("duplicate key %q", key)
	}
	seen[key] = struct{}{}
	return key, nil
}

func decodeRecords(dec *json.Decoder, observed bool) ([]audit.GoObservation, error) {
	if err := expectDelim(dec, '['); err != nil {
		return nil, err
	}
	out := make([]audit.GoObservation, 0)
	for i := 0; dec.More(); i++ {
		rec, err := decodeRecord(dec, observed)
		if err != nil {
			return nil, fmt.Errorf("entry %d: %w", i, err)
		}
		out = append(out, rec)
	}
	if err := expectDelim(dec, ']'); err != nil {
		return nil, err
	}
	return out, nil
}

func decodeRecord(dec *json.Decoder, observed bool) (audit.GoObservation, error) {
	if err := expectDelim(dec, '{'); err != nil {
		return audit.GoObservation{}, err
	}
	var module, goos, goarch, check, revision, evidence *string
	var tags *[]string
	var cgo *bool
	seen := make(map[string]struct{}, 8)
	for dec.More() {
		key, err := readKey(dec, seen)
		if err != nil {
			return audit.GoObservation{}, err
		}
		switch {
		case key == "module":
			err = dec.Decode(&module)
		case key == "goos":
			err = dec.Decode(&goos)
		case key == "goarch":
			err = dec.Decode(&goarch)
		case key == "tags":
			err = dec.Decode(&tags)
		case key == "cgo":
			err = dec.Decode(&cgo)
		case key == "check":
			err = dec.Decode(&check)
		case observed && key == "revision":
			err = dec.Decode(&revision)
		case observed && key == "evidence":
			err = dec.Decode(&evidence)
		default:
			return audit.GoObservation{}, fmt.Errorf("unknown key %q", key)
		}
		if err != nil {
			return audit.GoObservation{}, fmt.Errorf("key %q: %w", key, err)
		}
	}
	if err := expectDelim(dec, '}'); err != nil {
		return audit.GoObservation{}, err
	}
	if module == nil || goos == nil || goarch == nil || tags == nil || cgo == nil || check == nil {
		return audit.GoObservation{}, errors.New("missing module, goos, goarch, tags, cgo or check")
	}
	rec := audit.GoObservation{GoVariant: audit.GoVariant{
		Module: *module, GOOS: *goos, GOARCH: *goarch, Tags: *tags, CGO: *cgo, Check: *check,
	}}
	if observed {
		if revision == nil || evidence == nil {
			return audit.GoObservation{}, errors.New("missing revision or evidence")
		}
		rec.Revision, rec.Evidence = *revision, *evidence
	}
	return rec, nil
}

func compareDeclaredVariants(scope audit.Scope, records, requirements []byte, revision string) ([]audit.GoGap, error) {
	if !utf8.Valid(requirements) {
		return nil, errors.New("invalid requirements encoding")
	}
	dec := json.NewDecoder(bytes.NewReader(requirements))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return nil, errors.New("expected requirement array")
	}
	var matrix []audit.GoRequirement
	for dec.More() {
		if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
			return nil, errors.New("expected requirement object")
		}
		var req audit.GoRequirement
		seen := make(map[string]struct{})
		for dec.More() {
			key, err := readKey(dec, seen)
			if err != nil {
				return nil, err
			}
			switch key {
			case "module":
				err = dec.Decode(&req.Module)
			case "checks":
				err = dec.Decode(&req.Checks)
			default:
				return nil, errors.New("unknown requirement field")
			}
			if err != nil {
				return nil, err
			}
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		if req.Module == "" || req.Checks == nil {
			return nil, errors.New("incomplete requirement")
		}
		matrix = append(matrix, req)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing requirement data")
	}
	expected, observed, err := decodeGoVariants(records)
	if err != nil {
		return nil, err
	}
	gaps := audit.GoMatrixGaps(scope.Go, matrix, expected)
	return append(gaps, audit.ReconcileGoModules(scope.Go, expected, observed, revision)...), nil
}
