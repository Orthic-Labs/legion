package skills

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInventoryCouncilCountsFromRealSkills(t *testing.T) {
	summaries, err := Inventory("../..")
	if err != nil {
		t.Fatalf("Inventory: %v", err)
	}
	council := findSummary(t, summaries, "council")
	if council.Kind != KindTrigger {
		t.Fatalf("kind = %q, want %q", council.Kind, KindTrigger)
	}
	if council.Path != "skills/council/evals/evals.json" {
		t.Fatalf("path = %q", council.Path)
	}
	want := []Category{
		{Name: "compatibility", Entries: 2, Statuses: map[string]int{"unspecified": 2}},
		{Name: "model_free", Entries: 23, Statuses: map[string]int{"unwired": 23}},
		{Name: "output_quality", Entries: 9, Statuses: map[string]int{"unspecified": 9}},
		{Name: "pressure", Entries: 3, Statuses: map[string]int{"unspecified": 3}},
		{Name: "safety", Entries: 5, Statuses: map[string]int{"unspecified": 5}},
		{Name: "should_not_trigger", Entries: 4, Statuses: map[string]int{"unspecified": 4}},
		{Name: "should_trigger", Entries: 9, Statuses: map[string]int{"unspecified": 9}},
	}
	if !reflect.DeepEqual(council.Categories, want) {
		t.Fatalf("categories = %+v, want %+v", council.Categories, want)
	}
}

