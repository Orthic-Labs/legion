package registry

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func realRegistry(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../../src/registry/providers.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mutate(t *testing.T, fn func(top map[string]any, providers []any) []any) []byte {
	t.Helper()
	var top map[string]any
	if err := json.Unmarshal(realRegistry(t), &top); err != nil {
		t.Fatal(err)
	}
	providers := top["providers"].([]any)
	top["providers"] = fn(top, providers)
	out, err := json.Marshal(top)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func provider(providers []any, index int) map[string]any {
	return providers[index].(map[string]any)
}

func TestRealRegistryAgainstItself(t *testing.T) {
	data := realRegistry(t)
	result, err := Compare(data, data)
	if err != nil {
		t.Fatal(err)
	}
	if result.Before == 0 || result.Before != result.After {
		t.Fatalf("counts %d %d", result.Before, result.After)
	}
	if len(result.Added)+len(result.Removed)+len(result.Changed) != 0 {
		t.Fatalf("unexpected diff %+v", result)
	}
}

func TestResultArraysAreNeverNull(t *testing.T) {
	data := realRegistry(t)
	result, err := Compare(data, data)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	for _, want := range []string{`"added":[]`, `"removed":[]`, `"changed":[]`} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %s in %s", want, text)
		}
	}
}

func TestRemovalsAndAdditionsAreSorted(t *testing.T) {
	data := realRegistry(t)
	var ids []string
	trimmed := mutate(t, func(top map[string]any, providers []any) []any {
		for _, p := range providers[:3] {
			ids = append(ids, p.(map[string]any)["id"].(string))
		}
		return providers[3:]
	})
	removed, err := Compare(data, trimmed)
	if err != nil {
		t.Fatal(err)
	}
	want := append([]string(nil), ids...)
	for i := range want {
		for j := i + 1; j < len(want); j++ {
			if want[j] < want[i] {
				want[i], want[j] = want[j], want[i]
			}
		}
	}
	if !reflect.DeepEqual(removed.Removed, want) || len(removed.Added) != 0 || removed.After != removed.Before-3 {
		t.Fatalf("removed %+v want %v", removed, want)
	}
	added, err := Compare(trimmed, data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(added.Added, want) || len(added.Removed) != 0 {
		t.Fatalf("added %+v", added)
	}
}

func TestEveryPreservedFieldAlterationIsDetected(t *testing.T) {
	data := realRegistry(t)
	fields := []string{"selector", "role", "lensIds", "dependsOn", "runner", "execution", "unknownFutureField"}
	for _, field := range fields {
		altered := mutate(t, func(top map[string]any, providers []any) []any {
			provider(providers, 0)[field] = map[string]any{"altered": field}
			return providers
		})
		result, err := Compare(data, altered)
		if field == "dependsOn" {
			if err == nil {
				t.Fatalf("%s: invalid dependency accepted", field)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", field, err)
		}
		if len(result.Changed) != 1 || len(result.Added) != 0 || len(result.Removed) != 0 {
			t.Fatalf("%s: %+v", field, result)
		}
	}
}

func TestDependencyChangeIsDetected(t *testing.T) {
	data := realRegistry(t)
	var target, dependency string
	altered := mutate(t, func(top map[string]any, providers []any) []any {
		target = provider(providers, 0)["id"].(string)
		dependency = provider(providers, 1)["id"].(string)
		provider(providers, 0)["dependsOn"] = []any{dependency}
		return providers
	})
	result, err := Compare(data, altered)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.Changed, []string{target}) {
		t.Fatalf("changed %v want %s", result.Changed, target)
	}
}

func TestRejectsInvalidInput(t *testing.T) {
	data := realRegistry(t)
	cases := map[string][]byte{
		"empty":            []byte(""),
		"malformed":        []byte(`{"schemaVersion":2,`),
		"not an object":    []byte(`[]`),
		"trailing data":    append(append([]byte(nil), data...), []byte(` {}`)...),
		"trailing garbage": append(append([]byte(nil), data...), []byte(`x`)...),
		"duplicate key": []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[` +
			`{"schemaVersion":2,"id":"a","id":"b"}]}`),
		"duplicate top key": []byte(`{"schemaVersion":2,"schemaVersion":2,"kind":"legion-provider-registry","providers":[]}`),
		"unknown schema":    []byte(`{"schemaVersion":3,"kind":"legion-provider-registry","providers":[]}`),
		"wrong kind":        []byte(`{"schemaVersion":2,"kind":"other","providers":[]}`),
		"provider schema": []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[` +
			`{"schemaVersion":1,"id":"a"}]}`),
		"missing id": []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[` +
			`{"schemaVersion":2}]}`),
		"empty id": []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[` +
			`{"schemaVersion":2,"id":""}]}`),
		"duplicate id": []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[` +
			`{"schemaVersion":2,"id":"a"},{"schemaVersion":2,"id":"a"}]}`),
		"unknown dependency": []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[` +
			`{"schemaVersion":2,"id":"a","dependsOn":["missing"]}]}`),
		"self dependency": []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[` +
			`{"schemaVersion":2,"id":"a","dependsOn":["a"]}]}`),
		"dependency cycle": []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[` +
			`{"schemaVersion":2,"id":"a","dependsOn":["b"]},{"schemaVersion":2,"id":"b","dependsOn":["a"]}]}`),
		"dependency type": []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[` +
			`{"schemaVersion":2,"id":"a","dependsOn":"b"}]}`),
		"provider not object": []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[1]}`),
		"null list":           []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":null}`),
		"empty list":          []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[]}`),
		"null dependencies":   []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[{"id":"a","schemaVersion":2,"dependsOn":null}]}`),
		"reserved id":         []byte(`{"schemaVersion":2,"kind":"legion-provider-registry","providers":[{"id":"@registry","schemaVersion":2}]}`),
		"providers missing":   []byte(`{"schemaVersion":2,"kind":"legion-provider-registry"}`),
	}
	for name, bad := range cases {
		if _, err := Compare(bad, data); err == nil {
			t.Errorf("%s: before accepted", name)
		}
		if _, err := Compare(data, bad); err == nil {
			t.Errorf("%s: after accepted", name)
		}
	}
}

func TestTopLevelUnknownFieldChangeIsReported(t *testing.T) {
	data := realRegistry(t)
	altered := mutate(t, func(top map[string]any, providers []any) []any {
		top["futureTopLevel"] = "x"
		return providers
	})
	result, err := Compare(data, altered)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.Changed, []string{TopLevelChange}) {
		t.Fatalf("changed %v", result.Changed)
	}
}

func TestProviderOrderDoesNotMatter(t *testing.T) {
	data := realRegistry(t)
	reversed := mutate(t, func(top map[string]any, providers []any) []any {
		out := make([]any, len(providers))
		for i, p := range providers {
			out[len(providers)-1-i] = p
		}
		return out
	})
	result, err := Compare(data, reversed)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Added)+len(result.Removed)+len(result.Changed) != 0 {
		t.Fatalf("order change reported %+v", result)
	}
}
