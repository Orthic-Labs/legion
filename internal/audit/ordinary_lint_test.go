package audit

import (
	"path/filepath"
	"testing"
)

func TestBiomeCountsProveOnlyIsolatedAndCompleteUnits(t *testing.T) {
	code := 0
	for _, tc := range []struct {
		name, report string
		run, want    bool
	}{
		{"verified", `{"command":"lint","summary":{"changed":0,"unchanged":2,"skipped":0,"diagnosticsNotPrinted":0}}`, true, true},
		{"unbound", `{"command":"lint","summary":{"changed":0,"unchanged":2,"skipped":0,"diagnosticsNotPrinted":0}}`, false, false},
		{"skipped", `{"command":"lint","summary":{"changed":0,"unchanged":2,"skipped":1,"diagnosticsNotPrinted":0}}`, true, false},
		{"partial", `{"command":"lint","summary":{"changed":0,"unchanged":1,"skipped":0,"diagnosticsNotPrinted":0}}`, true, false},
		{"unreadable", `{"command":"lint","summary":{"unchanged":2}}`, true, false},
		{"cut", `{"command":"lint","summary":{"changed":0,"unchanged":2,"skipped":0,"diagnosticsNotPrinted":1}}`, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := JSEvidenceResult{ExecutionProven: tc.run, ProvenanceProven: tc.run, FilesExpected: 2, RawReport: []byte(tc.report), ExitCode: &code, Status: "incomplete", Gaps: []string{biomeGap(biomeScannedSetUnproven)}}
			reconcileStagedJS(&out, JSLinterBiome)
			if out.CoverageProven != tc.want || (out.Status == "clean") != tc.want {
				t.Fatal(out)
			}
		})
	}
}

func TestRuffListMustMatchEveryFrozenInputExactly(t *testing.T) {
	stage := t.TempDir()
	a, b := filepath.Join(stage, "a.py"), filepath.Join(stage, "src", "b.py")
	allowed := map[string]struct{}{"a.py": {}, "src/b.py": {}}
	if !exactRuffSelection([]byte(b+"\r\n"+a+"\r\n"), stage, allowed) {
		t.Fatal("complete selection rejected")
	}
	for _, s := range []string{"", a, a + "\n" + a, a + "\n" + b + "\n" + b, a + "\n" + filepath.Join(stage, "other.py")} {
		if exactRuffSelection([]byte(s), stage, allowed) {
			t.Fatal("bad selection accepted", s)
		}
	}
}
