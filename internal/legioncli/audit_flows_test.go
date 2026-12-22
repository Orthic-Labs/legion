package legioncli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const persistImpl = "pub fn persist(body: &str) -> Result<(), std::io::Error> {\n    let _ = std::fs::write(\"draft.txt\", body);\n    Ok(())\n}\n"

// tauriApp writes a small Tauri app. The same persist implementation lives in a
// local module or in the dependency named crate, so owner changes nothing else.
func tauriApp(t *testing.T, crate string, local bool) (root, depRoot string) {
	t.Helper()
	root, depRoot = t.TempDir(), t.TempDir()
	module, decl, callee := strings.ReplaceAll(crate, "-", "_"), "", ""
	files := map[string]string{
		"package.json":              `{"name":"mail","dependencies":{"react":"18.3.1","@tauri-apps/api":"2.0.0"}}` + "\n",
		"src/App.tsx":               "import { invoke } from \"@tauri-apps/api/core\";\n\nexport function App() {\n  const save = () => invoke(\"save_draft\", { body: \"x\" });\n  const open = () => invoke(\"open_missing_page\");\n  const dyn = (name: string) => invoke(name);\n  return <div onClick={dyn}><button onClick={save}>Save</button><button onClick={open}>Open</button></div>;\n}\n",
		"src/Quick.tsx":             "import { invoke } from \"@tauri-apps/api/core\";\n\nexport const quick = () => invoke(\"save_draft\", { body: \"q\" });\n",
		"src-tauri/Cargo.toml":      "[package]\nname = \"mail\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[dependencies]\ntauri = \"2\"\n",
		"src-tauri/tauri.conf.json": `{"productName":"mail","identifier":"dev.example.mail"}` + "\n",
		"src-tauri/src/store.rs":    "pub fn write_draft(body: &str) -> Result<(), String> {\n    if body.is_empty() {\n        return Err(\"empty\".into());\n    }\n    Ok(())\n}\n",
	}
	if local {
		decl, callee = "mod persist;\n", "persist"
		files["src-tauri/src/persist.rs"] = persistImpl
	} else {
		callee = module
		files["src-tauri/Cargo.toml"] += fmt.Sprintf("%s = \"0.3.1\"\n", crate)
		files["src-tauri/Cargo.lock"] = fmt.Sprintf("version = 3\n\n[[package]]\nname = \"mail\"\nversion = \"0.1.0\"\n\n[[package]]\nname = %q\nversion = \"0.3.1\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\nchecksum = \"00\"\n", crate)
		writeTree(t, depRoot, map[string]string{
			crate + "-0.3.1/Cargo.toml": fmt.Sprintf("[package]\nname = %q\nversion = \"0.3.1\"\n", crate),
			crate + "-0.3.1/src/lib.rs": persistImpl,
		})
		vendorRecord(t, filepath.Join(depRoot, crate+"-0.3.1"), "00")
	}
	files["src-tauri/src/main.rs"] = fmt.Sprintf("mod store;\n%s\n#[tauri::command]\nfn save_draft(body: String) -> Result<(), String> {\n    store::write_draft(&body)?;\n    %s::persist(&body).map_err(|e| e.to_string())\n}\n\n#[tauri::command]\nfn unregistered_cmd() -> u8 {\n    1\n}\n\nfn main() {\n    tauri::Builder::default()\n        .invoke_handler(tauri::generate_handler![save_draft])\n        .run(tauri::generate_context!())\n        .expect(\"run\");\n}\n", decl, callee)
	writeTree(t, root, files)
	return root, depRoot
}

// vendorRecord writes the checksum record that cargo vendor puts in a package folder.
func vendorRecord(t *testing.T, dir, checksum string) {
	t.Helper()
	sums := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		sums[filepath.ToSlash(rel)] = fmt.Sprintf("%x", sha256.Sum256(raw))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"package": checksum, "files": sums})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".cargo-checksum.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func laneUnits(plan map[string]any, lens string) (units []map[string]any, files int) {
	byID := map[string]map[string]any{}
	for _, raw := range plan["units"].([]any) {
		u := raw.(map[string]any)
		byID[u["id"].(string)] = u
	}
	for _, raw := range plan["lenses"].([]any) {
		l := raw.(map[string]any)
		if l["id"] != lens {
			continue
		}
		files = int(l["files"].(float64))
		for _, id := range l["units"].([]any) {
			units = append(units, byID[id.(string)])
		}
	}
	return units, files
}

