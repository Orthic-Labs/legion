package skills

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func sharedEvalFiles(extra ...libFile) []libFile {
	return append([]libFile{{"SKILL.md", []byte("---\nname: x\n---\nbody\n")}}, extra...)
}

func sharedEvalLib(t *testing.T, skills map[string][]libFile) string {
	t.Helper()
	root := t.TempDir()
	var list []LibrarySkill
	for _, id := range []string{"alpha", "beta", "delta", "gamma"} {
		files, ok := skills[id]
		if !ok {
			continue
		}
		files[0].data = fixtureSkill(id, "core")
		list = append(list, addSkill(t, root, "core", id, files))
	}
	writeManifest(t, root, list...)
	return root
}

func sharedEvalFile(t *testing.T, inv EvalInventory, skill, rel string) EvalFile {
	t.Helper()
	for _, s := range inv.Skills {
		if s.ID != skill {
			continue
		}
		for _, f := range s.Files {
			if f.Path == rel {
				return f
			}
		}
	}
	t.Fatalf("no eval file %s in skill %s", rel, skill)
	return EvalFile{}
}

func TestInventoryEvalsRealSharedLibrary(t *testing.T) {
	inv, err := InventoryEvals("../../skill-library")
	if err != nil {
		t.Fatalf("InventoryEvals: %v", err)
	}
	if inv.Executed {
		t.Fatal("inventory must never claim execution")
	}
	tot := inv.Totals()
	if tot.Skills != 51 {
		t.Fatalf("skills = %d, want 51", tot.Skills)
	}
	// Six additional QA declarations cover explicit qualification routing and five admission states.
	if tot.Cases != 1100 || tot.SuiteCases != 923 || tot.PatternCases != 177 || tot.Malformed != 0 || tot.UnknownShape != 0 {
		t.Fatalf("expected 923 suite cases plus 177 audit patterns, got %+v", tot)
	}
	if tot.Files != 71 {
		t.Fatalf("eval files = %d, want 71", tot.Files)
	}
	if tot.Modes["discovery"] != 458 || tot.Modes["static"] != 442 || tot.Modes["human"] != 3 || tot.Modes["runtime"] != 17 || len(tot.UnknownModes) != 0 {
		t.Fatalf("modes = %v unknown = %v", tot.Modes, tot.UnknownModes)
	}
	modeSum := tot.NoMode
	for _, n := range tot.Modes {
		modeSum += n
	}
	if modeSum != tot.Cases {
		t.Fatalf("mode counts %d != cases %d", modeSum, tot.Cases)
	}
	t.Logf("real shared evals: %+v", tot)

	research := sharedEvalFile(t, inv, "research", "evals/evals.json")
	if research.Shape != EvalShapeSuite || research.Cases != 19 || research.Modes["runtime"] != 10 ||
		research.Modes["discovery"] != 3 || research.Modes["static"] != 6 {
		t.Fatalf("research inventory = %+v", research)
	}
	patterns := sharedEvalFile(t, inv, "audit", "evals/patterns/cases.json")
	if patterns.Shape != EvalShapeCards || patterns.Cases == 0 || patterns.NoMode != patterns.Cases {
		t.Fatalf("audit patterns = %+v", patterns)
	}
	foundation := sharedEvalFile(t, inv, "foundation", "evals/evals.json")
	if foundation.Shape != EvalShapeSuite || foundation.Cases != 5 || foundation.NoMode != 3 ||
		foundation.StaticCases != 2 || foundation.StaticAsserted != 2 {
		t.Fatalf("foundation = %+v", foundation)
	}
	guard := sharedEvalFile(t, inv, "guard", "evals/evals.json")
	if guard.Modes["discovery"] < 2 || guard.Modes["static"] < 2 {
		t.Fatalf("guard = %+v", guard)
	}
}

