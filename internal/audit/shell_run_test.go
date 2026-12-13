package audit

import (
	"bytes"
	"encoding/json"

	"testing"
)

func TestShellRunVerifierRecomputesVerdict(t *testing.T) {
	for _, tt := range []struct{ name, expected, status string }{
		{"clean", "[]", ShellRunMatch},
		{"missing", "", ShellRunUnknown},
		{"malformed", "[", ShellRunUnknown},
		{"different", `[{"file":"a.sh","line":1,"column":1,"level":"info","code":2086,"message":"quote"}]`, ShellRunContradictory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := ShellRunResult{PlanDigest: "p", InventoryDigest: "i", Selected: []string{"a.sh"}, SelectionDigest: digestBytes([]byte("a.sh")), RawReport: []byte("[]"), EvidenceDigest: digestBytes([]byte("[]")), ExpectedReport: []byte(tt.expected)}
			if tt.expected != "" {
				r.ExpectedDigest = digestBytes(r.ExpectedReport)
			}
			compareShellReports(&r)
			raw, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			got, err := VerifyShellRunReport(raw)
			if err != nil || got.Status != tt.status {
				t.Fatalf("got %+v err %v", got, err)
			}
			for _, mutate := range []func(*ShellRunResult){
				func(v *ShellRunResult) { v.Examined++ },
				func(v *ShellRunResult) { v.Status = "PASS" },
				func(v *ShellRunResult) { v.ExpectedDigest = "forged" },
				func(v *ShellRunResult) { v.RawReport = []byte("[{}]") },
				func(v *ShellRunResult) { v.Selected = []string{"b.sh"} },
			} {
				altered := r
				mutate(&altered)
				if _, err := VerifyShellRunReport(mustJSON(t, altered)); err == nil {
					t.Fatal("accepted changed report")
				}
			}
		})
	}
}

func TestBoundedShellReportRejectsOversizeOutput(t *testing.T) {
	b := &boundedBuffer{buf: new(bytes.Buffer), limit: 2}
	if _, err := b.Write([]byte("abc")); err == nil {
		t.Fatal("oversize output accepted")
	}
}

func TestParityEquivalentDetectsContradictoryFinding(t *testing.T) {
	a := ShellParityResult{Findings: []ShellParityFinding{{Ordinal: 0, Rule: "SC2086", Path: "a.sh", Line: 2, Message: "quote"}}}
	b := ShellParityResult{Findings: []ShellParityFinding{{Ordinal: 0, Rule: "SC2086", Path: "a.sh", Line: 3, Message: "quote"}}}
	if parityEquivalent(a, b) {
		t.Fatal("contradictory findings matched")
	}
}
