package gatetools

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestLibParseScalar(t *testing.T) {
	cases := []struct {
		in   string
		want any
		err  bool
	}{
		{"true", true, false},
		{"false", false, false},
		{"null", nil, false},
		{"~", nil, false},
		{"12", int64(12), false},
		{"-3", int64(-3), false},
		{`"a: b"`, "a: b", false},
		{`'it''s'`, "it's", false},
		{"plain text", "plain text", false},
		{"[a, b]", []any{"a", "b"}, false},
		{"[]", []any{}, false},
		{"[a, [b, c]]", []any{"a", []any{"b", "c"}}, false},
		{"'unterminated", nil, true},
		{"[a, b", nil, true},
		{"key: value", nil, true},
		{"trailing:", nil, true},
		{"has #hash", nil, true},
		{`"unterminated`, nil, true},
	}
	for _, c := range cases {
		got, err := LibParseScalar(c.in)
		if (err != nil) != c.err {
			t.Errorf("LibParseScalar(%q) error = %v, want error %v", c.in, err, c.err)
			continue
		}
		if !c.err && !DeepEqual(got, c.want) {
			t.Errorf("LibParseScalar(%q) = %#v, want %#v", c.in, got, c.want)
		}
	}
}

func TestLibParseYAML(t *testing.T) {
	good := "name: x\nmetadata:\n  legion:\n    domain: core\n    triggers: [a, b]\nflag: true\n"
	m, err := LibParseYAML(good)
	if err != nil {
		t.Fatal(err)
	}
	legion := ctMap(ctMap(m["metadata"])["legion"])
	if legion["domain"] != "core" || !genStrListIs(legion["triggers"], []string{"a", "b"}) || m["flag"] != true {
		t.Fatalf("parsed = %#v", m)
	}
	for _, bad := range []string{"a: 1\na: 2\n", "a:\tb\n", "not a key line\n", "a: [x\n"} {
		if _, err := LibParseYAML(bad); err == nil {
			t.Errorf("LibParseYAML(%q) must fail", bad)
		}
	}
	back, err := LibParseYAML("a:\n  b: 1\nc: 2\n")
	if err != nil || ctMap(back["a"])["b"] != int64(1) || back["c"] != int64(2) {
		t.Fatalf("dedent handling: %#v %v", back, err)
	}
}

const sampleSkill = `---
name: example
description: A short description.
metadata:
  legion:
    domain: core
    tier: always
    version: 1.0.1
    effects: [source-read]
    host_requirements: []
    phone_capable: false
---
Body text.
`

func TestLibCheckSkillMutations(t *testing.T) {
	known := map[string]bool{"lg-verify": true}
	if v, fm := LibCheckSkill(sampleSkill, "example", "library", known); len(v) != 0 || fm == nil {
		t.Fatalf("the sample must be valid: %v", v)
	}
	cases := []struct {
		name, old, new, rule string
	}{
		{"renamed", "name: example", "name: other", "C02-R01"},
		{"unknown key", "name: example", "kind: x\nname: example", "C02-R03"},
		{"bad domain", "domain: core", "domain: nope", "C02-R04"},
		{"bad tier", "tier: always", "tier: sometimes", "C02-R04"},
		{"alias without alias_of", "tier: always", "tier: alias", "C02-R07"},
		{"paths without a list", "tier: always", "tier: paths", "C02-R08"},
		{"user-only without disable", "tier: always", "tier: user-only", "C02-R09"},
		{"no version", "    version: 1.0.1\n", "", "C02-R12"},
		{"two part version", "version: 1.0.1", "version: 1.0", "C02-R12"},
		{"bad effect", "effects: [source-read]", "effects: [Source_Read]", "C02-R12"},
		{"phone with exec", "effects: [source-read]\n    host_requirements: []\n    phone_capable: false", "effects: [process-exec]\n    host_requirements: []\n    phone_capable: true", "C02-R14"},
	}
	for _, c := range cases {
		v, _ := LibCheckSkill(strings.Replace(sampleSkill, c.old, c.new, 1), "example", "library", known)
		found := false
		for _, item := range v {
			if item.Rule == c.rule {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: rule %s not reported in %v", c.name, c.rule, v)
		}
	}
	long := strings.Replace(sampleSkill, "A short description.", strings.Repeat("d", 201), 1)
	if v, _ := LibCheckSkill(long, "example", "library", known); len(v) == 0 || v[0].Rule != "C02-R05" && len(v) < 2 {
		t.Errorf("a description over 200 characters on an always skill must be reported: %v", v)
	}
	if v, _ := LibCheckSkill(sampleSkill, "example", "command", known); len(v) == 0 || v[0].Rule != "C02-R13" {
		t.Errorf("a command that carries a library key is refused: %v", v)
	}
	if v, _ := LibCheckSkill("no front matter\n", "example", "library", known); len(v) != 1 || v[0].Rule != "C02-R02" {
		t.Errorf("missing front matter: %v", v)
	}
}

func TestFilesDigestFormula(t *testing.T) {
	files := []LibFile{{Path: "b", Sha256: "2"}, {Path: "a", Sha256: "1"}}
	if got, want := LibFilesDigest(files), SHA256Text("a\x001\nb\x002\n"); got != want {
		t.Fatalf("digest %s, want %s", got, want)
	}
}

func TestNestedMethodRightsSurfaceOnOwningSkill(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"package.json":                                       `{"version": "2.3.4", "visibility": "public"}`,
		"library/core/example/SKILL.md":                      sampleSkill,
		"library/core/example/references/visual/RIGHTS.json": "{}",
	})
	_, warnings, errs := LibBuildManifest(dir, LibFlavorSkillLibrary, LibOptions{})
	if len(errs) != 0 || len(warnings) != 1 || warnings[0] != "example" {
		t.Fatalf("nested rights: warnings=%v errors=%v", warnings, errs)
	}
}

