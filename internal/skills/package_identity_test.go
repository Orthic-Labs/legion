package skills

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

const (
	identityPkgOK    = `"kind":"skill-library","name":"legion-skills","version":"2.13.7","source_commit":null,"visibility":"public","stand_in":"membrane-library-format"`
	identityCompatOK = `"manifest_schema":1,"min_host_schema":null`
)

func identityFixture(schema, pkg, compat string) []byte {
	return []byte(fmt.Sprintf(`{%s"package":{%s},"compat":{%s},"skills":[]}`, schema, pkg, compat))
}

func identityWithout(body, key string) string {
	parts := strings.Split(body, ",")
	out := parts[:0]
	for _, p := range parts {
		if !strings.HasPrefix(p, `"`+key+`"`) {
			out = append(out, p)
		}
	}
	return strings.Join(out, ",")
}

func TestValidateLibraryPackageRealManifest(t *testing.T) {
	raw, err := os.ReadFile("../../skill-library/library/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateLibraryPackage(raw); err != nil {
		t.Fatal(err)
	}
	dup := bytes.Replace(raw, []byte(`"schema": 1,`), []byte(`"schema": 1, "schema": 1,`), 1)
	if bytes.Equal(dup, raw) {
		t.Fatal("real manifest has no top-level schema line to duplicate")
	}
	wantIdentityProblem(t, validateLibraryPackage(dup), `duplicate key "schema"`)
}

func TestValidateLibraryPackageAcceptsVaryingIdentity(t *testing.T) {
	good := []string{
		identityPkgOK,
		strings.Replace(identityPkgOK, `"source_commit":null`, `"source_commit":"44befc78"`, 1),
		strings.Replace(identityPkgOK, `"2.13.7"`, `"0.0.1"`, 1),
		strings.Replace(identityPkgOK, `"2.13.7"`, `"1.0.6-rc.1"`, 1),
		strings.Replace(identityPkgOK, `"public"`, `"private"`, 1),
	}
	for _, pkg := range good {
		if err := validateLibraryPackage(identityFixture(`"schema":1,`, pkg, identityCompatOK)); err != nil {
			t.Errorf("%s: %v", pkg, err)
		}
	}
	if err := validateLibraryPackage(identityFixture(`"schema":1,`, identityPkgOK, `"manifest_schema":1,"min_host_schema":2`)); err != nil {
		t.Error(err)
	}
}

