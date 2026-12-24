package legioncli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const obligationLens = "reasoning.security"

// twoTauriApps holds two apps that define the same command. In apps/one every
// boundary is there; in apps/two the handler is in no generate_handler![] list.
func twoTauriApps(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{"package.json": `{"name":"suite","dependencies":{"@tauri-apps/api":"2.0.0"}}` + "\n"}
	for _, app := range []string{"one", "two"} {
		handlers := "store::save_note"
		if app == "two" {
			handlers = ""
		}
		dir := "apps/" + app + "/"
		files[dir+"src/api.ts"] = "import { invoke } from \"@tauri-apps/api/core\";\n\nexport const save = (body: string) => invoke(\"save_note\", { body });\n"
		files[dir+"src-tauri/tauri.conf.json"] = `{"productName":"` + app + `","identifier":"dev.example.` + app + `"}` + "\n"
		files[dir+"src-tauri/Cargo.toml"] = "[package]\nname = \"" + app + "\"\nversion = \"0.1.0\"\nedition = \"2021\"\n"
		files[dir+"src-tauri/Cargo.lock"] = "version = 4\n\n[[package]]\nname = \"" + app + "\"\nversion = \"0.1.0\"\n"
		files[dir+"src-tauri/src/main.rs"] = "mod disk;\nmod store;\n\nfn main() {\n    tauri::Builder::default()\n        .invoke_handler(tauri::generate_handler![" + handlers + "])\n        .run(tauri::generate_context!())\n        .expect(\"run\");\n}\n"
		files[dir+"src-tauri/src/store.rs"] = "#[tauri::command]\npub fn save_note(body: String) -> Result<(), String> {\n    disk::write(&body).map_err(|e| e.to_string())\n}\n"
		files[dir+"src-tauri/src/disk.rs"] = "pub fn write(body: &str) -> std::io::Result<()> {\n    std::fs::write(\"note.txt\", body)\n}\n"
	}
	writeTree(t, root, files)
	return root
}