func TestBuildManifestOnTempLibrary(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"package.json":                      `{"version": "2.3.4", "visibility": "public"}`,
		"library/core/example/SKILL.md":     sampleSkill,
		"library/core/example/references/a": "ref\r\nline\r\n",
		"library/core/example/RIGHTS.json":  "{}",
		"library/_shared/doc.md":            "shared",
		"skills/oracle/SKILL.md":            "---\nname: oracle\ndescription: Command.\nmetadata:\n  legion:\n    domain: core\n    tier: always\n---\nBody.\n",
		"bin/lg-extra":                      "#!/bin/sh\n",
	})
	manifest, warnings, errs := LibBuildManifest(dir, LibFlavorSkillLibrary, LibOptions{})
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	if len(warnings) != 1 || warnings[0] != "example" {
		t.Fatalf("warnings = %v", warnings)
	}
	pkg := manifest.vals["package"].(*OMap)
	if pkg.Str("version") != "2.3.4" || pkg.Str("visibility") != "public" {
		t.Fatalf("package = %#v", pkg)
	}
	skills := manifest.vals["skills"].([]any)
	entry := skills[0].(*OMap)
	files := entry.vals["files"].([]any)
	if len(files) != 3 {
		t.Fatalf("files = %d", len(files))
	}
	var paths []string
	for _, f := range files {
		paths = append(paths, f.(*OMap).Str("path"))
	}
	if !sort.StringsAreSorted(paths) {
		t.Fatalf("files are not sorted: %v", paths)
	}
	for _, f := range files {
		if fm := f.(*OMap); fm.Str("path") == "references/a" && fm.vals["size"] != 9 {
			t.Fatalf("CRLF must be normalized before hashing: size %v", fm.vals["size"])
		}
	}
	rendered := string(LibRender(manifest))
	if !strings.HasPrefix(rendered, "{\n  \"schema\": 1,\n  \"package\": {\n    \"kind\": \"skill-library\",") || !strings.HasSuffix(rendered, "}\n") {
		t.Fatalf("rendered manifest does not follow the json.dumps layout:\n%s", rendered[:120])
	}

	bad := t.TempDir()
	writeTree(t, bad, map[string]string{
		"library/core/example/SKILL.md": strings.Replace(sampleSkill, "name: example", "name: wrong", 1),
		"library/core/script/SKILL.md":  strings.Replace(sampleSkill, "name: example", "name: script", 1),
		"library/core/script/run.sh":    "#!/bin/sh\n",
		"library/nodomain/x/SKILL.md":   sampleSkill,
		"skills/notacommand/SKILL.md":   "---\nname: notacommand\n---\n",
	})
	_, _, errs = LibBuildManifest(bad, LibFlavorSkillLibrary, LibOptions{})
	joined := strings.Join(errs, "\n")
	for _, want := range []string{"C02-R01", "C02-R15 library/core/script holds the executable file run.sh", "C02-R10 library/nodomain is not a domain folder", "C02-R13 skills/notacommand is not an agent command"} {
		if !strings.Contains(joined, want) {
			t.Errorf("errors lack %q:\n%s", want, joined)
		}
	}
	if !sort.StringsAreSorted(errs) {
		t.Errorf("errors must be sorted: %v", errs)
	}
	_, _, errs = LibBuildManifest(t.TempDir(), LibFlavorSkillLibrary, LibOptions{})
	if len(errs) != 1 || errs[0] != "C02-R10 library/ does not exist" {
		t.Errorf("a tree with no library: %v", errs)
	}
}

