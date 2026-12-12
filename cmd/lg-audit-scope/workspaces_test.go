package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func workspaceScope() audit.Scope {
	return audit.Scope{Go: audit.Go{
		Modules:    []string{"go.mod", "a/go.mod", "a/b/go.mod", "tools/go.mod"},
		Workspaces: []string{"go.work", "a/go.work"},
	}}
}

func TestCompareGoWorkspacesNested(t *testing.T) {
	raw := `[
		{"workspace":"a/go.work","uses":[".","b"]},
		{"workspace":"go.work","uses":[".","./a"]}
	]`
	got, err := compareGoWorkspaces(workspaceScope(), []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	want := audit.GoWorkspaceReport{
		Workspaces: []audit.GoWorkspaceMembership{
			{Workspace: "a/go.work", Modules: []string{"a/b/go.mod", "a/go.mod"}},
			{Workspace: "go.work", Modules: []string{"a/go.mod", "go.mod"}},
		},
		Standalone: []string{"tools/go.mod"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCompareGoWorkspacesParentOperandStaysInRoot(t *testing.T) {
	scope := workspaceScope()
	scope.Go.Workspaces = []string{"a/go.work"}
	got, err := compareGoWorkspaces(scope, []byte(`[{"workspace":"a/go.work","uses":["../a","../tools"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Workspaces[0].Modules, []string{"a/go.mod", "tools/go.mod"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestCompareGoWorkspacesRejects(t *testing.T) {
	one := `[{"workspace":"go.work","uses":["."]}]`
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"empty input", ``, "EOF"},
		{"not array", `{"workspace":"go.work","uses":["."]}`, "want"},
		{"trailing data", one + `[]`, "trailing"},
		{"non-object entry", `["go.work"]`, "want"},
		{"unknown key", `[{"workspace":"go.work","uses":["."],"extra":1}]`, "unknown key"},
		{"case variant key", `[{"Workspace":"go.work","uses":["."]}]`, "unknown key"},
		{"duplicate key", `[{"workspace":"go.work","workspace":"a/go.work","uses":["."]}]`, "duplicate key"},
		{"missing uses key", `[{"workspace":"go.work"}]`, "missing"},
		{"null uses", `[{"workspace":"go.work","uses":null}]`, "missing"},
		{"null workspace", `[{"workspace":null,"uses":["."]}]`, "missing"},
		{"wrong type", `[{"workspace":"go.work","uses":"."}]`, "uses"},
		{"missing workspace entry", `[{"workspace":"go.work","uses":["."]}]`, "missing observed"},
		{"unknown workspace", `[{"workspace":"x/go.work","uses":["."]}]`, "unknown"},
		{"duplicate workspace", `[{"workspace":"go.work","uses":["."]},{"workspace":"go.work","uses":["a"]}]`, "duplicate"},
		{"empty uses", `[{"workspace":"go.work","uses":[]}]`, "no uses"},
		{"root escape", `[{"workspace":"go.work","uses":["../x"]}]`, "escapes root"},
		{"nested root escape", `[{"workspace":"a/go.work","uses":["../../x"]}]`, "escapes root"},
		{"absolute operand", `[{"workspace":"go.work","uses":["/a"]}]`, "absolute"},
		{"backslash operand", `[{"workspace":"go.work","uses":["a\\b"]}]`, "backslash"},
		{"duplicate resolved use", `[{"workspace":"go.work","uses":["a","./a"]}]`, "duplicate"},
		{"unresolved module", `[{"workspace":"go.work","uses":["c"]}]`, "unresolved"},
		{"non go.work workspace", `[{"workspace":"go.mod","uses":["."]}]`, "go.work"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scope := workspaceScope()
			scope.Go.Workspaces = []string{"go.work"}
			switch c.name {
			case "nested root escape":
				scope.Go.Workspaces = []string{"a/go.work"}
			case "missing workspace entry":
				scope.Go.Workspaces = []string{"go.work", "a/go.work"}
			}
			_, err := compareGoWorkspaces(scope, []byte(c.raw))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want containing %q", err, c.want)
			}
		})
	}
}

func TestCompareGoWorkspacesNoWorkspaces(t *testing.T) {
	scope := audit.Scope{Go: audit.Go{Modules: []string{"go.mod"}}}
	got, err := compareGoWorkspaces(scope, []byte(`[]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Workspaces) != 0 || !reflect.DeepEqual(got.Standalone, []string{"go.mod"}) {
		t.Fatalf("got %+v", got)
	}
}