func TestInventoryEvalsFixtureShapes(t *testing.T) {
	suite := `{"schema_version":1,"skill":"alpha","should_trigger":[{"id":"a","mode":"discovery"}],` +
		`"output_quality":[{"id":"b","mode":"static","assertions":[{"type":"required_text","value":"x"}]},` +
		`{"id":"c","mode":"static"},{"id":"d","mode":"static","assertions":[]},{"id":"e"}]}`
	cards := `{"schema_version":1,"cases":[{"card":"c1","cases":[{"id":"1"},{"id":"2"}]},{"card":"c2","cases":[{"id":"3"}]}]}`
	root := sharedEvalLib(t, map[string][]libFile{
		"alpha": sharedEvalFiles(
			libFile{"evals/evals.json", []byte(suite)},
			libFile{"evals/patterns/cases.json", []byte(cards)},
			libFile{"specialists/s/evals/evals.json", []byte(`{"schema_version":1,"skill":"s","safety":[{"id":"n","mode":"human"}]}`)},
			libFile{"references/evals-notes.md", []byte("not an eval\n")},
		),
	})
	inv, err := InventoryEvals(root)
	if err != nil {
		t.Fatalf("InventoryEvals: %v", err)
	}
	if inv.Executed {
		t.Fatal("inventory must never claim execution")
	}
	main := sharedEvalFile(t, inv, "alpha", "evals/evals.json")
	if main.Shape != EvalShapeSuite || main.Cases != 5 || main.NoMode != 1 ||
		main.StaticCases != 3 || main.StaticAsserted != 1 ||
		!reflect.DeepEqual(main.Modes, map[string]int{"discovery": 1, "static": 3}) {
		t.Fatalf("suite = %+v", main)
	}
	pat := sharedEvalFile(t, inv, "alpha", "evals/patterns/cases.json")
	if pat.Shape != EvalShapeCards || pat.Cases != 3 || pat.NoMode != 3 {
		t.Fatalf("cards = %+v", pat)
	}
	tot := inv.Totals()
	if tot.Cases != 9 || tot.SuiteCases != 6 || tot.PatternCases != 3 {
		t.Fatalf("mixed-shape totals = %+v", tot)
	}
	nested := sharedEvalFile(t, inv, "alpha", "specialists/s/evals/evals.json")
	if nested.Shape != EvalShapeSuite || nested.Modes["human"] != 1 {
		t.Fatalf("nested = %+v", nested)
	}
	for _, s := range inv.Skills {
		for _, f := range s.Files {
			if f.Path == "references/evals-notes.md" {
				t.Fatalf("file outside an evals directory listed: %+v", f)
			}
		}
	}
}

func TestInventoryEvalsMissingMalformedAndUnknown(t *testing.T) {
	root := sharedEvalLib(t, map[string][]libFile{
		"alpha": sharedEvalFiles(),
		"beta":  sharedEvalFiles(libFile{"evals/evals.json", []byte("{")}),
		"gamma": sharedEvalFiles(libFile{"evals/evals.json", []byte(`{"schema_version":1,"skill":"gamma","should_trigger":[{"id":"a","mode":"telepathy"},{"id":"b","mode":""}]}`)}),
		"delta": sharedEvalFiles(
			libFile{"evals/evals.json", []byte(`{"schema_version":1,"mystery":[]}`)},
			libFile{"evals/old.json", []byte(`{"schema_version":3,"safety":[]}`)},
			libFile{"evals/both.json", []byte(`{"schema_version":1,"safety":[],"cases":[]}`)},
			libFile{"evals/notes.md", []byte("text\n")},
			libFile{"evals/bad-case.json", []byte(`{"schema_version":1,"safety":[{"mode":7}]}`)},
		),
	})
	inv, err := InventoryEvals(root)
	if err != nil {
		t.Fatalf("InventoryEvals: %v", err)
	}
	byID := make(map[string]SkillEvals)
	for _, s := range inv.Skills {
		byID[s.ID] = s
	}
	if a := byID["alpha"]; !a.Missing || len(a.Files) != 0 {
		t.Fatalf("alpha = %+v", a)
	}
	if b := byID["beta"]; b.Missing || len(b.Files) != 1 || b.Files[0].Shape != EvalShapeMalformed || b.Files[0].Problem == "" {
		t.Fatalf("beta = %+v", b)
	}
	g := byID["gamma"].Files[0]
	if g.Shape != EvalShapeSuite || g.Cases != 2 || !reflect.DeepEqual(g.UnknownModes(), []string{"", "telepathy"}) {
		t.Fatalf("gamma = %+v unknown %q", g, g.UnknownModes())
	}
	want := map[string]string{
		"evals/evals.json":    EvalShapeUnknown,
		"evals/old.json":      EvalShapeUnknown,
		"evals/both.json":     EvalShapeUnknown,
		"evals/notes.md":      EvalShapeUnknown,
		"evals/bad-case.json": EvalShapeMalformed,
	}
	for _, f := range byID["delta"].Files {
		if f.Shape != want[f.Path] || f.Problem == "" || f.Cases != 0 {
			t.Fatalf("delta %s = %+v, want shape %s", f.Path, f, want[f.Path])
		}
		delete(want, f.Path)
	}
	if len(want) != 0 {
		t.Fatalf("delta files not listed: %v", want)
	}

	tot := inv.Totals()
	if tot.Skills != 4 || tot.Missing != 1 || tot.Files != 7 || tot.Malformed != 2 || tot.UnknownShape != 4 ||
		tot.Cases != 2 || !reflect.DeepEqual(tot.UnknownModes, []string{"", "telepathy"}) {
		t.Fatalf("totals = %+v", tot)
	}
}

