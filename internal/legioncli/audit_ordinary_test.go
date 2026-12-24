package legioncli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func copyFixture(t *testing.T, name string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", "audit", name))); err != nil {
		t.Fatal(err)
	}
	return root
}

func auditJSON(t *testing.T, args ...string) (int, map[string]any, string) {
	t.Helper()
	var out, diag bytes.Buffer
	code := runAudit(args, &out, &diag, true)
	var doc map[string]any
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("output is not JSON: %q (%v) stderr %s", out.String(), err, diag.String())
		}
	}
	return code, doc, diag.String()
}

func newRun(t *testing.T, root string, extra ...string) string {
	t.Helper()
	code, doc, diag := auditJSON(t, append([]string{root}, extra...)...)
	if doc == nil || doc["kind"] != "legion-audit-ordinary-run" || (code != 1 && code != 2) {
		t.Fatalf("code=%d doc=%v stderr=%s", code, doc, diag)
	}
	run, _ := doc["run"].(string)
	return run
}

func noShellCheck(t *testing.T) []string {
	t.Helper()
	return []string{"--shellcheck", filepath.Join(t.TempDir(), "no-shellcheck")}
}

func readFacts(t *testing.T, run string) audit.OrdinaryFacts {
	t.Helper()
	facts, err := audit.ReadOrdinaryFacts(run)
	if err != nil {
		t.Fatal(err)
	}
	return facts
}

func mustRow(t *testing.T, facts audit.OrdinaryFacts, id string) audit.CheckRow {
	t.Helper()
	for _, row := range facts.Checks {
		if row.ID == id {
			return row
		}
	}
	t.Fatalf("no row for %s", id)
	return audit.CheckRow{}
}