func hasFile(unit map[string]any, path string) bool {
	return slices.Contains(stringsOf(unit["files"]), path)
}

func lensReads(t *testing.T, run, lens, path string) bool {
	t.Helper()
	files, err := audit.ReadFrozenFiles(run)
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := audit.ReadLensScopes(run, files)
	if err != nil {
		t.Fatal(err)
	}
	return slices.Contains(scopes.Lenses[lens].Paths, path)
}

func recordUnit(t *testing.T, plan map[string]any, lens, holding string) map[string]any {
	t.Helper()
	units, _ := laneUnits(plan, lens)
	for _, u := range units {
		if hasFile(u, holding) {
			return u
		}
	}
	t.Fatalf("%s has no unit holding %s", lens, holding)
	return nil
}

func TestTauriFlowIsPackedWithItsCallersHandlerEffectAndDependency(t *testing.T) {
	root, depRoot := tauriApp(t, "shared-store", false)
	run := newRun(t, root, noShellCheck(t)...)
	plan := planUnits(t, run, "--skill-dir", auditSkillDir(t), "--dependency-root", depRoot)
	flow := []string{"src/App.tsx", "src/Quick.tsx", "src-tauri/src/main.rs", "src-tauri/src/store.rs"}

	// Every judged file appears exactly once per lens, and the flow shares one unit for each lens that reads all of it.
	for _, raw := range plan["lenses"].([]any) {
		lens := raw.(map[string]any)
		var all []string
		units, files := laneUnits(plan, lens["id"].(string))
		for _, u := range units {
			all = append(all, stringsOf(u["files"])...)
		}
		seen := map[string]bool{}
		for _, p := range all {
			if seen[p] {
				t.Fatalf("%s assigns %s twice", lens["id"], p)
			}
			seen[p] = true
		}
		if len(all) != files {
			t.Fatalf("%s lists %d files in its units but %d in its scope", lens["id"], len(all), files)
		}
	}
	unit := recordUnit(t, plan, "reasoning.correctness", "src-tauri/src/main.rs")
	for _, p := range flow {
		if lensReads(t, run, "reasoning.correctness", p) && !hasFile(unit, p) {
			t.Fatalf("the save_draft flow was split: %s is missing from the unit of main.rs: %v", p, unit)
		}
	}
	inv := readInvocation(t, run, "reasoning.correctness", unit["id"].(string))
	byCommand := map[string]audit.FlowRecord{}
	for _, f := range inv.Flows {
		byCommand[f.Command] = f
	}
	control := byCommand["save_draft"]
	callers := 0
	for _, site := range control.Sites {
		if strings.HasPrefix(site, "caller ") {
			callers++
		}
	}
	if callers != 2 || len(control.Missing) != 0 || len(control.Sites) < 5 {
		t.Fatalf("the working control must show both callers, the registration, handler and effect with no missing edge: %+v", control)
	}
	if m := byCommand["open_missing_page"].Missing; len(m) != 1 || !strings.Contains(m[0], "no #[tauri::command]") {
		t.Fatalf("a button wired to no handler: %v", m)
	}
	if m := byCommand["unregistered_cmd"].Missing; len(m) == 0 || !strings.Contains(m[0], "generate_handler") {
		t.Fatalf("a handler that is not registered: %v", m)
	}
	if !strings.Contains(strings.Join(inv.Limitations, "\n"), "src/App.tsx:") {
		t.Fatalf("an invoke with a dynamic name must be reported as unresolved: %v", inv.Limitations)
	}
	var dep *audit.Counterpart
	for i, c := range inv.Counterparts {
		if c.Kind == "dependency" {
			dep = &inv.Counterparts[i]
		}
	}
	if dep == nil || dep.Path != "~dep/cargo/shared-store@0.3.1/src/lib.rs" || !strings.Contains(dep.Excerpt, "fn persist") {
		t.Fatalf("the resolved dependency implementation is not in the reviewer context: %+v", inv.Counterparts)
	}
	frozen, err := audit.ReadFrozenFiles(run)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range frozen.Files {
		if strings.HasPrefix(f.Path, "~dep/") || strings.Contains(f.Path, "shared-store") {
			t.Fatalf("a dependency file was counted as the app's: %s", f.Path)
		}
	}
	var pkgs []struct {
		Name      string
		Available bool
		Included  int
	}
	rawPlan, _ := json.Marshal(plan["dependencies"])
	if err = json.Unmarshal(rawPlan, &pkgs); err != nil || len(pkgs) != 1 || pkgs[0].Name != "shared-store" || !pkgs[0].Available || pkgs[0].Included < 1 {
		t.Fatalf("the plan does not count the dependency apart: %v %+v", err, pkgs)
	}

	// A finding in the dependency is cited from the app's entry point.
	anchorLine, anchorText := lineOf(t, root, "src-tauri/src/main.rs", "persist(&body)")
	depLine, depText := lineOf(t, depRoot, "shared-store-0.3.1/src/lib.rs", "let _ = std::fs::write")
	finding := findingJSON("dep-1", "high", "write result discarded", "src-tauri/src/main.rs", anchorLine, anchorText)
	finding["reproduction"] = "TestPersistReportsWriteFailure"
	finding["locations"] = []map[string]any{{"path": dep.Path, "line": depLine, "text": depText}}
	finding["evidence"] = []string{fmt.Sprintf("src-tauri/src/main.rs:%d", anchorLine), fmt.Sprintf("%s:%d", dep.Path, depLine)}
	if code, _, diag := ingestResult(t, run, "reasoning.correctness", writeLensResult(t, t.TempDir(), "reasoning.correctness", plan, unit, finding)); code != 0 {
		t.Fatalf("a finding cited in a resolved dependency was refused: %d %s", code, diag)
	}
	auditJSON(t, "report", run)
	report, err := os.ReadFile(filepath.Join(run, "report.md"))
	if err != nil || !strings.Contains(string(report), "Dependency surface") || !strings.Contains(string(report), "~dep/cargo/shared-store@0.3.1/src/lib.rs") {
		t.Fatalf("the report does not cite the dependency source apart from the app's files: %v\n%s", err, report)
	}
	var out, errOut bytes.Buffer
	Run([]string{"audit", "verify", run}, &out, &errOut)
	var verified map[string]any
	if err := json.Unmarshal(out.Bytes(), &verified); err != nil || verified["status"] != "consistent" {
		t.Fatalf("verify did not accept a run with a dependency citation: %v %s %s", err, out.String(), errOut.String())
	}
}

