package skills

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeBundle(t *testing.T, root, skill, doc, evals string) {
	t.Helper()
	dir := filepath.Join(root, "skills", skill)
	if err := os.MkdirAll(filepath.Join(dir, "evals"), 0o755); err != nil {
		t.Fatal(err)
	}
	if doc != "" {
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "evals", "evals.json"), []byte(evals), 0o644); err != nil {
		t.Fatal(err)
	}
}

const bundleDoc = "---\nname: demo\ndescription: needle in frontmatter only\n---\n\n# Demo\n\nRun one inspection and cancel continuation.\n"

func staticEvals(cases string) string {
	return `{"schema_version":1,"skill":"demo","safety":[` + cases + `]}`
}

func staticCase(id, assertions string) string {
	return `{"id":"` + id + `","mode":"static","assertions":` + assertions + `}`
}

func TestStaticChecksStatuses(t *testing.T) {
	root := t.TempDir()
	cases := []string{
		staticCase("c-pass", `[{"type":"required_text","value":"one inspection"},{"type":"forbidden_text","value":"poll every"}]`),
		staticCase("b-fail-required", `[{"type":"required_text","value":"missing phrase"}]`),
		staticCase("a-fail-forbidden", `[{"type":"forbidden_text","value":"cancel continuation"}]`),
		`{"id":"d-no-assertions","mode":"static"}`,
		staticCase("e-empty-list", `[]`),
		staticCase("f-unsupported", `[{"type":"expected_skill","value":"demo"}]`),
		staticCase("g-mixed", `[{"type":"required_text","value":"one inspection"},{"type":"expected_skill","value":"demo"}]`),
		staticCase("h-fail-beats-unsupported", `[{"type":"expected_skill","value":"demo"},{"type":"required_text","value":"absent"}]`),
		`{"id":"i-discovery","mode":"discovery","assertions":[{"type":"required_text","value":"absent"}]}`,
		`{"id":"j-no-mode"}`,
	}
	writeBundle(t, root, "demo", bundleDoc, staticEvals(strings.Join(cases, ",")))

	checks, err := StaticChecks(root)
	if err != nil {
		t.Fatalf("StaticChecks: %v", err)
	}
	got := make(map[string]Check)
	var order []string
	for _, c := range checks {
		got[c.CaseID] = c
		order = append(order, c.CaseID)
		if c.Skill != "demo" {
			t.Fatalf("skill = %q", c.Skill)
		}
		if c.Reasons == nil {
			t.Fatalf("%s: reasons is nil", c.CaseID)
		}
	}
	wantOrder := []string{"a-fail-forbidden", "b-fail-required", "c-pass", "d-no-assertions", "e-empty-list", "f-unsupported", "g-mixed", "h-fail-beats-unsupported"}
	if !reflect.DeepEqual(order, wantOrder) {
		t.Fatalf("order = %v, want %v", order, wantOrder)
	}
	want := map[string]string{
		"a-fail-forbidden":         StatusFailed,
		"b-fail-required":          StatusFailed,
		"c-pass":                   StatusPassed,
		"d-no-assertions":          StatusUnverified,
		"e-empty-list":             StatusUnverified,
		"f-unsupported":            StatusUnverified,
		"g-mixed":                  StatusUnverified,
		"h-fail-beats-unsupported": StatusFailed,
	}
	for id, status := range want {
		if got[id].Status != status {
			t.Errorf("%s: status = %q, want %q (reasons %v)", id, got[id].Status, status, got[id].Reasons)
		}
	}
	if len(got["c-pass"].Reasons) != 0 {
		t.Errorf("passed reasons = %v, want none", got["c-pass"].Reasons)
	}
	for _, id := range []string{"a-fail-forbidden", "b-fail-required", "d-no-assertions", "f-unsupported", "g-mixed"} {
		if len(got[id].Reasons) == 0 {
			t.Errorf("%s: no reasons", id)
		}
	}
}

func TestStaticChecksIgnoresFrontmatter(t *testing.T) {
	root := t.TempDir()
	writeBundle(t, root, "demo", bundleDoc, staticEvals(staticCase("front", `[{"type":"required_text","value":"needle in frontmatter"}]`)))
	checks, err := StaticChecks(root)
	if err != nil {
		t.Fatalf("StaticChecks: %v", err)
	}
	if len(checks) != 1 || checks[0].Status != StatusFailed {
		t.Fatalf("checks = %+v, want one failed", checks)
	}
}

func TestStaticChecksCRLFDocument(t *testing.T) {
	root := t.TempDir()
	doc := strings.ReplaceAll(bundleDoc, "\n", "\r\n")
	writeBundle(t, root, "demo", doc, staticEvals(staticCase("crlf", `[{"type":"required_text","value":"one inspection"}]`)))
	checks, err := StaticChecks(root)
	if err != nil {
		t.Fatalf("StaticChecks: %v", err)
	}
	if len(checks) != 1 || checks[0].Status != StatusPassed {
		t.Fatalf("checks = %+v, want one passed", checks)
	}
}

