package audit

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFreezeFilesMarksWhatAReviewerCannotRead(t *testing.T) {
	root := t.TempDir()
	write := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(root, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("text.go", []byte("package p\n"))
	write("binary.bin", []byte("abc\x00def"))
	write("big.txt", []byte(strings.Repeat("a", MaxJudgedFileBytes+1)))
	linked := runtime.GOOS != "windows" && os.Symlink("text.go", filepath.Join(root, "link.go")) == nil
	inventory, err := ObserveFilesystemInventory(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := FreezeFiles(context.Background(), root, inventory)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]FrozenFile{}
	for _, f := range frozen.Files {
		got[f.Path] = f
	}
	if !got["text.go"].Judged || got["binary.bin"].Judged || got["binary.bin"].Skip != "binary" || got["big.txt"].Judged || got["big.txt"].Skip != "oversize" {
		t.Fatalf("classification: %+v", got)
	}
	if linked && (got["link.go"].Judged || got["link.go"].Skip != "symlink") {
		t.Fatalf("a symlink is judged: %+v", got["link.go"])
	}
	counts := frozen.SkipCounts()
	if counts["binary"] != 1 || counts["oversize"] != 1 || len(frozen.Judged()) != 1 {
		t.Fatalf("counts %v judged %d", counts, len(frozen.Judged()))
	}
}

func TestReadFrozenFilesRejectsAnEditedList(t *testing.T) {
	dir := t.TempDir()
	files := FrozenFiles{SchemaVersion: 1, Kind: OrdinaryFilesKind, Files: []FrozenFile{{Path: "a.go", Digest: "sha256:" + strings.Repeat("a", 64), Judged: true}}}
	files.Digest = frozenFilesDigest(files.Files)
	if err := WriteFrozenFiles(dir, files); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFrozenFiles(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "files.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), "a.go", "b.go", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFrozenFiles(dir); err == nil {
		t.Fatal("an edited file list was read")
	}
}

func gateFixture(t *testing.T, configured bool) string {
	t.Helper()
	root := t.TempDir()
	if configured {
		if err := os.WriteFile(filepath.Join(root, ".gate.toml"), []byte("setup = []\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func fakeGate(out string, code int, found bool, seen *[]string) GateRunner {
	return func(dir string, args ...string) (string, int, bool) {
		if seen != nil {
			*seen = append([]string{dir}, args...)
		}
		return out, code, found
	}
}

func gateRowsByID(rows []CheckRow) map[string]CheckRow {
	out := map[string]CheckRow{}
	for _, r := range rows {
		out[r.ID] = r
	}
	return out
}

func TestImportGateOnlyReadsTheStoredResult(t *testing.T) {
	git := GitFacts{Available: true, Commit: "abc", Tree: "tree1"}
	stored := `{"class_a":"pass","tests_status":"pass","tree":"tree1","workspaces":{"root":{"stored":["build"],"not_stored":[]}}}`
	var seen []string
	root := gateFixture(t, true)
	facts, rows := ImportGate(fakeGate(stored, 0, true, &seen), root, git)
	if !facts.Configured || !facts.Stored || len(rows) != 3 {
		t.Fatalf("facts %+v rows %+v", facts, rows)
	}
	for _, r := range rows {
		if r.Status != CheckChecked || r.Failed {
			t.Fatalf("a stored passing result must be CHECKED: %+v", r)
		}
	}
	want := []string{root, "stored", root, "--commit", "abc", "--to", "build"}
	if strings.Join(seen, "|") != strings.Join(want, "|") {
		t.Fatalf("the gate was called as %v, want %v", seen, want)
	}
}

func TestImportGateAcceptsStoredArtifactsOnlyForTheAuditedCommit(t *testing.T) {
	root := gateFixture(t, true)
	git := GitFacts{Available: true, Commit: "abc", Tree: "tree1"}
	stored := `{"commit":"abc","tree":"tree1","class_a":"pass","tests_status":"pass","workspaces":{"root":{"stored":[{"class":"build","step":"build:1","folder":"/private/output","sha256":{"bin/legion":"digest"}}],"not_stored":[]}}}`
	facts, rows := ImportGate(fakeGate(stored, 0, true, nil), root, git)
	if !facts.Stored || strings.Join(facts.Workspaces["root"].Stored, ",") != "build:1" || gateRowsByID(rows)["gate.build"].Status != CheckChecked {
		t.Fatalf("stored artifact not recognized: %+v, %+v", facts, rows)
	}
	for _, bad := range []string{
		strings.Replace(stored, "abc", "other", 1),
		strings.Replace(stored, "tree1", "", 1),
		strings.Replace(stored, "build:1", "", 1),
	} {
		_, rows := ImportGate(fakeGate(bad, 0, true, nil), root, git)
		if gateRowsByID(rows)["gate.build"].Status != CheckGap {
			t.Fatalf("invalid or unrelated evidence counted: %+v", rows)
		}
	}
}

func TestImportGateMissingOrStaleResultIsAGapWithTheGateCommand(t *testing.T) {
	git := GitFacts{Available: true, Commit: "abc", Tree: "tree1"}
	cases := map[string]struct {
		root   string
		git    GitFacts
		runner GateRunner
		gap    string
	}{
		"no git":        {gateFixture(t, true), GitFacts{}, fakeGate("", 0, true, nil), "no-git-commit"},
		"dirty":         {gateFixture(t, true), GitFacts{Available: true, Commit: "abc", Tree: "tree1", Dirty: true}, fakeGate("", 0, true, nil), "uncommitted-changes"},
		"not installed": {gateFixture(t, true), git, fakeGate("", 0, false, nil), "gate-not-installed"},
		"no result":     {gateFixture(t, true), git, fakeGate("no step list in the commit\n", 1, true, nil), "gate-no-stored-result"},
		"other tree":    {gateFixture(t, true), git, fakeGate(`{"class_a":"pass","tests_status":"pass","tree":"tree2","workspaces":{}}`, 0, true, nil), "gate-result-for-another-tree"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, rows := ImportGate(c.runner, c.root, c.git)
			if len(rows) != 3 {
				t.Fatalf("rows %+v", rows)
			}
			for _, r := range rows {
				if r.Status != CheckGap || !contains(r.Gaps, c.gap) || !strings.Contains(r.Close, "gate build "+FolderToken) {
					t.Fatalf("want a GAP %s with the gate command: %+v", c.gap, r)
				}
			}
		})
	}
}

func TestImportGateReadsEachStepOfTheStoredResult(t *testing.T) {
	git := GitFacts{Available: true, Commit: "abc", Tree: "tree1"}
	root := gateFixture(t, true)

	_, rows := ImportGate(fakeGate(`{"class_a":"fail","tests_status":"fail","tree":"tree1","workspaces":{"root":{"stored":[],"not_stored":["build"]}}}`, 0, true, nil), root, git)
	by := gateRowsByID(rows)
	if r := by["gate.preflight"]; r.Status != CheckChecked || !r.Failed {
		t.Fatalf("a failed stored preflight must stand as a failure: %+v", r)
	}
	if r := by["gate.tests"]; r.Status != CheckChecked || !r.Failed {
		t.Fatalf("failed stored tests must stand as a failure: %+v", r)
	}
	if r := by["gate.build"]; r.Status != CheckGap || !strings.Contains(r.Close, "--workspace root") {
		t.Fatalf("a build that is not stored needs the gate command for its workspace: %+v", r)
	}

	_, rows = ImportGate(fakeGate(`{"class_a":"pass","tests_status":"not-required","tree":"tree1","workspaces":{"root":{"stored":["build"],"not_stored":[]}}}`, 0, true, nil), root, git)
	if r := gateRowsByID(rows)["gate.tests"]; r.Status != CheckNA || r.Reason == "" {
		t.Fatalf("tests the gate does not require are NA with a reason: %+v", r)
	}

	_, rows = ImportGate(fakeGate(`{"class_a":"pass","tests_status":"pass","tree":"tree1","workspaces":{"root":{"stored":[],"not_stored":["build"]}}}`, 0, true, nil), root, git)
	if r := gateRowsByID(rows)["gate.build"]; r.Status != CheckGap {
		t.Fatalf("a build with a step not stored is a GAP: %+v", r)
	}

	_, rows = ImportGate(fakeGate(`{"class_a":"pass","tests_status":"missing","tree":"tree1","workspaces":{"root":{"stored":[],"not_stored":["build"],"build_status":"fail"}}}`, 0, true, nil), root, git)
	if r := gateRowsByID(rows)["gate.build"]; r.Status != CheckChecked || !r.Failed || !strings.Contains(r.Reason, "root") {
		t.Fatalf("a stored build that failed must stand as a failure, not as never run: %+v", r)
	}
}

func TestImportGateWithoutAGateFileIsNotApplicable(t *testing.T) {
	_, rows := ImportGate(fakeGate("", 0, true, nil), gateFixture(t, false), GitFacts{})
	if len(rows) != 3 {
		t.Fatalf("rows %+v", rows)
	}
	for _, r := range rows {
		if r.Status != CheckNA || r.Reason == "" {
			t.Fatalf("%+v", r)
		}
	}
}

func completeProvider(id string) PlannedProvider {
	return PlannedProvider{ID: id, Required: true, Executable: true, DenominatorCount: 2}
}

func TestRowFromOutcomeIsCheckedOnlyForACompleteResultWithoutGaps(t *testing.T) {
	p := completeProvider("x.check")
	complete := ProviderOutcome{ID: p.ID, Outcome: "finished", Attempts: 1, Result: NewProviderResult(p.ID, true, "complete", true, nil, nil, nil)}
	if row, _ := rowFromOutcome(p, "script", complete, nil, ""); row.Status != CheckChecked || row.Evidence != "checks/x.check.json" {
		t.Fatalf("%+v", row)
	}
	cases := map[string]struct {
		outcome ProviderOutcome
		extras  []string
		gap     string
	}{
		"partial":                     {ProviderOutcome{Outcome: "finished", Result: NewProviderResult(p.ID, true, "partial", false, nil, nil, nil)}, nil, "provider-incomplete"},
		"complete with gaps":          {ProviderOutcome{Outcome: "finished", Result: NewProviderResult(p.ID, true, "complete", true, []string{"scope-unproven"}, nil, nil)}, nil, "scope-unproven"},
		"failed":                      {ProviderOutcome{Outcome: "failed", Result: NewProviderResult(p.ID, true, "failed", false, nil, nil, nil)}, nil, "provider-failed"},
		"candidates":                  {ProviderOutcome{Outcome: "finished", Result: NewProviderResult(p.ID, true, "complete", true, nil, nil, nil)}, []string{"candidates-unadjudicated:x.check:2"}, "candidates-unadjudicated:x.check:2"},
		"complete but status partial": {ProviderOutcome{Outcome: "finished", Result: NewProviderResult(p.ID, true, "partial", true, nil, nil, nil)}, nil, "provider-incomplete"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			row, _ := rowFromOutcome(p, "script", c.outcome, c.extras, "")
			if row.Status != CheckGap || !contains(row.Gaps, c.gap) || row.Rerun == "" {
				t.Fatalf("%+v", row)
			}
		})
	}
	notApplicable := NewProviderResult(p.ID, true, "complete", true, nil, nil, nil)
	notApplicable["applicable"] = false
	if row, _ := rowFromOutcome(p, "script", ProviderOutcome{Outcome: "finished", Result: notApplicable}, nil, ""); row.Status != CheckGap {
		t.Fatalf("a provider that reports itself not applicable is not CHECKED: %+v", row)
	}
}

func TestRowFromOutcomeForACheckWithNoGoCodeSaysSo(t *testing.T) {
	p := PlannedProvider{ID: "x.unported", Required: true}
	row, _ := rowFromOutcome(p, "script", UnavailableProviderResult(p), nil, "")
	if row.Status != CheckGap || len(row.Gaps) != 1 || row.Gaps[0] != GapNoGoCode || row.Close != "" || row.Rerun != "" || row.Evidence != "" || !strings.Contains(row.Reason, "no Go code") {
		t.Fatalf("%+v", row)
	}
}

func TestPlannedDenominatorsCanBeRederived(t *testing.T) {
	repo, _ := nativeFixture(t)
	plan, err := CompileNativePlan(context.Background(), NativePlanRequest{Root: repo})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range plan.Providers {
		if m, ok := p.Selector.(map[string]any); ok && m["op"] == "securityCandidatesSelected" {
			continue
		}
		paths, err := plan.DenominatorPaths(p.ID)
		if err != nil || len(paths) != p.DenominatorCount {
			t.Errorf("%s: %d paths, want %d: %v", p.ID, len(paths), p.DenominatorCount, err)
		}
	}
}

func TestVerdictNeverPassesWithARequiredGapOrAnUnreadFile(t *testing.T) {
	base := func() *OrdinaryRun {
		return &OrdinaryRun{
			Rows:   []CheckRow{{ID: "a", Required: true, Status: CheckChecked}, {ID: "b", Required: true, Status: CheckNA}},
			Judged: 3, Scope: 3, Reviewed: 3,
		}
	}
	verdict := func(r *OrdinaryRun) (string, string) {
		r.Blockers, r.GapIDs = ordinaryBlockers(r)
		return ordinaryVerdict(r)
	}
	if v, w := verdict(base()); v != VerdictPass || w != VerdictPass {
		t.Fatalf("a clean, fully read run is PASS, got %s %s", v, w)
	}
	r := base()
	r.Rows = append(r.Rows, CheckRow{ID: "c", Required: true, Status: CheckGap, Gaps: []string{"tool-missing"}})
	if v, w := verdict(r); v != VerdictUnknown || w != VerdictUnknown {
		t.Fatalf("a GAP in a required check is UNKNOWN, got %s %s", v, w)
	}
	r = base()
	r.Rows = append(r.Rows, CheckRow{ID: "c", Required: false, Status: CheckGap, Gaps: []string{"optional"}})
	if v, _ := verdict(r); v != VerdictPass {
		t.Fatalf("a GAP in an optional check alone does not stop PASS, got %s", v)
	}
	r = base()
	r.Reviewed = 2
	if v, w := verdict(r); v != VerdictUnknown || w != VerdictUnknown {
		t.Fatalf("a file nobody read is UNKNOWN, got %s %s", v, w)
	}
	r = base()
	r.Scope, r.Reviewed = 0, 0
	if v, _ := verdict(r); v != VerdictUnknown {
		t.Fatalf("a run that read nothing is UNKNOWN, got %s", v)
	}
	r = base()
	r.Sampled, r.Scope, r.Reviewed = true, 2, 2
	if v, w := verdict(r); v != VerdictPass || w != VerdictUnknown {
		t.Fatalf("a sample gives PASS for its files and UNKNOWN for the whole, got %s %s", v, w)
	}
}

func TestVerdictBlocksOnStandingFindingsAndFailedGateRows(t *testing.T) {
	gap := CheckRow{ID: "c", Required: true, Status: CheckGap, Gaps: []string{"tool-missing"}}
	r := &OrdinaryRun{Rows: []CheckRow{gap}, Facts: OrdinaryFacts{Findings: []ToolFinding{{Check: "x", ID: "f", Severity: "high", Location: "a.go:1"}}}}
	r.Blockers, r.GapIDs = ordinaryBlockers(r)
	if v, w := ordinaryVerdict(r); v != VerdictBlock || w != VerdictBlock {
		t.Fatalf("a standing finding blocks even with open gaps, got %s %s", v, w)
	}
	r = &OrdinaryRun{Facts: OrdinaryFacts{Findings: []ToolFinding{{Check: "x", ID: "f", Severity: "low"}, {Check: "x", ID: "g", Severity: "medium"}}}, Judged: 1, Scope: 1, Reviewed: 1}
	r.Blockers, r.GapIDs = ordinaryBlockers(r)
	if v, _ := ordinaryVerdict(r); v != VerdictPass {
		t.Fatalf("a low or medium finding does not block, got %s", v)
	}
	r = &OrdinaryRun{Rows: []CheckRow{{ID: "gate.tests", Required: true, Status: CheckChecked, Failed: true}}, Judged: 1, Scope: 1, Reviewed: 1}
	r.Blockers, r.GapIDs = ordinaryBlockers(r)
	if v, _ := ordinaryVerdict(r); v != VerdictBlock {
		t.Fatalf("a failed stored gate result blocks, got %s", v)
	}
	r = &OrdinaryRun{Groups: []GroupStatus{{FindingGroup: FindingGroup{ID: "g001", Severity: "high"}, Challenge: ChallengeRefuted}, {FindingGroup: FindingGroup{ID: "g002", Severity: "high"}, Challenge: "unchallenged"}}, Judged: 1, Scope: 1, Reviewed: 1}
	r.Blockers, r.GapIDs = ordinaryBlockers(r)
	if len(r.Blockers) != 1 || !strings.Contains(r.Blockers[0], "g002") {
		t.Fatalf("only the group nobody refuted blocks: %v", r.Blockers)
	}
	if got := PreReviewVerdict(OrdinaryFacts{Checks: []CheckRow{{ID: "a", Status: CheckChecked}}}); got != VerdictUnknown {
		t.Fatalf("a run nobody reviewed is never PASS, got %s", got)
	}
}

func TestGroupFindingsMergesOneRootCauseOfOneFile(t *testing.T) {
	finding := func(id, severity, cause, path string) ReviewFinding {
		return ReviewFinding{ID: id, Severity: severity, Title: "t", Claim: "c", Cause: cause, Path: path, Line: 3, Quote: "some quoted line of code"}
	}
	records := []ReviewRecord{
		{Lens: "reasoning.correctness", Unit: "u001", Findings: []ReviewFinding{finding("a", "low", "Off by one", "a.go"), finding("b", "high", "other cause", "a.go")}},
		{Lens: "reasoning.resilience", Unit: "u001", Findings: []ReviewFinding{finding("c", "medium", "off  by   one", "a.go"), finding("d", "low", "Off by one", "b.go")}},
	}
	groups := GroupFindings(records)
	if len(groups) != 3 {
		t.Fatalf("groups %+v", groups)
	}
	var merged *FindingGroup
	for i := range groups {
		if groups[i].Path == "a.go" && groups[i].Cause == "off by one" {
			merged = &groups[i]
		}
	}
	if merged == nil || len(merged.Members) != 2 || merged.Severity != "medium" {
		t.Fatalf("one file and one root cause must be one group with the highest severity: %+v", groups)
	}
	again := GroupFindings(records)
	for i := range groups {
		if groups[i].ID != again[i].ID || groups[i].Digest != again[i].Digest {
			t.Fatal("grouping is not a function of the findings alone")
		}
	}
	records[0].Findings[0].Quote = "a different quoted line"
	if GroupFindings(records)[0].Digest == groups[0].Digest && GroupFindings(records)[1].Digest == groups[1].Digest && GroupFindings(records)[2].Digest == groups[2].Digest {
		t.Fatal("a changed quote did not change any group digest")
	}
}

func TestReadOrdinaryFactsRejectsADuplicateOrReasonlessRow(t *testing.T) {
	dir := t.TempDir()
	files := FrozenFiles{SchemaVersion: 1, Kind: OrdinaryFilesKind, Files: []FrozenFile{{Path: "a.go", Digest: "sha256:" + strings.Repeat("a", 64), Judged: true}}}
	files.Digest = frozenFilesDigest(files.Files)
	if err := WriteFrozenFiles(dir, files); err != nil {
		t.Fatal(err)
	}
	for name, rows := range map[string][]CheckRow{
		"duplicate":     {{ID: "a", Status: CheckChecked}, {ID: "a", Status: CheckNA}},
		"gap no reason": {{ID: "a", Status: CheckGap}},
		"fourth state":  {{ID: "a", Status: "PASS"}},
	} {
		t.Run(name, func(t *testing.T) {
			run := t.TempDir()
			if err := WriteFrozenFiles(run, files); err != nil {
				t.Fatal(err)
			}
			facts := NewOrdinaryFacts(GitFacts{}, files, GateFacts{}, nil, rows, nil)
			if err := WriteOrdinaryFacts(run, facts); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadOrdinaryFacts(run); err == nil {
				t.Fatal("an inconsistent facts.json was read")
			}
		})
	}
	good := NewOrdinaryFacts(GitFacts{}, files, GateFacts{}, nil, []CheckRow{{ID: "a", Status: CheckGap, Gaps: []string{"x"}}}, nil)
	if err := WriteOrdinaryFacts(dir, good); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadOrdinaryFacts(dir); err != nil {
		t.Fatal(err)
	}
	if !IsOrdinaryRun(dir) {
		t.Fatal("a run with facts.json of kind legion-audit-facts is not recognised")
	}
}

func TestRenderStatusTableFillsPlaceholdersAndEscapesPipes(t *testing.T) {
	rows := []CheckRow{{ID: "a", Kind: "script", Status: CheckGap, Gaps: []string{"x|y"}, Rerun: "legion audit " + FolderToken, Close: "run " + RunToken}}
	table := RenderStatusTable(rows, "/repo", "/repo/.audit/r1")
	if !strings.Contains(table, "x\\|y") || !strings.Contains(table, "run /repo/.audit/r1") || strings.Contains(table, FolderToken) {
		t.Fatalf("%s", table)
	}
}
