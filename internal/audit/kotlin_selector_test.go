package audit

import (
	"reflect"
	"strings"
	"testing"
)

func kotlinTestDigest(c string) string { return "sha256:" + strings.Repeat(c, 64) }

func kotlinTestPin() KotlinToolPin {
	return KotlinToolPin{
		DetektVersion:         KotlinPinnedDetektVersion,
		DistributionDigest:    kotlinTestDigest("a"),
		JDKVersion:            "21.0.9+10",
		KotlinLanguageVersion: "2.0",
		JVMTarget:             "17",
	}
}

func kotlinTestTyped() *KotlinTypedEvidence {
	cp := []KotlinClasspathEntry{{Path: "b.jar", Digest: kotlinTestDigest("b")}, {Path: "a.jar", Digest: kotlinTestDigest("c")}}
	return &KotlinTypedEvidence{
		Classpath:         cp,
		ClasspathDigest:   KotlinClasspathDigest(cp),
		CompilationTarget: "android-35",
		Variant:           "release",
		Provenance:        KotlinTypedProvenance{Kind: KotlinProvenanceAdmittedBuild, ReceiptID: "r1", ArtifactDigest: kotlinTestDigest("d")},
	}
}

func TestKotlinGlobMatch(t *testing.T) {
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"**/generated/**", "app/src/generated/A.kt", true},
		{"**/generated/**", "generated/A.kt", true},
		{"**/generated/**", "app/src/A.kt", false},
		{"src/*.kt", "src/A.kt", true},
		{"src/*.kt", "src/x/A.kt", false},
		{"src/?.kt", "src/AB.kt", false},
		{"a/**", "a", true},
	}
	for _, c := range cases {
		if got := KotlinGlobMatch(c.pattern, c.path); got != c.want {
			t.Errorf("KotlinGlobMatch(%q,%q)=%v want %v", c.pattern, c.path, got, c.want)
		}
	}
}

func TestSelectKotlinFilesAccountsEveryPath(t *testing.T) {
	entries := []KotlinEntry{
		{Path: "build.gradle.kts"},
		{Path: "z/Z.KT", Digest: kotlinTestDigest("1")},
		{Path: "app/build.gradle"},
		{Path: "app/src/A.kt", Digest: kotlinTestDigest("2")},
		{Path: "app/src/generated/G.kt", Digest: kotlinTestDigest("3")},
		{Path: "scripts.kts"},
		{Path: "generated/skip.kts"},
		{Path: "README.md"},
	}
	sel := SelectKotlinFiles(entries, []KotlinExclusion{{Pattern: "**/generated/**", Reason: "gen"}})
	wantScanned := []string{"app/src/A.kt", "z/Z.KT"}
	var got []string
	for _, f := range sel.Scanned {
		got = append(got, f.Path)
	}
	if !reflect.DeepEqual(got, wantScanned) {
		t.Fatalf("scanned=%v want %v", got, wantScanned)
	}
	if !reflect.DeepEqual(sel.Excluded, []KotlinExcluded{{Path: "app/src/generated/G.kt", Pattern: "**/generated/**"}}) {
		t.Fatalf("excluded=%v", sel.Excluded)
	}
	// kts is unsupported before exclusion is consulted.
	if !reflect.DeepEqual(sel.Unsupported, []string{"build.gradle.kts", "generated/skip.kts", "scripts.kts"}) {
		t.Fatalf("unsupported=%v", sel.Unsupported)
	}
	if !reflect.DeepEqual(sel.Modules["app"], []string{"app/src/A.kt"}) || !reflect.DeepEqual(sel.Modules[""], []string{"z/Z.KT"}) {
		t.Fatalf("modules=%v", sel.Modules)
	}
}

