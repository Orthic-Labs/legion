package legioncli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func auditSkillDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "skill-library", "library", "engineering", "audit"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func copySkill(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "audit")
	if err := os.CopyFS(dst, os.DirFS(auditSkillDir(t))); err != nil {
		t.Fatal(err)
	}
	return dst
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readInvocation(t *testing.T, run, lens, unit string) audit.ReviewInvocation {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(run, "invocations", lens, unit+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var inv audit.ReviewInvocation
	if err := json.Unmarshal(raw, &inv); err != nil {
		t.Fatal(err)
	}
	return inv
}

// guideIDs lists every guide any lens receives for any unit of the plan.
func guideIDs(t *testing.T, run string, plan map[string]any) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, raw := range plan["lenses"].([]any) {
		lens := raw.(map[string]any)
		for _, id := range lens["units"].([]any) {
			inv := readInvocation(t, run, lens["id"].(string), id.(string))
			for _, g := range inv.Guides {
				if g.Excerpt == "" || !strings.HasPrefix(g.Digest, "sha256:") || len(g.Excerpt) > 8192 {
					t.Fatalf("%s %v carries an unbounded or unbound guide %+v", lens["id"], id, g)
				}
				out[g.ID] = true
			}
		}
	}
	return out
}

func TestDesktopRepositoryGuidesReachReviewersAndAPlainBackendGetsNone(t *testing.T) {
	skill := auditSkillDir(t)
	desk := t.TempDir()
	writeTree(t, desk, map[string]string{
		"package.json":              `{"name":"desk","version":"0.1.0","dependencies":{"react":"18.3.1","@tauri-apps/api":"2.0.0"}}` + "\n",
		"src/App.tsx":               "import { invoke } from \"@tauri-apps/api/core\";\n\nexport function App() {\n  const save = () => invoke(\"save_draft\", { body: \"hello\" });\n  return <button onClick={save}>Save</button>;\n}\n",
		"src-tauri/Cargo.toml":      "[package]\nname = \"desk\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[dependencies]\nrusqlite = \"0.31\"\ntauri = \"2\"\n",
		"src-tauri/tauri.conf.json": `{"productName":"desk","identifier":"dev.example.desk"}` + "\n",
		"src-tauri/src/main.rs":     "#[tauri::command]\nfn save_draft(body: String) -> Result<(), String> {\n    let _ = body;\n    Ok(())\n}\n\nfn main() {\n    tauri::Builder::default()\n        .invoke_handler(tauri::generate_handler![save_draft])\n        .run(tauri::generate_context!())\n        .expect(\"run\");\n}\n",
		"db/001_init.sql":           "CREATE TABLE drafts (id INTEGER PRIMARY KEY, body TEXT NOT NULL);\n",
	})
	run := newRun(t, desk, noShellCheck(t)...)
	plan := planUnits(t, run, "--skill-dir", skill)
	got := guideIDs(t, run, plan)
	for _, want := range []string{"pattern-cards", "desktop-tauri", "sqlite-local-first", "rubric-rust", "rubric-typescript", "rubric-react"} {
		if !got[want] {
			t.Fatalf("a Tauri, React and SQLite repository lacks the guide %s: %v", want, got)
		}
	}
	for _, raw := range plan["lenses"].([]any) {
		lens := raw.(map[string]any)
		if lens["id"] == "reasoning.data-safety" {
			if !got["migration-safety"] {
				t.Fatalf("a repository with SQL files reviewed for data safety lacks migration-safety: %v", got)
			}
		}
		if lens["id"] != "reasoning.correctness" {
			continue
		}
		inv := readInvocation(t, run, "reasoning.correctness", lens["units"].([]any)[0].(string))
		for _, g := range inv.Guides {
			if g.ID == "pattern-cards" && (!strings.Contains(g.Excerpt, "return-key-consumer-migration") || strings.Contains(g.Excerpt, "tenant-authorization-scope")) {
				t.Fatalf("the correctness lens must receive its own cards only: %q", g.Excerpt)
			}
		}
	}

	plain := copyFixture(t, "service")
	prun := newRun(t, plain, noShellCheck(t)...)
	pgot := guideIDs(t, prun, planUnits(t, prun, "--skill-dir", skill))
	for _, banned := range []string{"desktop-tauri", "sqlite-local-first", "migration-safety", "rubric-rust", "rubric-typescript", "rubric-react", "rubric-qwik"} {
		if pgot[banned] {
			t.Fatalf("a plain Go backend received the guide %s", banned)
		}
	}
	if !pgot["pattern-cards"] {
		t.Fatalf("every lens with cards receives them: %v", pgot)
	}
}

