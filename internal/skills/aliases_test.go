package skills

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestAliasesRealCheckout(t *testing.T) {
	mappings, issues, err := ValidateAliases("../..")
	if err != nil {
		t.Fatalf("ValidateAliases: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("issues: %v", issues)
	}
	got := map[string]string{}
	for _, m := range mappings {
		got[m.Alias] = m.Target
		if m.Path != "skills/"+m.Alias+"/SKILL.md" {
			t.Fatalf("path = %q", m.Path)
		}
	}
	if !reflect.DeepEqual(got, aliasExpected) {
		t.Fatalf("mapping = %v, want %v", got, aliasExpected)
	}
}

func aliasFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	var ids []string
	for _, target := range aliasExpected {
		ids = append(ids, target)
	}
	aliasWrite(t, root, aliasLockPath, aliasLockText(ids...))
	for name, target := range aliasExpected {
		aliasWrite(t, root, "skills/"+name+"/SKILL.md", aliasStubText(name, target))
	}
	return root
}

func aliasLockEntry(id string) string {
	return `{"id":"` + id + `","version":"1.0.1","digest":"` + strings.Repeat("0", 64) + `","domain":"engineering","path":"library/engineering/` + id + `"}`
}

func aliasLockText(ids ...string) string {
	var e []string
	for _, id := range ids {
		e = append(e, aliasLockEntry(id))
	}
	return aliasLockWith(`"schema":2,"skills":`+strconv.Itoa(len(ids)), `"entries":[`+strings.Join(e, ",")+`]`)
}

func aliasLockWith(parts ...string) string {
	return `{"kind":"skill-library",` + strings.Join(parts, ",") + `}`
}

func aliasStubText(name, target string) string {
	return "---\nname: " + name + "\ndescription: Alias of legion:" + target + ".\ndisable-model-invocation: true\nmetadata:\n  legion:\n    domain: core\n    tier: alias\n    alias_of: " + target + "\n---\nAlias of `legion:" + target + "`. Load that skill.\n"
}

