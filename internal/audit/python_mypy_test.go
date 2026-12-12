package audit

import "testing"

func TestParseMypyPreservesFindingIdentity(t *testing.T) {
	raw := []byte("pkg/a.py:7:3: error: bad type  [arg-type]\nFound 1 error in 1 file (checked 2 source files)\n")
	r, err := ParseMypyReport(raw)
	if err != nil || len(r.Findings) != 1 {
		t.Fatalf("report=%+v err=%v", r, err)
	}
	f := r.Findings[0]
	if f.Rule != "mypy:arg-type" || f.Path != "pkg/a.py" || f.Line != 7 || f.Severity != "error" {
		t.Fatalf("finding=%+v", f)
	}
	if r.CheckedFiles != 2 {
		t.Fatalf("checked=%d", r.CheckedFiles)
	}
	if r.AffectedFiles != 1 {
		t.Fatalf("affected=%d", r.AffectedFiles)
	}
}

func TestMypySummaryUsesDistinctErrorPaths(t *testing.T) {
	raw := []byte("pkg/a.py:7: error: first\npkg/a.py:8: error: second\npkg/b.py:2: note: detail\nFound 2 errors in 1 file (checked 3 source files)\n")
	r, err := ParseMypyReport(raw)
	if err != nil || r.AffectedFiles != 1 || r.CheckedFiles != 3 {
		t.Fatalf("report=%+v err=%v", r, err)
	}
	if _, err := ParseMypyReport([]byte("pkg/a.py:7: error: bad\nFound 1 error in 9 files (checked 1 source file)\n")); err == nil {
		t.Fatal("inconsistent affected total accepted")
	}
}

func TestMypyMissingAndTamperedReportsStayUnknown(t *testing.T) {
	missing := ClassifyMypyRun(pythonReportExit(0), nil, 10)
	if missing.Status != MypyUnknown || len(missing.Findings) != 0 {
		t.Fatalf("missing=%+v", missing)
	}
	tampered := ClassifyMypyRun(pythonReportExit(0), []byte("a.py:1: error: broken\n"), 10)
	if tampered.Status != MypyMalformedReport || len(tampered.Gaps) == 0 {
		t.Fatalf("tampered=%+v", tampered)
	}
}

func TestMypySummaryAndExitMismatchFailClosed(t *testing.T) {
	if _, err := ParseMypyReport([]byte("Success: no issues found in 1 source file\nextra\n")); err == nil {
		t.Fatal("trailing output accepted")
	}
	out := ClassifyMypyRun(pythonReportExit(0), []byte("a.py:1: error: bad\nFound 1 error in 1 file (checked 1 source file)\n"), 10)
	if out.Status != MypyOperationalError || len(out.Findings) != 0 {
		t.Fatalf("out=%+v", out)
	}
}
