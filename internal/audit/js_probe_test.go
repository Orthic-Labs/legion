package audit

import (
	"reflect"
	"strings"
	"testing"
)

func TestJSProbePin(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	other := "sha256:" + strings.Repeat("b", 64)
	ok := func(out string) JSProbeEvidence {
		return JSProbeEvidence{Available: true, HasExit: true, ExitCode: 0, Output: []byte(out)}
	}
	cases := []struct {
		name    string
		linter  JSLinter
		pin     string
		pinDig  string
		obsDig  string
		ev      JSProbeEvidence
		version string
		proven  bool
		gaps    []string
	}{
		{"success", JSLinterOxlint, "1.2.3", digest, digest, ok("oxlint 1.2.3\n"), "1.2.3", true, nil},
		{"mismatch", JSLinterBiome, "1.2.3", digest, digest, ok("Version: 1.2.4"), "1.2.4", true,
			[]string{"code.javascript.native:biome-version-mismatch:1.2.4"}},
		{"unicode digits match", JSLinterOxlint, "١.٢.٣", digest, digest, ok("oxlint ١.٢.٣"), "١.٢.٣", true, nil},
		{"unicode word boundary rejects", JSLinterOxlint, "1.2.3", digest, digest, ok("é1.2.3"), "", false,
			[]string{"code.javascript.native:oxlint-version-unproven"}},
		{"v prefix unproven", JSLinterOxlint, "1.2.3", digest, digest, ok("v1.2.3"), "", false,
			[]string{"code.javascript.native:oxlint-version-unproven"}},
		{"missing output", JSLinterOxlint, "1.2.3", digest, digest, ok(""), "", false,
			[]string{"code.javascript.native:oxlint-version-unproven"}},
		{"unavailable ignores output", JSLinterOxlint, "1.2.3", digest, digest,
			JSProbeEvidence{Available: false, HasExit: true, Output: []byte("oxlint 1.2.3")}, "", false,
			[]string{"code.javascript.native:oxlint-probe-unavailable", "code.javascript.native:oxlint-version-unproven"}},
		{"failed exit ignores output", JSLinterBiome, "1.2.3", digest, digest,
			JSProbeEvidence{Available: true, HasExit: true, ExitCode: 2, Output: []byte("1.2.3")}, "", false,
			[]string{"code.javascript.native:biome-probe-exit:2", "code.javascript.native:biome-version-unproven"}},
		{"exit 1 is not accepted for probe", JSLinterBiome, "1.2.3", digest, digest,
			JSProbeEvidence{Available: true, HasExit: true, ExitCode: 1, Output: []byte("1.2.3")}, "", false,
			[]string{"code.javascript.native:biome-probe-exit:1", "code.javascript.native:biome-version-unproven"}},
		{"no exit", JSLinterOxlint, "1.2.3", digest, digest,
			JSProbeEvidence{Available: true, Output: []byte("1.2.3")}, "", false,
			[]string{"code.javascript.native:oxlint-probe-no-exit", "code.javascript.native:oxlint-version-unproven"}},
		{"non utf8 output", JSLinterOxlint, "1.2.3", digest, digest,
			JSProbeEvidence{Available: true, HasExit: true, Output: []byte{0xff, '1', '.', '2', '.', '3'}}, "", false,
			[]string{"code.javascript.native:oxlint-version-unproven"}},
		{"pin gaps precede probe gaps", JSLinterOxlint, " ", "bad", "", ok("1.2.3"), "1.2.3", true,
			[]string{
				"code.javascript.native:oxlint-version-unpinned",
				"code.javascript.native:oxlint-distribution-digest-missing",
				"code.javascript.native:oxlint-version-mismatch:1.2.3",
			}},
		{"digest mismatch with good probe", JSLinterOxlint, "1.2.3", digest, other, ok("1.2.3"), "1.2.3", true,
			[]string{"code.javascript.native:oxlint-distribution-digest-mismatch:" + other}},
		{"unknown linter", JSLinter("eslint"), "1.2.3", digest, digest, ok("1.2.3"), "", false,
			[]string{"code.javascript.native:linter-unknown"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := JSProbePin(c.linter, c.pin, c.pinDig, c.obsDig, c.ev)
			if got.Version != c.version || got.VersionProven != c.proven {
				t.Fatalf("version = %q/%v, want %q/%v", got.Version, got.VersionProven, c.version, c.proven)
			}
			if !reflect.DeepEqual(got.Gaps, c.gaps) {
				t.Fatalf("gaps = %#v, want %#v", got.Gaps, c.gaps)
			}
		})
	}
}