func TestSkillManifestCommandWritesAndChecks(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"library/core/example/SKILL.md": sampleSkill})
	var out, errOut bytes.Buffer
	if code := SkillManifest(dir, []string{"--root", dir}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "(1 skills)") {
		t.Fatalf("write: %d %s %s", code, out.String(), errOut.String())
	}
	out.Reset()
	if code := SkillManifest(dir, []string{"--root", dir, "--check"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "library manifest ok (1 skills)") {
		t.Fatalf("check: %d %s %s", code, out.String(), errOut.String())
	}
	if err := os.WriteFile(filepath.Join(dir, "library", "manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	errOut.Reset()
	if code := SkillManifest(dir, []string{"--root", dir, "--check"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "library manifest is out of date") {
		t.Fatalf("a stale manifest must fail: %d %s", code, errOut.String())
	}
	if code := SkillManifest(dir, []string{"--visibility", "secret"}, &out, &errOut); code != 2 {
		t.Fatalf("a bad visibility must exit 2, got %d", code)
	}
}

func TestPackageTarballIsReproducible(t *testing.T) {
	members := []PackageMember{{"library/manifest.json", []byte("{}")}, {"library/a/SKILL.md", []byte("x")}}
	first, err := PackageTarball(members)
	if err != nil {
		t.Fatal(err)
	}
	second, err := PackageTarball(members)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatalf("two builds must be byte-identical: %v", err)
	}
}

func TestGenerateMatchesCheckedInFiles(t *testing.T) {
	repo := repoRootForTest(t)
	var previous any
	if data, ok := genCurrentBytes(repo, "adapters/catalog/manifest.json"); ok {
		parsed, err := ParseOrdered(string(data))
		if err != nil {
			t.Fatal(err)
		}
		previous = parsed
	}
	gen, err := Generate(repo, repo, previous, "")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(gen.Outputs) == 0 {
		t.Fatal("the generator produced no files")
	}
	tmp := t.TempDir()
	if err := WriteGenerated(tmp, gen.Outputs); err != nil {
		t.Fatal(err)
	}
	for _, rel := range sortedKeys(gen.Outputs) {
		want, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("%s: checked-in file unreadable: %v", rel, err)
			continue
		}
		got, err := os.ReadFile(filepath.Join(tmp, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: the Go generator output differs from the checked-in file", rel)
		}
	}
	if stale := genStaleFiles(repo, gen.Outputs); len(stale) != 0 {
		t.Errorf("stale generated files: %v", stale)
	}
}

func TestGenerateAdaptersCheckMode(t *testing.T) {
	repo := repoRootForTest(t)
	var out, errOut bytes.Buffer
	code := GenerateAdapters(repo, []string{"--check"}, &out, &errOut)
	if code != 0 || !strings.HasPrefix(out.String(), "generated files ok (") {
		t.Fatalf("--check: %d out %q err %q", code, out.String(), errOut.String())
	}
	if code := GenerateAdapters(repo, []string{"--bogus"}, &out, &errOut); code != 2 {
		t.Fatalf("an unknown flag must exit 2, got %d", code)
	}
	empty := t.TempDir()
	errOut.Reset()
	if code := GenerateAdapters(repo, []string{"--check", "--root", empty}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "C03-R01") {
		t.Fatalf("a root with no roster must fail: %d %s", code, errOut.String())
	}
}

func TestGenFillAndScalarSafe(t *testing.T) {
	values := map[string]any{"VERSION": "1.2.3", "LIST": []any{"a"}}
	order := []string{"VERSION", "LIST"}
	tpl := NewOMap("v", "@VERSION@", "s", "x-@VERSION@-y", "l", "@LIST@", "n", int64(1), "o", NewOMap("k", []any{"@VERSION@"}))
	got := DumpIndent(genFill(tpl, values, order), 2)
	for _, want := range []string{`"v": "1.2.3"`, `"s": "x-1.2.3-y"`, "\"l\": [\n    \"a\"\n  ]", `"n": 1`, "\"k\": [\n      \"1.2.3\"\n    ]"} {
		if !strings.Contains(got, want) {
			t.Errorf("fill lacks %q in\n%s", want, got)
		}
	}
	cases := map[string]bool{"plain": true, "has: colon": false, "ends:": false, "has #hash": false, "": false, `"quoted"`: false, "[list": false, "two\nlines": false}
	for in, want := range cases {
		if got := genScalarSafe(in); got != want {
			t.Errorf("genScalarSafe(%q) = %v, want %v", in, got, want)
		}
	}
}

// Pinning a library changes the lock, never the release the plugin names: the
// library has a version of its own.
func TestPinningALibraryKeepsTheReleaseVersion(t *testing.T) {
	repo := repoRootForTest(t)
	gen, err := Generate(repo, repo, nil, filepath.Join(repo, "skill-library"))
	if err != nil {
		t.Fatal(err)
	}
	var plugin struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(gen.Outputs[".claude-plugin/plugin.json"], &plugin); err != nil {
		t.Fatal(err)
	}
	if want := LibFlavorTools.ReleaseVersion(repo); plugin.Version != want || want == "" {
		t.Fatalf("plugin version %q, release %q", plugin.Version, want)
	}
}
