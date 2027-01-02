package skills

import (
	"os"
	"strings"
	"testing"
)

const (
	dispatchStubPath = "../../skills/debugger/SKILL.md"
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
		t.Fatal("debugger alias lacks top-level disable-model-invocation: true")
	}
	if s.target != "debug" || aliasExpected["debugger"] != "debug" {
		t.Fatalf("alias_of = %q, aliasExpected = %q, want debug", s.target, aliasExpected["debugger"])
	}
	if issues := aliasCheckStub("debugger", "skills/debugger/SKILL.md", s); len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
}

func TestRetiredDispatchRoutesThroughWorkorder(t *testing.T) {
	data, err := os.ReadFile("../../skill-library/library/engineering/workorder/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Join(strings.Fields(string(data)), " ")
	for _, phrase := range []string{
		"Plan, Build and Dispatch are retired public entries",
		"route their work through canonical Workorder",
	} {
		if !strings.Contains(s, phrase) {
			t.Fatalf("Workorder source missing retirement contract %q", phrase)
		}
	}
	if _, err := os.Stat("../../skills/dispatch/SKILL.md"); !os.IsNotExist(err) {
		t.Fatalf("retired dispatch entry still exists: %v", err)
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
		if m.Alias == "debugger" {
			found = append(found, m)
		}
	}
	if len(found) != 1 || found[0].Target != "debug" || found[0].Path != "skills/debugger/SKILL.md" {
		t.Fatalf("debugger mappings = %v, want one mapping to debug", found)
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
			aliasWrite(t, root, "skills/debugger/SKILL.md", c.text)
			mappings, issues, err := ValidateAliases(root)
			if err != nil {
				t.Fatal(err)
			}
			mapped := false
			for _, m := range mappings {
				if m.Alias == "debugger" {
					mapped = true
				}
			}
			if mapped != c.mapped {
				t.Fatalf("mapped = %v, want %v; issues = %v", mapped, c.mapped, issues)
			}
			if c.mapped && len(issues) != 0 {
				t.Fatalf("control issues: %v", issues)
			}
			if !c.mapped && !aliasHas(issues, "debugger", AliasMalformed) {
				t.Fatalf("want debugger/%s in %v", AliasMalformed, issues)
			}
		})
	}
}
