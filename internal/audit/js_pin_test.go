package audit

import (
	"reflect"
	"strings"
	"testing"
)

func TestJSValidatePinDigest(t *testing.T) {
	good := "sha256:" + strings.Repeat("a1", 32)
	other := "sha256:" + strings.Repeat("b2", 32)
	upper := "sha256:" + strings.Repeat("A1", 32)
	short := "sha256:abc"
	pre := "oxlint"
	g := func(k string) string { return JSNativeProviderID + ":" + k }

	cases := []struct {
		name            string
		linter          JSLinter
		version, pin, o string
		want            []string
	}{
		{"match", JSLinterOxlint, "1.2.3", good, good, nil},
		{"pin empty", JSLinterOxlint, "1.2.3", "", good, []string{g(pre + "-distribution-digest-missing")}},
		{"pin malformed short", JSLinterOxlint, "1.2.3", short, good, []string{g(pre + "-distribution-digest-missing")}},
		{"pin uppercase", JSLinterOxlint, "1.2.3", upper, upper, []string{g(pre + "-distribution-digest-missing")}},
		{"pin wrong prefix", JSLinterOxlint, "1.2.3", "sha512:" + strings.Repeat("a", 64), good, []string{g(pre + "-distribution-digest-missing")}},
		{"observed missing", JSLinterOxlint, "1.2.3", good, "", []string{g(pre + "-distribution-digest-unproven")}},
		{"observed malformed", JSLinterOxlint, "1.2.3", good, short, []string{g(pre + "-distribution-digest-malformed")}},
		{"mismatch", JSLinterBiome, "1.2.3", good, other, []string{g("biome-distribution-digest-mismatch:" + other)}},
		{"version blank and digest missing", JSLinterBiome, " ", "", "", []string{g("biome-version-unpinned"), g("biome-distribution-digest-missing")}},
		{"unknown linter", JSLinter("eslint"), "1.2.3", good, good, []string{g("linter-unknown")}},
	}
	for _, c := range cases {
		got := JSValidatePin(c.linter, c.version, c.pin, c.o)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestJSIsSha256Digest(t *testing.T) {
	if !jsIsSha256Digest("sha256:" + strings.Repeat("0", 64)) {
		t.Error("valid digest rejected")
	}
	for _, bad := range []string{"", "sha256:", "sha256:" + strings.Repeat("g", 64), "sha256:" + strings.Repeat("0", 65), strings.Repeat("0", 71)} {
		if jsIsSha256Digest(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
}
