package audit

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestOrdinaryReportSeparatesOpenReviewsFromRequiredCheckGaps(t *testing.T) {
	r := &OrdinaryRun{Reviewed: 1, Scope: 1, Judged: 1,
		Plan: &ReviewPlan{Lenses: []ReviewLens{{ID: "reasoning.correctness", Units: []string{"u001"}}, {ID: "reasoning.architecture", Units: []string{"u001"}}}},
		Rows: []CheckRow{{ID: "scanner", Status: CheckChecked, Required: true, Evidence: "checks/scanner.json"}},
		Groups: []GroupStatus{
			{FindingGroup: FindingGroup{ID: "g001", Severity: "low", Path: "a.go"}, Challenge: "unchallenged"},
			{FindingGroup: FindingGroup{ID: "g002", Severity: "medium", Path: "b.go"}, Challenge: ChallengeUncertain},
		},
	}
	r.Blockers, r.GapIDs = ordinaryBlockers(r)
	r.Verdict, r.Whole = ordinaryVerdict(r)
	original := append([]GroupStatus(nil), r.Groups...)
	report := RenderOrdinaryReport(r, "dir", "run")
	for _, token := range []string{"0 GAP in required checks", "0 of 2 lens assignments", "1 awaiting challenge", "1 uncertain", "legion audit challenge", "legion audit units", "g001", "g002"} {
		if !strings.Contains(report, token) {
			t.Errorf("missing %q in %s", token, report)
		}
	}
	if r.Verdict != VerdictUnknown || len(r.GapIDs) != 1 || strings.Contains(report, "\nNone.\n") || strings.Contains(report, "2 required checks") || !reflect.DeepEqual(original, r.Groups) {
		t.Fatalf("misstated obligations or mutated groups: %s", report)
	}
}

func TestOrdinaryPassAllowsNonblockingFindings(t *testing.T) {
	r := &OrdinaryRun{Reviewed: 1, Scope: 1, Judged: 1,
		Groups: []GroupStatus{{FindingGroup: FindingGroup{ID: "g001", Severity: "medium", Path: "profile.py"}, Challenge: ChallengeConfirmed}}}
	r.Blockers, r.GapIDs = ordinaryBlockers(r)
	r.Verdict, r.Whole = ordinaryVerdict(r)
	report := RenderOrdinaryReport(r, "dir", "run")
	if r.Verdict != VerdictPass || strings.Contains(report, "no finding stands") || !strings.Contains(report, "no blocking finding") || !strings.Contains(report, "g001") {
		t.Fatal(report)
	}
}

func TestOrdinaryReportSummarizesDecisionsWithoutLosingUncertainty(t *testing.T) {
	row := CheckRow{ID: "docs.contract", Status: CheckGap, Required: true, Gaps: []string{"gate-report-missing:docs.contract"}}
	r := &OrdinaryRun{Scope: 1, Judged: 1, Reviewed: 1}
	for i := 0; i < 1000; i++ {
		subject := fmt.Sprintf("review-%05d", i)
		row.Gaps = append(row.Gaps, "uncertain:"+subject)
		r.Decisions = append(r.Decisions, ObservationDecision{Subject: subject, Verdict: ChallengeUncertain, Reason: "Need independent source evidence."})
	}
	r.Decisions = append(r.Decisions, ObservationDecision{Subject: "positive", Verdict: ChallengeConfirmed, Reason: "Confirmed by the consumer."}, ObservationDecision{Subject: "negative", Verdict: ChallengeRefuted, Reason: "Counterevidence in the declared standard."})
	r.Rows = []CheckRow{row}
	r.Blockers, r.GapIDs = ordinaryBlockers(r)
	r.Verdict, r.Whole = ordinaryVerdict(r)
	before := r.Record()
	body := RenderOrdinaryReport(r, "dir", "run")
	for _, token := range []string{"1 confirmed", "1 refuted", "1000 uncertain", "gate-report-missing:docs.contract", "[decisions](decisions/)", "decisions/" + decisionFile("positive"), "decisions/" + decisionFile("negative")} {
		if !strings.Contains(body, token) {
			t.Errorf("missing %q", token)
		}
	}
	if len(body) > 6000 || len(r.Decisions) != 1002 || len(r.Rows[0].Gaps) != 1001 || !reflect.DeepEqual(before, r.Record()) || body != RenderOrdinaryReport(r, "dir", "run") {
		t.Fatalf("length=%d, records=%d, gaps=%d", len(body), len(r.Decisions), len(r.Rows[0].Gaps))
	}
}

func TestUnresolvedLensDispute(t *testing.T) {
	g := FindingGroup{ID: "g003", Path: "p.ts", Severity: "high", Cause: "contested claim", Members: []GroupMember{{Lens: "a", Line: 3, Claim: "claim A"}, {Lens: "b", Line: 3, Claim: "claim B"}}}
	valid := func() bool { return validChallengeStatus(g, ChallengeUncertain, "disputed") }
	if !valid() || validChallengeStatus(g, ChallengeConfirmed, "disputed") || validChallengeStatus(g, ChallengeUncertain, "other") {
		t.Fatal("bad dispute validation")
	}
	r := &OrdinaryRun{Groups: []GroupStatus{{FindingGroup: g, Challenge: ChallengeUncertain, Status: "disputed", Reason: "Missing caller evidence"}}}
	report := RenderOrdinaryReport(r, "folder", "run")
	if strings.Count(report, "Status: disputed") != 1 || strings.Contains(report, "claim A") || strings.Contains(report, "claim B") || strings.Contains(report, g.Cause) || !strings.Contains(report, "Missing caller evidence") {
		t.Fatal(report)
	}
	g.Members[1].Line = 4
	if valid() {
		t.Fatal("lost another location")
	}
	g.Members[1] = g.Members[0]
	if valid() {
		t.Fatal("duplicate from one lens")
	}
}