func TestResearchSchemaTwoRejectsMalformedDeclarations(t *testing.T) {
	base := `"schema_version":2,"skill":"research","should_trigger":[{"id":"x","prompt":"p","expected_behavior":"b","expected_skill":"research","forbidden_skills":[],"severity":"error","mode":"runtime"}],"should_not_trigger":[],"output_quality":[],"safety":[],"pressure":[],"compatibility":[],"human_quality":[]`
	cases := map[string]string{
		"missing prompt":         strings.Replace(base, `"prompt":"p",`, "", 1),
		"bad expected skill":     strings.Replace(base, `"expected_skill":"research"`, `"expected_skill":7`, 1),
		"bad forbidden skills":   strings.Replace(base, `"forbidden_skills":[]`, `"forbidden_skills":7`, 1),
		"null forbidden skills":  strings.Replace(base, `"forbidden_skills":[]`, `"forbidden_skills":null`, 1),
		"incomplete suite":       `"schema_version":2,"safety":[]`,
		"bad severity":           strings.Replace(base, `"severity":"error"`, `"severity":"urgent"`, 1),
		"bad mode":               strings.Replace(base, `"mode":"runtime"`, `"mode":"telepathy"`, 1),
		"missing required group": strings.Replace(base, `,"compatibility":[]`, "", 1),
		"cards shape":            `"schema_version":2,"skill":"research","cases":[]`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "evals.json")
			if err := os.WriteFile(p, []byte("{"+body+"}"), 0o600); err != nil {
				t.Fatal(err)
			}
			f := inspectEvalFile(p, "evals.json", "research")
			if f.Shape != EvalShapeMalformed || f.Cases != 0 || f.Problem == "" {
				t.Fatalf("malformed schema 2 counted as %+v", f)
			}
		})
	}
}

func TestInventoryEvalsRejectsUnverifiedLibrary(t *testing.T) {
	root := sharedEvalLib(t, map[string][]libFile{
		"alpha": sharedEvalFiles(libFile{"evals/evals.json", []byte(`{"schema_version":1,"safety":[]}`)}),
	})
	abs := filepath.Join(root, "library", "core", "alpha", "evals", "evals.json")
	if err := os.WriteFile(abs, []byte(`{"schema_version":1,"safety":[{"id":"x"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	inv, err := InventoryEvals(root)
	wantProblem(t, err, "sha256 mismatch")
	if len(inv.Skills) != 0 {
		t.Fatalf("inventory returned for an unverified library: %+v", inv)
	}
	if _, err := InventoryEvals(""); err == nil {
		t.Fatal("empty root must fail")
	}
}

func TestEvalDeclarationsRejectPhantomCases(t *testing.T) {
	for _, fields := range []string{
		`"safety":[]`, `"safety":[null]`, `"safety":[{"id":"x"},{"id":"x"}]`,
		`"cases":[{"id":"flat"}]`, `"cases":[{"cases":[null]}]`,
		`"should_trigger":null,"safety":[{"id":"x"}]`,
	} {
		p := filepath.Join(t.TempDir(), "evals.json")
		if err := os.WriteFile(p, []byte(`{"schema_version":1,"skill":"alpha",`+fields+"}"), 0600); err != nil {
			t.Fatal(err)
		}
		if f := inspectEvalFile(p, "evals.json", "alpha"); f.Shape != EvalShapeMalformed || f.Cases != 0 || f.Problem == "" {
			t.Errorf("%s counted as %+v", fields, f)
		}
	}
}

func TestEvalCardModes(t *testing.T) {
	got := EvalFile{Modes: make(map[string]int)}.cards([]byte(`{"cases":[{"cases":[{"id":"x","mode":"static","assertions":["text"]},{"id":"y","mode":"new"},{"id":"z","mode":"output"}]}]}`))
	if got.Modes["output"] != 1 || got.StaticAsserted != 1 || got.NoMode != 0 || !reflect.DeepEqual(got.UnknownModes(), []string{"new"}) {
		t.Fatalf("card modes: %+v", got)
	}
}

func TestInventoryNestedParentAndRoute(t *testing.T) {
	root := sharedEvalLib(t, map[string][]libFile{"alpha": sharedEvalFiles(
		libFile{"specialists/s/evals/evals.json", []byte(`{"schema_version":1,"skill":"alpha","safety":[{"id":"n","mode":"human"}]}`)},
		libFile{"evals/evals.json", []byte(`{"schema_version":1,"skill":"alpha","safety":[{"id":"bad","expected_skill":"alpha","forbidden_skills":["alpha"]}]}`)},
	)})
	inv, err := InventoryEvals(root)
	if err != nil || inv.Totals().Malformed != 1 || inv.Totals().Cases != 1 || inv.Totals().Modes["human"] != 1 {
		t.Fatalf("inventory: %+v %v", inv, err)
	}
}

func TestInventoryRejectsMisboundSuite(t *testing.T) {
	for _, data := range []string{`{"schema_version":1,"safety":[{"id":"a"}]}`, `{"schema_version":1,"skill":"beta","safety":[{"id":"a"}]}`} {
		root := sharedEvalLib(t, map[string][]libFile{"alpha": sharedEvalFiles(libFile{"evals/evals.json", []byte(data)})})
		inv, err := InventoryEvals(root)
		if err != nil || inv.Totals().Malformed != 1 || inv.Totals().Cases != 0 {
			t.Fatalf("misbound suite %s: %+v %v", data, inv, err)
		}
	}
}
