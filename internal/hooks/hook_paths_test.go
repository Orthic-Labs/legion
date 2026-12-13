package hooks

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFnmatchFollowsPython(t *testing.T) {
	cases := []struct {
		name, pattern string
		want          bool
	}{
		{"a/b/c.go", "*.go", true}, // * crosses "/", unlike path.Match
		{"a/b/c.go", "a/*.go", true},
		{"c.go", "?.go", true},
		{"cc.go", "?.go", false},
		{"x", "[!a]", true},
		{"a", "[!a]", false},
		{"b", "[a-c]", true},
		{"[", "[", true}, // an unclosed bracket is a literal
		{"a.b", "a.b", true},
		{"axb", "a.b", false}, // the dot is literal
	}
	for _, tc := range cases {
		if got := hgFnmatchCase(tc.name, tc.pattern); got != tc.want {
			t.Errorf("fnmatchcase(%q, %q) = %v, want %v", tc.name, tc.pattern, got, tc.want)
		}
	}
}

func TestGlobMatchUsesLastSegmentWithoutSlash(t *testing.T) {
	if !hgGlobMatch("deep/dir/.env", ".env") {
		t.Fatal("a pattern without a slash matches the last segment")
	}
	if hgGlobMatch("deep/dir/.env", "dir/.env.x") {
		t.Fatal("a pattern with a slash matches the whole path")
	}
	if !hgGlobMatch("docs/guide.md", "docs/*") {
		t.Fatal("docs/* must match docs/guide.md")
	}
}

func TestProtectedPolicyPrefixes(t *testing.T) {
	for rel, want := range map[string]bool{
		".legion/state/x.json":  true,
		".legion/config.json":   true,
		".legion/tasks":         true,
		".legion/plans/a.md":    false,
		"src/.legion/state/x":   false,
		".legion/config.json.x": false,
	} {
		if got := hgProtectedPolicy(rel); got != want {
			t.Errorf("hgProtectedPolicy(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestPathStateClassifiesRepositoryPaths(t *testing.T) {
	proj := t.TempDir()
	cfg := DefaultHookConfig()
	for _, tc := range []struct{ path, want string }{
		{".env", "protected"},
		{"keys/server.pem", "protected"},
		{".legion/tasks/t.json", "policy"},
		{".legion/config.json", "policy"},
		{"src/a.go", ""},
		{filepath.Join(proj, "src", "a.go"), ""},
		{"../outside.txt", "external"},
	} {
		got, rel := hgPathState(tc.path, proj, cfg)
		if got != tc.want {
			t.Errorf("hgPathState(%q) = %q (rel %q), want %q", tc.path, got, rel, tc.want)
		}
	}
	if got, rel := hgPathState("src/a.go", proj, cfg); got != "" || rel != "src/a.go" {
		t.Fatalf("an ordinary path returns its relative text: %q %q", got, rel)
	}
	if got, _ := hgPathState("src/a.go", "", cfg); got != "external" {
		t.Fatalf("with no project root nothing is inside it, got %q", got)
	}
}

func TestPathStateTraversalInsideProject(t *testing.T) {
	proj := t.TempDir()
	cfg := DefaultHookConfig()
	got, rel := hgPathState("src/../.legion/state/x", proj, cfg)
	if got != "policy" || rel != ".legion/state/x" {
		t.Fatalf("a .. segment must not hide a protected path: %q %q", got, rel)
	}
}

func TestPathStateFrozenAndAuthorised(t *testing.T) {
	proj := t.TempDir()
	cfg := DefaultHookConfig()
	frozen := `{"frozen":[{"path":"gen/*","kind":"generated","why":"it is generated","except":["gen/keep.go"]}]}`
	if err := os.WriteFile(filepath.Join(proj, "frozen-paths.json"), []byte(frozen), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, rel := hgPathState("gen/a.go", proj, cfg); got != "frozen" || rel != "gen/a.go" {
		t.Fatalf("frozen path: %q %q", got, rel)
	}
	if got, _ := hgPathState("gen/keep.go", proj, cfg); got != "" {
		t.Fatalf("an except glob must release the path, got %q", got)
	}
	expired := `{"authorisations":[{"paths":["gen/*"],"by":"owner","words":"yes","where":"chat","until":"2000-01-01"}]}`
	if err := os.WriteFile(filepath.Join(proj, "frozen-authorisations.json"), []byte(expired), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := hgPathState("gen/a.go", proj, cfg); got != "frozen" {
		t.Fatalf("an expired authorisation must not release the path, got %q", got)
	}
	current := `{"authorisations":[{"paths":["gen/*"],"by":"owner","words":"yes","where":"chat","until":"2999-01-01"}]}`
	if err := os.WriteFile(filepath.Join(proj, "frozen-authorisations.json"), []byte(current), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := hgPathState("gen/a.go", proj, cfg); got != "" {
		t.Fatalf("a current authorisation releases the path, got %q", got)
	}
	incomplete := `{"authorisations":[{"paths":["gen/*"],"by":"owner","until":"2999-01-01"}]}`
	if err := os.WriteFile(filepath.Join(proj, "frozen-authorisations.json"), []byte(incomplete), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := hgPathState("gen/a.go", proj, cfg); got != "frozen" {
		t.Fatalf("an authorisation missing its words must not count, got %q", got)
	}
}

func TestFrozenListThatDoesNotParseFreezesOnlyItself(t *testing.T) {
	proj := t.TempDir()
	if err := os.WriteFile(filepath.Join(proj, "frozen-paths.json"), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultHookConfig()
	if got, _ := hgPathState("frozen-paths.json", proj, cfg); got != "frozen" {
		t.Fatalf("the list itself must stay frozen, got %q", got)
	}
	if got, _ := hgPathState("src/a.go", proj, cfg); got != "" {
		t.Fatalf("other paths must stay editable, got %q", got)
	}
}

func TestPathStateUserLegionDirectoryIsPolicy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	proj := t.TempDir()
	got, _ := hgPathState(filepath.Join(home, ".legion", "state", "user.db"), proj, DefaultHookConfig())
	if got != "policy" {
		t.Fatalf("the user's ~/.legion directory is protected, got %q", got)
	}
}

func TestPathStateSymlinkOutOfProjectIsEscape(t *testing.T) {
	proj, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(proj, "link")); err != nil {
		t.Skipf("cannot create a symbolic link here: %v", err)
	}
	got, _ := hgPathState("link/new.txt", proj, DefaultHookConfig())
	if got != "escape" {
		t.Fatalf("a link out of the repository must be an escape, got %q", got)
	}
}
