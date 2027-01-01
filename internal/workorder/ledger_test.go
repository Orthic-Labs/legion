package workorder

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ledgerFixture() Ledger {
	return Ledger{
		Schema: LedgerSchema, Batch: "formatting", Revision: 1,
		Sources:      []LedgerSource{{Repo: "app", Commit: strings.Repeat("a", 40), Graph: "unavailable", Coverage: "read declaration and manifest", Fallback: []string{"src/format.go", "go.mod"}}},
		Requirements: []LedgerRequirement{{ID: "r1", Text: "Output preserves exact spacing", Source: "spec.md:9"}, {ID: "r2", Text: "Installed output identical", Source: "spec.md:10"}},
		Records: []LedgerRecord{
			{ID: "prepare", Revision: 1, Kind: "prepare", State: "ready", Repo: "app", Owner: "reader", Authority: "reviewer", Goal: "inspect", Reads: []string{"src/format.go"}, Check: "read fixture", Expected: "source cited", Evidence: "inspection notes"},
			{ID: "repair", Revision: 1, Kind: "implementation", State: "waiting", Repo: "app", Owner: "formatter", Authority: "judge", Goal: "format", Writes: []string{"src/format.go", "go.mod"}, Covers: []string{"r1"}, After: []Edge{{Order: "prepare", Revision: 1, Milestone: "prepared", Reason: "consume fixture"}}, Check: "existing unit fixture", Expected: "exact output", Evidence: "receipt"},
			{ID: "native", Revision: 1, Kind: "native-proof", State: "held", Repo: "app", Owner: "device", Authority: "judge", Goal: "native result", Reads: []string{"src/format.go"}, Consumes: []string{"src/format.go"}, Covers: []string{"r2"}, After: []Edge{{Order: "repair", Revision: 1, Milestone: "landed", Reason: "consume artifact"}}, Check: "installed output", Expected: "same bytes", Evidence: "native receipt", Hold: "signed artifact and device required"},
		},
	}
}
func TestLedgerSeparatesPreparationAndHeldProof(t *testing.T) {
	l := ledgerFixture()
	s, err := ValidateLedger(l)
	if err != nil || s.Obligations != 2 || s.Records != 3 || s.Coverage["r2"] != "native" || s.Owners["app:go.mod"] != "formatter" {
		t.Fatalf("%+v %v", s, err)
	}
}
func TestLedgerRejectsStructuralLossOrFalseReadiness(t *testing.T) {
	cases := map[string]func(*Ledger){
		"native ready":                func(l *Ledger) { l.Records[2].State = "ready"; l.Records[2].Hold = ""; l.Records[2].After = nil },
		"missing hold":                func(l *Ledger) { l.Records[2].Hold = "" },
		"preparation proof":           func(l *Ledger) { l.Records[0].Covers = []string{"r1"} },
		"preparation writes":          func(l *Ledger) { l.Records[0].Writes = []string{"new.go"} },
		"lost requirement":            func(l *Ledger) { l.Records[2].Covers = nil },
		"duplicate proof":             func(l *Ledger) { l.Records[1].Covers = append(l.Records[1].Covers, "r2") },
		"self-verification":           func(l *Ledger) { l.Records[1].Authority = l.Records[1].Owner },
		"wrong milestone":             func(l *Ledger) { l.Records[1].After[0].Milestone = "landed" },
		"missing consumed dependency": func(l *Ledger) { l.Records[2].After = nil },
		"stale edge":                  func(l *Ledger) { l.Records[1].After[0].Revision = 99 },
		"cycle": func(l *Ledger) {
			l.Records[0].State = "waiting"
			l.Records[0].After = []Edge{{Order: "native", Revision: 1, Milestone: "qualified", Reason: "cyclic"}}
		},
		"unknown graph fallback": func(l *Ledger) { l.Sources[0].Fallback = nil; l.Records[1].After = nil; l.Records[1].State = "ready" },
		"duplicate lock writer": func(l *Ledger) {
			v := l.Records[1]
			v.ID = "extra"
			v.Writes = []string{"GO.MOD"}
			v.Covers = nil
			l.Records = append(l.Records, v)
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			l := ledgerFixture()
			mutate(&l)
			if _, err := ValidateLedger(l); err == nil {
				t.Fatal("accepted invalid ledger")
			}
		})
	}
}
func TestLedgerCheckCLIIsPlanningOnly(t *testing.T) {
	l := ledgerFixture()
	raw, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "ledger.json")
	if err := os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if n := Run([]string{"ledger-check", p}, &out, &diag); n != 0 || !strings.Contains(out.String(), "ledger-check.v1") {
		t.Fatalf("%d %s %s", n, &out, &diag)
	}
	if _, err := DecodeLedger(append(raw, []byte("{}")...)); err == nil {
		t.Fatal("accepted trailing data")
	}
}

func TestLedgerSharedPinnedReadDoesNotForceDependency(t *testing.T) {
	l := ledgerFixture()
	l.Records = append(l.Records, LedgerRecord{ID: "lint", Revision: 1, Kind: "implementation", State: "ready", Repo: "app", Owner: "lint-owner", Authority: "judge", Goal: "update lint", Reads: []string{"src/format.go"}, Writes: []string{"lint.go"}, Check: "check lint", Expected: "no findings", Evidence: "receipt"})
	if _, err := ValidateLedger(l); err != nil {
		t.Fatal(err)
	}
}

func TestLedgerJourneyProofRequiresDeclaredRouteAndStaysHeld(t *testing.T) {
	l := ledgerFixture()
	l.Records[2].Kind = "journey-proof"
	if _, err := ValidateLedger(l); err == nil {
		t.Fatal("accepted journey without declared surface")
	}
	l.Records[2].Route = "web"
	if _, err := ValidateLedger(l); err != nil {
		t.Fatalf("valid held web journey: %v", err)
	}
	l.Records[2].Route = "installed"
	if _, err := ValidateLedger(l); err == nil {
		t.Fatal("accepted unsupported surface")
	}
	l.Records[2].Route = "web"
	l.Records[2].State, l.Records[2].Hold, l.Records[2].After = "ready", "", nil
	if _, err := ValidateLedger(l); err == nil {
		t.Fatal("accepted unqualified journey as ready")
	}
}
