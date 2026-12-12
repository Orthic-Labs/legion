package audit

import (
	"strings"
	"testing"
)

func TestParseJSOxlintReportRustExamples(t *testing.T) {
	raw := []byte(`{"diagnostics":[{"message":"  debugger statement  ","code":"eslint(no-debugger)","severity":"warning","filename":"src/app.ts","labels":[{"span":{"line":7}}]}],"number_of_files":1}`)
	report, err := ParseJSOxlintReport(raw)
	if err != nil || len(report.Diagnostics) != 1 {
		t.Fatalf("parse = %#v, %v", report, err)
	}
	d := report.Diagnostics[0]
	if d.Rule != "eslint/no-debugger" || d.Severity != "warning" || d.Path != "src/app.ts" || d.Line != 7 || d.Message != "debugger statement" {
		t.Fatalf("diagnostic = %#v", d)
	}
	if report.FilesScanned == nil || *report.FilesScanned != 1 {
		t.Fatalf("files scanned = %#v", report.FilesScanned)
	}
}

func TestParseJSOxlintMalformedAndUnresolved(t *testing.T) {
	if _, err := ParseJSOxlintReport([]byte(`{"diagnostics":`)); err == nil || !strings.Contains(err.Error(), "native-lint-report-not-json") {
		t.Fatalf("malformed = %v", err)
	}
	report, err := ParseJSOxlintReport([]byte(`{"diagnostics":[{"code":"x","severity":"fatal","filename":"a.js","message":"m"}]}`))
	if err != nil || report.UnresolvedLines != 1 || report.Diagnostics[0].Severity != "error" {
		t.Fatalf("unresolved = %#v, %v", report, err)
	}
	if _, err := ParseJSOxlintReport([]byte(`{"diagnostics":null}`)); err == nil {
		t.Fatal("null diagnostics accepted")
	}
	if _, err := ParseJSOxlintReport([]byte(`{"diagnostics":[],"number_of_files":1,"number_of_files":2}`)); err == nil {
		t.Fatal("duplicate key accepted")
	}
	if _, err := ParseJSOxlintReport([]byte{'{', '"', 'd', 'i', 'a', 'g', 'n', 'o', 's', 't', 'i', 'c', 's', '"', ':', '[', 0xff, ']'}); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
	report, err = ParseJSOxlintReport([]byte(`{"diagnostics":[{"labels":{}},{"code":"eslint(no-eval)","severity":"error","filename":"b.js","labels":[{"span":{"line":2}}]}],"number_of_files":1}`))
	if err != nil || len(report.Diagnostics) != 2 || report.Diagnostics[1].Rule != "eslint/no-eval" {
		t.Fatalf("recoverable diagnostics = %#v, %v", report, err)
	}
}

func TestClassifyJSOxlintIncompleteSignals(t *testing.T) {
	code := 0
	r := ClassifyJSOxlintRun(JSOxlintUnit{FilesExpected: 2, Runnable: true}, &code, []byte(`{"diagnostics":[],"number_of_files":1}`), nil, 20)
	if r.Status != JSOxlintIncomplete || len(r.Gaps) != 1 || !strings.Contains(r.Gaps[0], "scanned-set-mismatch") {
		t.Fatalf("mismatch = %#v", r)
	}
	code = 1
	r = ClassifyJSOxlintRun(JSOxlintUnit{FilesExpected: 1, Runnable: true}, &code, []byte(`{"diagnostics":[],"number_of_files":1}`), nil, 20)
	if r.Status != JSOxlintOperationalFailure || len(r.Gaps) != 1 {
		t.Fatalf("exit 1 = %#v", r)
	}
	r = ClassifyJSOxlintRun(JSOxlintUnit{FilesExpected: 1, Runnable: true}, nil, nil, nil, 20)
	if r.Status != JSOxlintOperationalFailure || !strings.Contains(r.Gaps[0], "no-exit") {
		t.Fatalf("no exit = %#v", r)
	}
}

func TestOxlintGappedUnitCannotRun(t *testing.T) {
	code := 0
	unit := JSOxlintUnit{FilesExpected: 1, Runnable: true, Gaps: []string{"missing-pin"}}
	got := ClassifyJSOxlintRun(unit, &code, nil, nil, 20)
	if got.Status != JSOxlintIncomplete || len(got.Gaps) != 1 {
		t.Fatalf("unexpected gapped classification %+v", got)
	}
}
