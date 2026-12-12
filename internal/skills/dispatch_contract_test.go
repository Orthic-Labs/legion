package skills

import (
	"os"
	"strings"
	"testing"
)

const (
	dispatchStubPath = "../../skills/dispatch/SKILL.md"
	dispatchUserOnly = "disable-model-invocation: true"
)

func TestDispatchContractRealStub(t *testing.T) {
	data, err := os.ReadFile(dispatchStubPath)
	if err != nil {
		t.Fatal(err)
	}
	s := aliasParse(string(data))
	if !s.frontmatterOK || s.err != nil {
		t.Fatalf("frontmatterOK=%v err=%v", s.frontmatterOK, s.err)
	}
	if !s.dmi {
		t.Fatal("dispatch lacks top-level disable-model-invocation: true")
	}
	if s.target != "build" || aliasExpected["dispatch"] != "build" {
		t.Fatalf("alias_of = %q, aliasExpected = %q, want build", s.target, aliasExpected["dispatch"])
	}
	if issues := aliasCheckStub("dispatch", "skills/dispatch/SKILL.md", s); len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
}

func TestDispatchContractRealMapping(t *testing.T) {
	mappings, issues, err := ValidateAliases("../..")
	if err != nil {
		t.Fatalf("ValidateAliases: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
	var found []AliasMapping
	for _, m := range mappings {
		if m.Alias == "dispatch" {
			found = append(found, m)
		}
	}
	if len(found) != 1 || found[0].Target != "build" || found[0].Path != "skills/dispatch/SKILL.md" {
		t.Fatalf("dispatch mappings = %v, want one mapping to build", found)
	}
}

func TestDispatchContractUserOnlyMutations(t *testing.T) {
	raw, err := os.ReadFile(dispatchStubPath)
	if err != nil {
		t.Fatal(err)
	}
	stub := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if strings.Count(stub, dispatchUserOnly+"\n") != 1 || !strings.Contains(stub, "    tier: alias\n") {
		t.Fatalf("real stub lacks the anchors this test mutates")
	}
	cases := []struct {
		name   string
		text   string
		mapped bool
	}{
		{"control", stub, true},
		{"false", strings.Replace(stub, dispatchUserOnly, "disable-model-invocation: false", 1), false},
		{"absent", strings.Replace(stub, dispatchUserOnly+"\n", "", 1), false},
		{"quoted true", strings.Replace(stub, dispatchUserOnly, `disable-model-invocation: "true"`, 1), false},
		{"capitalised true", strings.Replace(stub, dispatchUserOnly, "disable-model-invocation: True", 1), false},
		{"nested under legion", strings.Replace(strings.Replace(stub, dispatchUserOnly+"\n", "", 1), "    tier: alias\n", "    tier: alias\n    "+dispatchUserOnly+"\n", 1), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := aliasFixture(t)
			aliasWrite(t, root, "skills/dispatch/SKILL.md", c.text)
			mappings, issues, err := ValidateAliases(root)
			if err != nil {
				t.Fatal(err)
			}
			mapped := false
			for _, m := range mappings {
				if m.Alias == "dispatch" {
					mapped = true
				}
			}
			if mapped != c.mapped {
				t.Fatalf("mapped = %v, want %v; issues = %v", mapped, c.mapped, issues)
			}
			if c.mapped && len(issues) != 0 {
				t.Fatalf("control issues: %v", issues)
			}
			if !c.mapped && !aliasHas(issues, "dispatch", AliasMalformed) {
				t.Fatalf("want dispatch/%s in %v", AliasMalformed, issues)
			}
		})
	}
}
