package audit

import (
	"reflect"
	"testing"
)

func TestParseJSToolVersionOutput(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{"oxlint", "oxlint 1.89.0\n", "1.89.0", true},
		{"biome label", "Version: 2.6.2\n", "2.6.2", true},
		{"bare", "10.20.30", "10.20.30", true},
		{"first line wins", "9.9.9\n1.2.3\n", "9.9.9", true},
		{"first match in line", "1.2.3 and 4.5.6", "1.2.3", true},
		{"fourth line accepted", "a\nb\nc\n1.2.3\n", "1.2.3", true},
		{"fifth line ignored", "a\nb\nc\nd\n1.2.3\n", "", false},
		{"crlf", "tool\r\n1.2.3\r\n", "1.2.3", true},
		{"prerelease truncated", "1.2.3-beta.1", "1.2.3", true},
		{"four parts takes three", "1.2.3.4", "1.2.3", true},
		{"leading zeros kept", "01.02.03", "01.02.03", true},
		{"v prefix has no boundary", "v1.2.3", "", false},
		{"two parts", "1.2", "", false},
		{"digits glued to letters", "1.2.34abc", "", false},
		{"empty", "", "", false},
		{"no version", "oxlint\n", "", false},
		{"invalid utf8", "\xff1.2.3", "", false},
		{"letter é before digit rejects", "é1.2.3", "", false},
		{"letter é after rejects", "1.2.3é", "", false},
		{"arabic-indic digits accepted", "١.٢.٣", "١.٢.٣", true},
		{"mixed ascii and arabic digits", "1.٢.3", "1.٢.3", true},
		{"later valid after invalid", "x1.2.3 4.5.6", "4.5.6", true},
		{"later valid after glued letter", "1.2.3é 7.8.9", "7.8.9", true},
		{"overlapping later match", "1.2.3a1.2.3", "", false},
		{"overlap resolved after dot", "1.2.1.2.3", "1.2.1", true},
		{"combining mark after digit rejects", "1.2.3́", "", false},
		{"combining mark before digit rejects", "́1.2.3", "", false},
		{"connector punctuation rejects", "_1.2.3", "", false},
		{"zero width joiner rejects", "1.2.3‍", "", false},
		{"non-word symbol is a boundary", "(1.2.3)", "1.2.3", true},
	}
	for _, c := range cases {
		got, ok := ParseJSToolVersionOutput([]byte(c.in))
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got (%q,%v) want (%q,%v)", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestJSVersionGaps(t *testing.T) {
	cases := []struct {
		name   string
		probed string
		ok     bool
		linter JSLinter
		pin    string
		want   []string
	}{
		{"match", "1.89.0", true, JSLinterOxlint, "1.89.0", nil},
		{"mismatch oxlint", "1.89.1", true, JSLinterOxlint, "1.89.0",
			[]string{"code.javascript.native:oxlint-version-mismatch:1.89.1"}},
		{"mismatch biome", "2.6.1", true, JSLinterBiome, "2.6.2",
			[]string{"code.javascript.native:biome-version-mismatch:2.6.1"}},
		{"unproven", "", false, JSLinterBiome, "2.6.2",
			[]string{"code.javascript.native:biome-version-unproven"}},
		{"unproven ignores probed text", "1.89.0", false, JSLinterOxlint, "1.89.0",
			[]string{"code.javascript.native:oxlint-version-unproven"}},
		{"exact compare, no trim", "1.89.0", true, JSLinterOxlint, "1.89.0 ",
			[]string{"code.javascript.native:oxlint-version-mismatch:1.89.0"}},
		{"empty pin vs probe mismatches", "1.89.0", true, JSLinterOxlint, "",
			[]string{"code.javascript.native:oxlint-version-mismatch:1.89.0"}},
		{"unknown linter never passes", "1.0.0", true, JSLinter("eslint"), "1.0.0",
			[]string{"code.javascript.native:linter-unknown"}},
	}
	for _, c := range cases {
		got := JSVersionGaps(c.probed, c.ok, c.linter, c.pin)
		if len(got) == 0 && len(c.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestJSPinVersionGaps(t *testing.T) {
	if got := JSPinVersionGaps(JSLinterOxlint, "1.89.0"); len(got) != 0 {
		t.Errorf("pinned: got %v", got)
	}
	for _, blank := range []string{"", "  ", "\t\n"} {
		want := []string{"code.javascript.native:biome-version-unpinned"}
		if got := JSPinVersionGaps(JSLinterBiome, blank); !reflect.DeepEqual(got, want) {
			t.Errorf("blank %q: got %v want %v", blank, got, want)
		}
	}
	if got := JSPinVersionGaps(JSLinter(""), "1.0.0"); !reflect.DeepEqual(got, []string{"code.javascript.native:linter-unknown"}) {
		t.Errorf("unknown linter: got %v", got)
	}
}

func TestParseJSPnpmPackageManager(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"pnpm@12.29.0", "12.29.0", true},
		{"pnpm@9.0.1", "9.0.1", true},
		{"pnpm@١٢.٢٩.٠", "١٢.٢٩.٠", true},
		{"pnpm@1.2.3́", "", false},
		{"pnpm@12.29.0\n", "", false},
		{" pnpm@12.29.0", "", false},
		{"pnpm@12.29", "", false},
		{"pnpm@^12.29.0", "", false},
		{"pnpm@12.29.0+sha512.abc", "", false},
		{"npm@10.0.0", "", false},
		{"yarn@4.0.0", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := ParseJSPnpmPackageManager(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("%q: got (%q,%v) want (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}