func reviewPlanOf(t *testing.T, run string) audit.ReviewPlan {
	t.Helper()
	plan, err := audit.ReadReviewPlan(run)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func obligationOf(t *testing.T, run, app string) audit.ReviewObligation {
	t.Helper()
	plan := reviewPlanOf(t, run)
	for _, o := range plan.Obligations.Items {
		if o.AppRoot == app {
			return o
		}
	}
	t.Fatalf("no obligation of %s in %+v", app, plan.Obligations)
	return audit.ReviewObligation{}
}

// answerFor is a full CHECKED answer: one reference for each site of the obligation.
func answerFor(t *testing.T, run string, o audit.ReviewObligation) map[string]any {
	t.Helper()
	refs := []string{}
	for _, site := range o.Sites {
		_, at, _ := strings.Cut(site, " ")
		i := strings.LastIndex(at, ":")
		refs = append(refs, at+"-"+at[i+1:])
	}
	return map[string]any{
		"obligation_id": o.ID, "status": "CHECKED", "observation": "the write error reaches the caller", "evidence_ref": refs, "evidence_type": "source",
		"snapshot_sha": reviewPlanOf(t, run).FilesDigest, "app_root": o.AppRoot, "guide_digest": o.GuideDigest, "dependency_context": o.Dependencies,
	}
}

func submitUnit(t *testing.T, run string, plan map[string]any, unitID string, answers []map[string]any, findings ...map[string]any) (int, map[string]any, string) {
	t.Helper()
	for _, raw := range plan["units"].([]any) {
		unit := raw.(map[string]any)
		if unit["id"] != unitID {
			continue
		}
		path := writeLensResult(t, t.TempDir(), obligationLens, plan, unit, findings...)
		if answers != nil {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			doc["obligations"] = answers
			raw, _ = json.Marshal(doc)
			if err := os.WriteFile(path, raw, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return ingestResult(t, run, obligationLens, path)
	}
	t.Fatalf("no unit %s", unitID)
	return 0, nil, ""
}

func obligationRun(t *testing.T, root string, extra ...string) (string, map[string]any) {
	t.Helper()
	run := newRun(t, root, noShellCheck(t)...)
	return run, planUnits(t, run, append([]string{"--lens", obligationLens, "--skill-dir", auditSkillDir(t)}, extra...)...)
}

func computedRun(t *testing.T, run string) *audit.OrdinaryRun {
	t.Helper()
	r, err := audit.ComputeOrdinaryRun(run)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func statusIn(t *testing.T, r *audit.OrdinaryRun, app string) audit.ObligationStatus {
	t.Helper()
	i := slices.IndexFunc(r.Obligations.Items, func(o audit.ObligationStatus) bool { return o.AppRoot == app })
	if i < 0 {
		t.Fatalf("no status of %s: %+v", app, r.Obligations)
	}
	return r.Obligations.Items[i]
}

func TestAnAcceptedPacketClosesNoObligation(t *testing.T) {
	run, plan := obligationRun(t, twoTauriApps(t))
	one, two := obligationOf(t, run, "apps/one"), obligationOf(t, run, "apps/two")
	if len(one.Gaps) != 0 || len(one.Sites) != 3 {
		t.Fatalf("the complete flow: %+v", one)
	}
	if len(two.Gaps) == 0 || !strings.Contains(strings.Join(two.Gaps, "\n"), "generate_handler") {
		t.Fatalf("the flow without a registration must be a known gap: %+v", two)
	}
	for _, raw := range plan["units"].([]any) {
		if code, _, diag := submitUnit(t, run, plan, raw.(map[string]any)["id"].(string), nil); code != 0 {
			t.Fatalf("an empty result without evidence is accepted, and proves nothing: %d %s", code, diag)
		}
	}
	r := computedRun(t, run)
	if r.Obligations.Checked != 0 || r.Obligations.Applicable != 2 || r.Obligations.Gap != 2 || r.Packets.FilesInAccepted == 0 || r.Packets.Accepted != r.Packets.Assigned {
		t.Fatalf("obligations %+v, packets %+v", r.Obligations, r.Packets)
	}
	if !slices.Contains(r.GapIDs, "review.obligations") || r.Verdict == audit.VerdictPass {
		t.Fatalf("open obligations must hold the verdict: %s %v", r.Verdict, r.GapIDs)
	}
	auditJSON(t, "report", run)
	report, _ := os.ReadFile(filepath.Join(run, "report.md"))
	verdict, _ := os.ReadFile(filepath.Join(run, "verdict.json"))
	for _, want := range []string{"0/2 applicable obligations CHECKED; 2 GAP. Scope", "assigned files in accepted packets", "Deterministic tool checks:", "Confirmed findings: 0", "obligations remain open"} {
		if !strings.Contains(string(report), want) {
			t.Errorf("report.md lacks %q:\n%s", want, report)
		}
	}
	if strings.Contains(strings.ToLower(string(report)), "clean") || !strings.Contains(string(verdict), `"files_in_accepted_packets"`) || strings.Contains(string(verdict), `"reviewed"`) {
		t.Errorf("report or verdict misnames the coverage:\n%s\n%s", report, verdict)
	}
}

func TestEvidenceClosesItsOwnObligationOnly(t *testing.T) {
	for _, defect := range []bool{false, true} {
		t.Run(fmt.Sprintf("defect %v", defect), func(t *testing.T) {
			root := twoTauriApps(t)
			run, plan := obligationRun(t, root)
			one, two := obligationOf(t, run, "apps/one"), obligationOf(t, run, "apps/two")
			answers := []map[string]any{answerFor(t, run, one)}
			var findings []map[string]any
			if defect {
				line, text := lineOf(t, root, "apps/one/src-tauri/src/disk.rs", "std::fs::write")
				findings = append(findings, findingJSON("f1", "high", "the note is truncated before the new text is safe", "apps/one/src-tauri/src/disk.rs", line, text))
				answers[0]["findings"] = []string{"f1"}
			}
			if one.Unit == two.Unit {
				answers = append(answers, answerFor(t, run, two))
			}
			if code, _, diag := submitUnit(t, run, plan, one.Unit, answers, findings...); code != 0 {
				t.Fatalf("%d %s", code, diag)
			}
			r := computedRun(t, run)
			first, second := statusIn(t, r, "apps/one"), statusIn(t, r, "apps/two")
			if r.Obligations.Checked != 1 || r.Obligations.Applicable != 2 || first.Status != "CHECKED" || second.Status != "GAP" || len(second.Reasons) == 0 {
				t.Fatalf("obligations %+v", r.Obligations)
			}
			if (len(first.Defects) == 1) != defect || len(second.Defects) != 0 {
				t.Fatalf("defects: %+v, %+v", first, second)
			}
			if !defect {
				return
			}
			auditJSON(t, "report", run)
			report, _ := os.ReadFile(filepath.Join(run, "report.md"))
			if !strings.Contains(string(report), "`tauri-ipc:apps/one:save_note`: CHECKED with a defect") {
				t.Errorf("the report hides the defect of a checked obligation:\n%s", report)
			}
		})
	}
}

func TestEvidenceThatDoesNotFitLeavesTheObligationOpen(t *testing.T) {
	root := twoTauriApps(t)
	for name, change := range map[string]func(a map[string]any){
		"another app":               func(a map[string]any) { a["app_root"] = "apps/two" },
		"another snapshot":          func(a map[string]any) { a["snapshot_sha"] = "sha256:" + strings.Repeat("0", 64) },
		"another guide":             func(a map[string]any) { a["guide_digest"] = "sha256:" + strings.Repeat("0", 64) },
		"no dependency context":     func(a map[string]any) { delete(a, "dependency_context") },
		"no observation":            func(a map[string]any) { a["observation"] = " " },
		"one site only":             func(a map[string]any) { a["evidence_ref"] = a["evidence_ref"].([]string)[0] },
		"a file not in the packet":  func(a map[string]any) { a["evidence_ref"] = "apps/one/src-tauri/Cargo.lock:1-2" },
		"lines past the end":        func(a map[string]any) { a["evidence_ref"] = "apps/one/src-tauri/src/store.rs:1-900" },
		"a run that did not happen": func(a map[string]any) { a["evidence_type"] = "runtime" },
		"NA with a reason":          func(a map[string]any) { a["status"], a["reason"] = "NA", "this command is not used" },
		"an unknown obligation":     func(a map[string]any) { a["obligation_id"] = "tauri-ipc:apps/one:other" },
		"an unknown finding":        func(a map[string]any) { a["findings"] = []string{"f9"} },
	} {
		t.Run(name, func(t *testing.T) {
			run, plan := obligationRun(t, root)
			one := obligationOf(t, run, "apps/one")
			answer := answerFor(t, run, one)
			change(answer)
			if code, _, diag := submitUnit(t, run, plan, one.Unit, []map[string]any{answer}); code == 0 {
				t.Errorf("accepted: %s", diag)
			}
			if r := computedRun(t, run); r.Obligations.Checked != 0 || statusIn(t, r, "apps/one").Status != "GAP" {
				t.Errorf("closed: %+v", r.Obligations)
			}
		})
	}
}

func TestAPlanThatCannotShowTheFlowKeepsAGap(t *testing.T) {
	const one = "apps/one/src-tauri/"
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"a conditional registration":          {map[string]string{one + "src/main.rs": "mod disk;\nmod store;\n\nfn main() {\n    tauri::Builder::default()\n        .invoke_handler(tauri::generate_handler![#[cfg(any(desktop, test))] store::save_note])\n        .run(tauri::generate_context!())\n        .expect(\"run\");\n}\n"}, "only under a condition"},
		"an effect that is not in the source": {map[string]string{one + "src/store.rs": "#[tauri::command]\npub fn save_note(body: String) -> Result<(), String> {\n    vault::write(&body).map_err(|e| e.to_string())\n}\n"}, "vault::write"},
		"an effect in a crate": {map[string]string{
			one + "src/store.rs": "#[tauri::command]\npub fn save_note(body: String) -> Result<(), String> {\n    vault::write(&body).map_err(|e| e.to_string())\n}\n",
			one + "Cargo.toml":   "[package]\nname = \"one\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[dependencies]\nvault = \"0.3.1\"\n",
			one + "Cargo.lock":   "version = 4\n\n[[package]]\nname = \"one\"\nversion = \"0.1.0\"\ndependencies = [\"vault\"]\n\n[[package]]\nname = \"vault\"\nversion = \"0.3.1\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\nchecksum = \"" + strings.Repeat("a", 64) + "\"\n",
		}, "does not prove the locked bytes"},
	} {
		t.Run(name, func(t *testing.T) {
			root := twoTauriApps(t)
			writeTree(t, root, c.files)
			deps := t.TempDir()
			writeTree(t, deps, map[string]string{
				"vault-0.3.1/Cargo.toml": "[package]\nname = \"vault\"\nversion = \"0.3.1\"\n",
				"vault-0.3.1/src/lib.rs": "pub fn write(body: &str) -> std::io::Result<()> {\n    std::fs::write(\"note.txt\", body)\n}\n",
			})
			run, plan := obligationRun(t, root, "--dependency-root", deps)
			o := obligationOf(t, run, "apps/one")
			if !strings.Contains(strings.Join(o.Gaps, "\n"), c.want) {
				t.Fatalf("gaps %v, want %q", o.Gaps, c.want)
			}
			if code, _, diag := submitUnit(t, run, plan, o.Unit, []map[string]any{{"obligation_id": o.ID, "status": "GAP", "reason": "the effect is not shown"}}); code != 0 {
				t.Fatalf("%d %s", code, diag)
			}
			if r := computedRun(t, run); statusIn(t, r, "apps/one").Status != "GAP" {
				t.Errorf("closed: %+v", r.Obligations)
			}
		})
	}

	t.Run("a registration the source does not name", func(t *testing.T) {
		root := twoTauriApps(t)
		writeTree(t, root, map[string]string{one + "src/main.rs": "mod disk;\nmod store;\n\nfn main() {\n    tauri::Builder::default()\n        .invoke_handler(commands())\n        .run(tauri::generate_context!())\n        .expect(\"run\");\n}\n"})
		run, _ := obligationRun(t, root)
		if r := computedRun(t, run); r.Obligations.Dynamic != 1 || !strings.Contains(r.Obligations.Scope, "dynamic registrations unresolved: 1") {
			t.Errorf("obligations %+v", r.Obligations)
		}
	})

	t.Run("a boundary the packet has no room for", func(t *testing.T) {
		root := twoTauriApps(t)
		files := map[string]string{}
		for i := range 12 {
			files[fmt.Sprintf("apps/one/src/caller%02d.ts", i)] = "import { invoke } from \"@tauri-apps/api/core\";\n\nexport const save = () => invoke(\"save_note\", { body: \"x\" });\n"
		}
		writeTree(t, root, files)
		run, _ := obligationRun(t, root, "--unit-files", "1")
		if gaps := strings.Join(obligationOf(t, run, "apps/one").Gaps, "\n"); !strings.Contains(gaps, "the packet omits the effect") {
			t.Errorf("gaps %q", gaps)
		}
	})
}

func TestResumeDropsAnAnswerWhoseContextChanged(t *testing.T) {
	const one = "apps/one/"
	for name, c := range map[string]struct {
		file, add string
		kept      bool
	}{
		"nothing near the flow":    {"apps/two/src/api.ts", "// note\n", true},
		"the caller":               {one + "src/api.ts", "// note\n", false},
		"the registration":         {one + "src-tauri/src/main.rs", "// note\n", false},
		"the module of the effect": {one + "src-tauri/src/disk.rs", "// note\n", false},
		"the lockfile":             {one + "src-tauri/Cargo.lock", "\n[[package]]\nname = \"extra\"\nversion = \"1.0.0\"\n", false},
		"a guide":                  {"references/rubrics/rust.md", "\nOne more rule.\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			root, skill := twoTauriApps(t), t.TempDir()
			if err := os.CopyFS(skill, os.DirFS(auditSkillDir(t))); err != nil {
				t.Fatal(err)
			}
			start := func(extra ...string) (string, map[string]any) {
				run := newRun(t, root, noShellCheck(t)...)
				return run, planUnits(t, run, append([]string{"--lens", obligationLens, "--unit-files", "1", "--skill-dir", skill}, extra...)...)
			}
			first, plan := start()
			o := obligationOf(t, first, "apps/one")
			if code, _, diag := submitUnit(t, first, plan, o.Unit, []map[string]any{answerFor(t, first, o)}); code != 0 {
				t.Fatalf("%d %s", code, diag)
			}
			if s := statusIn(t, computedRun(t, first), "apps/one"); s.Status != "CHECKED" {
				t.Fatalf("before the change: %+v", s)
			}
			path := filepath.Join(root, filepath.FromSlash(c.file))
			if strings.HasPrefix(c.file, "references/") {
				path = filepath.Join(skill, filepath.FromSlash(c.file))
			}
			f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteString(c.add); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			second, _ := start("--resume", first)
			s := statusIn(t, computedRun(t, second), "apps/one")
			if (s.Status == "CHECKED") != c.kept {
				t.Errorf("after the change: %+v", s)
			}
		})
	}
}

func TestResumeAsksAgainForAnOpenObligation(t *testing.T) {
	root := twoTauriApps(t)
	first, plan := obligationRun(t, root)
	o := obligationOf(t, first, "apps/one")
	if code, _, diag := submitUnit(t, first, plan, o.Unit, nil); code != 0 {
		t.Fatalf("%d %s", code, diag)
	}
	second, _ := obligationRun(t, root, "--resume", first)
	records, err := audit.ReadReviewRecords(second)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		if r.Unit == obligationOf(t, second, "apps/one").Unit {
			t.Errorf("a review that left the obligation open was reused: %+v", r)
		}
	}
}