func aliasWrite(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func aliasHas(issues []AliasIssue, alias, code string) bool {
	for _, i := range issues {
		if i.Alias == alias && i.Code == code {
			return true
		}
	}
	return false
}

func TestAliasesFixtureClean(t *testing.T) {
	m, issues, err := ValidateAliases(aliasFixture(t))
	if err != nil || len(issues) != 0 || len(m) != len(aliasExpected) {
		t.Fatalf("m=%v issues=%v err=%v", m, issues, err)
	}
}

func TestAliasesFailures(t *testing.T) {
	lockWith := aliasLockText
	cases := []struct {
		name, alias, code string
		mutate            func(t *testing.T, root string)
	}{
		{"missing stub", "debugger", AliasMissing, func(t *testing.T, r string) {
			os.Remove(filepath.Join(r, "skills", "debugger", "SKILL.md"))
		}},
		{"missing lock target", "debugger", AliasMissing, func(t *testing.T, r string) {
			aliasWrite(t, r, aliasLockPath, lockWith("plan", "commit", "learn"))
		}},
		{"duplicate lock id", "debug", AliasDuplicate, func(t *testing.T, r string) {
			aliasWrite(t, r, aliasLockPath, lockWith("debug", "debug", "build", "plan", "commit", "learn"))
		}},
		{"self loop", "gotchas", AliasSelfLoop, func(t *testing.T, r string) {
			aliasWrite(t, r, "skills/gotchas/SKILL.md", aliasStubText("gotchas", "gotchas"))
		}},
		{"target is alias", "gotchas", AliasAmbiguous, func(t *testing.T, r string) {
			aliasWrite(t, r, "skills/gotchas/SKILL.md", aliasStubText("gotchas", "debugger"))
		}},
		{"wrong target", "debugger", AliasAmbiguous, func(t *testing.T, r string) {
			aliasWrite(t, r, "skills/debugger/SKILL.md", aliasStubText("debugger", "build"))
		}},
		{"malformed target", "debugger", AliasMalformed, func(t *testing.T, r string) {
			aliasWrite(t, r, "skills/debugger/SKILL.md", aliasStubText("debugger", "Debug/../x"))
		}},
		{"empty target", "debugger", AliasMissing, func(t *testing.T, r string) {
			aliasWrite(t, r, "skills/debugger/SKILL.md", aliasStubText("debugger", ""))
		}},
		{"duplicate key", "debugger", AliasDuplicate, func(t *testing.T, r string) {
			s := aliasStubText("debugger", "debug")
			aliasWrite(t, r, "skills/debugger/SKILL.md", strings.Replace(s, "    alias_of: debug\n", "    alias_of: debug\n    alias_of: plan\n", 1))
		}},
		{"no frontmatter", "debugger", AliasMalformed, func(t *testing.T, r string) {
			aliasWrite(t, r, "skills/debugger/SKILL.md", "Alias of `legion:debug`. Load that skill.\n")
		}},
		{"extra body", "debugger", AliasMalformed, func(t *testing.T, r string) {
			aliasWrite(t, r, "skills/debugger/SKILL.md", aliasStubText("debugger", "debug")+"More.\n")
		}},
		{"unexpected alias", "extra", AliasAmbiguous, func(t *testing.T, r string) {
			aliasWrite(t, r, "skills/extra/SKILL.md", aliasStubText("extra", "debug"))
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := aliasFixture(t)
			c.mutate(t, root)
			_, issues, err := ValidateAliases(root)
			if err != nil {
				t.Fatal(err)
			}
			if !aliasHas(issues, c.alias, c.code) {
				t.Fatalf("want %s/%s in %v", c.alias, c.code, issues)
			}
		})
	}
}

func TestAliasesNestedBlocksCannotImpersonate(t *testing.T) {
	const other = "  other:\n    tier: skill\n    alias_of: plan\n"
	const legionKeys = "    tier: alias\n    alias_of: debug\n"
	clean := map[string]string{
		"sibling before": "metadata:\n" + other,
		"sibling after":  "    alias_of: debug\n" + other,
	}
	for name, ins := range clean {
		t.Run("clean "+name, func(t *testing.T) {
			root := aliasFixture(t)
			s := aliasStubText("debugger", "debug")
			if strings.HasPrefix(ins, "metadata:") {
				s = strings.Replace(s, "metadata:\n", ins, 1)
			} else {
				s = strings.Replace(s, "    alias_of: debug\n", ins, 1)
			}
			aliasWrite(t, root, "skills/debugger/SKILL.md", s)
			m, issues, err := ValidateAliases(root)
			if err != nil || len(issues) != 0 || len(m) != len(aliasExpected) {
				t.Fatalf("m=%v issues=%v err=%v", m, issues, err)
			}
		})
	}
	t.Run("tier only in sibling block", func(t *testing.T) {
		root := aliasFixture(t)
		s := strings.Replace(aliasStubText("debugger", "debug"), "    tier: alias\n", "", 1)
		aliasWrite(t, root, "skills/debugger/SKILL.md", strings.Replace(s, "    alias_of: debug\n", "    alias_of: debug\n  other:\n    tier: alias\n", 1))
		_, issues, _ := ValidateAliases(root)
		if !aliasHas(issues, "debugger", AliasMalformed) {
			t.Fatalf("issues = %v", issues)
		}
	})
	t.Run("alias_of only in sibling block", func(t *testing.T) {
		root := aliasFixture(t)
		s := "---\nname: debugger\ndescription: Alias of legion:debug.\ndisable-model-invocation: true\nmetadata:\n  legion:\n    tier: alias\n  other:\n    alias_of: debug\n---\nAlias of `legion:debug`. Load that skill.\n"
		aliasWrite(t, root, "skills/debugger/SKILL.md", s)
		m, issues, _ := ValidateAliases(root)
		if !aliasHas(issues, "debugger", AliasMissing) {
			t.Fatalf("issues = %v", issues)
		}
		for _, x := range m {
			if x.Alias == "debugger" {
				t.Fatalf("mapped %v", x)
			}
		}
	})
	t.Run("top level and non-metadata blocks", func(t *testing.T) {
		root := aliasFixture(t)
		s := "---\nname: debugger\ndescription: Alias of legion:debug.\ndisable-model-invocation: true\ntier: alias\nalias_of: debug\nother:\n  legion:\n    tier: alias\n    alias_of: debug\n---\nAlias of `legion:debug`. Load that skill.\n"
		aliasWrite(t, root, "skills/debugger/SKILL.md", s)
		_, issues, _ := ValidateAliases(root)
		if !aliasHas(issues, "debugger", AliasMalformed) || !aliasHas(issues, "debugger", AliasMissing) {
			t.Fatalf("issues = %v", issues)
		}
	})
	t.Run("second legion block", func(t *testing.T) {
		root := aliasFixture(t)
		s := strings.Replace(aliasStubText("debugger", "debug"), legionKeys, legionKeys+"  legion:\n    tier: skill\n", 1)
		aliasWrite(t, root, "skills/debugger/SKILL.md", s)
		_, issues, _ := ValidateAliases(root)
		if !aliasHas(issues, "debugger", AliasDuplicate) {
			t.Fatalf("issues = %v", issues)
		}
	})
	t.Run("unrelated skill with nested tier alias", func(t *testing.T) {
		root := aliasFixture(t)
		aliasWrite(t, root, "skills/extra/SKILL.md", "---\nname: extra\nmetadata:\n  legion:\n    tier: skill\n  other:\n    tier: alias\n---\nBody\n")
		_, issues, _ := ValidateAliases(root)
		if len(issues) != 0 {
			t.Fatalf("issues = %v", issues)
		}
	})
}

func aliasDebuggerWith(t *testing.T, old, new string) string {
	t.Helper()
	s := aliasStubText("debugger", "debug")
	if !strings.Contains(s, old) {
		t.Fatalf("stub lacks %q", old)
	}
	return strings.Replace(s, old, new, 1)
}

func TestAliasesQuotedScalarsAccepted(t *testing.T) {
	cases := map[string][2]string{
		"double tier":       {"tier: alias", `tier: "alias"`},
		"single tier":       {"tier: alias", `tier: 'alias'`},
		"double alias_of":   {"alias_of: debug", `alias_of: "debug"`},
		"single alias_of":   {"alias_of: debug", `alias_of: 'debug'`},
		"quoted name":       {"name: debugger", `name: "debugger"`},
		"quoted colon desc": {"description: Alias of legion:debug.", `description: "Alias of legion:debug."`},
		"escaped desc":      {"description: Alias of legion:debug.", `description: "Alias of legion:debug."`},
		"trailing blank":    {"alias_of: debug", "alias_of: debug\n\n"},
		"list sibling":      {"domain: core", "domain: core\n    triggers: [\"a, b\", 'c']"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root := aliasFixture(t)
			aliasWrite(t, root, "skills/debugger/SKILL.md", aliasDebuggerWith(t, c[0], c[1]))
			m, issues, err := ValidateAliases(root)
			if err != nil || len(issues) != 0 || len(m) != len(aliasExpected) {
				t.Fatalf("m=%v issues=%v err=%v", m, issues, err)
			}
		})
	}
}

