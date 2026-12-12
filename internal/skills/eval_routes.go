package skills

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// EvalCaseRouteProblems checks the routing fields of one raw eval case without
// consulting a registry. It reports wrong JSON types and contradictions between
// expected_skill, forbidden_skills and route assertions. A null or absent
// expected_skill is tolerated, and unknown skill names are never judged here.
// Messages carry no case location, so the caller prefixes its own.
func EvalCaseRouteProblems(raw json.RawMessage) []string {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return []string{"case must be an object"}
	}
	var problems []string
	expected, hasExpected := "", false
	if v, ok := obj["expected_skill"]; ok {
		switch jsonKind(v) {
		case 'n':
		case '"':
			_ = json.Unmarshal(v, &expected)
			hasExpected = true
		default:
			problems = append(problems, "expected_skill must be a string or null")
		}
	}
	forbidden := make(map[string]bool)
	if v, ok := obj["forbidden_skills"]; ok {
		names, ok := stringArray(v)
		if !ok {
			problems = append(problems, "forbidden_skills must be an array of strings")
		}
		for _, n := range names {
			forbidden[n] = true
		}
		if hasExpected && forbidden[expected] {
			problems = append(problems, fmt.Sprintf("expected_skill `%s` is also listed in forbidden_skills", expected))
		}
	}
	v, ok := obj["assertions"]
	if !ok || jsonKind(v) != '[' {
		return problems
	}
	var list []json.RawMessage
	if json.Unmarshal(v, &list) != nil {
		return problems
	}
	for i, a := range list {
		problems = append(problems, assertionRouteProblems(i, a, expected, hasExpected, forbidden)...)
	}
	return problems
}

func assertionRouteProblems(i int, raw json.RawMessage, expected string, hasExpected bool, forbidden map[string]bool) []string {
	var a map[string]json.RawMessage
	if jsonKind(raw) != '{' || json.Unmarshal(raw, &a) != nil {
		return nil
	}
	var kind string
	if json.Unmarshal(a["type"], &kind) != nil || (kind != "expected_skill" && kind != "forbidden_skill") {
		return nil
	}
	loc := fmt.Sprintf("assertions.%d", i)
	val, ok := a["value"]
	if !ok {
		return []string{loc + ": " + kind + " assertion needs a value"}
	}
	switch jsonKind(val) {
	case 'n':
		if kind == "expected_skill" {
			if hasExpected {
				return []string{loc + ": null assertion contradicts expected_skill"}
			}
			return nil
		}
	case '"':
		var name string
		_ = json.Unmarshal(val, &name)
		return assertionContradictions(loc, kind, name, expected, hasExpected, forbidden)
	}
	return []string{loc + ": " + kind + " value must be a string"}
}

func assertionContradictions(loc, kind, name, expected string, hasExpected bool, forbidden map[string]bool) []string {
	var out []string
	switch kind {
	case "expected_skill":
		if hasExpected && expected != name {
			out = append(out, fmt.Sprintf("%s: expected_skill assertion `%s` disagrees with case expected_skill `%s`", loc, name, expected))
		}
		if forbidden[name] {
			out = append(out, fmt.Sprintf("%s: expected_skill assertion `%s` is also listed in forbidden_skills", loc, name))
		}
	case "forbidden_skill":
		if hasExpected && expected == name {
			out = append(out, fmt.Sprintf("%s: forbidden_skill assertion `%s` is the case expected_skill", loc, name))
		}
	}
	return out
}

func stringArray(raw json.RawMessage) ([]string, bool) {
	if jsonKind(raw) != '[' {
		return nil, false
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil, false
	}
	names := make([]string, 0, len(items))
	ok := true
	for _, it := range items {
		var s string
		if jsonKind(it) != '"' || json.Unmarshal(it, &s) != nil {
			ok = false
			continue
		}
		names = append(names, s)
	}
	return names, ok
}

// jsonKind returns the first significant byte of a raw JSON value: n, ", [, {,
// t, f or a digit or minus sign for numbers. It returns 0 for empty input.
func jsonKind(raw json.RawMessage) byte {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		return 0
	}
	return t[0]
}