func TestAdditionalCallerLocationSurvivesChallengeAndReport(t *testing.T) {
	f := ReviewFinding{ID: "a", Path: "account.rs", Line: 1, Quote: "pub fn debit() {}", Title: "Guard removed", Claim: "Unexpected success", Cause: "missing guard", Severity: "high", Reproduction: "transfer()", Evidence: []string{"account.rs:1", "transfer.rs:2"}}
	record := ReviewRecord{Files: []string{"account.rs", "transfer.rs"}, Unit: "u1", Lens: "reasoning.correctness", Findings: []ReviewFinding{f}}
	before := GroupFindings([]ReviewRecord{record})[0].Digest
	src := map[string][]byte{"account.rs": []byte(f.Quote), "transfer.rs": []byte("// caller\nfrom.debit(amount)?;")}
	loc := ReviewLocation{Path: "transfer.rs", Line: 2, Text: "from.debit(amount)?;"}
	record.Findings[0].Locations = []ReviewLocation{loc}
	if err := validateRecordedFindings(record, src); err != nil {
		t.Fatal(err)
	}
	g := GroupFindings([]ReviewRecord{record})[0]
	if g.Digest == before || len(g.Members[0].Locations) != 1 || g.Members[0].Locations[0] != loc {
		t.Fatal(g)
	}
	report := RenderOrdinaryReport(&OrdinaryRun{Groups: []GroupStatus{{FindingGroup: g, Challenge: ChallengeConfirmed}}}, "folder", "run")
	if !strings.Contains(report, loc.Path) || !strings.Contains(report, loc.Text) {
		t.Fatal(report)
	}
	for _, bad := range []ReviewLocation{{Path: "other.rs", Line: 2, Text: loc.Text}, {Path: loc.Path, Line: 1, Text: loc.Text}, {Path: loc.Path, Line: 2, Text: "from.credit(amount)?;"}} {
		record.Findings[0].Locations = []ReviewLocation{bad}
		if validateRecordedFindings(record, src) == nil {
			t.Fatal(bad)
		}
	}
	record.Findings[0].Locations = []ReviewLocation{loc}
	record.Findings[0].Evidence = f.Evidence[:1]
	if validateRecordedFindings(record, src) == nil {
		t.Fatal("unbound caller location")
	}
}

func TestChallengeSeverityCalibratesBlockersAndGaps(t *testing.T) {
	if !validChallengeSeverity(ChallengeConfirmed, "") || !validChallengeSeverity(ChallengeUncertain, "low") || validChallengeSeverity(ChallengeRefuted, "low") || validChallengeSeverity(ChallengeConfirmed, "severe") {
		t.Fatal("severity admitted on a refutation or outside the four levels")
	}
	group := func(id, severity, challenge string) GroupStatus {
		return GroupStatus{FindingGroup: FindingGroup{ID: id, Severity: severity, Path: id + ".go"}, Challenge: challenge}
	}
	// A confirmed group calibrated to medium and a medium uncertain one leave a PASS.
	calibrated := group("g001", "medium", ChallengeConfirmed)
	calibrated.LensSeverity = "high"
	r := &OrdinaryRun{Reviewed: 1, Scope: 1, Judged: 1, Groups: []GroupStatus{calibrated, group("g002", "medium", ChallengeUncertain)}}
	r.Blockers, r.GapIDs = ordinaryBlockers(r)
	r.Verdict, r.Whole = ordinaryVerdict(r)
	report := RenderOrdinaryReport(r, "dir", "run")
	if r.Verdict != VerdictPass || len(r.Blockers) != 0 || len(r.GapIDs) != 0 || !strings.Contains(report, "Severity calibrated from high") || !strings.Contains(report, "g002") {
		t.Fatalf("%s %v %v %s", r.Verdict, r.Blockers, r.GapIDs, report)
	}
	// A high uncertain group still blocks and stays a gap; an unchallenged low one stays a gap.
	r = &OrdinaryRun{Reviewed: 1, Scope: 1, Judged: 1, Groups: []GroupStatus{group("g003", "high", ChallengeUncertain), group("g004", "low", "unchallenged")}}
	r.Blockers, r.GapIDs = ordinaryBlockers(r)
	if len(r.Blockers) != 1 || !reflect.DeepEqual(r.GapIDs, []string{"challenge.g003", "challenge.g004"}) {
		t.Fatalf("%v %v", r.Blockers, r.GapIDs)
	}
}

func TestOnlyUnsuppliedOptionalInputsMakeAGapAdvisory(t *testing.T) {
	for _, gaps := range [][]string{
		{"gate-report-missing:code.rust.targets"}, {"unavailable:visual-spec-not-supplied"},
		{"imported-sarif-execution-unverified", "imported-sarif-not-supplied"},
		{"policy-denominator-zero", "unavailable:artifact-not-produced:governance.policy"},
		{"provenance-evidence-missing", "sbom-evidence-missing"},
	} {
		if !notSuppliedOnly(gaps) {
			t.Errorf("%v must be advisory", gaps)
		}
	}
	for _, gaps := range [][]string{
		nil, {"imported-sarif-execution-unverified"}, {"policy-denominator-zero"}, {"gate-build-not-stored"},
		{"gate-report-missing:code.rust.targets", "artifact-digest-mismatch"}, {"trivy-unexamined-inputs"},
	} {
		if notSuppliedOnly(gaps) {
			t.Errorf("%v must stay required", gaps)
		}
	}
}
