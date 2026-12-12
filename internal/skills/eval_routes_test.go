package skills

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestEvalCaseRouteProblems(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{"real shared negative case", `{"id":"decide-not-single-root-cause","prompt":"Why is this one test failing?","expected_skill":"debug","forbidden_skills":["decide"],"severity":"error","mode":"discovery","expected_behavior":"x","assertions":[{"type":"forbidden_skill","value":"decide"}]}`, nil},
		{"real shared positive case with empty forbidden", `{"id":"decide-label-many-failures","expected_skill":"decide","forbidden_skills":[],"mode":"discovery"}`, nil},
		{"absent routing fields", `{"id":"a"}`, nil},
		{"null expected tolerated", `{"id":"a","expected_skill":null,"forbidden_skills":["x"]}`, nil},
		{"null expected assertion tolerated", `{"expected_skill":null,"assertions":[{"type":"expected_skill","value":null}]}`, nil},
		{"unknown names are not judged", `{"expected_skill":"nonexistent","forbidden_skills":["also-nonexistent"]}`, nil},
		{"string and object assertions ignored when unrelated", `{"assertions":["plain text",{"type":"contains","value":7},{"type":7}]}`, nil},
		{"expected in forbidden", `{"expected_skill":"debug","forbidden_skills":["x","debug"]}`, []string{"expected_skill `debug` is also listed in forbidden_skills"}},
		{"null contradicts explicit route", `{"expected_skill":"a","assertions":[{"type":"expected_skill","value":null}]}`, []string{"assertions.0: null assertion contradicts expected_skill"}},
		{"expected number", `{"expected_skill":3}`, []string{"expected_skill must be a string or null"}},
		{"expected array", `{"expected_skill":["debug"]}`, []string{"expected_skill must be a string or null"}},
		{"expected bool", `{"expected_skill":false}`, []string{"expected_skill must be a string or null"}},
		{"forbidden string", `{"forbidden_skills":"debug"}`, []string{"forbidden_skills must be an array of strings"}},
		{"forbidden null", `{"forbidden_skills":null}`, []string{"forbidden_skills must be an array of strings"}},
		{"forbidden mixed", `{"expected_skill":"a","forbidden_skills":["a",1]}`, []string{
			"forbidden_skills must be an array of strings",
			"expected_skill `a` is also listed in forbidden_skills",
		}},
		{"assertion disagrees", `{"expected_skill":"a","assertions":[{"type":"expected_skill","value":"b"}]}`, []string{"assertions.0: expected_skill assertion `b` disagrees with case expected_skill `a`"}},
		{"assertion expects forbidden", `{"forbidden_skills":["b"],"assertions":[{"type":"expected_skill","value":"b"}]}`, []string{"assertions.0: expected_skill assertion `b` is also listed in forbidden_skills"}},
		{"forbidden assertion names expected", `{"expected_skill":"a","assertions":["x",{"type":"forbidden_skill","value":"a"}]}`, []string{"assertions.1: forbidden_skill assertion `a` is the case expected_skill"}},
		{"forbidden assertion null", `{"assertions":[{"type":"forbidden_skill","value":null}]}`, []string{"assertions.0: forbidden_skill value must be a string"}},
		{"expected assertion number", `{"assertions":[{"type":"expected_skill","value":1}]}`, []string{"assertions.0: expected_skill value must be a string"}},
		{"assertion missing value", `{"assertions":[{"type":"expected_skill"}]}`, []string{"assertions.0: expected_skill assertion needs a value"}},
		{"assertions not an array", `{"assertions":{"type":"expected_skill","value":"a"}}`, nil},
		{"case is array", `[]`, []string{"case must be an object"}},
		{"case is null", `null`, []string{"case must be an object"}},
		{"case is garbage", `{`, []string{"case must be an object"}},
		{"case is empty input", ``, []string{"case must be an object"}},
		{"padded whitespace values", "{\"expected_skill\": \n null ,\"forbidden_skills\" :\t [ \"a\" ]}", nil},
		{"case sensitive", `{"expected_skill":"Debug","forbidden_skills":["debug"]}`, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := EvalCaseRouteProblems(json.RawMessage(c.raw))
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestEvalCaseRouteProblemsDoesNotMutateInput(t *testing.T) {
	raw := json.RawMessage(`{"expected_skill":"a","forbidden_skills":["a"]}`)
	before := string(raw)
	if got := EvalCaseRouteProblems(raw); len(got) != 1 {
		t.Fatalf("got %q", got)
	}
	if string(raw) != before {
		t.Fatalf("input changed to %s", raw)
	}
}
