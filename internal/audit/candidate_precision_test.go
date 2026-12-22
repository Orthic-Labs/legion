package audit

import (
	"context"
	"go/build"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestSQLInterpolationNeedsAStatement(t *testing.T) {
	for text, want := range map[string]int{
		"if selection[f.Path] && format(x) {":                      0,
		"const msg = `updated ${count} rows`":                      0,
		"please select one: ${name}":                               0,
		"db.query(`SELECT * FROM users WHERE id = ${id}`)":         1,
		"db.query(`SELECT ${cols}\n FROM users`)":                  1,
		"cur.execute(f\"SELECT * FROM t WHERE id = {uid}\")":       1,
		"cur.execute(\"DELETE FROM t WHERE id = {}\".format(uid))": 1,
		"db.run('UPDATE users SET name = ' + input)":               1,
		"db.query('SELECT * FROM users WHERE id = ?', [id])":       0,
	} {
		var out []any
		dataSuiteSQL(text, "a.js", &out)
		if len(out) != want {
			t.Errorf("%q: %d candidates, want %d", text, len(out), want)
		}
	}
}

func TestReleaseDownloadNeedsAnArtifact(t *testing.T) {
	for text, want := range map[string]int{
		"fetch(`https://api.example.com/items`).then(r => r.json())":                  0,
		"const r = await fetch('https://example.com/tool.tar.gz'); writeFile(p, r)":   1,
		"curl -fsSLO https://example.com/tool":                                        1,
		"curl -fsSLO https://example.com/tool\necho \"$h  tool\" | sha256sum --check": 0,
	} {
		var out []any
		collectReleaseDownloadNoHash("get.js", text, &out)
		if len(out) != want {
			t.Errorf("%q: %d candidates, want %d", text, len(out), want)
		}
	}
	if infraRelease("config/source-manifest.json", "") || !infraRelease("package.json", "") {
		t.Error("JSON selection is wrong")
	}
}

func TestDeadCitationsAreFactsPerDocument(t *testing.T) {
	row := func(doc, target string) any {
		return map[string]any{"authority": doc, "claim": doc + " cites " + target, "line": 3}
	}
	got := deadCitations([]any{row("README.md", "a/b.go"), row("README.md", "c/d.go"), row("docs/plans/2026-12-14-x/P.md", "e/f.go")})
	if len(got) != 1 || got[0].Severity != "low" || !strings.Contains(got[0].Message, "a/b.go, c/d.go") {
		t.Fatalf("%+v", got)
	}
}

func TestDevelopmentOnlyPackageShipsNothing(t *testing.T) {
	root := t.TempDir()
	in := toolPlanInput{Root: root, Has: map[string]bool{}}
	for dir, text := range map[string]string{"dev": `{"devDependencies":{"x":"1"},"dependencies":{}}`, "ship": `{"dependencies":{"x":"1"}}`} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "package.json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		in.Has[dir+"/package.json"] = true
	}
	if in.shipsDependencies("dev") || !in.shipsDependencies("ship") || !in.shipsDependencies("absent") {
		t.Fatal("production dependencies misread")
	}
}

func TestStaleToolCopyDoesNotHideAWorkingOne(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts")
	}
	stale, good := t.TempDir(), t.TempDir()
	for dir, body := range map[string]string{stale: "exit 1", good: "exec fakeengine"} {
		if err := os.WriteFile(filepath.Join(dir, "fakescan"), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// The launcher finds its engine by name; the stale folder holds a broken one.
	for dir, body := range map[string]string{stale: "exit 1", good: "echo 1.2.3"} {
		if err := os.WriteFile(filepath.Join(dir, "fakeengine"), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", stale+string(os.PathListSeparator)+good+string(os.PathListSeparator)+os.Getenv("PATH"))
	if !ToolQualifiedOnPath(context.Background(), "fakescan") {
		t.Fatal("the working copy was not found")
	}
}

func TestSQLiteTimeoutRuleReadsCallsNotProse(t *testing.T) {
	for text, want := range map[string]int{
		"dispatch(sqlite)\n// before stores open (or while they close)": 0,
		"db = sqlite3.connect('app.db')":                                1,
		"sql.Open(\"sqlite\", path)":                                    1,
		"sql.Open(\"sqlite\", \":memory:\")":                            0,
		"sqlite3.connect('app.db', timeout=5)":                          0,
	} {
		var out []any
		dataSuiteSQLiteTimeout(text, "a.py", &out)
		if len(out) != want {
			t.Errorf("%q: %d candidates, want %d", text, len(out), want)
		}
	}
}

type fakeDownload string

func (f fakeDownload) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(f)))}, nil
}

func TestFetchedLinterMustMatchItsPin(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(key, home)
	}
	if _, err := FetchJSDistribution(t.Context(), JSLinterOxlint, &http.Client{Transport: fakeDownload("not the linter")}); err == nil || !strings.Contains(err.Error(), "does not match its pin") {
		t.Fatalf("accepted a wrong download: %v", err)
	}
	if got := CachedJSDistribution(JSLinterOxlint); got != "" {
		t.Fatalf("kept a rejected download at %s", got)
	}
}

func TestReviewSkipsSamplesBundlesAndRecords(t *testing.T) {
	for p, want := range map[string]string{
		"internal/a/testdata/x.go": skipSample, "web/app.min.js": skipBundle, "docs/provenance/old.md": skipRecord,
		"docs/plans/2026-12-14-x/P.md": skipRecord, "archive/tool.go": "", "db/2026-12-14-users.sql": "", "docs/guide.md": "", "a_test.go": "",
	} {
		if got := unreviewedReason(p); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
	if f := (FrozenFile{Skip: skipSample}); !f.readable() || (FrozenFile{Skip: "binary"}).readable() {
		t.Error("scanners must still read samples, and never binaries")
	}
}

func TestScannersFindTheGoModuleCache(t *testing.T) {
	t.Setenv("GOMODCACHE", "")
	want := "GOMODCACHE=" + filepath.Join(filepath.SplitList(build.Default.GOPATH)[0], "pkg", "mod")
	if env := scannerEnv(t.TempDir(), ""); !slices.Contains(env, want) {
		t.Fatalf("%s is not in the scanner environment", want)
	}
}
