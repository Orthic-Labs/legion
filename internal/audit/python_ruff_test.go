package audit

import "testing"

func TestParsePythonRuffPreservesFindingIdentity(t *testing.T) {
	raw := []byte(`[{"filename":"pkg/a.py","code":"E501","location":{"row":7,"column":3},"message":"line too long"}]`)
	r, err := ParsePythonRuffReport(raw)
	if err != nil || len(r.Findings) != 1 {
		t.Fatalf("report=%+v err=%v", r, err)
	}
	f := r.Findings[0]
	if f.Rule != "ruff:E501" || f.Path != "pkg/a.py" || f.Line != 7 || f.Message != "line too long" {
		t.Fatalf("finding=%+v", f)
	}
}

func TestPythonRuffMissingAndTamperedReportsStayUnknown(t *testing.T) {
	missing := ClassifyPythonRuffRun(pythonReportExit(0), nil, 10)
	if missing.Status != PythonRuffUnknown || len(missing.Findings) != 0 {
		t.Fatalf("missing=%+v", missing)
	}
	tampered := ClassifyPythonRuffRun(pythonReportExit(0), []byte(`[{"filename":"a.py"`), 10)
	if tampered.Status != PythonRuffMalformedReport || len(tampered.Gaps) == 0 {
		t.Fatalf("tampered=%+v", tampered)
	}
	if _, err := ParsePythonRuffReport([]byte(`[{"filename":"a.py","code":"E1","location":{"row":0,"column":1},"message":"bad"}]`)); err == nil {
		t.Fatal("invalid location accepted")
	}
}

func TestPythonRuffExitMismatchFailsClosed(t *testing.T) {
	out := ClassifyPythonRuffRun(pythonReportExit(0), []byte(`[{"filename":"a.py","code":"E1","location":{"row":1,"column":1},"message":"bad"}]`), 10)
	if out.Status != PythonRuffOperationalError || len(out.Findings) != 0 {
		t.Fatalf("out=%+v", out)
	}
}

func pythonReportExit(n int) *int { return &n }

func TestRuffOnlyEmptyArrayCanPass(t *testing.T) {
	for _, raw := range []string{"null", "[] null", `[{"filename":"a.py","code":"E1","code":null,"location":{"row":1,"column":1},"message":"bad"}]`} {
		if _, err := ParsePythonRuffReport([]byte(raw)); err == nil {
			t.Fatal("accepted ambiguous report")
		}
	}
	if out := ClassifyPythonRuffRun(pythonReportExit(0), []byte("[]"), 10); out.Status != PythonRuffClean {
		t.Fatalf("empty report: %+v", out)
	}
}
