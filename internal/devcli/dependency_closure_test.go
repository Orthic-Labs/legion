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