func TestValidateLibraryPackageRejectsMalformed(t *testing.T) {
	schema := `"schema":1,`
	cases := []struct {
		name string
		raw  []byte
		want string
	}{
		{"empty", nil, "invalid JSON"},
		{"truncated", []byte(`{"schema":1,`), "invalid JSON"},
		{"array", []byte(`[]`), "not a JSON object"},
		{"null document", []byte(`null`), "not a JSON object"},
		{"trailing data", append(identityFixture(schema, identityPkgOK, identityCompatOK), []byte(`{}`)...), "after the top-level object"},
		{"schema absent", identityFixture("", identityPkgOK, identityCompatOK), "schema is missing"},
		{"schema null", identityFixture(`"schema":null,`, identityPkgOK, identityCompatOK), "schema is null"},
		{"schema string", identityFixture(`"schema":"1",`, identityPkgOK, identityCompatOK), "schema is not an integer"},
		{"schema wrong", identityFixture(`"schema":2,`, identityPkgOK, identityCompatOK), "schema 2, want 1"},
		{"schema duplicate", identityFixture(`"schema":1,"schema":1,`, identityPkgOK, identityCompatOK), `duplicate key "schema"`},
		{"schema escaped duplicate", identityFixture(`"schema":1,"\u0073chema":1,`, identityPkgOK, identityCompatOK), `duplicate key "schema"`},
		{"package absent", []byte(`{"schema":1,"compat":{` + identityCompatOK + `}}`), "package is missing"},
		{"package null", []byte(`{"schema":1,"package":null,"compat":{` + identityCompatOK + `}}`), "package is null"},
		{"package array", []byte(`{"schema":1,"package":[],"compat":{` + identityCompatOK + `}}`), "package is not a JSON object"},
		{"package duplicate", []byte(`{"schema":1,"package":{` + identityPkgOK + `},"package":{` + identityPkgOK + `},"compat":{` + identityCompatOK + `}}`), `duplicate key "package"`},
		{"compat absent", []byte(`{"schema":1,"package":{` + identityPkgOK + `}}`), "compat is missing"},
		{"compat null", []byte(`{"schema":1,"package":{` + identityPkgOK + `},"compat":null}`), "compat is null"},
		{"kind absent", identityFixture(schema, identityWithout(identityPkgOK, "kind"), identityCompatOK), "kind is missing"},
		{"kind wrong", identityFixture(schema, strings.Replace(identityPkgOK, `"skill-library"`, `"other"`, 1), identityCompatOK), `kind "other"`},
		{"name null", identityFixture(schema, strings.Replace(identityPkgOK, `"legion-skills"`, `null`, 1), identityCompatOK), "name is null"},
		{"name empty", identityFixture(schema, strings.Replace(identityPkgOK, `"legion-skills"`, `""`, 1), identityCompatOK), "name is empty or padded"},
		{"name number", identityFixture(schema, strings.Replace(identityPkgOK, `"legion-skills"`, `7`, 1), identityCompatOK), "name is not a string"},
		{"version absent", identityFixture(schema, identityWithout(identityPkgOK, "version"), identityCompatOK), "version is missing"},
		{"version null", identityFixture(schema, strings.Replace(identityPkgOK, `"2.13.7"`, `null`, 1), identityCompatOK), "version is null"},
		{"version short", identityFixture(schema, strings.Replace(identityPkgOK, `"2.13.7"`, `"1.0"`, 1), identityCompatOK), "not MAJOR.MINOR.PATCH"},
		{"version padded", identityFixture(schema, strings.Replace(identityPkgOK, `"2.13.7"`, `" 1.0.1"`, 1), identityCompatOK), "version is empty or padded"},
		{"visibility absent", identityFixture(schema, identityWithout(identityPkgOK, "visibility"), identityCompatOK), "visibility is missing"},
		{"visibility unknown", identityFixture(schema, strings.Replace(identityPkgOK, `"public"`, `"secret"`, 1), identityCompatOK), `visibility "secret"`},
		{"stand_in absent", identityFixture(schema, identityWithout(identityPkgOK, "stand_in"), identityCompatOK), "stand_in is missing"},
		{"source_commit absent", identityFixture(schema, identityWithout(identityPkgOK, "source_commit"), identityCompatOK), "source_commit is missing"},
		{"source_commit number", identityFixture(schema, strings.Replace(identityPkgOK, `"source_commit":null`, `"source_commit":5`, 1), identityCompatOK), "source_commit is not a string"},
		{"source_commit empty", identityFixture(schema, strings.Replace(identityPkgOK, `"source_commit":null`, `"source_commit":""`, 1), identityCompatOK), "source_commit is empty or padded"},
		{"package field duplicate", identityFixture(schema, identityPkgOK+`,"version":"2.13.7"`, identityCompatOK), `package: duplicate key "version"`},
		{"manifest_schema absent", identityFixture(schema, identityPkgOK, `"min_host_schema":null`), "manifest_schema is missing"},
		{"manifest_schema null", identityFixture(schema, identityPkgOK, `"manifest_schema":null,"min_host_schema":null`), "manifest_schema is null"},
		{"manifest_schema wrong", identityFixture(schema, identityPkgOK, `"manifest_schema":3,"min_host_schema":null`), "manifest_schema 3, want 1"},
		{"min_host_schema absent", identityFixture(schema, identityPkgOK, `"manifest_schema":1`), "min_host_schema is missing"},
		{"min_host_schema zero", identityFixture(schema, identityPkgOK, `"manifest_schema":1,"min_host_schema":0`), "min_host_schema is not null"},
		{"min_host_schema string", identityFixture(schema, identityPkgOK, `"manifest_schema":1,"min_host_schema":"1"`), "min_host_schema is not null"},
		{"compat duplicate", identityFixture(schema, identityPkgOK, identityCompatOK+`,"manifest_schema":1`), `compat: duplicate key "manifest_schema"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantIdentityProblem(t, validateLibraryPackage(tc.raw), tc.want)
		})
	}
}

func wantIdentityProblem(t *testing.T, err error, sub string) {
	t.Helper()
	var le *LibraryError
	if !errors.As(err, &le) {
		t.Fatalf("want LibraryError containing %q, got %v", sub, err)
	}
	if !strings.Contains(le.Error(), sub) {
		t.Fatalf("want problem containing %q, got:\n%v", sub, le)
	}
}

func TestVerifyLibraryBindsPackageIdentity(t *testing.T) {
	for _, name := range []string{"legion-skills", "membrane-library-format"} {
		root, _ := newLib(t)
		p := root + "/library/manifest.json"
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, bytes.Replace(data, []byte(name), []byte("foreign"), 1), 0644); err != nil {
			t.Fatal(err)
		}
		_, err = VerifyLibrary(root)
		wantIdentityProblem(t, err, "want "+name)
	}
}
