package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const packageVariant = `{"module":"go.mod","goos":"linux","goarch":"amd64","tags":[],"cgo":false,"check":"build"}`

func packageInput(revision, digest, variant, imports, packages string) string {
	return `{"revision":"` + revision + `","treeDigest":"` + digest + `","variants":[{"variant":` + variant + `,"imports":` + imports + `,"packages":` + packages + `}]}`
}

func TestGoPackagesRequireAccompanyingFlags(t *testing.T) {
	tree := lsTreeOutput("100644 blob " + testBlob + "\tgo.mod")
	file := filepath.Join(t.TempDir(), "packages.json")
	if err := os.WriteFile(file, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{testRevision, "--go-packages", file}, {testRevision, "--go-packages", file, "--go-variants", file}, {testRevision, "--go-packages", file, "--go-requirements", file}} {
		if code, out, _ := runWith(t, args, bytes.NewReader(tree)); code != 2 || out != "" {
			t.Fatalf("args %v: code=%d output=%q", args, code, out)
		}
	}
}

func TestGoPackagesInventoryGapsAndBoundaries(t *testing.T) {
	tree := lsTreeOutput("100644 blob "+testBlob+"\tapp/main.go", "100644 blob "+testBlob+"\tgo.mod")
	baseCode, baseOut, _ := runWith(t, []string{testRevision}, bytes.NewReader(tree))
	if baseCode != 0 {
		t.Fatal("base inventory failed")
	}
	var base report
	if err := json.Unmarshal([]byte(baseOut), &base); err != nil || base.TreeDigest == "" {
		t.Fatalf("inventory: %v", err)
	}
	digestValue := base.TreeDigest
	dir := t.TempDir()
	variants, requirements := filepath.Join(dir, "variants"), filepath.Join(dir, "requirements")
	if err := os.WriteFile(variants, []byte(variantInput(packageVariant, variantObserved(testRevision, "ok"))), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(requirements, []byte(`[{"module":"go.mod","checks":["build"]}]`), 0600); err != nil {
		t.Fatal(err)
	}
	row := `{"variant":` + packageVariant + `,"imports":["app"],"packages":[{"ImportPath":"app"}]}`
	wrap := func(rows string) string {
		return `{"revision":"` + testRevision + `","treeDigest":"` + digestValue + `","variants":[` + rows + `]}`
	}
	cases := []struct {
		name, raw, want string
		code            int
	}{
		{"unbound package", wrap(row), "missing primary module identity", 0},
		{"consistent declarations", wrap(strings.Replace(row, `"ImportPath":"app"`, `"ImportPath":"app","Module":{"Main":true,"Path":"app","Dir":"/src","GoMod":"/src/go.mod"}`, 1)), "", 0},
		{"wrong module", wrap(strings.Replace(row, `"ImportPath":"app"`, `"ImportPath":"app","Module":{"Main":true,"Path":"other","Dir":"/src","GoMod":"/src/go.mod"}`, 1)), "contradicts", 0},
		{"duplicate row", wrap(row + "," + row), "", 2},
		{"omitted variant", wrap(""), "missing package observation", 0},
		{"wrong revision", strings.Replace(wrap(row), testRevision, strings.Repeat("0", 40), 1), "", 2},
		{"missing primary", packageInput(testRevision, digestValue, packageVariant, `["app"]`, `[]`), "missing", 0},
		{"failed dependency only", packageInput(testRevision, digestValue, packageVariant, `["app"]`, `[{"ImportPath":"dep","DepOnly":true,"DepsErrors":[{"Err":"private detail"}]}]`), "error", 0},
		{"wrong digest", packageInput(testRevision, "wrong", packageVariant, `["app"]`, `[{"ImportPath":"app"}]`), "", 2},
		{"wrong variant", packageInput(testRevision, digestValue, strings.Replace(packageVariant, "linux", "windows", 1), `["app"]`, `[{"ImportPath":"app"}]`), "", 2},
	}
	for _, tc := range cases {
		file := filepath.Join(dir, tc.name+".json")
		if err := os.WriteFile(file, []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		args := []string{testRevision, "--go-packages", file, "--go-variants", variants, "--go-requirements", requirements}
		code, out, errout := runWith(t, args, bytes.NewReader(tree))
		if code != tc.code {
			t.Fatalf("%s: code=%d stderr=%q", tc.name, code, errout)
		}
		if code == 2 {
			if out != "" || errout == "" {
				t.Fatalf("%s: invalid error output", tc.name)
			}
			continue
		}
		var result report
		if errout != "" || json.Unmarshal([]byte(out), &result) != nil || result.Claim != claimText || result.GoPackageGaps == nil {
			t.Fatalf("%s: invalid report %q %q", tc.name, out, errout)
		}
		gaps := *result.GoPackageGaps
		encoded, _ := json.Marshal(gaps)
		if (tc.want == "" && len(gaps) != 0) || !strings.Contains(string(encoded), tc.want) {
			t.Fatalf("%s: unexpected gaps: %+v", tc.name, gaps)
		}
		if strings.Contains(out, "private detail") || strings.Contains(out, `"Error"`) {
			t.Fatalf("%s leaked raw error: %s", tc.name, out)
		}
	}
}
