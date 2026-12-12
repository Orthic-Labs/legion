package audit

import (
	"reflect"
	"strings"
	"testing"
)

func TestReconcileGoWorkspacesNestedSiblings(t *testing.T) {
	modules := []string{"go.mod", "a/go.mod", "a/b/go.mod", "a/c/go.mod", "tools/go.mod"}
	frozen := []string{"go.work", "a/go.work"}
	observed := []GoWorkspaceUse{
		{Workspace: "a/go.work", Uses: []string{"a/b/go.mod", "a/go.mod"}},
		{Workspace: "go.work", Uses: []string{"go.mod", "a/go.mod"}},
	}
	got, err := ReconcileGoWorkspaces(frozen, observed, modules)
	if err != nil {
		t.Fatal(err)
	}
	want := GoWorkspaceReport{
		Workspaces: []GoWorkspaceMembership{
			{Workspace: "a/go.work", Modules: []string{"a/b/go.mod", "a/go.mod"}},
			{Workspace: "go.work", Modules: []string{"a/go.mod", "go.mod"}},
		},
		Standalone: []string{"a/c/go.mod", "tools/go.mod"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestReconcileGoWorkspacesNoWorkspaces(t *testing.T) {
	got, err := ReconcileGoWorkspaces(nil, nil, []string{"x/go.mod", "go.mod"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Workspaces) != 0 || !reflect.DeepEqual(got.Standalone, []string{"go.mod", "x/go.mod"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestReconcileGoWorkspacesRejects(t *testing.T) {
	modules := []string{"a/go.mod", "b/go.mod"}
	use := func(w string, u ...string) []GoWorkspaceUse { return []GoWorkspaceUse{{Workspace: w, Uses: u}} }
	cases := []struct {
		name     string
		frozen   []string
		observed []GoWorkspaceUse
		modules  []string
		want     string
	}{
		{"unknown workspace", []string{"go.work"}, use("x/go.work", "a/go.mod"), modules, "unknown"},
		{"missing workspace", []string{"go.work", "x/go.work"}, use("go.work", "a/go.mod"), modules, "missing observed"},
		{"duplicate observed", []string{"go.work"}, append(use("go.work", "a/go.mod"), use("go.work", "b/go.mod")...), modules, "duplicate"},
		{"duplicate frozen", []string{"go.work", "go.work"}, nil, modules, "duplicate"},
		{"duplicate module", []string{"go.work"}, use("go.work", "a/go.mod"), []string{"a/go.mod", "a/go.mod"}, "duplicate"},
		{"duplicate use", []string{"go.work"}, use("go.work", "a/go.mod", "a/go.mod"), modules, "duplicate"},
		{"unresolved use", []string{"go.work"}, use("go.work", "c/go.mod"), modules, "unresolved"},
		{"empty uses", []string{"go.work"}, use("go.work"), modules, "no uses"},
		{"escaping use", []string{"go.work"}, use("go.work", "../a/go.mod"), modules, "escaping"},
		{"absolute use", []string{"go.work"}, use("go.work", "/a/go.mod"), modules, "absolute"},
		{"unclean use", []string{"go.work"}, use("go.work", "a/./go.mod"), modules, "unclean"},
		{"directory use", []string{"go.work"}, use("go.work", "a"), modules, "not a go.mod"},
		{"empty use", []string{"go.work"}, use("go.work", ""), modules, "empty"},
		{"unsafe frozen", []string{"../go.work"}, nil, modules, "escaping"},
		{"wrong frozen name", []string{"a/go.mod"}, nil, modules, "not a go.work"},
		{"wrong module name", []string{"go.work"}, nil, []string{"a/go.sum"}, "not a go.mod"},
		{"unsafe module", []string{"go.work"}, nil, []string{"a\x00/go.mod"}, "NUL"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ReconcileGoWorkspaces(c.frozen, c.observed, c.modules)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want containing %q", err, c.want)
			}
		})
	}
}
