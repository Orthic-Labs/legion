package legioncli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const persistDep = "~dep/cargo/shared-store@0.3.1/src/lib.rs"

func writeDoc(t *testing.T, doc map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "doc.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func bugAt(t *testing.T, id, cause, path, dir, rel, needle string) map[string]any {
	t.Helper()
	line, text := lineOf(t, dir, rel, needle)
	f := findingJSON(id, "high", cause, path, line, text)
	f["reproduction"] = "TestPersistReportsWriteFailure"
	return f
}

func computed(t *testing.T, run string) *audit.OrdinaryRun {
	t.Helper()
	r, err := audit.ComputeOrdinaryRun(run)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func rowOf(t *testing.T, r *audit.OrdinaryRun, id string) audit.CheckRow {
	t.Helper()
	for _, row := range r.Rows {
		if row.ID == id {
			return row
		}
	}
	t.Fatalf("no row for %s", id)
	return audit.CheckRow{}
}

func verifiedRun(t *testing.T, run string) {
	t.Helper()
	auditJSON(t, "report", run)
	if report, err := audit.VerifyOrdinaryRun(run); err != nil || !report.Intact {
		t.Fatalf("verify refused the run: %v %+v", err, report)
	}
}

// With one file in each unit, the unit of main.rs holds neither the caller nor the effect.
func TestNarrowUnitMayAnchorAFindingInEitherSideOfItsFlow(t *testing.T) {
	root, depRoot := tauriApp(t, "shared-store", false)
	lens := "reasoning.correctness"
	args := []string{"--lens", lens, "--unit-files", "1", "--skill-dir", auditSkillDir(t), "--dependency-root", depRoot}

	clean := newRun(t, root, noShellCheck(t)...)
	reviewEverything(t, clean, planUnits(t, clean, args...), nil)
	control := computed(t, clean)
	if row := rowOf(t, control, lens); row.Status != audit.CheckChecked {
		t.Fatalf("a complete review with every source supplied is not checked: %+v", row)
	}

	run := newRun(t, root, noShellCheck(t)...)
	plan := planUnits(t, run, args...)
	main := recordUnit(t, plan, lens, "src-tauri/src/main.rs")
	outside := bugAt(t, "f0", "not in context", "src-tauri/Cargo.toml", root, "src-tauri/Cargo.toml", "edition = \"2021\"")
	if code, _, _ := ingestResult(t, run, lens, writeLensResult(t, t.TempDir(), lens, plan, main, outside)); code != 2 {
		t.Fatalf("a quote from a file outside the unit and its counterparts was accepted: exit %d", code)
	}
	reviewEverything(t, run, plan, func(_ string, unit map[string]any) []map[string]any {
		if unit["id"] != main["id"] {
			return nil
		}
		return []map[string]any{
			bugAt(t, "f1", "caller ignores the error", "src/App.tsx", root, "src/App.tsx", "invoke(\"save_draft\""),
			bugAt(t, "f2", "write result discarded", persistDep, depRoot, "shared-store-0.3.1/src/lib.rs", "let _ = std::fs::write"),
		}
	})
	got := computed(t, run)
	if len(got.Groups) != 2 || got.Reviewed != control.Reviewed || rowOf(t, got, lens).Files != rowOf(t, control, lens).Files {
		t.Fatalf("groups %+v; reviewed %d, control %d", got.Groups, got.Reviewed, control.Reviewed)
	}
	verifiedRun(t, run)

	// The same reviews resume into a new run with the evidence still admissible.
	next := newRun(t, root, noShellCheck(t)...)
	code, out, diag := auditJSON(t, append([]string{"units", next, "--resume", run}, args...)...)
	if units, _ := laneUnits(plan, lens); code != 0 || out["resumed"] != float64(len(units)) {
		t.Fatalf("resume: %d %v %s", code, out["resumed"], diag)
	}
	if groups := computed(t, next).Groups; len(groups) != 2 {
		t.Fatalf("the resumed run lost a finding: %+v", groups)
	}
}

func TestChallengeMayQuoteADependencyOfAMembersUnit(t *testing.T) {
	root, depRoot := tauriApp(t, "shared-store", false)
	for _, lens := range []string{"reasoning.correctness", "reasoning.security"} {
		run := newRun(t, root, noShellCheck(t)...)
		plan := planUnits(t, run, "--lens", lens, "--unit-files", "1", "--skill-dir", auditSkillDir(t), "--dependency-root", depRoot)
		main := recordUnit(t, plan, lens, "src-tauri/src/main.rs")
		reviewEverything(t, run, plan, func(_ string, unit map[string]any) []map[string]any {
			if unit["id"] != main["id"] {
				return nil
			}
			return []map[string]any{
				bugAt(t, "f1", "persist cannot fail", "src-tauri/src/main.rs", root, "src-tauri/src/main.rs", "persist(&body)"),
				bugAt(t, "f2", "write result discarded", persistDep, depRoot, "shared-store-0.3.1/src/lib.rs", "let _ = std::fs::write"),
			}
		})
		line, text := lineOf(t, depRoot, "shared-store-0.3.1/src/lib.rs", "pub fn persist")
		var answers []any
		for _, g := range computed(t, run).Groups {
			answer := map[string]any{"group": g.ID, "digest": g.Digest, "verdict": "confirmed", "reason": "the write result is dropped"}
			if g.Path != persistDep {
				answer["verdict"], answer["reason"] = "refuted", "persist returns a Result"
				answer["disproof"] = map[string]any{"path": persistDep, "line": line, "text": text}
			}
			answers = append(answers, answer)
		}
		code, out, diag := auditJSON(t, "challenge", run, "--result", writeDoc(t, map[string]any{"schemaVersion": 1, "kind": "legion-audit-challenge", "groups": answers}))
		if recorded, _ := out["recorded"].([]any); code != 0 || len(recorded) != 2 {
			t.Fatalf("%s: a disproof in a dependency was refused: %d %v %s", lens, code, out, diag)
		}
		for _, g := range computed(t, run).Groups {
			if want := map[bool]string{true: audit.ChallengeConfirmed, false: audit.ChallengeRefuted}[g.Path == persistDep]; g.Challenge != want {
				t.Fatalf("%s: %s is %s, want %s", lens, g.Path, g.Challenge, want)
			}
		}
		verifiedRun(t, run)
	}
}

func TestResultMustNameTheExactInvocation(t *testing.T) {
	root := copyFixture(t, "service")
	run := newRun(t, root, noShellCheck(t)...)
	lens := "reasoning.correctness"
	plan := planUnits(t, run, "--lens", lens, "--skill-dir", auditSkillDir(t))
	unit := unitHolding(t, plan, "main.go")
	good := writeLensResult(t, t.TempDir(), lens, plan, unit)
	raw, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}
	for name, digest := range map[string]any{"missing": nil, "stale": "sha256:" + strings.Repeat("0", 64)} {
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if doc["invocationDigest"] == nil {
			t.Fatal("review.json lists no invocation digest for the unit")
		}
		delete(doc, "invocationDigest")
		if digest != nil {
			doc["invocationDigest"] = digest
		}
		if code, _, diag := ingestResult(t, run, lens, writeDoc(t, doc)); code != 2 || !strings.Contains(diag, "invocationDigest") {
			t.Fatalf("%s: a result for another invocation was stored: %d %s", name, code, diag)
		}
	}
	if code, _, diag := ingestResult(t, run, lens, good); code != 0 {
		t.Fatalf("the exact invocation was refused: %d %s", code, diag)
	}
	inv := readInvocation(t, run, lens, unit["id"].(string))
	if !strings.Contains(inv.Result, "invocationDigest") {
		t.Fatalf("the reviewer is not told the field: %q", inv.Result)
	}

	stored := filepath.Join(run, "reviews", lens, unit["id"].(string)+".json")
	raw, err = os.ReadFile(stored)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(raw, &record); err != nil || record["invocationDigest"] == nil {
		t.Fatalf("the record does not keep the invocation digest: %v %s", err, raw)
	}
	record["invocationDigest"] = "sha256:" + strings.Repeat("0", 64)
	if raw, err = json.Marshal(record); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stored, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := audit.ComputeOrdinaryRun(run); err == nil || !strings.Contains(err.Error(), "invocation") {
		t.Fatalf("a record bound to another invocation was accepted: %v", err)
	}
}

