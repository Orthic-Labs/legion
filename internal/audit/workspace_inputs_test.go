package audit

import (
	"slices"
	"testing"
)

func TestResolveGoWorkspaceUses(t *testing.T) {
	cases := []struct {
		name string
		ws   string
		dirs []string
		want []string
	}{
		{"root dot", "go.work", []string{"."}, []string{"go.mod"}},
		{"root children", "go.work", []string{"./foo", "bar/baz/", "./a/../b"}, []string{"foo/go.mod", "bar/baz/go.mod", "b/go.mod"}},
		{"nested sibling", "tools/go.work", []string{".", "./x", "../sibling"}, []string{"tools/go.mod", "tools/x/go.mod", "sibling/go.mod"}},
		{"nested to root", "tools/go.work", []string{".."}, []string{"go.mod"}},
		{"order kept", "go.work", []string{"z", "a"}, []string{"z/go.mod", "a/go.mod"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ResolveGoWorkspaceUses(c.ws, c.dirs)
			if err != nil {
				t.Fatal(err)
			}
			if got.Workspace != c.ws || !slices.Equal(got.Uses, c.want) {
				t.Fatalf("got %+v, want uses %v", got, c.want)
			}
		})
	}
}

func TestResolveGoWorkspaceUsesRejects(t *testing.T) {
	cases := []struct {
		name string
		ws   string
		dirs []string
	}{
		{"empty operand", "go.work", []string{""}},
		{"absolute", "go.work", []string{"/etc"}},
		{"escape root", "go.work", []string{".."}},
		{"escape deep", "go.work", []string{"a/../../x"}},
		{"escape nested", "tools/go.work", []string{"../../x"}},
		{"windows drive", "go.work", []string{`C:\foo`}},
		{"windows drive slash", "go.work", []string{"C:/foo"}},
		{"drive relative", "go.work", []string{"C:foo"}},
		{"backslash", "go.work", []string{`foo\bar`}},
		{"unc", "go.work", []string{`\\host\share`}},
		{"double slash", "go.work", []string{"//host/share"}},
		{"nul", "go.work", []string{"a\x00b"}},
		{"bad utf8", "go.work", []string{"a\xffb"}},
		{"duplicate", "go.work", []string{"foo", "./foo"}},
		{"duplicate dot", "tools/go.work", []string{".", "../tools"}},
		{"bad workspace name", "go.mod", []string{"."}},
		{"absolute workspace", "/go.work", []string{"."}},
		{"empty workspace", "", []string{"."}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, err := ResolveGoWorkspaceUses(c.ws, c.dirs); err == nil {
				t.Fatalf("got %+v, want error", got)
			}
		})
	}
}

func TestResolveGoWorkspaceUsesFeedsReconcile(t *testing.T) {
	use, err := ResolveGoWorkspaceUses("go.work", []string{".", "./sub"})
	if err != nil {
		t.Fatal(err)
	}
	report, err := ReconcileGoWorkspaces([]string{"go.work"}, []GoWorkspaceUse{use}, []string{"go.mod", "sub/go.mod", "other/go.mod"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(report.Workspaces[0].Modules, []string{"go.mod", "sub/go.mod"}) || !slices.Equal(report.Standalone, []string{"other/go.mod"}) {
		t.Fatalf("report %+v", report)
	}
}