func TestAliasesSupportedMetadataKeysAccepted(t *testing.T) {
	root := aliasFixture(t)
	s := aliasStubText("debugger", "debug")
	s = strings.Replace(s, "    alias_of: debug\n", "    alias_of: debug\n    triggers: [\"a\"]\n    roles: [legion]\n", 1)
	aliasWrite(t, root, "skills/debugger/SKILL.md", s)
	m, issues, err := ValidateAliases(root)
	if err != nil || len(issues) != 0 || len(m) != len(aliasExpected) {
		t.Fatalf("m=%v issues=%v err=%v", m, issues, err)
	}
}

func TestAliasesRejectUnknownAndLibraryKeys(t *testing.T) {
	cases := []struct {
		name, insert string
	}{
		{"unknown top-level", "kind: x\n"},
		{"unknown metadata", "    mystery: x\n"},
		{"library version", "    version: 1.0.1\n"},
		{"numeric library version", "    version: 3\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := aliasFixture(t)
			s := aliasStubText("debugger", "debug")
			if strings.HasPrefix(c.insert, "    ") {
				s = strings.Replace(s, "    alias_of: debug\n", "    alias_of: debug\n"+c.insert, 1)
			} else {
				s = strings.Replace(s, "name: debugger\n", "name: debugger\n"+c.insert, 1)
			}
			aliasWrite(t, root, "skills/debugger/SKILL.md", s)
			_, issues, err := ValidateAliases(root)
			if err != nil || !aliasHas(issues, "debugger", AliasMalformed) {
				t.Fatalf("issues=%v err=%v", issues, err)
			}
		})
	}
}