func TestWithheldDependencyLeavesTheEffectLensesAGap(t *testing.T) {
	root, _ := tauriApp(t, "shared-store", false)
	run := newRun(t, root, noShellCheck(t)...)
	plan := planUnits(t, run, "--lens", "reasoning.correctness", "--lens", "reasoning.ai-slop", "--skill-dir", auditSkillDir(t))
	reviewEverything(t, run, plan, nil)
	r := computed(t, run)
	if row := rowOf(t, r, "reasoning.correctness"); row.Status != audit.CheckGap || !strings.Contains(strings.Join(row.Gaps, "\n"), "shared-store@0.3.1") {
		t.Fatalf("the lens is checked without the source of the effect it judges: %+v", row)
	}
	if row := rowOf(t, r, "reasoning.ai-slop"); row.Status != audit.CheckChecked {
		t.Fatalf("a lens that judges no effect was held back: %+v", row)
	}
}

func TestResumeRefusesTamperedPreviousInvocation(t *testing.T) {
	root, depRoot := tauriApp(t, "shared-store", false)
	lens := "reasoning.correctness"
	args := []string{"--lens", lens, "--unit-files", "1", "--skill-dir", auditSkillDir(t), "--dependency-root", depRoot}
	run := newRun(t, root, noShellCheck(t)...)
	plan := planUnits(t, run, args...)
	reviewEverything(t, run, plan, nil)
	main := recordUnit(t, plan, lens, "src-tauri/src/main.rs")
	invPath := filepath.Join(run, "invocations", lens, main["id"].(string)+".json")
	if err := os.WriteFile(invPath, []byte(`{"tampered":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	next := newRun(t, root, noShellCheck(t)...)
	code, _, diag := auditJSON(t, append([]string{"units", next, "--resume", run}, args...)...)
	if code == 0 || !strings.Contains(diag, "invocation") {
		t.Fatalf("resume accepted a tampered previous invocation: code=%d diag=%s", code, diag)
	}
}
