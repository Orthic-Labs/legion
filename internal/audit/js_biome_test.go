package audit

import "testing"

func TestParseBiomeReportPreservesDiagnosticIdentity(t *testing.T) {
	input := []byte(`{"diagnostics":[{"category":"lint/suspicious/noExplicitAny","severity":"warning","message":"use a safer type","location":{"path":"src/a.ts","start":{"line":7}}},{"category":"lint/style/useConst","severity":"error","message":"use const","location":{"path":{"file":"src/b.ts"},"span":[3,2],"sourceCode":"x\ny\nz"}}],"summary":{"diagnosticsNotPrinted":2}}`)
	report, err := ParseBiomeReport(input, nil)
	if err != nil {
		t.Fatalf("ParseBiomeReport() error = %v", err)
	}
	if report.FilesScanned != nil || report.DiagnosticsNotShown != 2 || report.UnresolvedLines != 0 {
		t.Fatalf("report coverage signals = %#v", report)
	}
	if len(report.Diagnostics) != 2 {
		t.Fatalf("diagnostic count = %d", len(report.Diagnostics))
	}
	got := report.Diagnostics[0]
	if got.Rule != "lint/suspicious/noExplicitAny" || got.Severity != "warning" || got.Path != "src/a.ts" || got.Line != 7 || got.Message != "use a safer type" {
		t.Fatalf("first diagnostic = %#v", got)
	}
	got = report.Diagnostics[1]
	if got.Rule != "lint/style/useConst" || got.Severity != "error" || got.Path != "src/b.ts" || got.Line != 2 || got.Message != "use const" {
		t.Fatalf("second diagnostic = %#v", got)
	}
}

func TestParseBiomeReportLegacySpanAndMalformed(t *testing.T) {
	input := []byte(`{"diagnostics":[{"category":"lint/correctness/noUnusedVariables","severity":"fatal","description":"  too   long  ","location":{"path":{"file":"src/a.ts"},"span":[4,1]}}]}`)
	report, err := ParseBiomeReport(input, func(path string) ([]byte, bool) {
		if path == "src/a.ts" {
			return []byte("a\nb\nc\nd\ne"), true
		}
		return nil, false
	})
	if err != nil || len(report.Diagnostics) != 1 {
		t.Fatalf("legacy parse = %#v, %v", report, err)
	}
	if report.Diagnostics[0].Line != 3 || report.Diagnostics[0].Severity != "error" || report.UnresolvedLines != 0 {
		t.Fatalf("legacy diagnostic = %#v", report.Diagnostics[0])
	}
	if _, err := ParseBiomeReport([]byte(`{"diagnostics":`), nil); err == nil || err.Error() != biomeReportNotJSON {
		t.Fatalf("malformed report error = %v", err)
	}
	if _, err := ParseBiomeReport([]byte(`{"diagnostics":[]}{"diagnostics":[]}`), nil); err == nil || err.Error() != biomeReportNotJSON {
		t.Fatalf("trailing report error = %v", err)
	}
	for _, input := range [][]byte{
		[]byte(`{"diagnostics":[{"message":"\uD800"}]}`),
		[]byte(`{"diagnostics":[{"message":"\uDC00"}]}`),
		append([]byte{'{', 0xff}, []byte(`"diagnostics":[]}`)...),
	} {
		if _, err := ParseBiomeReport(input, nil); err == nil || err.Error() != biomeReportNotJSON {
			t.Fatalf("invalid Unicode accepted: %q, error = %v", input, err)
		}
	}
}

func TestClassifyBiomeRunRetainsIncompleteSignals(t *testing.T) {
	exit := 0
	out := ClassifyBiomeRun(BiomeRunInput{
		FilesExpected: 1,
		Runnable:      true,
		ExitCode:      &exit,
		Stdout:        []byte(`{"diagnostics":[],"summary":{"diagnosticsNotPrinted":1}}`),
		MaxFindings:   10,
	})
	if out.Status != "incomplete" || len(out.Findings) != 0 {
		t.Fatalf("empty Biome result = %#v", out)
	}
	if !hasBiomeGap(out.Gaps, "biome-scanned-set-unproven") || !hasBiomeGap(out.Gaps, "native-lint-diagnostics-truncated:1") {
		t.Fatalf("incomplete gaps = %#v", out.Gaps)
	}
	withGap := ClassifyBiomeRun(BiomeRunInput{FilesExpected: 1, Runnable: true, UnitGaps: []string{"preexisting-gap"}, ExitCode: &exit, Stdout: []byte(`{"diagnostics":[{"category":"lint/x"}]}`), MaxFindings: 10})
	if withGap.Status != "incomplete" || len(withGap.Findings) != 0 {
		t.Fatalf("unit gap was ignored = %#v", withGap)
	}

	exit = 1
	out = ClassifyBiomeRun(BiomeRunInput{FilesExpected: 1, Runnable: true, ExitCode: &exit, Stdout: []byte(`{"diagnostics":[]}`), MaxFindings: 10})
	if out.Status != "operational-failure" || !hasBiomeGap(out.Gaps, "native-lint-exit-without-diagnostics") {
		t.Fatalf("exit-without-diagnostics = %#v", out)
	}
}

func hasBiomeGap(gaps []string, suffix string) bool {
	for _, gap := range gaps {
		if len(gap) >= len(suffix) && gap[len(gap)-len(suffix):] == suffix {
			return true
		}
	}
	return false
}