func TestAliasesParserRejections(t *testing.T) {
	cases := []struct {
		name, old, new, code string
	}{
		{"duplicate description", "description: Alias of legion:debug.\n", "description: Alias of legion:debug.\ndescription: Alias of legion:debug.\n", AliasDuplicate},
		{"duplicate dmi", "disable-model-invocation: true\n", "disable-model-invocation: true\ndisable-model-invocation: true\n", AliasDuplicate},
		{"duplicate name", "name: debugger\n", "name: debugger\nname: debugger\n", AliasDuplicate},
		{"duplicate tier", "    tier: alias\n", "    tier: alias\n    tier: alias\n", AliasDuplicate},
		{"duplicate metadata", "metadata:\n", "metadata:\n  legion:\n    tier: alias\nmetadata:\n", AliasDuplicate},
		{"quoted dmi is a string", "disable-model-invocation: true", `disable-model-invocation: "true"`, AliasMalformed},
		{"dmi false", "disable-model-invocation: true", "disable-model-invocation: false", AliasMalformed},
		{"quoted wrong tier", "tier: alias", `tier: "skill"`, AliasMalformed},
		{"unquoted colon space", "description: Alias of legion:debug.", "description: Alias: legion:debug.", AliasMalformed},
		{"unquoted trailing colon", "description: Alias of legion:debug.", "description: Alias of build:", AliasMalformed},
		{"unquoted comment", "alias_of: debug", "alias_of: debug # note", AliasMalformed},
		{"unterminated single", "alias_of: debug", "alias_of: 'build", AliasMalformed},
		{"unterminated double", "alias_of: debug", `alias_of: "build`, AliasMalformed},
		{"trailing after double", "alias_of: debug", `alias_of: "build" x`, AliasMalformed},
		{"missing domain", "    domain: core\n", "", AliasMalformed},
		{"wrong domain", "domain: core", "domain: engineering", AliasMalformed},
		{"typed domain", "domain: core", "domain: true", AliasMalformed},
		{"unterminated list", "domain: core", "domain: [core", AliasMalformed},
		{"tab indent", "    domain: core", "\tdomain: core", AliasMalformed},
		{"bad line", "domain: core", "domain core", AliasMalformed},
		{"no space after colon", "domain: core", "domain:core", AliasMalformed},
		{"alias_of integer", "alias_of: debug", "alias_of: 7", AliasMalformed},
		{"alias_of list", "alias_of: debug", "alias_of: [build]", AliasMalformed},
		{"alias_of boolean", "alias_of: debug", "alias_of: true", AliasMalformed},
		{"alias_of null", "alias_of: debug", "alias_of: null", AliasMissing},
		{"alias_of empty quoted", "alias_of: debug", `alias_of: ""`, AliasMissing},
		{"legion not a block", "  legion:\n    domain: core\n    tier: alias\n    alias_of: debug\n", "  legion: x\n", AliasMalformed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := aliasFixture(t)
			aliasWrite(t, root, "skills/debugger/SKILL.md", aliasDebuggerWith(t, c.old, c.new))
			m, issues, err := ValidateAliases(root)
			if err != nil {
				t.Fatal(err)
			}
			if !aliasHas(issues, "debugger", c.code) {
				t.Fatalf("want debugger/%s in %v", c.code, issues)
			}
			for _, x := range m {
				if x.Alias == "debugger" {
					t.Fatalf("mapped %v", x)
				}
			}
		})
	}
}

func TestAliasesScalarParity(t *testing.T) {
	good := map[string]any{
		"":            nil,
		"null":        nil,
		"~":           nil,
		"true":        true,
		"false":       false,
		"-12":         aliasInt("-12"),
		"3":           aliasInt("3"),
		`"a: b"`:      "a: b",
		`'it''s'`:     "it's",
		"plain text":  "plain text",
		"a:b":         "a:b",
		"[]":          []any{},
		`[a, "b, c"]`: []any{"a", "b, c"},
		"[[1], 2]":    []any{[]any{aliasInt("1")}, aliasInt("2")},
	}
	for in, want := range good {
		got, err := aliasScalar(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("aliasScalar(%q) = %#v, %v want %#v", in, got, err, want)
		}
	}
	for _, in := range []string{"a: b", "a #b", "a:", `"x`, `"x" y`, "'", "'x", "[x", `"\q"`} {
		if got, err := aliasScalar(in); err == nil {
			t.Fatalf("aliasScalar(%q) = %#v, want error", in, got)
		}
	}
}

func TestAliasesDuplicateLockIDWithholdsMappings(t *testing.T) {
	root := aliasFixture(t)
	aliasWrite(t, root, aliasLockPath, aliasLockText("debug", "debug", "build", "plan", "commit", "learn"))
	m, issues, err := ValidateAliases(root)
	if err != nil {
		t.Fatal(err)
	}
	if !aliasHas(issues, "debugger", AliasDuplicate) || !aliasHas(issues, "debug", AliasDuplicate) {
		t.Fatalf("issues = %v", issues)
	}
	got := map[string]bool{}
	for _, x := range m {
		got[x.Alias] = true
	}
	if got["debugger"] || len(m) != len(aliasExpected)-1 {
		t.Fatalf("mappings = %v", m)
	}
}

