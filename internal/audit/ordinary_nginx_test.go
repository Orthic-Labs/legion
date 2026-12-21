package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNginxFrozenConfigurationAndIncludes(t *testing.T) {
	for _, c := range []struct {
		name, rule, gap string
		servers         int
	}{
		{"quoted", "", "", 1}, {"static-only", "", "", 1}, {"split-servers", "", "", 3},
		{"private-cache-good", "", "", 1}, {"header-merge", "", "", 1},
		{"header-broken", "header-inheritance-loss", "", 1}, {"request-id", "request-id-propagation", "", 1},
		{"private-cache-bad", "cache-private-shared", "", 1}, {"alias-bad", "alias-path-mismatch", "", 1},
		{"forwarded", "forwarded-host-trust", "", 1}, {"unknown-module", "", "module-semantics-unverified", 1},
		{"include-cycle", "", "cycle-or-depth", 1}, {"include-escape", "", "unresolved-include", 1},
		{"variable-target", "", "dynamic-upstream", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", "legacy", "nginx-assurance", c.name))); err != nil {
				t.Fatal(err)
			}
			in := toolPlanInput{Root: root, Has: map[string]bool{}, digests: map[string]string{}, observed: map[string]any{}}
			for _, f := range frozenOf(t, root).Files {
				in.Paths = append(in.Paths, f.Path)
				in.Has[f.Path] = true
				in.digests[f.Path] = f.Digest
			}
			found, gaps, ran := inspectNginx(in)
			if !ran || in.observed["servers"] != c.servers {
				t.Fatalf("missing server context: %v %v", in.observed, gaps)
			}
			if (c.gap == "" && len(gaps) != 0) || !strings.Contains(strings.Join(gaps, ","), c.gap) {
				t.Fatalf("gaps %v", gaps)
			}
			if c.rule == "" {
				if len(found) > 0 {
					t.Fatalf("unexpected findings %v", found)
				}
				return
			}
			for _, f := range found {
				if f.Title == c.rule {
					return
				}
			}
			t.Fatalf("missing %s in %v", c.rule, found)
		})
	}
}
