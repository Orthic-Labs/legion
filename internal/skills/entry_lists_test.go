package skills

import (
	"encoding/json"
	"strings"
	"testing"
)

const entryListsSource = `---
name: sample
description: "Sample skill."
disable-model-invocation: true
paths: ["src/**", "docs/**"]
metadata:
  legion:
    domain: build
    tier: paths
    version: 1.2.3
    triggers: ["one", "two"]
    roles: [alchemist]
    effects: [file-write, process-exec]
    host_requirements: [git]
    phone_capable: false
---
body
`

const entryListsGood = `{"id":"sample","version":"1.2.3","domain":"build","paths":["src/**","docs/**"],` +
	`"triggers":["one","two"],"roles":["alchemist"],"disable_model_invocation":true,` +
	`"effects":["file-write","process-exec"],"host_requirements":["git"]}`

func TestCompareEntryListsMatches(t *testing.T) {
	if err := compareEntryLists(json.RawMessage(entryListsGood), []byte(entryListsSource)); err != nil {
		t.Fatal(err)
	}
	crlf := strings.ReplaceAll(entryListsSource, "\n", "\r\n")
	if err := compareEntryLists(json.RawMessage(entryListsGood), []byte(crlf)); err != nil {
		t.Fatal(err)
	}
}

func TestCompareEntryListsDefaults(t *testing.T) {
	source := "---\nname: bare\ndescription: d\nmetadata:\n  legion:\n    domain: build\n    tier: always\n" +
		"    version: 0.1.0\n    effects: []\n    host_requirements: []\n    phone_capable: true\n---\n"
	entry := `{"id":"bare","version":"0.1.0","domain":"build","paths":[],"triggers":[],"roles":[],` +
		`"disable_model_invocation":false,"effects":[],"host_requirements":[]}`
	if err := compareEntryLists(json.RawMessage(entry), []byte(source)); err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(entry, `"roles":[]`, `"roles":["oracle"]`, 1)
	if err := compareEntryLists(json.RawMessage(bad), []byte(source)); err == nil {
		t.Fatal("roles drift against the default was accepted")
	}
}

func TestCompareEntryListsNegativeControls(t *testing.T) {
	cases := []struct{ name, old, new, want string }{
		{"id", `"id":"sample"`, `"id":"other"`, "id"},
		{"version", `"version":"1.2.3"`, `"version":"1.2.4"`, "version"},
		{"domain", `"domain":"build"`, `"domain":"audit"`, "domain"},
		{"paths order", `["src/**","docs/**"]`, `["docs/**","src/**"]`, "paths"},
		{"paths short", `["src/**","docs/**"]`, `["src/**"]`, "paths"},
		{"paths null", `"paths":["src/**","docs/**"]`, `"paths":null`, "paths"},
		{"triggers extra", `["one","two"]`, `["one","two","three"]`, "triggers"},
		{"roles empty", `"roles":["alchemist"]`, `"roles":[]`, "roles"},
		{"roles wrong type", `"roles":["alchemist"]`, `"roles":[1]`, "roles"},
		{"dmi flipped", `"disable_model_invocation":true`, `"disable_model_invocation":false`, "disable_model_invocation"},
		{"dmi string", `"disable_model_invocation":true`, `"disable_model_invocation":"true"`, "disable_model_invocation"},
		{"effects reordered", `["file-write","process-exec"]`, `["process-exec","file-write"]`, "effects"},
		{"effects scalar", `"effects":["file-write","process-exec"]`, `"effects":"file-write"`, "effects"},
		{"host_requirements dropped", `"host_requirements":["git"]`, `"host_requirements":[]`, "host_requirements"},
		{"id missing", `"id":"sample",`, ``, "id is missing"},
		{"host_requirements missing", `,"host_requirements":["git"]`, ``, "host_requirements is missing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !strings.Contains(entryListsGood, c.old) {
				t.Fatalf("fixture lacks %q", c.old)
			}
			entry := strings.Replace(entryListsGood, c.old, c.new, 1)
			err := compareEntryLists(json.RawMessage(entry), []byte(entryListsSource))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %v does not name %q", err, c.want)
			}
		})
	}
}

func TestCompareEntryListsSourceErrors(t *testing.T) {
	cases := []struct{ name, old, new, want string }{
		{"no effects", "    effects: [file-write, process-exec]\n", "", "metadata.legion.effects is missing"},
		{"no host_requirements", "    host_requirements: [git]\n", "", "metadata.legion.host_requirements is missing"},
		{"no version", "    version: 1.2.3\n", "", "metadata.legion.version is not a string"},
		{"no domain", "    domain: build\n", "", "metadata.legion.domain is not a string"},
		{"numeric name", "name: sample", "name: 7", "name is not a string"},
		{"dmi string", "disable-model-invocation: true", `disable-model-invocation: "yes"`, "disable-model-invocation is not a boolean"},
		{"paths scalar", `paths: ["src/**", "docs/**"]`, "paths: src", "paths is not a list of strings"},
		{"triggers mixed", `triggers: ["one", "two"]`, `triggers: ["one", 2]`, "triggers is not a list of strings"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !strings.Contains(entryListsSource, c.old) {
				t.Fatalf("fixture lacks %q", c.old)
			}
			source := strings.Replace(entryListsSource, c.old, c.new, 1)
			err := compareEntryLists(json.RawMessage(entryListsGood), []byte(source))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %v does not name %q", err, c.want)
			}
		})
	}
}

func TestCompareEntryListsMalformed(t *testing.T) {
	good := json.RawMessage(entryListsGood)
	for name, source := range map[string]string{
		"no frontmatter": "body",
		"unterminated":   "---\nname: x\n",
		"no legion":      "---\nname: x\n---\n",
		"bad yaml":       "---\nname: x: y\n---\n",
	} {
		if err := compareEntryLists(good, []byte(source)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for _, entry := range []string{`[]`, `null`, `"x"`, `{`} {
		if err := compareEntryLists(json.RawMessage(entry), []byte(entryListsSource)); err == nil {
			t.Errorf("entry %s was accepted", entry)
		}
	}
}