func TestSameDefectGetsTheSameFindingWhoeverOwnsTheImplementation(t *testing.T) {
	type outcome struct{ severity, cause, title string }
	got := map[string]outcome{}
	for name, setup := range map[string]struct {
		crate string
		local bool
	}{"local": {"", true}, "shared-store": {"shared-store", false}, "vault-store": {"vault-store", false}} {
		root, depRoot := tauriApp(t, setup.crate, setup.local)
		run := newRun(t, root, noShellCheck(t)...)
		plan := planUnits(t, run, "--lens", "reasoning.correctness", "--skill-dir", auditSkillDir(t), "--dependency-root", depRoot)
		units, _ := laneUnits(plan, "reasoning.correctness")
		unit := recordUnit(t, plan, "reasoning.correctness", "src-tauri/src/main.rs")
		anchorLine, anchorText := lineOf(t, root, "src-tauri/src/main.rs", "persist(&body)")
		finding := findingJSON("f1", "high", "write result discarded", "src-tauri/src/main.rs", anchorLine, anchorText)
		finding["reproduction"] = "TestPersistReportsWriteFailure"
		if setup.local {
			l, text := lineOf(t, root, "src-tauri/src/persist.rs", "let _ = std::fs::write")
			finding["locations"] = []map[string]any{{"path": "src-tauri/src/persist.rs", "line": l, "text": text}}
			finding["evidence"] = []string{fmt.Sprintf("src-tauri/src/main.rs:%d", anchorLine), fmt.Sprintf("src-tauri/src/persist.rs:%d", l)}
		} else {
			virtual := "~dep/cargo/" + setup.crate + "@0.3.1/src/lib.rs"
			l, text := lineOf(t, depRoot, setup.crate+"-0.3.1/src/lib.rs", "let _ = std::fs::write")
			finding["locations"] = []map[string]any{{"path": virtual, "line": l, "text": text}}
			finding["evidence"] = []string{fmt.Sprintf("src-tauri/src/main.rs:%d", anchorLine), fmt.Sprintf("%s:%d", virtual, l)}
		}
		for _, u := range units {
			if u["id"] == unit["id"] {
				continue
			}
			if code, _, diag := ingestResult(t, run, "reasoning.correctness", writeLensResult(t, t.TempDir(), "reasoning.correctness", plan, u)); code != 0 {
				t.Fatalf("%s: %d %s", name, code, diag)
			}
		}
		if code, _, diag := ingestResult(t, run, "reasoning.correctness", writeLensResult(t, t.TempDir(), "reasoning.correctness", plan, unit, finding)); code != 0 {
			t.Fatalf("%s: the finding was refused: %d %s", name, code, diag)
		}
		records, err := audit.ReadReviewRecords(run)
		if err != nil || len(records) == 0 {
			t.Fatalf("%s: %v", name, err)
		}
		for _, r := range records {
			for _, f := range r.Findings {
				got[name] = outcome{f.Severity, f.Cause, f.Title}
			}
		}
	}
	if len(got) != 3 || got["local"] != got["shared-store"] || got["local"] != got["vault-store"] {
		t.Fatalf("the same defect was treated differently by owner: %+v", got)
	}
}

