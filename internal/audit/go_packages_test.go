package audit

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseGoListVariantRetainsSourcesDependenciesAndErrors(t *testing.T) {
	raw := `{"ImportPath":"example/app","Dir":"/workspace/app","Name":"app","Module":{"Path":"example","Dir":"/workspace"},"GoFiles":["main.go"],"CgoFiles":["c.go"],"IgnoredGoFiles":["windows.go"],"TestGoFiles":["main_test.go"],"XTestGoFiles":["app_test.go"],"Imports":["fmt"],"Deps":["fmt"],"Incomplete":true,"Error":{"ImportStack":["example/app"],"Err":"bad dependency"},"DepsErrors":[{"ImportStack":["example/app","fmt"],"Err":"broken"}]}`
	v := GoVariant{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Check: "test"}
	got, err := ParseGoListVariant([]byte(raw), v)
	if err != nil || len(got) != 1 {
		t.Fatalf("parse: %v (%d)", err, len(got))
	}
	p := got[0]
	if !reflect.DeepEqual(p.Variant, v) || len(p.CgoFiles) != 1 || len(p.IgnoredGoFiles) != 1 || len(p.TestGoFiles) != 1 || len(p.Deps) != 1 || !p.Incomplete || p.Error == nil || len(p.DepsErrors) != 1 {
		t.Fatalf("lost package evidence: %+v", p)
	}
}

func TestParseGoListRejectsAmbiguousIdentityAndVariant(t *testing.T) {
	raw := []byte(`{"ImportPath":"p"}` + "\n" + `{"ImportPath":"p"}`)
	if _, err := ParseGoListVariant(raw, GoVariant{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Check: "test"}); err == nil || !strings.Contains(err.Error(), "identity") {
		t.Fatalf("duplicate identity accepted: %v", err)
	}
	if _, err := ParseGoListVariant([]byte(`{"ImportPath":"p"}`), GoVariant{}); err == nil || !strings.Contains(err.Error(), "variant") {
		t.Fatalf("unbound variant accepted: %v", err)
	}
}

func TestParseGoListRejectsShadowNullAndUnsafeEvidence(t *testing.T) {
	v := GoVariant{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Check: "test"}
	for _, raw := range []string{
		`{"ImportPath":"example/app","ForTest":"bad test","Incomplete":true}`,
		`{"ImportPath":"p","importpath":"shadow"}`,
		`{"ImportPath":"p","GoFiles":null}`,
		`{"ImportPath":"p","GoFiles":["../escape.go"]}`,
		`{"ImportPath":"p","Module":{"Path":null}}`,
	} {
		if _, err := ParseGoListVariant([]byte(raw), v); err == nil {
			t.Fatalf("unsafe go list evidence accepted: %s", raw)
		}
	}
}

func TestParseGoListRetainsOmittedOptionalFields(t *testing.T) {
	v := GoVariant{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Check: "build"}
	got, err := ParseGoListVariant([]byte(`{"ImportPath":"p"}`), v)
	if err != nil || len(got) != 1 || got[0].ImportPath != "p" {
		t.Fatalf("legitimate omissions rejected: %v (%v)", err, got)
	}
}

func TestParseGoListRetainsGoPackagePublicEvidence(t *testing.T) {
	raw := `{"ImportPath":"example/app","InvalidGoFiles":["bad.go"],"CFiles":["x.c"],"CXXFiles":["x.cc"],"MFiles":["x.m"],"HFiles":["x.h"],"FFiles":["x.f"],"SFiles":["x.s"],"SwigFiles":["x.swig"],"SwigCXXFiles":["x.swigcxx"],"SysoFiles":["x.syso"],"EmbedPatterns":["assets/*"],"EmbedFiles":["assets/a.txt"],"TestEmbedPatterns":["testdata/*"],"TestEmbedFiles":["testdata/a"],"XTestEmbedPatterns":["xtestdata/*"],"XTestEmbedFiles":["xtestdata/a"],"ImportMap":{"alias":"example/dep"},"CgoCFLAGS":["-DOK"]}`
	got, err := ParseGoListVariant([]byte(raw), GoVariant{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Check: "build"})
	if err != nil || len(got) != 1 {
		t.Fatalf("parse: %v (%d)", err, len(got))
	}
	p := got[0]
	if len(p.InvalidGoFiles) != 1 || len(p.CFiles) != 1 || len(p.CXXFiles) != 1 || len(p.MFiles) != 1 || len(p.HFiles) != 1 || len(p.FFiles) != 1 || len(p.SFiles) != 1 || len(p.SwigFiles) != 1 || len(p.SwigCXXFiles) != 1 || len(p.SysoFiles) != 1 || len(p.EmbedFiles) != 1 || len(p.TestEmbedFiles) != 1 || len(p.XTestEmbedFiles) != 1 || p.ImportMap["alias"] != "example/dep" || len(p.CgoCFLAGS) != 1 {
		t.Fatalf("lost go list evidence: %+v", p)
	}
}

func TestParseGoListRetainsModuleReplaceAndError(t *testing.T) {
	raw := `{"ImportPath":"example/app","Module":{"Path":"example","Version":"v1.2.3","Replace":{"Path":"example.local","Version":"v0.0.0","Error":{"Err":"replacement failed"}}}}`
	got, err := ParseGoListVariant([]byte(raw), GoVariant{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Check: "build"})
	if err != nil || len(got) != 1 || got[0].Module == nil || got[0].Module.Replace == nil || got[0].Module.Replace.Error == nil || got[0].Module.Replace.Error.Err != "replacement failed" {
		t.Fatalf("lost module evidence: %v (%+v)", err, got)
	}
}

