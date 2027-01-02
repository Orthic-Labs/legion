package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func entrySource(t *testing.T, domain, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "skill-library", "library", domain, name, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCompareEntryMetadataRealSources(t *testing.T) {
	cases := []struct {
		domain, name, tier, desc string
		phone                    bool
	}{
		{"engineering", "audit", "always", "Diagnose a whole repository or subsystem read-only through Legion's frozen Audit plan. Use for /audit or repo-wide health and security; never for diffs, PRs, or commits.", false},
		{"engineering", "workorder", "always", "Prepare source-backed, small independently verifiable work orders; review an approved execution graph or its settled implementation method.", false},
	}
	for _, c := range cases {
		src := entrySource(t, c.domain, c.name)
		entry, _ := json.Marshal(map[string]any{
			"id": c.name, "tier": c.tier, "description": c.desc, "phone_capable": c.phone,
			"effects": []string{"source-read"}, "files": []any{},
		})
		if err := compareEntryMetadata(entry, src); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestCompareEntryMetadataMismatchAndTypes(t *testing.T) {
	src := entrySource(t, "engineering", "workorder")
	cases := map[string]struct {
		entry string
		want  string
	}{
		"tier":         {`{"description":"x","tier":"paths","phone_capable":false}`, "tier"},
		"phone":        {`{"tier":"always","phone_capable":true,"description":"Prepare source-backed, small independently verifiable work orders; review an approved execution graph or its settled implementation method."}`, "phone_capable true differs"},
		"phone string": {`{"description":"x","tier":"always","phone_capable":"false"}`, "phone_capable is not a boolean"},
		"tier number":  {`{"description":"x","tier":1,"phone_capable":false}`, "tier is not a string"},
		"desc null":    {`{"description":null,"tier":"always","phone_capable":false}`, "description is not a string"},
		"missing":      {`{"description":"x","tier":"always"}`, "phone_capable is missing"},
		"not object":   {`[]`, "not a JSON object"},
	}
	for name, c := range cases {
		err := compareEntryMetadata(json.RawMessage(c.entry), src)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}

func TestCompareEntryMetadataSourceErrors(t *testing.T) {
	entry := json.RawMessage(`{"description":"d","tier":"always","phone_capable":false}`)
	cases := map[string]string{
		"no frontmatter":  "# x\n",
		"unterminated":    "---\nname: x\n",
		"bad yaml":        "---\nname: x\ndescription: a: b\n---\n",
		"no legion":       "---\nname: x\ndescription: d\n---\n",
		"phone not bool":  "---\nname: x\ndescription: d\nmetadata:\n  legion:\n    tier: always\n    phone_capable: yes\n---\n",
		"desc not string": "---\nname: x\ndescription: 5\nmetadata:\n  legion:\n    tier: always\n    phone_capable: false\n---\n",
	}
	for name, src := range cases {
		if err := compareEntryMetadata(entry, []byte(src)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	ok := "---\r\nname: x\r\ndescription: d\r\nmetadata:\r\n  legion:\r\n    tier: always\r\n    phone_capable: false\r\n    extra: [a, b]\r\n---\r\nbody\r\n"
	if err := compareEntryMetadata(entry, []byte(ok)); err != nil {
		t.Errorf("crlf source: %v", err)
	}
}

func TestRejectMalformedSkillSource(t *testing.T) {
	valid := string(fixtureSkill("alpha", "core"))
	for _, src := range []string{
		strings.Replace(valid, "Demo skill.", `""`, 1),
		strings.Replace(valid, "always", "unknown", 1),
		strings.Replace(valid, "Demo skill.", strings.Repeat("x", 201), 1),
		valid + "\xff",
	} {
		if _, err := entrySourceMetadata([]byte(src)); err == nil {
			t.Fatal("accepted malformed source")
		}
	}
}