func TestAliasesAliasNameInLockWithholdsMapping(t *testing.T) {
	root := aliasFixture(t)
	aliasWrite(t, root, aliasLockPath, aliasLockText("debug", "build", "plan", "commit", "learn", "gotchas"))
	m, issues, _ := ValidateAliases(root)
	if !aliasHas(issues, "gotchas", AliasAmbiguous) {
		t.Fatalf("issues = %v", issues)
	}
	for _, x := range m {
		if x.Alias == "gotchas" {
			t.Fatalf("mapped %v", x)
		}
	}
}

func TestAliasesLockPinShape(t *testing.T) {
	five := []string{aliasLockEntry("debug"), aliasLockEntry("build"), aliasLockEntry("plan"), aliasLockEntry("commit"), aliasLockEntry("learn")}
	entries := `"entries":[` + strings.Join(five, ",") + `]`
	withExtra := func(extra string) string {
		return aliasLockWith(`"schema":2,"skills":6`, `"entries":[`+strings.Join(five, ",")+`,`+extra+`]`)
	}
	cases := map[string]string{
		"schema 1":         aliasLockWith(`"schema":1,"skills":5`, entries),
		"schema string":    aliasLockWith(`"schema":"2","skills":5`, entries),
		"schema float":     aliasLockWith(`"schema":2.0,"skills":5`, entries),
		"schema absent":    aliasLockWith(`"skills":5`, entries),
		"count high":       aliasLockWith(`"schema":2,"skills":6`, entries),
		"count low":        aliasLockWith(`"schema":2,"skills":4`, entries),
		"count absent":     aliasLockWith(`"schema":2`, entries),
		"count string":     aliasLockWith(`"schema":2,"skills":"5"`, entries),
		"count null":       aliasLockWith(`"schema":2,"skills":null`, entries),
		"entries absent":   aliasLockWith(`"schema":2,"skills":0`),
		"entries null":     aliasLockWith(`"schema":2,"skills":0,"entries":null`),
		"entries object":   aliasLockWith(`"schema":2,"skills":5,"entries":{}`),
		"entry without id": withExtra(`{"path":"library/core/x"}`),
		"entry id number":  withExtra(`{"id":7,"path":"library/core/x"}`),
		"entry id pattern": withExtra(`{"id":"Bad/Id","path":"library/core/x"}`),
		"entry no path":    withExtra(`{"id":"extra"}`),
		"entry null":       withExtra(`null`),
		"entry string":     withExtra(`"extra"`),
	}
	for name, lock := range cases {
		t.Run(name, func(t *testing.T) {
			root := aliasFixture(t)
			aliasWrite(t, root, aliasLockPath, lock)
			_, issues, err := ValidateAliases(root)
			if err != nil {
				t.Fatal(err)
			}
			if !aliasHas(issues, "lock", AliasMalformed) {
				t.Fatalf("want lock/%s in %v", AliasMalformed, issues)
			}
		})
	}
}

func TestAliasLockAcceptsLibraryIDGrammar(t *testing.T) {
	root := aliasFixture(t)
	aliasWrite(t, root, aliasLockPath, aliasLockText("debug", "build", "plan", "commit", "learn", "foo--bar", "foo-"))
	m, issues, err := ValidateAliases(root)
	if err != nil || len(issues) != 0 || len(m) != len(aliasExpected) {
		t.Fatalf("m=%v issues=%v err=%v", m, issues, err)
	}
}

func TestAliasesLockPinIsNotStagedSource(t *testing.T) {
	root := aliasFixture(t)
	if _, err := os.Stat(filepath.Join(root, "library")); !os.IsNotExist(err) {
		t.Fatalf("fixture carries library: %v", err)
	}
	m, issues, err := ValidateAliases(root)
	if err != nil || len(issues) != 0 || len(m) != len(aliasExpected) {
		t.Fatalf("m=%v issues=%v err=%v", m, issues, err)
	}
}

func TestAliasesErrors(t *testing.T) {
	if _, _, err := ValidateAliases(""); err == nil {
		t.Fatal("empty root accepted")
	}
	if _, _, err := ValidateAliases(t.TempDir()); err == nil {
		t.Fatal("missing lock accepted")
	}
	root := aliasFixture(t)
	aliasWrite(t, root, aliasLockPath, "{")
	if _, _, err := ValidateAliases(root); err == nil {
		t.Fatal("bad lock JSON accepted")
	}
}
