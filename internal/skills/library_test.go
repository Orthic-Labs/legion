package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type libFile struct {
	rel  string
	data []byte
}

func fixtureSkill(id, domain string) []byte {
	return []byte("---\nname: " + id + "\ndescription: Demo skill.\nmetadata:\n  legion:\n    domain: " + domain + "\n    tier: always\n    version: 1.0.1\n    effects: [source-read]\n    host_requirements: []\n    phone_capable: false\n---\nbody\n")
}
func defaultLibFiles(id string) []libFile {
	return []libFile{
		{"SKILL.md", fixtureSkill(id, "core")},
		{"agents/a.md", []byte("line\r\nline\r\n")},
		{"assets/b.bin", []byte{0, 1, 2, '\r', '\n'}},
	}
}

func testNormalize(data []byte) []byte {
	probe := data
	if len(probe) > 8000 {
		probe = probe[:8000]
	}
	for _, b := range probe {
		if b == 0 {
			return data
		}
	}
	return []byte(strings.ReplaceAll(string(data), "\r\n", "\n"))
}

func testDigest(files []LibraryFile) string {
	sorted := append([]LibraryFile(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	var b strings.Builder
	for _, f := range sorted {
		b.WriteString(f.Path + "\x00" + f.SHA256 + "\n")
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func addSkill(t *testing.T, root, domain, id string, files []libFile) LibrarySkill {
	t.Helper()
	s := LibrarySkill{ID: id, Version: "1.0.1", Path: "library/" + domain + "/" + id, Domain: domain}
	for _, f := range files {
		if f.rel == "SKILL.md" && string(f.data) == string(fixtureSkill(id, "core")) {
			f.data = fixtureSkill(id, domain)
		}
		abs := filepath.Join(root, "library", domain, id, filepath.FromSlash(f.rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, f.data, 0o644); err != nil {
			t.Fatal(err)
		}
		norm := testNormalize(f.data)
		sum := sha256.Sum256(norm)
		s.Files = append(s.Files, LibraryFile{Path: f.rel, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(norm))})
	}
	s.Digest = testDigest(s.Files)
	return s
}

func writeManifest(t *testing.T, root string, skills ...LibrarySkill) {
	t.Helper()
	entries := make([]map[string]any, 0, len(skills))
	for _, s := range skills {
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var entry map[string]any
		if err := json.Unmarshal(data, &entry); err != nil {
			t.Fatal(err)
		}
		entry["tier"] = "always"
		entry["description"] = "Demo skill."
		entry["phone_capable"] = false
		entry["disable_model_invocation"] = false
		entry["effects"] = []string{"source-read"}
		for _, key := range []string{"paths", "roles", "triggers", "host_requirements"} {
			entry[key] = []string{}
		}
		entries = append(entries, entry)
	}
	m := map[string]any{"schema": 1, "package": json.RawMessage("{" + identityPkgOK + "}"), "compat": json.RawMessage("{" + identityCompatOK + "}"), "skills": entries}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "library"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "library", "manifest.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func newLib(t *testing.T) (string, LibrarySkill) {
	t.Helper()
	root := t.TempDir()
	s := addSkill(t, root, "core", "alpha", defaultLibFiles("alpha"))
	writeManifest(t, root, s)
	return root, s
}

func wantProblem(t *testing.T, err error, sub string) {
	t.Helper()
	var le *LibraryError
	if !errors.As(err, &le) {
		t.Fatalf("error = %v, want LibraryError containing %q", err, sub)
	}
	if !strings.Contains(le.Error(), sub) {
		t.Fatalf("error %q does not contain %q", le.Error(), sub)
	}
}

func TestVerifyLibraryRealSkillLibrary(t *testing.T) {
	report, err := VerifyLibrary("../../skill-library")
	if err != nil {
		t.Fatalf("VerifyLibrary: %v", err)
	}
	if report.Skills != 45 {
		t.Fatalf("skills = %d, want 45", report.Skills)
	}
	if report.Files < report.Skills || report.Bytes <= 0 {
		t.Fatalf("implausible report %+v", report)
	}
}

func TestVerifyLibraryAcceptsNormalizedTextAndRawBinary(t *testing.T) {
	root, s := newLib(t)
	if s.Files[1].Size != 10 || s.Files[2].Size != 5 {
		t.Fatalf("fixture sizes = %d, %d, want 10, 5", s.Files[1].Size, s.Files[2].Size)
	}
	raw := sha256.Sum256([]byte("line\r\nline\r\n"))
	if s.Files[1].SHA256 == hex.EncodeToString(raw[:]) {
		t.Fatal("fixture hash was not normalized")
	}
	report, err := VerifyLibrary(root)
	if err != nil {
		t.Fatalf("VerifyLibrary: %v", err)
	}
	if report != (LibraryReport{Skills: 1, Files: 3, Bytes: int64(len(fixtureSkill("alpha", "core"))) + 15}) {
		t.Fatalf("report = %+v", report)
	}
}

func TestLibraryKnownVectors(t *testing.T) {
	sum := sha256.Sum256(libraryNormalize([]byte("abc")))
	if got := hex.EncodeToString(sum[:]); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("sha256(abc) = %s", got)
	}
	if got := string(libraryNormalize([]byte("a\r\nb\rc\r\n"))); got != "a\nb\rc\n" {
		t.Fatalf("normalized = %q", got)
	}
	late := []byte("x\r\n" + strings.Repeat("a", 8000) + "\x00")
	if got := libraryNormalize(late); len(got) != len(late)-1 {
		t.Fatalf("NUL after the 8000 byte probe must still normalize, len %d want %d", len(got), len(late)-1)
	}
}

func TestVerifyLibraryAdverseCases(t *testing.T) {
	zeros := strings.Repeat("0", 64)
	cases := []struct {
		name   string
		mutate func(t *testing.T, root string, s *LibrarySkill)
		want   string
	}{
		{"wrong sha", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[0].SHA256 = zeros }, "sha256 mismatch"},
		{"raw crlf hash", func(t *testing.T, _ string, s *LibrarySkill) {
			sum := sha256.Sum256([]byte("line\r\nline\r\n"))
			s.Files[1].SHA256 = hex.EncodeToString(sum[:])
			s.Files[1].Size = 12
		}, "sha256 mismatch"},
		{"wrong size", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[0].Size++ }, "size mismatch"},
		{"wrong digest", func(t *testing.T, _ string, s *LibrarySkill) { s.Digest = zeros }, "digest mismatch"},
		{"uppercase digest", func(t *testing.T, _ string, s *LibrarySkill) { s.Digest = strings.ToUpper(s.Digest) }, "digest is not lowercase"},
		{"missing file", func(t *testing.T, root string, s *LibrarySkill) {
			if err := os.Remove(filepath.Join(root, "library", "core", "alpha", "agents", "a.md")); err != nil {
				t.Fatal(err)
			}
		}, "declared file missing agents/a.md"},
		{"undeclared file", func(t *testing.T, root string, s *LibrarySkill) {
			if err := os.WriteFile(filepath.Join(root, "library", "core", "alpha", "extra.md"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, "undeclared file extra.md"},
		{"undeclared nested file", func(t *testing.T, root string, s *LibrarySkill) {
			dir := filepath.Join(root, "library", "core", "alpha", "deep", "er")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "x.md"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, "undeclared file deep/er/x.md"},
		{"duplicate file", func(t *testing.T, _ string, s *LibrarySkill) { s.Files = append(s.Files, s.Files[0]) }, "duplicate declared file SKILL.md"},
		{"SKILL.md not declared", func(t *testing.T, _ string, s *LibrarySkill) { s.Files = s.Files[1:] }, "SKILL.md not declared"},
		{"traversal", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[0].Path = "../x.md" }, "unsafe path"},
		{"inner traversal", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[0].Path = "a/../SKILL.md" }, "unsafe path"},
		{"bare parent segment", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[1].Path = ".." }, "unsafe path"},
		{"trailing parent segment", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[1].Path = "agents/.." }, "unsafe path"},
		{"bare dot", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[1].Path = "." }, "unsafe path"},
		{"empty path", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[1].Path = "" }, "unsafe path"},
		{"empty segment", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[1].Path = "agents//a.md" }, "unsafe path"},
		{"trailing slash", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[1].Path = "agents/" }, "unsafe path"},
		{"inner dot segment", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[1].Path = "agents/./a.md" }, "unsafe path"},
		{"control character", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[1].Path = "agents/a\n.md" }, "unsafe path"},
		{"absolute", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[0].Path = "/etc/passwd" }, "unsafe path"},
		{"drive path", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[0].Path = "C:/x.md" }, "unsafe path"},
		{"backslash", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[1].Path = `agents\a.md` }, "unsafe path"},
		{"dot segment", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[1].Path = "./agents/a.md" }, "unsafe path"},
		{"skill path mismatch", func(t *testing.T, _ string, s *LibrarySkill) { s.Path = "library/core/other" }, "must be"},
		{"skill path traversal", func(t *testing.T, _ string, s *LibrarySkill) { s.Path = "library/core/../core/alpha" }, "must be"},
		{"unknown domain", func(t *testing.T, _ string, s *LibrarySkill) { s.Domain = "misc"; s.Path = "library/misc/alpha" }, "unknown domain"},
		{"bad version", func(t *testing.T, _ string, s *LibrarySkill) { s.Version = "1.0" }, "MAJOR.MINOR.PATCH"},
		{"ignored name declared", func(t *testing.T, _ string, s *LibrarySkill) { s.Files[1].Path = ".DS_Store" }, "excluded by scan rules"},
		{"undeclared skill directory", func(t *testing.T, root string, s *LibrarySkill) {
			dir := filepath.Join(root, "library", "core", "ghost")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, "library/core/ghost: undeclared skill directory"},
		{"executable outside assets", func(t *testing.T, root string, s *LibrarySkill) {
			writeLibFile(t, filepath.Join(root, "library", "core", "alpha", "run.sh"), "x")
		}, "executable file run.sh outside assets/"},
		{"nested executable outside assets", func(t *testing.T, root string, s *LibrarySkill) {
			writeLibFile(t, filepath.Join(root, "library", "core", "alpha", "scripts", "x.PS1.py"), "x")
		}, "executable file scripts/x.PS1.py outside assets/"},
		{"shared executable", func(t *testing.T, root string, s *LibrarySkill) {
			writeLibFile(t, filepath.Join(root, "library", "_shared", "tool.py"), "x")
		}, "library/_shared: executable file tool.py outside assets/"},
		{"shared nested executable", func(t *testing.T, root string, s *LibrarySkill) {
			writeLibFile(t, filepath.Join(root, "library", "_shared", "lib", "tool.mjs"), "x")
		}, "library/_shared: executable file lib/tool.mjs outside assets/"},
		{"top level executable", func(t *testing.T, root string, s *LibrarySkill) {
			writeLibFile(t, filepath.Join(root, "library", "run.cmd"), "x")
		}, "library/run.cmd: executable file"},
		{"domain level executable", func(t *testing.T, root string, s *LibrarySkill) {
			writeLibFile(t, filepath.Join(root, "library", "core", "run.ts"), "x")
		}, "library/core/run.ts: executable file"},
		{"unknown library directory", func(t *testing.T, root string, s *LibrarySkill) {
			if err := os.MkdirAll(filepath.Join(root, "library", "misc"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "not a domain directory"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root, s := newLib(t)
			c.mutate(t, root, &s)
			writeManifest(t, root, s)
			_, err := VerifyLibrary(root)
			wantProblem(t, err, c.want)
		})
	}
}

func writeLibFile(t *testing.T, abs, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyLibraryAcceptsLegitimateSupportContent(t *testing.T) {
	root := t.TempDir()
	files := append(defaultLibFiles("alpha"), libFile{"assets/tool.py", []byte("print()\n")}, libFile{"deep/assets/run.sh", []byte("x\n")}, libFile{".py", []byte("dotfile\n")})
	writeManifest(t, root, addSkill(t, root, "core", "alpha", files))
	lib := filepath.Join(root, "library")
	writeLibFile(t, filepath.Join(lib, "README.md"), "x")
	writeLibFile(t, filepath.Join(lib, "core", "NOTES.md"), "x")
	writeLibFile(t, filepath.Join(lib, "_shared", "notes.md"), "x")
	writeLibFile(t, filepath.Join(lib, "_shared", "assets", "helper.py"), "x")
	writeLibFile(t, filepath.Join(lib, "_shared", "__pycache__", "m.py"), "x")
	writeLibFile(t, filepath.Join(lib, "_shared", "m.pyc"), "x")
	if _, err := VerifyLibrary(root); err != nil {
		t.Fatalf("VerifyLibrary: %v", err)
	}
}

func TestVerifyLibraryRejectsSymlinkInShared(t *testing.T) {
	root, _ := newLib(t)
	outside := filepath.Join(t.TempDir(), "outside.md")
	writeLibFile(t, outside, "secret")
	shared := filepath.Join(root, "library", "_shared")
	writeLibFile(t, filepath.Join(shared, "ok.md"), "x")
	if err := os.Symlink(outside, filepath.Join(shared, "link.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := VerifyLibrary(root)
	wantProblem(t, err, "library/_shared: symbolic link link.md")

	if err := os.Remove(filepath.Join(shared, "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(shared, "linkdir")); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	_, err = VerifyLibrary(root)
	wantProblem(t, err, "library/_shared: symbolic link linkdir")
}

func TestVerifyLibraryRejectsSymlinkedRoot(t *testing.T) {
	real, _ := newLib(t)
	link := filepath.Join(t.TempDir(), "skill-library")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, root := range []string{link, link + string(filepath.Separator)} {
		report, err := VerifyLibrary(root)
		if err == nil || !strings.Contains(err.Error(), "library root") || !strings.Contains(err.Error(), "symbolic link") {
			t.Fatalf("root %q error = %v, want root symbolic link rejection", root, err)
		}
		if report != (LibraryReport{}) {
			t.Fatalf("report = %+v, want empty", report)
		}
	}
}

func TestVerifyLibraryIgnoresScanExclusions(t *testing.T) {
	root, _ := newLib(t)
	dir := filepath.Join(root, "library", "core", "alpha")
	for rel, body := range map[string]string{
		".DS_Store":                 "x",
		"Thumbs.db":                 "x",
		"mod.pyc":                   "x",
		"__pycache__/m.cpython.pyc": "x",
		"__pycache__/notes.txt":     "x",
	} {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := VerifyLibrary(root); err != nil {
		t.Fatalf("VerifyLibrary: %v", err)
	}
}

func TestVerifyLibraryRejectsDuplicateAndUnsortedSkills(t *testing.T) {
	root := t.TempDir()
	a := addSkill(t, root, "core", "alpha", defaultLibFiles("alpha"))
	b := addSkill(t, root, "writing", "beta", defaultLibFiles("beta"))

	writeManifest(t, root, a, a, b)
	_, err := VerifyLibrary(root)
	wantProblem(t, err, `duplicate skill id "alpha"`)

	writeManifest(t, root, b, a)
	_, err = VerifyLibrary(root)
	wantProblem(t, err, "not sorted by id")

	dup := b
	dup.ID = "gamma"
	dup.Path = b.Path
	writeManifest(t, root, a, b, dup)
	_, err = VerifyLibrary(root)
	wantProblem(t, err, `duplicate skill path "library/writing/beta"`)

	writeManifest(t, root, a, b)
	if _, err := VerifyLibrary(root); err != nil {
		t.Fatalf("two valid skills: %v", err)
	}
}

func TestVerifyLibraryRejectsSymlinks(t *testing.T) {
	root, _ := newLib(t)
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "library", "core", "alpha")
	if err := os.Symlink(outside, filepath.Join(dir, "link.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := VerifyLibrary(root)
	wantProblem(t, err, "symbolic link link.md")

	if err := os.Remove(filepath.Join(dir, "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(dir, "linkdir")); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	_, err = VerifyLibrary(root)
	wantProblem(t, err, "symbolic link linkdir")
}

func TestVerifyLibraryRejectsSymlinkedSkillDirectory(t *testing.T) {
	root, _ := newLib(t)
	real := filepath.Join(root, "library", "core", "alpha")
	moved := filepath.Join(root, "library", "core", "alpha-real")
	if err := os.Rename(real, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, real); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := VerifyLibrary(root)
	wantProblem(t, err, "symbolic link")
}

func TestVerifyLibraryRejectsSymlinkedLibraryParent(t *testing.T) {
	real, _ := newLib(t)
	root := t.TempDir()
	if err := os.Symlink(filepath.Join(real, "library"), filepath.Join(root, "library")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	report, err := VerifyLibrary(root)
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("error = %v, want symbolic link rejection", err)
	}
	if report != (LibraryReport{}) {
		t.Fatalf("report = %+v, want empty", report)
	}
}

func TestVerifyLibraryRejectsSymlinkedManifest(t *testing.T) {
	root, _ := newLib(t)
	manifest := filepath.Join(root, "library", "manifest.json")
	moved := filepath.Join(root, "manifest-real.json")
	if err := os.Rename(manifest, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, manifest); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := VerifyLibrary(root); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("error = %v, want regular file rejection", err)
	}
}

func TestVerifyLibraryRejectsLibraryFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "library"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyLibrary(root); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("error = %v, want directory rejection", err)
	}
}

func TestSafeLibraryRel(t *testing.T) {
	for _, p := range []string{"SKILL.md", "a/b.md", "assets/x.bin", "a.b/c"} {
		if !safeLibraryRel(p) {
			t.Errorf("safeLibraryRel(%q) = false, want true", p)
		}
	}
	for _, p := range []string{"", ".", "..", "../a", "a/..", "a/../b", "/a", "a/", "a//b", "./a", "a/./b", `a\b`, "C:/a", "a\x00b", "a\x7f"} {
		if safeLibraryRel(p) {
			t.Errorf("safeLibraryRel(%q) = true, want false", p)
		}
	}
}

func TestVerifyLibraryManifestFailures(t *testing.T) {
	if _, err := VerifyLibrary(""); err == nil {
		t.Fatal("empty root must fail")
	}
	if _, err := VerifyLibrary(t.TempDir()); err == nil {
		t.Fatal("missing manifest must fail")
	}

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "library"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "library", "manifest.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyLibrary(root); err == nil || !strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("bad JSON error = %v", err)
	}

	root, s := newLib(t)
	m := libraryManifest{Schema: 2, Package: libraryPackage{Kind: "other"}, Skills: []LibrarySkill{s}}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "library", "manifest.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = VerifyLibrary(root)
	wantProblem(t, err, "schema 2")
	wantProblem(t, err, `package: kind "other"`)

	root = t.TempDir()
	writeManifest(t, root)
	_, err = VerifyLibrary(root)
	wantProblem(t, err, "no skills declared")
}

func TestVerifyLibraryRejectsEntryDrift(t *testing.T) {
	root, _ := newLib(t)
	p := filepath.Join(root, "library", "manifest.json")
	original, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ old, new, key string }{
		{`"tier": "always"`, `"tier": "paths"`, "tier"},
		{`"phone_capable": false`, `"phone_capable": null`, "phone_capable"},
		{`"description": "Demo skill."`, `"description": "Foreign."`, "description"},
	} {
		data := strings.Replace(string(original), tc.old, tc.new, 1)
		if data == string(original) {
			t.Fatal("fixture missing " + tc.key)
		}
		if err := os.WriteFile(p, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
		_, err = VerifyLibrary(root)
		wantProblem(t, err, tc.key)
	}
}
