package audit

import "testing"

func TestTranslateShellCheckReportPreservesProviderFields(t *testing.T) {
	got, err := TranslateShellCheckReport([]byte(`[{"file":"scripts/a.sh","line":4,"code":2086,"level":"warning","message":"quote"}]`), []string{"scripts/a.sh"})
	if err != nil || len(got.Findings) != 1 {
		t.Fatalf("result=%+v err=%v", got, err)
	}
	f := got.Findings[0]
	wantDigest, _ := ShellRawDigest(f.Raw)
	wantID, _ := ShellCandidateID("", 0, wantDigest)
	if f.Rule != "SC2086" || f.Domain != "reliability" || f.Severity != "warning" || f.Path != "scripts/a.sh" || f.Line != 4 || f.RawFindingDigest != wantDigest || f.CandidateID != wantID || !f.Resolved {
		t.Fatalf("finding lost provider identity: %+v", f)
	}
	if got.Complete || len(got.Gaps) != 0 {
		t.Fatalf("report must not claim coverage: %+v", got)
	}
}

func TestTranslateShellCheckReportFailsClosedOnMissingEvidence(t *testing.T) {
	got, err := TranslateShellCheckReport([]byte(`[{"file":"scripts/a.sh","line":4,"level":"warning","message":"unknown"}]`), []string{"scripts/a.sh"})
	if err != nil || len(got.Findings) != 1 || len(got.Gaps) == 0 {
		t.Fatalf("missing rule evidence was not retained as gap: %+v err=%v", got, err)
	}
	if got.Findings[0].Rule != "shellcheck.unknown" || got.Findings[0].Domain != "unknown" || got.Findings[0].Message != "unknown" || got.Complete || got.Status != ShellParityUnknown {
		t.Fatalf("missing evidence translated unsafely: %+v", got.Findings[0])
	}
}

func TestShellParityUsesRustFallbackAndRejectsNonASCIIRule(t *testing.T) {
	got, err := TranslateShellCheckReport([]byte(`[{"file":"a.sh","line":1,"code":2086,"message":""},{"file":"a.sh","line":2,"code":2086.0,"message":"m"}]`), []string{"a.sh"})
	if err != nil || len(got.Findings) != 2 {
		t.Fatalf("result=%+v err=%v", got, err)
	}
	if got.Findings[0].Message != "Scanner record requires source inspection" || got.Findings[1].RawFindingDigest != "" || len(got.Gaps) == 0 {
		t.Fatalf("fallback/digest gap lost: %+v", got)
	}
	if shellParityDomain("SC2086x") != "unknown" {
		t.Fatal("non-ASCII-digit rule accepted")
	}
}
