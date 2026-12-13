package devcli

import "testing"

func TestValidateSkillExportConfigRejectsUnknownSchema(t *testing.T) {
	if err := ValidateSkillExportConfig(SkillExportConfig{SchemaVersion: 2, Kind: skillExportKind, Hosts: map[string]SkillHost{"h": {DefaultOut: "out", PluginName: "p", PluginDescription: "d"}}}); err == nil {
		t.Fatal("expected schema validation error")
	}
}

func TestFrontmatterScalarPreservesBlockDescriptions(t *testing.T) {
	if got, ok := fm("---\ndescription: >\n  first line\n  second line\n---\n", "description"); !ok || got != "first line second line" {
		t.Fatalf("folded description = %q, %v", got, ok)
	}
	if got, ok := fm("---\ndescription: |\n  first line\n  second line\n---\n", "description"); !ok || got != "first line\nsecond line" {
		t.Fatalf("literal description = %q, %v", got, ok)
	}
}

func TestNormalizeExportRejectsTraversal(t *testing.T) {
	if _, ok := norm("../../outside.md"); ok {
		t.Fatal("expected traversal to be rejected")
	}
}

func TestExportSlashPathsAndBoundaries(t *testing.T) {
	c := exportContext{slash: map[string]bool{"writing": true}}
	if got := slash(c, "/writing now\nUse /writing or /writing/file.md"); got != "writing now\nUse the writing skill or /writing/file.md" {
		t.Fatal(got)
	}
	if got := rel("writing", "SKILL.md", "writing", "references/style.md"); got != "references/style.md" {
		t.Fatal(got)
	}
	if got := rel("writing", "references/x.md", "other", "SKILL.md"); got != "../../other/SKILL.md" {
		t.Fatal(got)
	}
}

func TestFrontmatterScalarRetainsMatchedQuoteSemantics(t *testing.T) {
	for in, want := range map[string]string{"|+\n  hello\n  world": "hello\nworld", ">+\n\u00a0left\n  right": "left right", "\"say \\\"hello\\\"\"": "say \"hello\"", "'incomplete": "'incomplete"} {
		if got, ok := fm("---\ndescription: "+in+"\n---\n", "description"); !ok || got != want {
			t.Fatalf("%q: got %q want %q", in, got, want)
		}
	}
}