func TestMissingWrongOrEscapingDependencySourceIsARecordedLimitation(t *testing.T) {
	cases := map[string]func(t *testing.T, depRoot string) []string{
		"no folder named": func(t *testing.T, depRoot string) []string { return nil },
		"other version only": func(t *testing.T, depRoot string) []string {
			if err := os.Rename(filepath.Join(depRoot, "shared-store-0.3.1"), filepath.Join(depRoot, "shared-store-0.2.0")); err != nil {
				t.Fatal(err)
			}
			return []string{"--dependency-root", depRoot}
		},
		"folder declares another version": func(t *testing.T, depRoot string) []string {
			writeTree(t, depRoot, map[string]string{"shared-store-0.3.1/Cargo.toml": "[package]\nname = \"shared-store\"\nversion = \"0.2.0\"\n"})
			return []string{"--dependency-root", depRoot}
		},
	}
	for name, prepare := range cases {
		root, depRoot := tauriApp(t, "shared-store", false)
		extra := prepare(t, depRoot)
		run := newRun(t, root, noShellCheck(t)...)
		plan := planUnits(t, run, append([]string{"--skill-dir", auditSkillDir(t)}, extra...)...)
		inv := readInvocation(t, run, "reasoning.correctness", recordUnit(t, plan, "reasoning.correctness", "src-tauri/src/main.rs")["id"].(string))
		for _, c := range inv.Counterparts {
			if c.Kind == "dependency" {
				t.Fatalf("%s: a dependency without verified source was read: %+v", name, c)
			}
		}
		if !strings.Contains(strings.Join(inv.Limitations, "\n"), "dependency shared-store@0.3.1") {
			t.Fatalf("%s: the missing source is not a recorded limitation: %v", name, inv.Limitations)
		}
		reviewEverything(t, run, plan, nil)
		auditJSON(t, "report", run)
		report, _ := os.ReadFile(filepath.Join(run, "report.md"))
		if !strings.Contains(string(report), "shared-store") || !strings.Contains(string(report), "not available") {
			t.Fatalf("%s: the missing dependency source is not stated in the report:\n%s", name, report)
		}
	}

	if runtime.GOOS == "windows" {
		return
	}
	root, depRoot := tauriApp(t, "shared-store", false)
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"stolen.rs": persistImpl})
	pkg := filepath.Join(depRoot, "shared-store-0.3.1", "src")
	if err := os.Remove(filepath.Join(pkg, "lib.rs")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "stolen.rs"), filepath.Join(pkg, "lib.rs")); err != nil {
		t.Skip("symbolic links are not available")
	}
	run := newRun(t, root, noShellCheck(t)...)
	plan := planUnits(t, run, "--skill-dir", auditSkillDir(t), "--dependency-root", depRoot)
	for _, c := range readInvocation(t, run, "reasoning.correctness", recordUnit(t, plan, "reasoning.correctness", "src-tauri/src/main.rs")["id"].(string)).Counterparts {
		if c.Kind == "dependency" {
			t.Fatalf("a link out of the package root was followed: %+v", c)
		}
	}
}

