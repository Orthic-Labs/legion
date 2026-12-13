package audit

import "testing"

func TestInventoryDependenciesRecognisedManifests(t *testing.T) {
	cases := []struct {
		file, data string
		want       string
	}{
		{"package.json", `{"dependencies":{"z":"1","a":"1"},"devDependencies":{"a":"2"}}`, "a,z"},
		{"go.mod", "module x\nrequire (\n z.example/z v1\n a.example/a v1\n)", "a.example/a,z.example/z"},
		{"requirements.txt", "requests>=1\n-r other.txt\nflask==2", "flask,requests"},
		{"Package.swift", ".package(url: \"https://example.com/kit.git/\"), .product(name: \"Library\")", "Library,kit"},
		{"Cargo.toml", "[target.unix.dependencies.serde]\nversion = '1'\n[workspace.dependencies]\nhex.workspace = true", "hex,serde"},
		{"pyproject.toml", "[project]\ndependencies = [\"alpha[extra]\",\n 'beta>=1']\n[dependency-groups]\nx = [{include-group='dev'}]\n[tool.poetry.dependencies]\npython = '3.11'", "alpha,beta"},
		{"build.gradle", "implementation 'group:artifact:2'\nid 'g:p'", "group:artifact"},
		{"pubspec.yaml", "dependencies:\n# comment\n  flutter:\n    sdk: flutter\n  child: 1", "child,flutter"},
		{"unknown", "anything", ""},
	}
	for _, tc := range cases {
		got := inventoryDependencies(tc.file, []byte(tc.data))
		actual := ""
		for i, s := range got {
			if i > 0 {
				actual += ","
			}
			actual += s
		}
		if actual != tc.want {
			t.Errorf("%s: got %q, want %q", tc.file, actual, tc.want)
		}
	}
}

func TestInventoryDependenciesInvalidUTF8IsEmpty(t *testing.T) {
	if got := inventoryDependencies("package.json", []byte{'{', 0xff, '}'}); got == nil || len(got) != 0 {
		t.Fatalf("got %#v", got)
	}
}