func TestGuideSourceMissingOrOldIsRefusedAndAlteredInvocationIsRejected(t *testing.T) {
	root := copyFixture(t, "service")
	run := newRun(t, root, noShellCheck(t)...)

	old := copySkill(t)
	skillMD := filepath.Join(old, "SKILL.md")
	raw, err := os.ReadFile(skillMD)
	if err != nil {
		t.Fatal(err)
	}
	version := regexp.MustCompile(`(?m)^(\s*version:\s*)\S+`)
	if err := os.WriteFile(skillMD, []byte(version.ReplaceAllString(string(raw), "${1}1.0.0")), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, diag := auditJSON(t, "units", run, "--skill-dir", old); code != 2 || !strings.Contains(diag, "needs 1.1.0") {
		t.Fatalf("an old audit skill was accepted: %d %s", code, diag)
	}
	incomplete := copySkill(t)
	if err := os.Remove(filepath.Join(incomplete, "references", "pattern-cards.md")); err != nil {
		t.Fatal(err)
	}
	if code, _, diag := auditJSON(t, "units", run, "--skill-dir", incomplete); code != 2 || !strings.Contains(diag, "pattern-cards.md") {
		t.Fatalf("a missing guide was accepted: %d %s", code, diag)
	}
	if code, _, diag := auditJSON(t, "units", run, "--skill-dir", t.TempDir()); code != 2 || !strings.Contains(diag, "holds no readable audit SKILL.md") {
		t.Fatalf("an empty folder was taken for the audit skill: %d %s", code, diag)
	}

	lens := "reasoning.correctness"
	plan := planUnits(t, run, "--lens", lens, "--skill-dir", auditSkillDir(t))
	unit := unitHolding(t, plan, "main.go")
	file := filepath.Join(run, "invocations", lens, unit["id"].(string)+".json")
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	result := writeLensResult(t, t.TempDir(), lens, plan, unit)
	if err := os.WriteFile(file, []byte(strings.TrimSpace(string(original))), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, diag := ingestResult(t, run, lens, result); code != 2 || !strings.Contains(diag, "differs from the frozen plan") {
		t.Fatalf("an altered invocation was accepted: %d %s", code, diag)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if code, _, diag := ingestResult(t, run, lens, result); code != 2 || !strings.Contains(diag, "invocation") {
		t.Fatalf("a missing invocation was accepted: %d %s", code, diag)
	}
	if err := os.WriteFile(file, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, diag := ingestResult(t, run, lens, result); code != 0 {
		t.Fatalf("the restored invocation was refused: %d %s", code, diag)
	}
}

func TestRunFrozenBeforeGuidanceStaysReadableAndIsNotReusedAcrossTheChange(t *testing.T) {
	root := copyFixture(t, "service")
	lens := "reasoning.correctness"
	skill := auditSkillDir(t)
	a := newRun(t, root, noShellCheck(t)...)
	plan := planUnits(t, a, "--lens", lens, "--skill-dir", skill)
	unit := unitHolding(t, plan, "main.go")

	// Rewrite review.json as legion 1.0.19 wrote it: no guidance fields and the two base correctness questions.
	path := filepath.Join(a, "review.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	delete(doc, "guidanceVersion")
	delete(doc, "guideSource")
	delete(doc, "invocations")
	for _, l := range doc["lenses"].([]any) {
		m := l.(map[string]any)
		m["questions"] = m["questions"].([]any)[:2]
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(a, "invocations")); err != nil {
		t.Fatal(err)
	}

	if code, _, diag := ingestResult(t, a, lens, writeLensResult(t, t.TempDir(), lens, plan, unit)); code != 0 {
		t.Fatalf("a run frozen before guidance cannot take a review: %d %s", code, diag)
	}
	if code, doc, diag := auditJSON(t, "report", a); doc == nil || code == 5 {
		t.Fatalf("a run frozen before guidance cannot be reported: %d %v %s", code, doc, diag)
	}
	if code, _, diag := auditJSON(t, "units", a, "--lens", lens, "--skill-dir", skill); code != 2 || !strings.Contains(diag, "before lens guidance") {
		t.Fatalf("an old plan was silently replanned: %d %s", code, diag)
	}
	b := newRun(t, root, noShellCheck(t)...)
	if code, _, diag := auditJSON(t, "units", b, "--resume", a, "--lens", lens, "--skill-dir", skill); code != 2 || !strings.Contains(diag, "cannot be reused") {
		t.Fatalf("reviews made without guides were reused: %d %s", code, diag)
	}
}

func TestResumeReusesWorkOnlyUnderTheSameGuides(t *testing.T) {
	root := copyFixture(t, "service")
	lens := "reasoning.correctness"
	skill := auditSkillDir(t)
	a := newRun(t, root, noShellCheck(t)...)
	plan := planUnits(t, a, "--lens", lens, "--skill-dir", skill)
	unit := unitHolding(t, plan, "main.go")
	if code, _, diag := ingestResult(t, a, lens, writeLensResult(t, t.TempDir(), lens, plan, unit)); code != 0 {
		t.Fatalf("%d %s", code, diag)
	}
	b := newRun(t, root, noShellCheck(t)...)
	if code, out, diag := auditJSON(t, "units", b, "--resume", a, "--lens", lens, "--skill-dir", skill); code != 0 || out["resumed"] != float64(1) {
		t.Fatalf("unchanged guides: %d %v %s", code, out["resumed"], diag)
	}
	changed := copySkill(t)
	cards := filepath.Join(changed, "references", "pattern-cards.md")
	body, err := os.ReadFile(cards)
	if err != nil {
		t.Fatal(err)
	}
	body = append(body, []byte("| `extra-seam` / correctness | A new trigger. | Trace. | None. | None. |\n")...)
	if err := os.WriteFile(cards, body, 0o644); err != nil {
		t.Fatal(err)
	}
	c := newRun(t, root, noShellCheck(t)...)
	if code, out, diag := auditJSON(t, "units", c, "--resume", a, "--lens", lens, "--skill-dir", changed); code != 0 || out["resumed"] != float64(0) {
		t.Fatalf("changed guides: %d %v %s", code, out["resumed"], diag)
	}
}
