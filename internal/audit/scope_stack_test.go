package audit

import (
	"slices"
	"testing"
)

type monorepoCase struct {
	path string
	want []string
}

func monorepoCases() []monorepoCase {
	return []monorepoCase{
		{"go.mod", []string{"go.modules"}},
		{"services/go/go.mod", []string{"go.modules", "go.nested"}},
		{"services/go/cmd/main.go", []string{"go.sources"}},
		{"services/go/internal/x_test.go", []string{"go.sources"}},
		{"tools/gen/go.mod", []string{"go.modules", "go.nested"}},
		{"services/api/app/main.py", []string{"python"}},
		{"services/api/pyproject.toml", []string{"python"}},
		{"services/api/requirements-dev.txt", []string{"python"}},
		{"apps/web/package.json", []string{"node"}},
		{"apps/web/pnpm-lock.yaml", []string{"node"}},
		{"apps/web/tsconfig.json", []string{"typescript"}},
		{"apps/web/src/App.tsx", []string{"typescript", "react.jsx_tsx"}},
		{"apps/web/src/legacy.jsx", []string{"javascript", "react.jsx_tsx"}},
		{"apps/web/src/index.js", []string{"javascript"}},
		{"apps/web/node_modules/pkg/index.js", []string{"javascript", "flags.vendor"}},
		{"apps/desktop/src-tauri/tauri.conf.json", []string{"tauri"}},
		{"apps/desktop/src-tauri/capabilities/default.json", []string{"tauri"}},
		{"apps/desktop/src-tauri/Cargo.toml", []string{"rust"}},
		{"apps/desktop/src-tauri/src/main.rs", []string{"rust"}},
		{"Cargo.toml", []string{"rust"}},
		{"db/schema.sql", []string{"sql"}},
		{".github/workflows/ci.yml", []string{"workflows", "flags.hidden"}},
		{"Makefile", []string{"unclassified"}},
		{"README.md", []string{"unclassified"}},
		{"apps/web/src/styles.css", []string{"unclassified"}},
		{"apps/web/src/vue/Widget.vue", []string{"unclassified"}},
		{"docs/architecture/notes.md", []string{"unclassified"}},
		{"scripts/deploy.sh", []string{"unclassified"}},
		{"services/api/static/index.html", []string{"unclassified"}},
	}
}

func bucketsOf(s Scope, p string) []string {
	named := []struct {
		name  string
		items []string
	}{
		{"unclassified", s.Unclassified},
		{"go.modules", s.Go.Modules},
		{"go.workspaces", s.Go.Workspaces},
		{"go.sources", s.Go.Sources},
		{"go.nested", s.Go.NestedModules},
		{"go.standalone", s.Go.StandaloneModules},
		{"python", s.Stacks.Python},
		{"javascript", s.Stacks.JavaScript},
		{"typescript", s.Stacks.TypeScript},
		{"node", s.Stacks.Node},
		{"react.jsx_tsx", s.Stacks.React.JSXTSX},
		{"react.confirmed", s.Stacks.React.Confirmed},
		{"tauri", s.Stacks.Tauri},
		{"rust", s.Stacks.Rust},
		{"sql", s.Stacks.SQL},
		{"workflows", s.Stacks.Workflows},
		{"flags.vendor", s.Flags.Vendor},
		{"flags.fixtures", s.Flags.Fixtures},
		{"flags.hidden", s.Flags.Hidden},
		{"flags.nonportable", s.Flags.Nonportable},
	}
	var got []string
	for _, n := range named {
		if slices.Contains(n.items, p) {
			got = append(got, n.name)
		}
	}
	return got
}

func TestClassifyNestedCrossLanguageMonorepo(t *testing.T) {
	cases := monorepoCases()
	paths := make([]string, 0, len(cases))
	for _, c := range cases {
		paths = append(paths, c.path)
	}
	s := mustClassify(t, paths...)
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			if got := bucketsOf(s, c.path); !slices.Equal(got, c.want) {
				t.Errorf("buckets = %q, want %q", got, c.want)
			}
		})
	}
	if s.Total != len(cases) {
		t.Errorf("total = %d, want %d", s.Total, len(cases))
	}
	if s.Classified != len(cases)-7 {
		t.Errorf("classified = %d, want %d", s.Classified, len(cases)-7)
	}
	eq(t, "unclassified", s.Unclassified,
		"Makefile", "README.md", "apps/web/src/styles.css", "apps/web/src/vue/Widget.vue",
		"docs/architecture/notes.md", "scripts/deploy.sh", "services/api/static/index.html")
	eq(t, "nested", s.Go.NestedModules, "services/go/go.mod", "tools/gen/go.mod")
	eq(t, "standalone", s.Go.StandaloneModules)
	eq(t, "nonportable", s.Flags.Nonportable)
}
