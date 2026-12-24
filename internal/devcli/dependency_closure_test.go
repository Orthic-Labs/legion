package devcli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeDependencies(t *testing.T, root, body string) {
	t.Helper()
	dir := filepath.Join(root, "skill-library", "library", "domain", "skill")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dependencies.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDependencyClosureSchemaVersion(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		want    int
		wantErr string
	}{
		{"schemaVersion 1 accepted", `{"schemaVersion":1,"kind":"legion-skill-dependencies","resources":[]}`, 0, ""},
		{"no schemaVersion accepted", `{"kind":"legion-skill-dependencies","resources":[]}`, 0, ""},
		{"schemaVersion 2 refused", `{"schemaVersion":2,"kind":"legion-skill-dependencies"}`, 1, "unsupported dependency schemaVersion 2"},
		{"schemaVersion string refused", `{"schemaVersion":"1","kind":"legion-skill-dependencies"}`, 1, "unsupported dependency schemaVersion"},
		{"snake_case still unknown", `{"schema_version":1,"kind":"legion-skill-dependencies"}`, 1, "unknown dependency field schema_version"},
		{"other field still unknown", `{"kind":"legion-skill-dependencies","extra":1}`, 1, "unknown dependency field extra"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeDependencies(t, root, tc.body)
			var out, errOut bytes.Buffer
			if got := dependencies(root, &out, &errOut); got != tc.want {
				t.Fatalf("exit %d, want %d; stderr %q", got, tc.want, errOut.String())
			}
			if tc.wantErr != "" && !strings.Contains(errOut.String(), tc.wantErr) {
				t.Fatalf("stderr %q does not contain %q", errOut.String(), tc.wantErr)
			}
		})
	}
}

func TestDependencyClosureComparesTheDeclarationWithTheFiles(t *testing.T) {
	const skill = "---\nname: skill\ndescription: d\nmetadata:\n  legion:\n    host_requirements: [okf]\n---\n\nRead `references/a.md` and `../../_shared/s.md`; write `docs/out.md`.\n"
	const all = `{"class":"PACKAGE_INTERNAL","path":"references/a.md"},{"class":"PACKAGE_INTERNAL","path":"../../_shared/s.md"},{"class":"HOST_CAPABILITY","capability":"okf"}`
	cases := []struct{ name, skill, resources, want string }{
		{"complete", skill, all, ""},
		{"a folder covers its files", skill, strings.Replace(all, "references/a.md", "references", 1), ""},
		{"an undeclared document", skill, strings.Replace(all, `{"class":"PACKAGE_INTERNAL","path":"references/a.md"},`, "", 1), `names "references/a.md", which dependencies.json does not declare`},
		{"a declared file that is gone", skill, all + `,{"class":"PACKAGE_INTERNAL","path":"references/gone.md"}`, `names "references/gone.md", which is not there`},
		{"a path out of the library", skill, all + `,{"class":"PACKAGE_INTERNAL","path":"../../../../README.md"}`, "leaves the skill library"},
		{"a named document that is gone", skill + "\nRead `references/none.md`.\n", all, `SKILL.md names "references/none.md", which is not there`},
		{"another host capability", strings.Replace(skill, "[okf]", "[]", 1), all, "declares the host capabilities [okf] and SKILL.md requires []"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeDependencies(t, root, `{"schemaVersion":1,"kind":"legion-skill-dependencies","resources":[`+c.resources+`]}`)
			library := filepath.Join(root, "skill-library", "library")
			for name, text := range map[string]string{"domain/skill/SKILL.md": c.skill, "domain/skill/references/a.md": "a\n", "_shared/s.md": "s\n"} {
				path := filepath.Join(library, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(root, "README.md"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			code := dependencies(root, &out, &errOut)
			if (code == 0) != (c.want == "") || !strings.Contains(errOut.String(), c.want) {
				t.Fatalf("exit %d, stderr %q, want %q", code, errOut.String(), c.want)
			}
		})
	}
}

func TestTheRealLibraryDeclaresItsDependencies(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := dependencies(filepath.Join("..", ".."), &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
}