func TestInventoryRealRootIsSortedAndRelative(t *testing.T) {
	summaries, err := Inventory("../..")
	if err != nil {
		t.Fatalf("Inventory: %v", err)
	}
	if len(summaries) == 0 {
		t.Fatal("no summaries from real skills")
	}
	for i, s := range summaries {
		if i > 0 && summaries[i-1].Skill >= s.Skill {
			t.Fatalf("skills not sorted: %q before %q", summaries[i-1].Skill, s.Skill)
		}
		if filepath.IsAbs(s.Path) || strings.Contains(s.Path, `\`) {
			t.Fatalf("path %q is not a relative slash path", s.Path)
		}
	}
}

func TestInventorySupportsAdditionalSkills(t *testing.T) {
	root := t.TempDir()
	writeEval(t, root, "beta", `{"model_free":[
		{"id":"B-1","expected":"x","proof":"unwired"},
		{"id":"B-2","expected":"y","proof":"unspecified"},
		{"id":"B-3","expected":"z","proof":"manual"}]}`)
	writeEval(t, root, "alpha", `{"model_free":[]}`)

	summaries, err := Inventory(root)
	if err != nil {
		t.Fatalf("Inventory: %v", err)
	}
	want := []Summary{
		{
			Skill:      "alpha",
			Path:       "skills/alpha/evals/evals.json",
			Kind:       KindSpecification,
			Categories: []Category{{Name: "model_free", Entries: 0, Statuses: map[string]int{}}},
		},
		{
			Skill:      "beta",
			Path:       "skills/beta/evals/evals.json",
			Kind:       KindSpecification,
			Categories: []Category{{Name: "model_free", Entries: 3, Statuses: map[string]int{"manual": 1, "unspecified": 1, "unwired": 1}}},
		},
	}
	if !reflect.DeepEqual(summaries, want) {
		t.Fatalf("summaries = %+v, want %+v", summaries, want)
	}
}

func TestInventoryAcceptsTriggerFixtureWithCases(t *testing.T) {
	root := t.TempDir()
	writeEval(t, root, "gamma", `{"schema_version":1,"skill":"gamma",
		"should_trigger":[{"id":"G-1","prompt":"p","expected_behavior":"e"}],
		"should_not_trigger":[],"output_quality":[],"safety":[],"pressure":[],"compatibility":[]}`)
	summaries, err := Inventory(root)
	if err != nil {
		t.Fatalf("Inventory: %v", err)
	}
	gamma := findSummary(t, summaries, "gamma")
	if gamma.Kind != KindTrigger || len(gamma.Categories) != 6 {
		t.Fatalf("gamma = %+v", gamma)
	}
}

func TestInventoryRejectsEmptyAndMissingRoots(t *testing.T) {
	if _, err := Inventory(""); err == nil {
		t.Fatal("empty root accepted")
	}
	if _, err := Inventory(t.TempDir()); err == nil {
		t.Fatal("root without skills directory accepted")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "skills", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Inventory(root); err == nil {
		t.Fatal("root without evals files accepted")
	}
}

func TestInventoryRejectsMalformedFiles(t *testing.T) {
	const triggerTail = `"should_not_trigger":[],"output_quality":[],"safety":[],"pressure":[],"compatibility":[]}`
	const oneCase = `"should_trigger":[{"id":"A","prompt":"p","expected_behavior":"e"}],`
	cases := []struct {
		name string
		body string
	}{
		{"invalid JSON", `{"model_free":`},
		{"top level array", `[]`},
		{"top level null", `null`},
		{"spec without model_free", `{}`},
		{"model_free null", `{"model_free":null}`},
		{"model_free object", `{"model_free":{}}`},
		{"entry missing id", `{"model_free":[{"expected":"x","proof":"unwired"}]}`},
		{"entry missing expected", `{"model_free":[{"id":"A","proof":"unwired"}]}`},
		{"entry missing proof", `{"model_free":[{"id":"A","expected":"x"}]}`},
		{"empty proof", `{"model_free":[{"id":"A","expected":"x","proof":" "}]}`},
		{"numeric proof", `{"model_free":[{"id":"A","expected":"x","proof":1}]}`},
		{"null entry", `{"model_free":[null]}`},
		{"duplicate model_free id", `{"model_free":[{"id":"A","expected":"x","proof":"unwired"},{"id":"A","expected":"y","proof":"unwired"}]}`},
		{"trigger missing schema", `{"skill":"s",` + oneCase + triggerTail},
		{"trigger string schema", `{"schema_version":"1","skill":"s",` + oneCase + triggerTail},
		{"trigger null schema", `{"schema_version":null,"skill":"s",` + oneCase + triggerTail},
		{"trigger missing skill", `{"schema_version":1,` + oneCase + triggerTail},
		{"skill mismatches dir", `{"schema_version":1,"skill":"other",` + oneCase + triggerTail},
		{"trigger missing safety", `{"schema_version":1,"skill":"s",` + oneCase + `"should_not_trigger":[],"output_quality":[],"pressure":[],"compatibility":[]}`},
		{"category not array", `{"schema_version":1,"skill":"s",` + oneCase + `"should_not_trigger":[],"output_quality":[],"safety":{},"pressure":[],"compatibility":[]}`},
		{"case missing prompt", `{"schema_version":1,"skill":"s","should_trigger":[{"id":"A","expected_behavior":"e"}],"should_not_trigger":[],"output_quality":[],"safety":[],"pressure":[],"compatibility":[]}`},
		{"duplicate trigger id", `{"schema_version":1,"skill":"s","should_trigger":[{"id":"A","prompt":"p","expected_behavior":"e"}],"should_not_trigger":[{"id":"A","prompt":"p","expected_behavior":"e"}],"output_quality":[],"safety":[],"pressure":[],"compatibility":[]}`},
		{"id reused across model_free", `{"schema_version":1,"skill":"s","model_free":[{"id":"A","expected":"x","proof":"unwired"}],` + oneCase + triggerTail},
		{"no trigger coverage", `{"schema_version":1,"skill":"s","should_trigger":[],"should_not_trigger":[],"output_quality":[],"safety":[],"pressure":[],"compatibility":[]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeEval(t, root, "s", tc.body)
			if _, err := Inventory(root); err == nil {
				t.Fatalf("malformed fixture accepted: %s", tc.body)
			}
		})
	}
}

func findSummary(t *testing.T, summaries []Summary, skill string) Summary {
	t.Helper()
	for _, s := range summaries {
		if s.Skill == skill {
			return s
		}
	}
	t.Fatalf("skill %q not in summaries", skill)
	return Summary{}
}

func writeEval(t *testing.T, root, skill, body string) {
	t.Helper()
	dir := filepath.Join(root, "skills", skill, "evals")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "evals.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