func fakeShellCheck(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	path := filepath.Join(t.TempDir(), "shellcheck")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOrdinaryAuditMissingToolIsAGapNeverChecked(t *testing.T) {
	root := copyFixture(t, "service")
	run := newRun(t, root, noShellCheck(t)...)
	row := mustRow(t, readFacts(t, run), "security.scanner-shellcheck")
	if row.Status != audit.CheckGap || len(row.Gaps) == 0 || row.Findings != 0 || row.Rerun == "" {
		t.Fatalf("a check whose tool is missing must be a GAP with a command: %+v", row)
	}
}

func TestOrdinaryAuditMissingShellCheckNamesTheInstallCommand(t *testing.T) {
	root := copyFixture(t, "service")
	run := newRun(t, root, noShellCheck(t)...)
	facts := readFacts(t, run)
	row := mustRow(t, facts, "security.scanner-shellcheck")
	if !contains(row.Gaps, "shellcheck-tool-unavailable") || !strings.Contains(row.Close, "install ShellCheck") {
		t.Fatalf("the gap does not name the tool or its install command: %+v", row)
	}
	var found bool
	for _, tool := range facts.Tools {
		if tool.Check == "security.scanner-shellcheck" {
			found = true
			if tool.Status != "missing-executable" || tool.ExitCode != nil || tool.Output != "" {
				t.Fatalf("a tool that never ran has a run record: %+v", tool)
			}
		}
	}
	if !found {
		t.Fatal("facts.json has no record of the shellcheck attempt")
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func TestOrdinaryAuditUnreadableToolOutputIsAGapNotZeroFindings(t *testing.T) {
	for name, body := range map[string]string{
		"not json":    "echo 'this is not a shellcheck report'",
		"exit status": "exit 3",
		"no output":   "exit 0",
	} {
		t.Run(name, func(t *testing.T) {
			root := copyFixture(t, "service")
			code, doc, diag := auditJSON(t, root, "--shellcheck", fakeShellCheck(t, body))
			if doc == nil || (code != 1 && code != 2) {
				t.Fatalf("code=%d doc=%v stderr=%s", code, doc, diag)
			}
			run, _ := doc["run"].(string)
			row := mustRow(t, readFacts(t, run), "security.scanner-shellcheck")
			if row.Status != audit.CheckGap || row.Findings != 0 || len(row.Gaps) == 0 {
				t.Fatalf("unreadable tool output must be a GAP, never zero findings: %+v", row)
			}
			if doc["verdict"] == audit.VerdictPass {
				t.Fatal("verdict PASS with an unreadable scanner result")
			}
		})
	}
}

func TestOrdinaryAuditAReadableScannerReportIsCheckedWithoutAReviewer(t *testing.T) {
	root := copyFixture(t, "service")
	tool := fakeShellCheck(t, "case \"$1\" in\n--version) echo 'version: 0.9.0';;\n*) echo '[]';;\nesac")
	run := newRun(t, root, "--shellcheck", tool)
	facts := readFacts(t, run)
	row := mustRow(t, facts, "security.scanner-shellcheck")
	if row.Status != audit.CheckChecked || row.Findings != 0 || row.Evidence != "tools/shellcheck.json" {
		t.Fatalf("a readable, in-scope scanner report is CHECKED: %+v", row)
	}
	for _, rec := range facts.Tools {
		if rec.Check == "security.scanner-shellcheck" && (rec.Status != "ran" || rec.ExitCode == nil || *rec.ExitCode != 0 || !strings.Contains(rec.Version, "0.9.0")) {
			t.Fatalf("tool record: %+v", rec)
		}
	}
}

func TestOrdinaryPythonNeedsSourceOrProjectEvidence(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("entry.ts", "export const ready = true;\n")
	write("package.json", "{\"name\":\"ordinary-example\"}\n")
	plain := readFacts(t, newRun(t, root))
	if row := mustRow(t, plain, "code.python"); row.Status != audit.CheckNA || row.Reason == "" {
		t.Fatalf("no Python inputs: %+v", row)
	}
	if row := mustRow(t, plain, "supply-chain.license-sbom-provenance"); row.Status != audit.CheckGap || !strings.Contains(row.Close, "CycloneDX") {
		t.Fatalf("need a concrete recovery step: %+v", row)
	}
	write("pyproject.toml", "[project]\nname = 'sample'\n")
	row := mustRow(t, readFacts(t, newRun(t, root)), "code.python")
	if row.Status != audit.CheckGap || !strings.Contains(row.Close, "Python source") {
		t.Fatalf("configured Python must remain visible: %+v", row)
	}
	write("entry.py", "print(1)\n")
	row = mustRow(t, readFacts(t, newRun(t, root)), "code.python")
	if row.Status != audit.CheckGap || !contains(row.Gaps, "ruff-tool-unavailable") {
		t.Fatalf("Python source without Ruff: %+v", row)
	}
}

func TestOrdinaryGoToolsCountAllNestedModuleInputsEvenWhenUnavailable(t *testing.T) {
	root := t.TempDir()
	for _, folder := range []string{"qa", "nested/utility"} {
		dir := filepath.Join(root, folder)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.test/"+folder+"\n\ngo 1.22\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", t.TempDir())
	facts := readFacts(t, newRun(t, root))
	for _, id := range []string{"go.staticcheck", "go.govulncheck"} {
		if row := mustRow(t, facts, id); row.Files != 2 || row.Status != audit.CheckGap {
			t.Errorf("%s should name two missing module checks, got %+v", id, row)
		}
	}
}

func TestOrdinaryAuditEveryApplicableCheckAppearsExactlyOnce(t *testing.T) {
	for _, name := range []string{"service", "app"} {
		t.Run(name, func(t *testing.T) {
			run := newRun(t, copyFixture(t, name), noShellCheck(t)...)
			facts := readFacts(t, run)
			specs, err := audit.LoadNativeDefaultProviderSpecs()
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]bool{"gate.preflight": true, "gate.build": true, "gate.tests": true, "go.staticcheck": true, "go.govulncheck": true}
			for _, id := range []string{"generic.source-accounting", "native.family-suite", "code.c-family", "code.php-ruby"} {
				want[id] = true
			}
			for _, spec := range specs {
				if spec.Selectable {
					want[spec.ID] = true
				}
			}
			seen := map[string]int{}
			for _, row := range facts.Checks {
				seen[row.ID]++
				switch row.Status {
				case audit.CheckChecked:
					if len(row.Gaps) != 0 || row.Evidence == "" {
						t.Errorf("CHECKED row without evidence or with gaps: %+v", row)
					}
					if file, _, hasPart := strings.Cut(row.Evidence, "#"); !hasPart {
						if _, err := os.Stat(filepath.Join(run, filepath.FromSlash(file))); err != nil {
							t.Errorf("evidence of %s is missing: %v", row.ID, err)
						}
					}
				case audit.CheckNA:
					if row.Reason == "" {
						t.Errorf("NA row without a reason: %+v", row)
					}
				case audit.CheckGap:
					if len(row.Gaps) == 0 || (row.Rerun == "" && !contains(row.Gaps, audit.GapNoGoCode) && !contains(row.Gaps, audit.GapToolHeld) && !contains(row.Gaps, audit.GapNoToolInput)) {
						t.Errorf("GAP row without a reason or a command: %+v", row)
					}
					if contains(row.Gaps, audit.GapNoGoCode) && (row.Close != "" || row.Rerun != "" || contains(row.Gaps, "provider-failed") || row.Reason == "") {
						t.Errorf("a check with no Go code must say so and offer no command: %+v", row)
					}
				default:
					t.Errorf("row %s has state %q", row.ID, row.Status)
				}
			}
			for id := range want {
				if seen[id] != 1 {
					t.Errorf("check %s appears %d times", id, seen[id])
				}
			}
			for id, n := range seen {
				if !want[id] {
					t.Errorf("unexpected row %s (%d)", id, n)
				}
			}
			counts := facts.Counts
			if counts[audit.CheckChecked]+counts[audit.CheckNA]+counts[audit.CheckGap] != len(facts.Checks) {
				t.Errorf("counts %v do not add up to %d rows", counts, len(facts.Checks))
			}
		})
	}
}

func TestOrdinaryAuditSameInputGivesTheSameFacts(t *testing.T) {
	root := copyFixture(t, "service")
	args := noShellCheck(t)
	first := newRun(t, root, args...)
	second := newRun(t, root, args...)
	if first == second {
		t.Fatal("two runs share a folder")
	}
	a, err := os.ReadFile(filepath.Join(first, "facts.json"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(second, "facts.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("facts.json differs between two runs of the same input:\n%s\n---\n%s", a, b)
	}
	af, err := os.ReadFile(filepath.Join(first, "files.json"))
	if err != nil {
		t.Fatal(err)
	}
	bf, err := os.ReadFile(filepath.Join(second, "files.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(af, bf) {
		t.Fatal("files.json differs between two runs of the same input")
	}
}

func TestOrdinaryAuditWritesNoSignatureAndRunsNoProjectCommand(t *testing.T) {
	root := copyFixture(t, "service")
	marker := filepath.Join(root, "project-command-ran")
	write := func(rel, body string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("package.json", `{"name":"fixture","scripts":{"build":"touch project-command-ran","test":"touch project-command-ran","lint":"touch project-command-ran"}}`)
	write(".legion/config.json", `{"verify":{"commands":["touch project-command-ran"]}}`)
	write(".gate.toml", "setup = [{ cmd = \"touch project-command-ran\", reads = [] }]\n")
	run := newRun(t, root, noShellCheck(t)...)
	if _, err := os.Lstat(marker); err == nil {
		t.Fatal("the audit ran a project command")
	}
	for _, name := range []string{"plan.json", "events.jsonl", "events.head.json", "journal-anchor.json", "provider-receipts", "report.json", "report.sarif"} {
		if _, err := os.Lstat(filepath.Join(run, name)); err == nil {
			t.Fatalf("an ordinary run wrote %s", name)
		}
	}
	for _, id := range []string{"legacy.quality.build", "legacy.quality.test"} {
		for _, row := range readFacts(t, run).Checks {
			if row.ID == id && row.Status == audit.CheckChecked {
				t.Fatalf("%s is CHECKED without a stored gate result: %+v", id, row)
			}
		}
	}
}

func firstLens(t *testing.T, run string) string {
	t.Helper()
	files, err := audit.ReadFrozenFiles(run)
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := audit.ReadLensScopes(run, files)
	if err != nil {
		t.Fatal(err)
	}
	ids := audit.DefaultReviewLenses(scopes)
	if len(ids) == 0 {
		t.Fatal("the fixture has no lens with files to read")
	}
	sort.Strings(ids)
	return ids[0]
}

func planUnits(t *testing.T, run string, args ...string) map[string]any {
	t.Helper()
	code, doc, diag := auditJSON(t, append([]string{"units", run}, args...)...)
	plan, _ := doc["plan"].(map[string]any)
	if code != 0 || plan == nil {
		t.Fatalf("units: code=%d doc=%v stderr=%s", code, doc, diag)
	}
	return plan
}

func unitHolding(t *testing.T, plan map[string]any, path string) map[string]any {
	t.Helper()
	for _, raw := range plan["units"].([]any) {
		unit := raw.(map[string]any)
		for _, f := range unit["files"].([]any) {
			if f == path {
				return unit
			}
		}
	}
	t.Fatalf("no unit holds %s", path)
	return nil
}

func lineOf(t *testing.T, root, rel, needle string) (int, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, needle) {
			return i + 1, line
		}
	}
	t.Fatalf("%s has no line with %q", rel, needle)
	return 0, ""
}

func findingJSON(id, severity, cause, path string, line int, text string) map[string]any {
	return map[string]any{
		"id": id, "severity": severity, "title": "title of " + id, "claim": "claim of " + id, "cause": cause,
		"anchor": map[string]any{"path": path, "line": line, "text": text}, "evidence": []string{fmt.Sprintf("%s:%d", path, line)},
	}
}

func writeLensResult(t *testing.T, dir, lens string, plan, unit map[string]any, findings ...map[string]any) string {
	t.Helper()
	if findings == nil {
		findings = []map[string]any{}
	}
	doc := map[string]any{
		"schemaVersion": 1, "kind": "legion-lens-result", "provider": lens, "packetDigest": unit["digest"], "planDigest": plan["filesDigest"],
		"complete": true, "findings": findings, "withdrawn": []any{}, "verdicts": []any{},
	}
	invocations, _ := plan["invocations"].([]any)
	for _, raw := range invocations {
		if ref := raw.(map[string]any); ref["lens"] == lens && ref["unit"] == unit["id"] {
			doc["invocationDigest"] = ref["digest"]
		}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, lens+"."+unit["id"].(string)+".json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func ingestResult(t *testing.T, run, lens, path string) (int, map[string]any, string) {
	t.Helper()
	return auditJSON(t, "ingest", "--run", run, "--provider", lens, "--result", path)
}

func TestIngestRejectsAnAlteredOrTooShortQuote(t *testing.T) {
	root := copyFixture(t, "service")
	run := newRun(t, root, noShellCheck(t)...)
	lens := firstLens(t, run)
	plan := planUnits(t, run, "--lens", lens)
	unit := unitHolding(t, plan, "main.go")
	line, text := lineOf(t, root, "main.go", "value := compute(41)")
	path := writeLensResult(t, t.TempDir(), lens, plan, unit,
		findingJSON("ok", "high", "cause a", "main.go", line, text),
		findingJSON("altered", "high", "cause b", "main.go", line, strings.Replace(text, "41", "42", 1)),
		findingJSON("short", "high", "cause c", "main.go", line, "value"),
		findingJSON("other-line", "high", "cause d", "main.go", line+1, text),
	)
	code, doc, diag := ingestResult(t, run, lens, path)
	if code != 2 || doc == nil || doc["stored"] != false {
		t.Fatalf("code=%d doc=%v stderr=%s", code, doc, diag)
	}
	rejected := map[string]bool{}
	for _, raw := range doc["rejected"].([]any) {
		rejected[raw.(map[string]any)["id"].(string)] = true
	}
	if len(rejected) != 3 || !rejected["altered"] || !rejected["short"] || !rejected["other-line"] {
		t.Fatalf("rejected %v, want altered, short and other-line", rejected)
	}
	if records, err := audit.ReadReviewRecords(run); err != nil || len(records) != 0 {
		t.Fatalf("a refused result was stored: %+v, err %v", records, err)
	}
	fixed := writeLensResult(t, t.TempDir(), lens, plan, unit, findingJSON("ok", "high", "cause a", "main.go", line, text))
	if code, doc, diag := ingestResult(t, run, lens, fixed); code != 0 || doc["results"].([]any)[0].(map[string]any)["accepted"] != float64(1) {
		t.Fatalf("corrected result: code=%d doc=%v stderr=%s", code, doc, diag)
	}
	records, err := audit.ReadReviewRecords(run)
	if err != nil || len(records) != 1 || len(records[0].Findings) != 1 || records[0].Findings[0].ID != "ok" {
		t.Fatalf("records %+v, err %v", records, err)
	}
}

func TestIngestRefusesAResultForAnotherUnitOrChangedFile(t *testing.T) {
	root := copyFixture(t, "service")
	run := newRun(t, root, noShellCheck(t)...)
	lens := firstLens(t, run)
	plan := planUnits(t, run, "--lens", lens)
	unit := unitHolding(t, plan, "main.go")
	wrong := map[string]any{"id": unit["id"], "digest": "sha256:" + strings.Repeat("0", 64)}
	if code, _, _ := ingestResult(t, run, lens, writeLensResult(t, t.TempDir(), lens, plan, wrong)); code != 2 {
		t.Fatalf("a result for an unknown unit digest was accepted: exit %d", code)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, diag := ingestResult(t, run, lens, writeLensResult(t, t.TempDir(), lens, plan, unit)); code != 2 || !strings.Contains(diag, "changed since the file list was frozen") {
		t.Fatalf("a result over a changed file was accepted: exit %d %s", code, diag)
	}
	if records, err := audit.ReadReviewRecords(run); err != nil || len(records) != 0 {
		t.Fatalf("refused results left records: %+v %v", records, err)
	}
}

func reviewEverything(t *testing.T, run string, plan map[string]any, mark func(lens string, unit map[string]any) []map[string]any) {
	t.Helper()
	units := map[string]map[string]any{}
	for _, raw := range plan["units"].([]any) {
		unit := raw.(map[string]any)
		units[unit["id"].(string)] = unit
	}
	dir := t.TempDir()
	for _, raw := range plan["lenses"].([]any) {
		lens := raw.(map[string]any)
		for _, id := range lens["units"].([]any) {
			unit := units[id.(string)]
			var findings []map[string]any
			if mark != nil {
				findings = mark(lens["id"].(string), unit)
			}
			code, doc, diag := ingestResult(t, run, lens["id"].(string), writeLensResult(t, dir, lens["id"].(string), plan, unit, findings...))
			if code != 0 {
				t.Fatalf("ingest %s %s: code=%d doc=%v stderr=%s", lens["id"], id, code, doc, diag)
			}
		}
	}
}

func TestJourneyServiceRepository(t *testing.T) {
	root := copyFixture(t, "service")
	run := newRun(t, root, noShellCheck(t)...)
	facts := readFacts(t, run)
	if row := mustRow(t, facts, "security.scanner-shellcheck"); row.Status != audit.CheckGap {
		t.Fatalf("with ShellCheck absent the shell check must be a GAP: %+v", row)
	}
	for _, id := range []string{"gate.preflight", "gate.build", "gate.tests"} {
		row := mustRow(t, facts, id)
		if row.Status != audit.CheckGap || !strings.Contains(row.Close, "gate build") {
			t.Fatalf("a repository with a .gate.toml and no stored result needs the gate command: %+v", row)
		}
	}
	line, text := lineOf(t, root, "main.go", "value := compute(41)")
	plan := planUnits(t, run, "--skill-dir", auditSkillDir(t))
	for _, raw := range plan["lenses"].([]any) {
		lens := raw.(map[string]any)
		for _, id := range lens["units"].([]any) {
			inv := readInvocation(t, run, lens["id"].(string), id.(string))
			if len(inv.Questions) < 2 || inv.GuideSource.Version == "" {
				t.Fatalf("%s %v received no lens question or no guide source: %+v", lens["id"], id, inv)
			}
			for _, g := range inv.Guides {
				if strings.HasPrefix(g.ID, "rubric-") || g.ID == "desktop-tauri" || g.ID == "sqlite-local-first" {
					t.Fatalf("a plain Go service received the guide %s", g.ID)
				}
			}
		}
	}
	first := ""
	reviewEverything(t, run, plan, func(lens string, unit map[string]any) []map[string]any {
		if first == "" && contains(stringsOf(unit["files"]), "main.go") {
			first = lens
			return []map[string]any{findingJSON("f1", "high", "wrong increment", "main.go", line, text)}
		}
		return nil
	})
	if first == "" {
		t.Fatal("no lens reviewed main.go")
	}
	code, doc, diag := auditJSON(t, "report", run)
	if code != 1 || doc["verdict"] != audit.VerdictBlock {
		t.Fatalf("an unrefuted high finding must BLOCK: code=%d doc=%v stderr=%s", code, doc, diag)
	}
	report, err := os.ReadFile(filepath.Join(run, "report.md"))
	if err != nil || !strings.Contains(string(report), "**Verdict: BLOCK**") || !strings.Contains(string(report), "files in accepted packets of at least one lens") {
		t.Fatalf("report.md: %v\n%s", err, report)
	}
	if !strings.Contains(string(report), "## Lens coverage") || !strings.Contains(string(report), "## Commands & imported evidence") {
		t.Fatalf("report.md has no per-lens coverage or command ledger:\n%s", report)
	}
	for _, raw := range plan["lenses"].([]any) {
		lens := raw.(map[string]any)
		n, files := len(lens["units"].([]any)), int(lens["files"].(float64))
		want := fmt.Sprintf("`%s`: %d of %d assigned units accepted, %d of %d assigned files in accepted packets", lens["id"], n, n, files, files)
		if !strings.Contains(string(report), want) {
			t.Fatalf("report.md lacks the exact per-lens denominators %q:\n%s", want, report)
		}
	}

	code, groups, diag := auditJSON(t, "groups", run)
	list, _ := groups["groups"].([]any)
	if code != 0 || len(list) != 1 {
		t.Fatalf("groups: code=%d doc=%v stderr=%s", code, groups, diag)
	}
	group := list[0].(map[string]any)
	challenge := func(disproof map[string]any) map[string]any {
		doc := map[string]any{"schemaVersion": 1, "kind": "legion-audit-challenge", "groups": []any{map[string]any{"group": group["id"], "digest": group["digest"], "verdict": "refuted", "reason": "the line is correct", "disproof": disproof}}}
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "challenge.json")
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		_, out, diag := auditJSON(t, "challenge", run, "--result", path)
		if out == nil {
			t.Fatalf("challenge: %s", diag)
		}
		return out
	}
	rejected := challenge(map[string]any{"path": "main.go", "line": line, "text": "compute"})
	if len(rejected["recorded"].([]any)) != 0 || len(rejected["rejected"].([]any)) != 1 {
		t.Fatalf("a refutation with a short quote was recorded: %v", rejected)
	}
	if code, doc, _ := auditJSON(t, "report", run); code != 1 || doc["verdict"] != audit.VerdictBlock {
		t.Fatalf("a refused refutation removed the block: %v", doc)
	}
	fnLine, fnText := lineOf(t, root, "main.go", "func compute(input int) int {")
	recorded := challenge(map[string]any{"path": "main.go", "line": fnLine, "text": fnText})
	if len(recorded["recorded"].([]any)) != 1 {
		t.Fatalf("a refutation with a valid quote was not recorded: %v", recorded)
	}
	code, doc, diag = auditJSON(t, "report", run)
	if code != 2 || doc["verdict"] != audit.VerdictUnknown || doc["wholeRepository"] != audit.VerdictUnknown {
		t.Fatalf("with required checks still a GAP the verdict is UNKNOWN, never PASS: code=%d doc=%v stderr=%s", code, doc, diag)
	}
	if again := challenge(map[string]any{"path": "main.go", "line": fnLine, "text": fnText}); len(again["recorded"].([]any)) != 0 {
		t.Fatalf("a group was challenged twice: %v", again)
	}

	var out, errOut bytes.Buffer
	if code := Run([]string{"audit", "verify", run}, &out, &errOut); code != 2 {
		t.Fatalf("verify exit %d: %s %s", code, out.String(), errOut.String())
	}
	var verified map[string]any
	if err := json.Unmarshal(out.Bytes(), &verified); err != nil || verified["status"] != "consistent" || verified["releaseApproval"] != false || verified["signing"] != "none" {
		t.Fatalf("verify: %v %s", err, out.String())
	}
	var legacy, legacyErr bytes.Buffer
	if code := Run([]string{"verify", "--json", run}, &legacy, &legacyErr); code != 2 || !bytes.Equal(out.Bytes(), legacy.Bytes()) {
		t.Fatalf("verify RUN returned different ordinary evidence: exit %d, %s", code, legacyErr.String())
	}
	legacyErr.Reset()
	if code := Run([]string{"verify", "--json", "--status", "--for", "invalid"}, &legacy, &legacyErr); code != 2 || !strings.Contains(legacyErr.String(), "lg-verify") {
		t.Fatalf("task flags changed owner: exit %d, %s", code, legacyErr.String())
	}
	out.Reset()
	if code := Run([]string{"audit", "gate", "--run", run, "--profile", "release"}, &out, &errOut); code != 2 {
		t.Fatalf("gate exit %d: %s", code, out.String())
	}
	var gate map[string]any
	if err := json.Unmarshal(out.Bytes(), &gate); err != nil || gate["verdict"] == "eligible" || !contains(stringsOf(gate["reasons"]), "unsigned-ordinary-run-is-not-release-approval") {
		t.Fatalf("an unsigned run must never be eligible: %v %s", err, out.String())
	}

	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	Run([]string{"audit", "verify", run}, &out, &errOut)
	if err := json.Unmarshal(out.Bytes(), &verified); err != nil || !contains(stringsOf(verified["drift"]), "main.go") {
		t.Fatalf("verify missed a file that changed after the freeze: %v %s", err, out.String())
	}

	verdictPath := filepath.Join(run, "verdict.json")
	raw, err := os.ReadFile(verdictPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(verdictPath, bytes.Replace(raw, []byte(`"verdict": "UNKNOWN"`), []byte(`"verdict": "PASS"`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := Run([]string{"audit", "verify", run}, &out, &errOut); code != 5 {
		t.Fatalf("verify accepted a verdict.json that says PASS: exit %d %s", code, out.String())
	}
	out.Reset()
	if code := Run([]string{"audit", "gate", "--run", run}, &out, &errOut); code != 5 {
		t.Fatalf("the gate accepted a tampered run: exit %d %s", code, out.String())
	}
}

func stringsOf(v any) []string {
	var out []string
	list, _ := v.([]any)
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func TestJourneyAppRepository(t *testing.T) {
	root := copyFixture(t, "app")
	run := newRun(t, root, noShellCheck(t)...)
	facts := readFacts(t, run)
	if row := mustRow(t, facts, "security.scanner-shellcheck"); row.Status != audit.CheckNA || row.Reason == "" {
		t.Fatalf("a repository with no shell script has no ShellCheck work: %+v", row)
	}
	for _, id := range []string{"gate.preflight", "gate.build", "gate.tests"} {
		if row := mustRow(t, facts, id); row.Status != audit.CheckNA {
			t.Fatalf("a repository without a .gate.toml has no gate rows to fill: %+v", row)
		}
	}

	files, err := audit.ReadFrozenFiles(run)
	if err != nil {
		t.Fatal(err)
	}
	judged := len(files.Judged())
	plan := planUnits(t, run, "--sample", "2")
	if plan["sampled"] != true || len(plan["sample"].([]any)) != 2 {
		t.Fatalf("a sample of two files was not frozen: %v", plan)
	}
	reviewEverything(t, run, plan, nil)
	code, doc, diag := auditJSON(t, "report", run)
	if doc == nil || doc["sampled"] != true || doc["verdict"] == audit.VerdictPass || doc["wholeRepository"] == audit.VerdictPass || code == 0 {
		t.Fatalf("a sampled review must give no PASS for the whole repository: code=%d doc=%v stderr=%s", code, doc, diag)
	}
	if doc["of"] != float64(judged) || doc["files_in_accepted_packets"].(float64) > 2 {
		t.Fatalf("reviewed %v of %v, want at most 2 of %d", doc["files_in_accepted_packets"], doc["of"], judged)
	}
	report, err := os.ReadFile(filepath.Join(run, "report.md"))
	if err != nil || !strings.Contains(string(report), "SAMPLED") || !strings.Contains(string(report), fmt.Sprintf(" of %d files", judged)) {
		t.Fatalf("report.md does not say it is sampled: %v\n%s", err, report)
	}
	if !strings.Contains(string(report), "in-scope files not assigned to it") {
		t.Fatalf("report.md does not show what the sample left unassigned per lens:\n%s", report)
	}
}

func TestOrdinaryAuditRefusesFlagsOfTheSignedRoute(t *testing.T) {
	root := copyFixture(t, "app")
	var out, diag bytes.Buffer
	if code := runAudit([]string{root, "--only", "docs.contract"}, &out, &diag, true); code != 2 {
		t.Fatalf("planner flags without --out must be a usage error, got %d", code)
	}
	for _, sub := range []string{"units", "groups", "challenge", "report"} {
		out.Reset()
		diag.Reset()
		if code := runAudit([]string{sub, root}, &out, &diag, true); code != 2 || !strings.Contains(diag.String(), "not an ordinary audit run") {
			t.Fatalf("%s on a folder that is no run: code=%d %s", sub, code, diag.String())
		}
	}
}

func fakeGitleaks(t *testing.T, report string, exit int) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	dir := t.TempDir()
	recorded := filepath.Join(dir, "recorded.out")
	if err := os.WriteFile(recorded, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf("#!/bin/sh\ncase \"$1\" in version) echo 'fake 1.2.3'; exit 0;; esac\n/bin/cat '%s'\nexit %d\n", recorded, exit)
	if err := os.WriteFile(filepath.Join(dir, "gitleaks"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestOrdinaryAuditToolRowsRecordTheRunAndTheVerdictBeforeReviewIsUnknown(t *testing.T) {
	root := copyFixture(t, "app")
	t.Setenv("PATH", fakeGitleaks(t, "[]\n", 0))
	run := newRun(t, root, noShellCheck(t)...)
	facts := readFacts(t, run)
	row := mustRow(t, facts, "legacy.security.secrets")
	if row.Status != audit.CheckChecked || row.Findings != 0 || !strings.HasPrefix(row.Evidence, "tools/") {
		t.Fatalf("%+v", row)
	}
	var found bool
	for _, rec := range facts.Tools {
		if rec.Check == "legacy.security.secrets" {
			found = true
			if rec.Version != "fake 1.2.3" || rec.Status != "ran" || rec.ExitCode == nil || *rec.ExitCode != 0 || len(rec.Command) < 2 || rec.Command[0] != "gitleaks" {
				t.Fatalf("%+v", rec)
			}
			if _, err := os.Stat(filepath.Join(run, filepath.FromSlash(rec.Output))); err != nil {
				t.Fatalf("the output named in facts.json is missing: %v", err)
			}
		}
	}
	if !found {
		t.Fatal("facts.json has no record of the gitleaks run")
	}
	if code, doc, _ := auditJSON(t, "report", run); code != 2 || doc["verdict"] != audit.VerdictUnknown {
		t.Fatalf("a run nobody reviewed is UNKNOWN: %v", doc)
	}
}

func TestOrdinaryAuditAStandingScannerFindingBlocks(t *testing.T) {
	root := copyFixture(t, "app")
	t.Setenv("PATH", fakeGitleaks(t, `[{"RuleID":"generic-api-key","Description":"credential","File":"app.py","StartLine":2}]`+"\n", 1))
	code, doc, diag := auditJSON(t, append([]string{root}, noShellCheck(t)...)...)
	if code != 1 || doc["verdict"] != audit.VerdictBlock {
		t.Fatalf("code=%d doc=%v stderr=%s", code, doc, diag)
	}
	facts := readFacts(t, doc["run"].(string))
	if len(facts.Findings) != 2 || facts.Findings[0].Check != "legacy.security.secrets" || facts.Findings[0].Location != "app.py:2" ||
		facts.Findings[0].Severity != "high" || facts.Findings[1].Check != "test-quality.core" ||
		facts.Findings[1].Title != "untested-source" || facts.Findings[1].Location != "app.py:1" || facts.Findings[1].Severity != "low" {
		t.Fatalf("%+v", facts.Findings)
	}
}

func TestAuditToolsListsTheTableWithInstallCommands(t *testing.T) {
	var out, diag bytes.Buffer
	if code := runAudit([]string{"tools"}, &out, &diag, false); code != 0 {
		t.Fatalf("%d %s", code, diag.String())
	}
	if strings.Contains(out.String(), "held: legacy.security.sast") {
		t.Fatal("the pinned Semgrep pack must run when installed")
	}
	for _, want := range []string{"gitleaks\t", "brew install gitleaks", "staticcheck\t", "govulncheck\t", "cargo-audit\t", "semgrep\t", "brew install semgrep", "import: legacy.security.rust-unsafe", "import: code.kotlin.detekt-typed"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("legion audit tools lacks %q:\n%s", want, out.String())
		}
	}
}

func TestOrdinaryAuditALinterErrorNeverBlocks(t *testing.T) {
	root := copyFixture(t, "app")
	if err := os.WriteFile(filepath.Join(root, "A.swift"), []byte("import Foundation\nlet value = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := fakeGitleaks(t, `[{"file":"`+filepath.ToSlash(root)+`/A.swift","line":2,"severity":"Error","rule_id":"line_length","reason":"Line should be 120 characters or less"}]`+"\n", 2)
	script, err := os.ReadFile(filepath.Join(dir, "gitleaks"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "swiftlint"), script, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	code, doc, diag := auditJSON(t, append([]string{root}, noShellCheck(t)...)...)
	if code != 2 || doc["verdict"] != audit.VerdictUnknown {
		t.Fatalf("a linter's error level must not block: code=%d doc=%v stderr=%s", code, doc, diag)
	}
	facts := readFacts(t, doc["run"].(string))
	var found bool
	for _, f := range facts.Findings {
		if f.Check == "legacy.quality.swift-lint" {
			found = true
			if f.Severity == "high" || f.Severity == "critical" {
				t.Fatalf("a style finding reached %s", f.Severity)
			}
		}
	}
	if !found {
		t.Fatalf("the swiftlint finding is not recorded: findings=%+v tools=%+v", facts.Findings, facts.Tools)
	}
}