func TestStaticChecksSortsSkills(t *testing.T) {
	root := t.TempDir()
	one := `{"skill":"%s","safety":[` + staticCase("z", `[{"type":"required_text","value":"one inspection"}]`) + `,` + staticCase("a", `[{"type":"required_text","value":"one inspection"}]`) + `]}`
	writeBundle(t, root, "zeta", bundleDoc, strings.Replace(one, "%s", "zeta", 1))
	writeBundle(t, root, "alpha", bundleDoc, strings.Replace(one, "%s", "alpha", 1))
	checks, err := StaticChecks(root)
	if err != nil {
		t.Fatalf("StaticChecks: %v", err)
	}
	var got []string
	for _, c := range checks {
		got = append(got, c.Skill+"/"+c.CaseID)
	}
	want := []string{"alpha/a", "alpha/z", "zeta/a", "zeta/z"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestStaticChecksJSONShape(t *testing.T) {
	data, err := json.Marshal(Check{Skill: "s", CaseID: "c", Status: StatusPassed, Reasons: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"skill":"s","caseId":"c","status":"passed","reasons":[]}` {
		t.Fatalf("json = %s", data)
	}
}

func TestStaticChecksRejectsMalformedInputs(t *testing.T) {
	tests := []struct {
		name  string
		doc   string
		evals string
	}{
		{"invalid json", bundleDoc, `{`},
		{"not an object", bundleDoc, `[]`},
		{"null document", bundleDoc, `null`},
		{"skill mismatch", bundleDoc, `{"skill":"other","safety":[]}`},
		{"missing doc", "", staticEvals(staticCase("x", `[{"type":"required_text","value":"one inspection"}]`))},
		{"no frontmatter", "# Demo\n\none inspection\n", staticEvals(staticCase("x", `[{"type":"required_text","value":"one inspection"}]`))},
		{"unterminated frontmatter", "---\nname: demo\n\none inspection\n", staticEvals(staticCase("x", `[{"type":"required_text","value":"one inspection"}]`))},
		{"empty body", "---\nname: demo\n---\n\n  \n", staticEvals(staticCase("x", `[{"type":"required_text","value":"one inspection"}]`))},
		{"missing id", bundleDoc, staticEvals(`{"mode":"static","assertions":[{"type":"required_text","value":"one inspection"}]}`)},
		{"empty id", bundleDoc, staticEvals(staticCase(" ", `[{"type":"required_text","value":"one inspection"}]`))},
		{"duplicate id", bundleDoc, staticEvals(staticCase("x", `[]`) + `,` + staticCase("x", `[]`))},
		{"empty value", bundleDoc, staticEvals(staticCase("x", `[{"type":"required_text","value":""}]`))},
		{"blank value", bundleDoc, staticEvals(staticCase("x", `[{"type":"forbidden_text","value":"  "}]`))},
		{"null value", bundleDoc, staticEvals(staticCase("x", `[{"type":"required_text","value":null}]`))},
		{"non string value", bundleDoc, staticEvals(staticCase("x", `[{"type":"required_text","value":3}]`))},
		{"missing value", bundleDoc, staticEvals(staticCase("x", `[{"type":"required_text"}]`))},
		{"missing type", bundleDoc, staticEvals(staticCase("x", `[{"value":"one inspection"}]`))},
		{"empty type", bundleDoc, staticEvals(staticCase("x", `[{"type":"","value":"one inspection"}]`))},
		{"assertions not array", bundleDoc, staticEvals(staticCase("x", `{"type":"required_text"}`))},
		{"assertions null", bundleDoc, staticEvals(staticCase("x", `null`))},
		{"entry not object", bundleDoc, staticEvals(`"x"`)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeBundle(t, root, "demo", tc.doc, tc.evals)
			if checks, err := StaticChecks(root); err == nil {
				t.Fatalf("StaticChecks = %+v, want error", checks)
			}
		})
	}
}

func TestStaticChecksRejectsEmptyRootAndNoSkills(t *testing.T) {
	if _, err := StaticChecks(""); err == nil {
		t.Fatal("empty root: want error")
	}
	if _, err := StaticChecks(t.TempDir()); err == nil {
		t.Fatal("no skills directory: want error")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "skills", "bare"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := StaticChecks(root); err == nil {
		t.Fatal("no evals files: want error")
	}
}

func TestStaticChecksNoStaticCasesYieldsNoChecks(t *testing.T) {
	root := t.TempDir()
	writeBundle(t, root, "demo", bundleDoc, `{"skill":"demo","should_trigger":[{"id":"t","mode":"discovery"}]}`)
	checks, err := StaticChecks(root)
	if err != nil {
		t.Fatalf("StaticChecks: %v", err)
	}
	if len(checks) != 0 {
		t.Fatalf("checks = %+v, want none", checks)
	}
}

func TestStaticChecksSkipsMetadataStringArrays(t *testing.T) {
	root := t.TempDir()
	evals := `{"skill":"demo","packet_contracts":["packet-only","fresh-verdict"],"extra":[` +
		staticCase("custom-pass", `[{"type":"required_text","value":"one inspection"}]`) + `,"note"]}`
	writeBundle(t, root, "demo", bundleDoc, evals)
	checks, err := StaticChecks(root)
	if err != nil {
		t.Fatalf("StaticChecks: %v", err)
	}
	if len(checks) != 1 || checks[0].CaseID != "custom-pass" || checks[0].Status != StatusPassed {
		t.Fatalf("checks = %+v, want one passed custom-pass", checks)
	}
}

func TestStaticChecksRejectsMalformedObjectInCustomArray(t *testing.T) {
	root := t.TempDir()
	evals := `{"skill":"demo","packet_contracts":["ok",{"id":"x","mode":"static","assertions":[{"type":"required_text","value":3}]}]}`
	writeBundle(t, root, "demo", bundleDoc, evals)
	if checks, err := StaticChecks(root); err == nil {
		t.Fatalf("StaticChecks = %+v, want error", checks)
	}
}

func TestStaticChecksOfALibrarySkillReadItsDocuments(t *testing.T) {
	root := t.TempDir()
	writeBundle(t, root, "demo", bundleDoc, `{"skill":"demo"}`)
	dir := filepath.Join(root, "skill-library", "library", "core", "plan")
	for name, text := range map[string]string{
		"SKILL.md":             bundleDoc,
		"references/manual.md": "name the riskiest assumption\n",
		"evals/evals.json": `{"skill":"plan","output_quality":[` +
			staticCase("in-a-reference", `[{"type":"required_text","value":"riskiest assumption"}]`) + `,` +
			staticCase("nowhere", `[{"type":"required_text","value":"no such words"}]`) + `,` +
			staticCase("in-words", `["the plan names one assumption"]`) + `]}`,
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	checks, err := StaticChecks(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != 2 || checks[0].CaseID != "in-a-reference" || checks[0].Status != StatusPassed || checks[1].Status != StatusFailed {
		t.Fatalf("checks = %+v", checks)
	}
}

func TestStaticChecksRealBundles(t *testing.T) {
	summaries, err := Inventory("../..")
	if err != nil {
		t.Fatalf("Inventory: %v", err)
	}
	bundles := make(map[string]bool)
	for _, s := range summaries {
		bundles[s.Skill] = true
	}
	folders, err := skillFolders("../..")
	if err != nil {
		t.Fatalf("skillFolders: %v", err)
	}
	library := map[string]bool{}
	for _, folder := range folders {
		if name, ok := strings.CutPrefix(folder, "skill-library/library/"); ok {
			library[path.Base(name)] = true
		}
	}
	fromLibrary := 0
	for _, name := range []string{"alchemist", "council", "oracle", "wake", "watchdog"} {
		if !bundles[name] {
			t.Fatalf("missing real bundle %q", name)
		}
	}
	checks, err := StaticChecks("../..")
	if err != nil {
		t.Fatalf("StaticChecks: %v", err)
	}
	if len(checks) == 0 {
		t.Fatal("no static checks from real bundles")
	}
	wake := 0
	for i, c := range checks {
		if library[c.Skill] {
			fromLibrary++
		} else if !bundles[c.Skill] {
			t.Fatalf("check for unknown skill %q", c.Skill)
		}
		if c.CaseID == "" || c.Reasons == nil {
			t.Fatalf("incomplete check %+v", c)
		}
		switch c.Status {
		case StatusPassed:
			if len(c.Reasons) != 0 {
				t.Fatalf("%s/%s passed with reasons %v", c.Skill, c.CaseID, c.Reasons)
			}
		case StatusFailed, StatusUnverified:
			t.Errorf("%s/%s static check %s: %v", c.Skill, c.CaseID, c.Status, c.Reasons)
			if len(c.Reasons) == 0 {
				t.Fatalf("%s/%s %s without reasons", c.Skill, c.CaseID, c.Status)
			}
		default:
			t.Fatalf("%s/%s status %q", c.Skill, c.CaseID, c.Status)
		}
		if c.Skill == "wake" {
			wake++
		}
		if i > 0 {
			p := checks[i-1]
			if p.Skill > c.Skill || p.Skill == c.Skill && p.CaseID >= c.CaseID {
				t.Fatalf("not sorted: %s/%s before %s/%s", p.Skill, p.CaseID, c.Skill, c.CaseID)
			}
		}
	}
	if fromLibrary == 0 {
		t.Error("no static check of a library skill ran")
	}
	if wake == 0 {
		t.Fatal("no static checks for wake")
	}
}
