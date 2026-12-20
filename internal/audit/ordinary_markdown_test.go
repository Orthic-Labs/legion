package audit

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestReportCondensesRepeatedSignalsWithoutChangingVerdict(t *testing.T) {
	r := &OrdinaryRun{Rows: []CheckRow{{ID: "gate.tests", Failed: true}}}
	for i := 0; i < 1000; i++ {
		r.Facts.Findings = append(r.Facts.Findings, ToolFinding{Check: "one", ID: fmt.Sprint(i), Title: "one repeated rule", Location: fmt.Sprintf("file.go:%d", i+1), Severity: "high"})
	}
	r.Facts.Findings = append(r.Facts.Findings, ToolFinding{Check: "one", Title: "one repeated rule", Severity: "low", Location: "second.go:25"}, ToolFinding{Check: "another", Title: "one repeated rule", Severity: "high", Location: "other.go:77"})
	r.Blockers, r.GapIDs = ordinaryBlockers(r)
	r.Verdict, r.Whole = ordinaryVerdict(r)
	before := r.Record()
	report := RenderOrdinaryReport(r, "dir", "run")
	if len(report) > 3000 || strings.Count(report, "one repeated rule") != 3 || !strings.Contains(report, "**high** × 1000") || !strings.Contains(report, "1001 scanner results") || !strings.Contains(report, "[Raw findings](facts.json)") || !strings.Contains(report, "gate.tests") || !strings.Contains(report, "other.go:77") || !strings.Contains(report, "second.go:25") {
		t.Fatalf("missing or expanded groups: %.2000s", report)
	}
	if !reflect.DeepEqual(r.Record(), before) || len(r.Blockers) != 1002 || r.Verdict != VerdictBlock || report != RenderOrdinaryReport(r, "dir", "run") {
		t.Fatal("presentation changed the run")
	}
}

func TestReportTreatsMessagesAsDataAndLinksOnlyLocalEvidence(t *testing.T) {
	raw := "text\n# fake heading\n![pixel](https://invalid.example) <img> `x`"
	r := &OrdinaryRun{Facts: OrdinaryFacts{Findings: []ToolFinding{{Check: "one", Title: raw, Message: raw, Location: "a`b.go:1", Severity: "low"}, {Check: "secrets.current-history", Title: "redacted", Message: "do not render", Location: "file:8", Severity: "high"}}}, Rows: []CheckRow{{ID: "two", Status: CheckChecked, Evidence: "https://invalid.example/pic"}, {ID: "one", Status: CheckChecked, Evidence: "tools/a (b).json"}, {ID: "three", Status: CheckGap, Gaps: []string{raw}}}}
	report := RenderOrdinaryReport(r, "dir", "run")
	for _, bad := range []string{"![pixel]", "<img>", "\n# fake heading", "do not render", "](https://invalid.example/pic)"} {
		if strings.Contains(report, bad) {
			t.Fatalf("active markup or private message %q", bad)
		}
	}
	for _, want := range []string{"``a`b.go:1``", "(tools/a%20%28b%29.json)", "invalid evidence path"} {
		if !strings.Contains(report, want) {
			t.Fatalf("missing %q in %s", want, report)
		}
	}
	for _, bad := range []string{"../file", "//server/file", "C:/path", "a/../x", "\\server", "file\ninjection"} {
		if !strings.Contains(reportLink("row", bad), "invalid evidence path") {
			t.Errorf("accepted %q", bad)
		}
	}
	if table := RenderStatusTable(r.Rows, "dir", "run"); strings.Contains(table, "![pixel]") || strings.Contains(table, "\n# fake heading") {
		t.Fatal("status table interpreted untrusted input")
	}
}
