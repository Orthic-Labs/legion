package audit

import "testing"

func TestGoPackageGapsReconcilesPrimarySelections(t *testing.T) {
	v := mxVariant("go.mod", "build")
	got := GoPackageGaps(v, []string{"app", "missing"}, []GoPackage{
		{Variant: v, ImportPath: "app"},
		{Variant: v, ImportPath: "dep", DepOnly: true},
	})
	if len(got) != 1 || got[0].Kind != GapMissing || got[0].Detail != "expected import path not observed" {
		t.Fatalf("dependency-only record changed primary reconciliation: %+v", got)
	}
}

func TestGoPackageGapsRetainsEvidenceFailuresAndDuplicates(t *testing.T) {
	v := mxVariant("go.mod", "build")
	got := GoPackageGaps(v, []string{"app", "app"}, []GoPackage{
		{Variant: v, ImportPath: "app", Incomplete: true, InvalidGoFiles: []string{"bad.go"}, Error: &GoPackageError{}, DepsErrors: []GoPackageError{{}}, Module: &GoPackageModule{Replace: &GoPackageModule{Error: &GoPackageModuleErr{}}}},
		{Variant: v, ImportPath: "app"},
	})
	kinds := map[string]bool{}
	for _, gap := range got {
		kinds[gap.Kind] = true
	}
	if !kinds[GapDuplicate] || !kinds[GapEmpty] {
		t.Fatalf("evidence failures or duplicate lost: %+v", got)
	}
}

func TestGoPackageGapsFailsClosedOnEmptyAndWrongVariant(t *testing.T) {
	v := mxVariant("go.mod", "build")
	if got := GoPackageGaps(v, nil, nil); len(got) == 0 {
		t.Fatal("empty inputs must not pass")
	}
	wrong := mxVariant("go.mod", "test")
	got := GoPackageGaps(v, []string{"app"}, []GoPackage{{Variant: wrong, ImportPath: "app"}})
	if len(got) != 2 {
		t.Fatalf("wrong variant should remain unrecognized and missing: %+v", got)
	}
}

func TestGoPackageGapsRetainsFailedDependencyAndRejectsUnsupported(t *testing.T) {
	v := mxVariant("go.mod", "test")
	got := GoPackageGaps(v, []string{"app"}, []GoPackage{
		{Variant: v, ImportPath: "app"},
		{Variant: v, ImportPath: "dep", DepOnly: true, Module: &GoPackageModule{Update: &GoPackageModule{Error: &GoPackageModuleErr{Err: "private detail"}}}},
	})
	if len(got) != 1 || got[0].Detail != "package or dependency has an error" {
		t.Fatalf("dependency error: %+v", got)
	}
	v.Check = "unsupported"
	if got := GoPackageGaps(v, []string{"app"}, []GoPackage{{Variant: v, ImportPath: "app"}}); len(got) == 0 {
		t.Fatal("unsupported variant accepted")
	}
}