func TestKotlinSourcePlanGapRules(t *testing.T) {
	entries := []KotlinEntry{{Path: "build.gradle.kts"}, {Path: "A.kt", Digest: kotlinTestDigest("1")}, {Path: "s.kts"}}
	r := PlanKotlinSource(entries, kotlinTestPin(), nil)
	if !r.Runnable {
		t.Fatalf("kts must not block kt scanning: %v", r.Gaps)
	}
	if !reflect.DeepEqual(r.Gaps, []string{KotlinSourceProviderID + ":detekt-unsupported-syntax:build.gradle.kts", KotlinSourceProviderID + ":detekt-unsupported-syntax:s.kts"}) {
		t.Fatalf("gaps=%v", r.Gaps)
	}
	if r.TypedPlanReady() {
		t.Fatal("source result must never count as typed")
	}

	bad := kotlinTestPin()
	bad.DetektVersion = "1.0.0"
	bad.DistributionDigest = ""
	r = PlanKotlinSource([]KotlinEntry{{Path: "A.kt"}}, bad, nil)
	if r.Runnable {
		t.Fatal("bad pin and unsealed file must block")
	}
	for _, want := range []string{
		"code.kotlin.detekt-source:detekt-version-mismatch:1.0.0",
		"code.kotlin.detekt-source:detekt-distribution-digest-missing",
		"code.kotlin.detekt-source:detekt-scanned-file-unsealed:A.kt",
	} {
		if !containsString(r.Gaps, want) {
			t.Errorf("missing gap %q in %v", want, r.Gaps)
		}
	}
	r = PlanKotlinSource(nil, kotlinTestPin(), nil)
	if r.Runnable || !containsString(r.Gaps, "code.kotlin.detekt-source:detekt-zero-files-selected") {
		t.Fatalf("zero files must block: %v", r.Gaps)
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func TestKotlinTypedNeverFallsBackToSource(t *testing.T) {
	entries := []KotlinEntry{{Path: "A.kt", Digest: kotlinTestDigest("1")}}
	src := PlanKotlinSource(entries, kotlinTestPin(), nil)
	if !src.Runnable || len(src.Gaps) != 0 {
		t.Fatalf("source=%v", src.Gaps)
	}
	typed := PlanKotlinTyped(entries, kotlinTestPin(), nil, nil, "android-35", "release")
	if typed.Runnable || typed.TypedPlanReady() || typed.ProviderID != KotlinTypedProviderID {
		t.Fatalf("missing evidence must be incomplete: %+v", typed)
	}
	if !reflect.DeepEqual(typed.Gaps, []string{"code.kotlin.detekt-typed:typed-classpath-missing"}) {
		t.Fatalf("gaps=%v", typed.Gaps)
	}
	ok := PlanKotlinTyped(entries, kotlinTestPin(), nil, kotlinTestTyped(), "android-35", "release")
	if !ok.Runnable || !ok.TypedPlanReady() || ok.TypedClasspathDigest == "" {
		t.Fatalf("valid evidence: %+v", ok)
	}
	wrong := PlanKotlinTyped(entries, kotlinTestPin(), nil, kotlinTestTyped(), "android-35", "debug")
	if wrong.TypedPlanReady() || wrong.TypedClasspathDigest != "" ||
		!containsString(wrong.Gaps, "code.kotlin.detekt-typed:typed-variant-mismatch:release") {
		t.Fatalf("wrong variant: %+v", wrong)
	}
	// kts gap keeps typed coverage false even though the plan is runnable.
	withKts := PlanKotlinTyped(append(entries, KotlinEntry{Path: "x.kts"}), kotlinTestPin(), nil, kotlinTestTyped(), "android-35", "release")
	if !withKts.Runnable || withKts.TypedPlanReady() {
		t.Fatalf("kts typed: %+v", withKts)
	}
}

func TestValidateKotlinTypedEvidenceGaps(t *testing.T) {
	ev := kotlinTestTyped()
	ev.Classpath = append(ev.Classpath, KotlinClasspathEntry{Path: "c.jar", Digest: "bad"})
	ev.GeneratedSources = []KotlinFile{{Path: "gen/G.kt"}}
	ev.Provenance = KotlinTypedProvenance{Kind: KotlinProvenanceAuthenticatedImport, ArtifactDigest: "x"}
	got := ValidateKotlinTypedEvidence(ev, "", "release")
	for _, want := range []string{
		"typed-classpath-entry-unsealed:c.jar",
		"typed-classpath-digest-mismatch",
		"typed-generated-source-unsealed:gen/G.kt",
		"typed-target-mismatch:android-35",
		"typed-import-unauthenticated",
		"typed-import-artifact-unsealed",
	} {
		if !containsString(got, KotlinTypedProviderID+":"+want) {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	empty := kotlinTestTyped()
	empty.Classpath = nil
	empty.ClasspathDigest = KotlinClasspathDigest(nil)
	empty.Provenance = KotlinTypedProvenance{Kind: KotlinProvenanceAdmittedBuild}
	got = ValidateKotlinTypedEvidence(empty, "android-35", "release")
	for _, want := range []string{"typed-classpath-empty", "typed-build-receipt-missing", "typed-build-artifact-unsealed"} {
		if !containsString(got, KotlinTypedProviderID+":"+want) {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	unknown := kotlinTestTyped()
	unknown.Provenance.Kind = "self-attested"
	if got = ValidateKotlinTypedEvidence(unknown, "android-35", "release"); len(got) != 1 {
		t.Fatalf("unknown provenance must be one named gap: %v", got)
	}
}

func TestKotlinClasspathDigestOrderIndependent(t *testing.T) {
	a := []KotlinClasspathEntry{{Path: "a", Digest: "1"}, {Path: "b", Digest: "2"}}
	b := []KotlinClasspathEntry{{Path: "b", Digest: "2"}, {Path: "a", Digest: "1"}}
	if KotlinClasspathDigest(a) != KotlinClasspathDigest(b) {
		t.Fatal("digest must sort by path")
	}
	if !kotlinIsSHA256(KotlinClasspathDigest(a)) {
		t.Fatal("digest form")
	}
}
