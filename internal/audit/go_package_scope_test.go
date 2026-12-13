package audit

import (
	"strings"
	"testing"
)

func TestGoPackageScopeForBindsFrozenModuleAndRetainsEvidence(t *testing.T) {
	scope := Go{Modules: []string{"go.mod"}}
	v := mxVariant("go.mod", "build")
	raw := []byte(`{"ImportPath":"app","Incomplete":true,"Error":{"Err":"broken"}}`)
	got, err := GoPackageScopeFor(scope, v, []string{"app", "missing"}, raw)
	if err != nil || len(got.Observed) != 1 || got.Observed[0].Error == nil || len(got.Gaps) == 0 {
		t.Fatalf("scope lost observed package or gap: %+v err=%v", got, err)
	}
	if !strings.Contains(got.Gaps[0].Detail, "package") && !strings.Contains(got.Gaps[0].Detail, "expected") {
		t.Fatalf("unexpected gaps: %+v", got.Gaps)
	}
}

func TestGoPackageScopeForRejectsModuleOutsideFrozenScope(t *testing.T) {
	v := mxVariant("nested/go.mod", "test")
	got, err := GoPackageScopeFor(Go{Modules: []string{"go.mod"}}, v, []string{"app"}, []byte(`{"ImportPath":"app"}`))
	if err == nil || len(got.Observed) != 0 || len(got.Gaps) != 1 || got.Gaps[0].Kind != GapUnrecognized {
		t.Fatalf("out-of-scope module accepted: %+v err=%v", got, err)
	}
}

func TestGoPackageScopeForRetainsParseFailureExplicitly(t *testing.T) {
	v := mxVariant("go.mod", "vet")
	got, err := GoPackageScopeFor(Go{Modules: []string{"go.mod"}}, v, []string{"app"}, []byte("{"))
	if err == nil || len(got.Observed) != 0 || len(got.Gaps) != 1 || got.Gaps[0].Kind != GapEmpty || !strings.Contains(got.Gaps[0].Detail, "parse failed") {
		t.Fatalf("parse failure hidden: %+v err=%v", got, err)
	}
}

func TestGoPackageScopeForDoesNotInventExpectedImports(t *testing.T) {
	v := mxVariant("go.mod", "build")
	got, err := GoPackageScopeFor(Go{Modules: []string{"go.mod"}}, v, []string{"app"}, []byte(`{"ImportPath":"dep","DepOnly":true}`))
	if err != nil || len(got.Observed) != 1 || len(got.Gaps) != 1 || got.Gaps[0].Kind != GapMissing {
		t.Fatalf("caller-declared expected imports not enforced: %+v err=%v", got, err)
	}
}

func TestGoPackageScopeForAcceptsNestedModuleBoundaryAndNativeWindowsModule(t *testing.T) {
	v := mxVariant("nested/go.mod", "build")
	raw := []byte(`{"ImportPath":"example/nested/app","Dir":"C:\\work\\nested","CompiledGoFiles":["C:\\work\\nested\\app.go"],"Module":{"Path":"example/nested","Dir":"C:\\work\\nested","GoMod":"C:\\work\\nested\\go.mod","Main":true}}`)
	got, err := GoPackageScopeFor(Go{Modules: []string{"go.mod", "nested/go.mod"}}, v, []string{"example/nested/app"}, raw)
	if err != nil || len(got.Observed) != 1 || len(got.Gaps) != 0 {
		t.Fatalf("nested Windows module rejected: %+v err=%v", got, err)
	}
}

func TestGoPackageScopeForRetainsGoModAndGeneratedFileEvidence(t *testing.T) {
	v := mxVariant("go.mod", "build")
	raw := []byte(`{"ImportPath":"example/app","Dir":"/work","GoFiles":["generated/app.go"],"CompiledGoFiles":["generated/app.go"],"Module":{"Path":"example","Dir":"/work","GoMod":"/work/go.mod","Main":true}}`)
	got, err := GoPackageScopeFor(Go{Modules: []string{"go.mod"}}, v, []string{"example/app"}, raw)
	if err != nil || len(got.Observed) != 1 || got.Observed[0].Module.GoMod != "/work/go.mod" || len(got.Observed[0].CompiledGoFiles) != 1 || len(got.Gaps) != 0 {
		t.Fatalf("GoMod/generated evidence lost: %+v err=%v", got, err)
	}
}

func TestGoPackageScopeForChecksPrimaryButIgnoresDependencyOnlyModuleIdentity(t *testing.T) {
	v := mxVariant("go.mod", "build")
	raw := []byte(`{"ImportPath":"example/app","Module":{"Path":"example","Dir":"/work","GoMod":"/work/go.mod","Main":true}}
{"ImportPath":"example/dep","DepOnly":true,"Module":{"Path":"wrong","Dir":"/other","GoMod":"/other/go.mod"}}`)
	got, err := GoPackageScopeFor(Go{Modules: []string{"go.mod"}}, v, []string{"example/app"}, raw)
	if err != nil || len(got.Observed) != 2 || len(got.Gaps) != 0 {
		t.Fatalf("dependency-only contradiction was treated as primary: %+v err=%v", got, err)
	}
}

func TestGoPackageScopeForReportsMismatchedAndMissingPrimaryModule(t *testing.T) {
	for name, raw := range map[string]string{
		"mismatched": `{"ImportPath":"example/app","Module":{"Path":"other","Dir":"/work","GoMod":"/work/go.mod","Main":true}}`,
		"missing":    `{"ImportPath":"example/app"}`,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := GoPackageScopeFor(Go{Modules: []string{"go.mod"}}, mxVariant("go.mod", "build"), []string{"example/app"}, []byte(raw))
			if err != nil || len(got.Gaps) != 1 {
				t.Fatalf("module evidence handling failed: %+v err=%v", got, err)
			}
			want := GapMissing
			if name == "mismatched" {
				want = GapUnrecognized
			}
			if got.Gaps[0].Kind != want {
				t.Fatalf("gap kind=%q want %q: %+v", got.Gaps[0].Kind, want, got.Gaps)
			}
		})
	}
}

func TestGoPackageScopeForNormalizesTagOrderingInVariantKey(t *testing.T) {
	v := GoVariant{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Tags: []string{"z", "a", "z"}, Check: "build"}
	key, err := v.PackageVariantKey()
	if err != nil || key[1] != "build linux/amd64 tags=a,z cgo=false" {
		t.Fatalf("tags not normalized: key=%v err=%v", key, err)
	}
}
