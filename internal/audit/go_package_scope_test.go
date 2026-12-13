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