func TestParseGoListRejectsMalformedImportPath(t *testing.T) {
	for _, importPath := range []string{".", "../escape", "/absolute", "example//app", "foo?bar", "foo*bar", "foo:bar", "example/é", "pkg./bad", "pkg/...", "example/CON/pkg", "example/com1/pkg", "example/LPT9.txt/pkg", "example/cache~1/pkg", "example/cache~12/pkg"} {
		if _, err := ParseGoListVariant([]byte(`{"ImportPath":"`+importPath+`"}`), GoVariant{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Check: "build"}); err == nil {
			t.Fatalf("malformed ImportPath accepted: %q", importPath)
		}
	}
}

func TestParseGoListAcceptsNonReservedImportPathElements(t *testing.T) {
	for _, importPath := range []string{"example/CONN/pkg", "example/com10/pkg", "example/cache~x/pkg", "example/cache~1x/pkg", "example/app [example/app.test]"} {
		if _, err := ParseGoListVariant([]byte(`{"ImportPath":"`+importPath+`"}`), GoVariant{Module: "go.mod", GOOS: "windows", GOARCH: "amd64", Check: "test"}); err != nil {
			t.Fatalf("valid ImportPath rejected: %q: %v", importPath, err)
		}
	}
}

func TestParseGoListAcceptsNativeAbsoluteModulePathsAndQualifiedTestImports(t *testing.T) {
	raw := `{"ImportPath":"example/app [example/app.test]","Dir":"C:\\work\\app","CompiledGoFiles":["C:\\work\\app\\app.go"],"Module":{"Path":"example","Dir":"C:\\work","GoMod":"C:\\work\\go.mod","Update":{"Path":"example","Version":"v1.2.4"}},"Imports":["example/dep [example/dep.test]"]}`
	got, err := ParseGoListVariant([]byte(raw), GoVariant{Module: "nested/go.mod", GOOS: "windows", GOARCH: "amd64", Check: "test"})
	if err != nil || len(got) != 1 || len(got[0].CompiledGoFiles) != 1 || got[0].Module == nil || got[0].Module.Update == nil || got[0].Module.Update.Version != "v1.2.4" {
		t.Fatalf("lost native/module evidence: %v (%+v)", err, got)
	}
}

func TestParseGoListSeparatesFilesFromImportsAndKeepsModuleMetadata(t *testing.T) {
	raw := `{"ImportPath":"example/app","ForTest":"example/app","GoFiles":["C:\\generated\\app_test.go"],"CompiledGoFiles":["generated/app.go"],"Imports":["example/dep [example/dep.test]"],"Deps":["example/dep"],"ImportMap":{"example/alias":"example/real"},"Module":{"Path":"example/app","Time":"2025-01-01T00:00:00Z","Origin":{"VCS":"git"},"Update":{"Path":"example/app","Version":"v1.1.0"},"Replace":{"Path":"example/app.local"}}}`
	got, err := ParseGoListVariant([]byte(raw), GoVariant{Module: "go.mod", GOOS: "windows", GOARCH: "amd64", Check: "test"})
	if err != nil || len(got) != 1 || got[0].Module == nil || len(got[0].GoFiles) != 1 || len(got[0].Imports) != 1 || got[0].Module.Update == nil || len(got[0].Module.Time) == 0 || len(got[0].Module.Origin) == 0 {
		t.Fatalf("lost valid file/import/module evidence: %v (%+v)", err, got)
	}
}

func TestParseGoListRejectsInvalidImportMetadataAndNullModuleFields(t *testing.T) {
	v := GoVariant{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Check: "build"}
	for _, raw := range []string{
		`{"ImportPath":"example/app bad"}`,
		`{"ImportPath":"example/app","ForTest":"example/app [example/app.test]"}`,
		`{"ImportPath":"p","Imports":["x?y"]}`,
		`{"ImportPath":"p","ImportMap":{"x":"x*y"}}`,
		`{"ImportPath":"example/app","Dir":"relative"}`,
		`{"ImportPath":"example/app","Module":{"GoMod":"go.mod"}}`,
		`{"ImportPath":"example/app [bad]"}`,
		`{"ImportPath":"example/app","GoFiles":["C:relative.go"]}`,
		`{"ImportPath":"example/app","Module":{"Update":null}}`,
		`{"ImportPath":"example/app","Module":{"Origin":null}}`,
	} {
		if _, err := ParseGoListVariant([]byte(raw), v); err == nil {
			t.Fatalf("unsafe metadata accepted: %s", raw)
		}
	}
}

func TestParseGoListRejectsRelativeVariantModule(t *testing.T) {
	for _, module := range []string{"../go.mod", "foo-go.mod", "C:\\work\\go.mod", "nested/module.txt"} {
		if _, err := ParseGoListVariant([]byte(`{"ImportPath":"p"}`), GoVariant{Module: module, GOOS: "linux", GOARCH: "amd64", Check: "build"}); err == nil {
			t.Fatalf("invalid variant module accepted: %q", module)
		}
	}
}

func TestGoPackageRetainsExtensionsAndErrorsWithoutStack(t *testing.T) {
	raw := []byte(`{"ImportPath":"p","Standard":true,"Error":{"ImportStack":null,"Err":"failed"}}`)
	got, err := ParseGoList(raw)
	if err != nil || len(got) != 1 || got[0].Error == nil || got[0].Error.Err != "failed" || string(got[0].Additional["Standard"]) != "true" {
		t.Fatalf("missing evidence: %+v %v", got, err)
	}
}
