package devcli

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestExpectedDimensionsUsesNestedRoutingAndCategoryDefaults(t *testing.T) {
	c := map[string]json.RawMessage{
		"routing": json.RawMessage(`{"should_route":true,"first_ranked_capability":"docs","context_selection":{"required":["AGENTS.md"]}}`),
	}
	got := expectedDimensions(c, "should_trigger")
	if got["shouldRoute"] != true || got["firstRankedCapability"] != "docs" {
		t.Fatalf("routing dimensions lost: %#v", got)
	}
	if !reflect.DeepEqual(got["contextSelection"], map[string]any{"required": []any{"AGENTS.md"}}) {
		t.Fatalf("context dimensions lost: %#v", got["contextSelection"])
	}
	if got := expectedDimensions(nil, "should_not_trigger")["shouldRoute"]; got != false {
		t.Fatalf("category default=%v", got)
	}
}

func TestExpectedDimensionsUsesRoutingAssertions(t *testing.T) {
	got := expectedDimensions(map[string]json.RawMessage{
		"assertions": json.RawMessage(`[{"type":"should_route","value":false},{"type":"attached_authorities","value":["oracle"]},{"type":"route_mode","value":"prepare"},{"type":"semantic_requirement","value":"typed"},{"type":"context_selection","value":["AGENTS.md"]}]`),
	}, "should_trigger")
	if got["shouldRoute"] != false || !reflect.DeepEqual(got["authority"], []any{"oracle"}) {
		t.Fatalf("routing assertions lost: %#v", got)
	}
	for _, key := range []string{"contextSelection", "routeMode", "semanticRequirement"} {
		if _, found := got[key]; found {
			t.Fatalf("unexpected dimension from assertions: %s", key)
		}
	}
}

func TestContextMatchesRequiredForbiddenAndSelected(t *testing.T) {
	actual := []any{"AGENTS.md", "prompt"}
	if !contextMatches(map[string]any{"required": []any{"AGENTS.md"}, "forbidden": []any{"secrets"}}, actual) {
		t.Fatal("required context should match")
	}
	if contextMatches(map[string]any{"forbidden": []any{"prompt"}}, actual) {
		t.Fatal("forbidden context should fail")
	}
}

func TestEvalCaseRoutingRejectsMalformedRoutingFields(t *testing.T) {
	for name, c := range map[string]map[string]json.RawMessage{
		"missing prompt":   {"expected_skill": json.RawMessage(`"wake"`)},
		"empty prompt":     {"prompt": json.RawMessage(`"  "`)},
		"numeric expected": {"prompt": json.RawMessage(`"/wake now"`), "expected_skill": json.RawMessage(`7`)},
		"null forbidden":   {"prompt": json.RawMessage(`"/wake now"`), "forbidden_skills": json.RawMessage(`null`)},
		"mixed forbidden":  {"prompt": json.RawMessage(`"/wake now"`), "forbidden_skills": json.RawMessage(`[` + `"wake", 7]`)},
	} {
		if _, _, _, _, err := evalCaseRouting(c); err == nil {
			t.Fatalf("%s: malformed case accepted", name)
		}
	}
}

func TestEvalCaseRoutingUsesAssertionWhenCaseOmitsExpected(t *testing.T) {
	prompt, expected, present, forbidden, err := evalCaseRouting(map[string]json.RawMessage{
		"prompt":     json.RawMessage(`"/wake now"`),
		"assertions": json.RawMessage(`[{"type":"expected_skill","value":"wake"},{"type":"forbidden_skill","value":"oracle"}]`),
	})
	if err != nil || prompt != "/wake now" || !present || expected == nil || *expected != "wake" || len(forbidden) != 1 || forbidden[0] != "oracle" {
		t.Fatalf("routing assertion not applied: prompt=%q expected=%v present=%v forbidden=%v err=%v", prompt, expected, present, forbidden, err)
	}
}

func TestCorpusResolvesCanonicalSkillAndSpecialist(t *testing.T) {
	path := "skill-library/library/marketing/marketing/specialists/cro/evals/evals.json"
	names := knownNames([]string{path, "skill-library/library/marketing/marketing/SKILL.md"})
	if !isEvalPath(path) || !names["marketing"] || !names["cro"] || !specialistMatch(path, "cro", "marketing") {
		t.Fatal(names)
	}
}