func TestNarrowUnitGetsTheMissingCounterpartAsContextWithoutCredit(t *testing.T) {
	root, depRoot := tauriApp(t, "shared-store", false)
	run := newRun(t, root, noShellCheck(t)...)
	lens := "reasoning.correctness"
	plan := planUnits(t, run, "--lens", lens, "--unit-files", "1", "--skill-dir", auditSkillDir(t), "--dependency-root", depRoot)
	unit := recordUnit(t, plan, lens, "src-tauri/src/main.rs")
	if hasFile(unit, "src/App.tsx") || len(stringsOf(unit["files"])) != 1 {
		t.Fatalf("one file per unit was requested: %v", unit)
	}
	inv := readInvocation(t, run, lens, unit["id"].(string))
	var caller *audit.Counterpart
	for i, c := range inv.Counterparts {
		if c.Kind == "caller" && c.Path == "src/App.tsx" {
			caller = &inv.Counterparts[i]
		}
	}
	frozen, err := audit.ReadFrozenFiles(run)
	if err != nil || caller == nil {
		t.Fatalf("the narrow unit did not receive the frontend caller: %v %+v", err, inv.Counterparts)
	}
	for _, f := range frozen.Files {
		if f.Path == "src/App.tsx" && f.Digest != caller.Digest {
			t.Fatalf("the counterpart is not bound to the frozen digest")
		}
	}
	units, files := laneUnits(plan, lens)
	if len(units) != files {
		t.Fatalf("every file must be assigned once: %d units for %d files", len(units), files)
	}
	result := writeLensResult(t, t.TempDir(), lens, plan, unit)
	if err := os.WriteFile(filepath.Join(root, "src", "App.tsx"), []byte("export const x = 1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, diag := ingestResult(t, run, lens, result); code != 2 || !strings.Contains(diag, "changed") {
		t.Fatalf("a changed counterpart was accepted: %d %s", code, diag)
	}
}

// Every command of a Tauri app is registered in one file. That file must not pull all flows into one group.
func TestFlowsRegisteredInOneFileKeepTheirOwnUnits(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"package.json":              `{"name":"mail","dependencies":{"@tauri-apps/api":"2.0.0"}}` + "\n",
		"src-tauri/Cargo.toml":      "[package]\nname = \"mail\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"src-tauri/tauri.conf.json": `{"productName":"mail","identifier":"dev.example.mail"}` + "\n",
		"src-tauri/src/main.rs": "mod archive;\nmod archive_rows;\nmod search;\nmod search_rows;\n\nfn main() {\n    tauri::Builder::default()\n        .invoke_handler(tauri::generate_handler![\n            archive::archive_mail, // moves\n" +
			"            #[cfg(debug_assertions)]\n            archive::dump_mail,\n            search::search_mail\n        ])\n        .run(tauri::generate_context!())\n        .expect(\"run\");\n}\n",
	}
	for _, name := range []string{"archive", "search"} {
		files["src/"+name+".ts"] = "import { invoke } from \"@tauri-apps/api/core\";\n\nexport const run = () => invoke<Array<Record<string, number>>>(\"" + name + "_mail\");\n"
		files["src-tauri/src/"+name+".rs"] = "#[tauri::command]\npub fn " + name + "_mail() -> Vec<u8> {\n    " + name + "_rows::load()\n}\n"
		files["src-tauri/src/"+name+"_rows.rs"] = "pub fn load() -> Vec<u8> {\n    Vec::new()\n}\n"
	}
	writeTree(t, root, files)
	run := newRun(t, root, noShellCheck(t)...)
	lens := "reasoning.correctness"
	plan := planUnits(t, run, "--lens", lens, "--unit-files", "3", "--skill-dir", auditSkillDir(t))
	for _, name := range []string{"archive", "search"} {
		unit := recordUnit(t, plan, lens, "src-tauri/src/"+name+".rs")
		for _, p := range []string{"src/" + name + ".ts", "src-tauri/src/" + name + "_rows.rs"} {
			if lensReads(t, run, lens, p) && !hasFile(unit, p) {
				t.Fatalf("the %s flow was split: %s is missing from %v", name, p, unit["files"])
			}
		}
		for _, f := range readInvocation(t, run, lens, unit["id"].(string)).Flows {
			if f.Command == name+"_mail" && len(f.Missing) != 0 {
				t.Fatalf("a working flow is reported as broken: %+v", f)
			}
		}
	}
}
