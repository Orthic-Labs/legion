package audit

import (
	"strings"
	"testing"
)

const covDigest = "sha256:aaaa"

func covJSON(digest, expected, examined, gaps string) []byte {
	return []byte(`{"denominator_digest":"` + digest + `","expected":` + expected + `,"examined":` + examined + `,"gaps":` + gaps + `}`)
}

func TestDecodeResultCoverage(t *testing.T) {
	cov, present, err := DecodeResultCoverage(covJSON(covDigest, "3", "4", `["g"]`))
	if err != nil || !present || cov.Expected != 3 || cov.Examined != 4 || len(cov.Gaps) != 1 || cov.Complete() {
		t.Fatalf("got %+v %v %v", cov, present, err)
	}
	for _, none := range []string{"", " null ", "null"} {
		if _, present, err := DecodeResultCoverage([]byte(none)); present || err != nil {
			t.Fatalf("%q: present=%v err=%v", none, present, err)
		}
	}
	bad := map[string]string{
		"array":         `[]`,
		"string":        `"x"`,
		"unknown":       `{"denominator_digest":"d","expected":1,"examined":1,"gaps":[],"x":1}`,
		"camelCase":     `{"denominatorDigest":"d","expected":1,"examined":1,"gaps":[]}`,
		"duplicate":     `{"denominator_digest":"d","expected":1,"expected":1,"examined":1,"gaps":[]}`,
		"missing gaps":  `{"denominator_digest":"d","expected":1,"examined":1}`,
		"null gaps":     `{"denominator_digest":"d","expected":1,"examined":1,"gaps":null}`,
		"digest number": `{"denominator_digest":1,"expected":1,"examined":1,"gaps":[]}`,
		"negative":      `{"denominator_digest":"d","expected":-1,"examined":1,"gaps":[]}`,
		"fraction":      `{"denominator_digest":"d","expected":1.5,"examined":1,"gaps":[]}`,
		"exponent":      `{"denominator_digest":"d","expected":1e2,"examined":1,"gaps":[]}`,
		"string count":  `{"denominator_digest":"d","expected":"1","examined":1,"gaps":[]}`,
		"overflow":      `{"denominator_digest":"d","expected":18446744073709551616,"examined":1,"gaps":[]}`,
		"gap not str":   `{"denominator_digest":"d","expected":1,"examined":1,"gaps":[1]}`,
		"trailing":      `{"denominator_digest":"d","expected":1,"examined":1,"gaps":[]} {}`,
		"truncated":     `{"denominator_digest":"d"`,
	}
	for name, raw := range bad {
		if _, _, err := DecodeResultCoverage([]byte(raw)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for name, esc := range map[string]string{"lone high": `\ud800`, "lone low": `\udc00`, "high then non-low": `\ud800A`} {
		raw := `{"denominator_digest":"` + esc + `","expected":1,"examined":1,"gaps":[]}`
		if _, _, err := DecodeResultCoverage([]byte(raw)); err == nil || !strings.Contains(err.Error(), "escape") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if _, _, err := DecodeResultCoverage([]byte(`{"denominator_digest":"😀","expected":1,"examined":1,"gaps":[]}`)); err != nil {
		t.Errorf("valid surrogate pair rejected: %v", err)
	}
	if cov, _, err := DecodeResultCoverage(covJSON("d", "3", "4", "[]")); err != nil || cov.Complete() {
		t.Errorf("overcount must decode but not be Complete: %+v %v", cov, err)
	}
	if _, _, err := DecodeResultCoverage([]byte("{\"denominator_digest\":\"\xff\",\"expected\":1,\"examined\":1,\"gaps\":[]}")); err == nil {
		t.Error("invalid UTF-8 accepted")
	}
	max := covJSON("d", "18446744073709551615", "18446744073709551615", "[]")
	if cov, _, err := DecodeResultCoverage(max); err != nil || !cov.Complete() {
		t.Errorf("u64 max: %+v %v", cov, err)
	}
}

func TestValidateResultCoverage(t *testing.T) {
	want := CoverageExpectation{DenominatorDigest: covDigest, Expected: 3}
	good := covJSON(covDigest, "3", "3", "[]")
	if err := ValidateResultCoverage(good, true, "complete", nil, want); err != nil {
		t.Fatalf("good: %v", err)
	}
	if err := ValidateResultCoverage(covJSON(covDigest, "3", "5", "[]"), true, "ok", nil, want); err == nil || !strings.Contains(err.Error(), "exceeds expected") {
		t.Fatalf("overcount accepted: %v", err)
	}
	if err := ValidateResultCoverage(covJSON(covDigest, "3", "5", `["x"]`), false, "partial", []string{"x"}, want); err == nil || !strings.Contains(err.Error(), "exceeds expected") {
		t.Fatalf("incomplete overcount accepted: %v", err)
	}
	if err := ValidateResultCoverage(covJSON(covDigest, "3", "1", `["x"]`), false, "partial", []string{"x"}, want); err != nil {
		t.Fatalf("honest partial: %v", err)
	}
	if err := ValidateResultCoverage(nil, false, "failed", nil, want); err != nil {
		t.Fatalf("absent coverage, incomplete: %v", err)
	}
	cases := map[string]struct {
		raw      []byte
		complete bool
		status   string
		gaps     []string
		want     CoverageExpectation
		msg      string
	}{
		"no coverage":    {nil, true, "complete", nil, want, "no coverage"},
		"null coverage":  {[]byte("null"), true, "complete", nil, want, "no coverage"},
		"gaps in cov":    {covJSON(covDigest, "3", "3", `["g"]`), true, "complete", nil, want, "proven coverage"},
		"short examined": {covJSON(covDigest, "3", "2", "[]"), true, "complete", nil, want, "proven coverage"},
		"zero expected":  {covJSON(covDigest, "0", "0", "[]"), true, "complete", nil, CoverageExpectation{covDigest, 0}, "proven coverage"},
		"result gaps":    {good, true, "complete", []string{"g"}, want, "coverage gaps"},
		"status partial": {good, true, "partial", nil, want, "status"},
		"status failed":  {good, true, "failed", nil, want, "status"},
		"digest differs": {covJSON("sha256:bbbb", "3", "3", "[]"), true, "complete", nil, want, "does not match expected"},
		"count differs":  {covJSON(covDigest, "2", "2", "[]"), true, "complete", nil, want, "does not match denominator count"},
		"blank expected": {good, true, "complete", nil, CoverageExpectation{" ", 3}, "expected denominator digest is blank"},
		"blank coverage": {covJSON(" ", "3", "3", "[]"), true, "complete", nil, want, "coverage denominator digest is blank"},
		"binds partial":  {covJSON("sha256:bbbb", "3", "1", `["x"]`), false, "partial", []string{"x"}, want, "does not match expected"},
		"zero want":      {good, true, "complete", nil, CoverageExpectation{covDigest, 0}, "count is zero"},
		"syntax":         {[]byte(`{"expected":1}`), false, "partial", nil, want, "missing field"},
	}
	for name, c := range cases {
		err := ValidateResultCoverage(c.raw, c.complete, c.status, c.gaps, c.want)
		if err == nil || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s: got %v, want containing %q", name, err, c.msg)
		}
	}
}
