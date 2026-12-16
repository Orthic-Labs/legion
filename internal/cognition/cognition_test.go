package cognition

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func copyTree(t *testing.T, name string) string {
	t.Helper()
	src := filepath.Join("testdata", name)
	dst := filepath.Join(t.TempDir(), name)
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func write(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func real(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func dep(t *testing.T, ix Index, eco, name string) Dep {
	t.Helper()
	for _, d := range ix.Deps {
		if d.Ecosystem == eco && d.Name == name {
			return d
		}
	}
	t.Fatalf("no %s dep %s in %+v", eco, name, ix.Deps)
	return Dep{}
}

func TestResolve(t *testing.T) {
	tmp := t.TempDir()
	modcache := mkdir(t, tmp, "mod", "github.com", "go-chi", "chi")
	mkdir(t, modcache, "v5@v5.0.12")
	modcache = filepath.Join(tmp, "mod")
	cargoHome := tmp + "/cargo"
	axumSrc := mkdir(t, cargoHome, "registry", "src", "index.crates.io-abc", "axum-0.7.5")
	mkdir(t, cargoHome, "registry", "src", "index.crates.io-abc", "axum-0.7.5-extra")

	goRoot := copyTree(t, "gorepo")
	cargoRoot := copyTree(t, "cargows")
	npmRoot := copyTree(t, "npmrepo")
	pnpmRoot := copyTree(t, "pnpmrepo")
	noLock := copyTree(t, "cargows")
	if err := os.Remove(filepath.Join(noLock, "Cargo.lock")); err != nil {
		t.Fatal(err)
	}
	bigLock := copyTree(t, "cargows")
	write(t, filepath.Join(bigLock, "Cargo.lock"), strings.Repeat("# padding\n", 500000))
	vendorRoot := copyTree(t, "gorepo")
	mkdir(t, vendorRoot, "vendor", "github.com", "spf13", "cobra")

	mkdir(t, npmRoot, "node_modules", "express")
	write(t, filepath.Join(npmRoot, "node_modules", "express", "package.json"), `{"name":"express","version":"4.17.1"}`)
	mkdir(t, npmRoot, "node_modules", "zod")
	write(t, filepath.Join(npmRoot, "node_modules", "zod", "package.json"), `{"name":"zod","version":"3.22.4"}`)
	mkdir(t, pnpmRoot, "node_modules", "react")
	write(t, filepath.Join(pnpmRoot, "node_modules", "react", "package.json"), `{"name":"react","version":"18.2.0"}`)

	env := Env{Home: filepath.Join(tmp, "home"), GoModCache: modcache, CargoHome: cargoHome}
	chiSrc := filepath.Join(modcache, "github.com", "go-chi", "chi", "v5@v5.0.12")

	cases := []struct {
		name string
		root string
		eco  string
		dep  string
		want Dep
	}{
		{"go installed", goRoot, "go", "github.com/go-chi/chi/v5", Dep{Version: "v5.0.12", From: "go.mod", Source: chiSrc}},
		{"go escaped path not installed", goRoot, "go", "github.com/Masterminds/semver/v3", Dep{Version: "v3.2.1", From: "go.mod"}},
		{"go local replace", goRoot, "go", "example.com/localdep", Dep{Version: "v0.0.0", From: "go.mod", Source: filepath.Join(goRoot, "third_party", "localdep")}},
		{"go vendor", vendorRoot, "go", "github.com/spf13/cobra", Dep{Version: "v1.8.0", From: "go.mod", Source: filepath.Join(vendorRoot, "vendor", "github.com", "spf13", "cobra")}},
		{"cargo installed", cargoRoot, "cargo", "axum", Dep{Version: "0.7.5", From: "Cargo.lock", Source: axumSrc}},
		{"cargo not installed", cargoRoot, "cargo", "tokio", Dep{Version: "1.38.0", From: "Cargo.lock"}},
		{"cargo workspace requirement narrows", cargoRoot, "cargo", "rand", Dep{Version: "0.8.5", From: "Cargo.lock"}},
		{"cargo rename", cargoRoot, "cargo", "hyper", Dep{Alias: "web-sys-x", Version: "1.3.1", From: "Cargo.lock"}},
		{"cargo dev dependency", cargoRoot, "cargo", "tower", Dep{Version: "0.4.13", From: "Cargo.lock"}},
		{"cargo target dependency", cargoRoot, "cargo", "nix", Dep{Version: "0.28.0", From: "Cargo.lock"}},
		{"cargo dependency subtable", cargoRoot, "cargo", "reqwest", Dep{Version: "0.12.4", From: "Cargo.lock"}},
		{"cargo member dotted workspace key", cargoRoot, "cargo", "serde_json", Dep{Version: "1.0.117", From: "Cargo.lock"}},
		{"cargo ambiguous", cargoRoot, "cargo", "itoa", Dep{}},
		{"cargo no lockfile", noLock, "cargo", "axum", Dep{}},
		{"cargo oversized lockfile", bigLock, "cargo", "axum", Dep{}},
		{"npm mismatch", npmRoot, "npm", "express", Dep{Version: "4.18.2", From: "package-lock.json", Source: real(t, filepath.Join(npmRoot, "node_modules", "express")), Installed: "4.17.1"}},
		{"npm match", npmRoot, "npm", "zod", Dep{Version: "3.22.4", From: "package-lock.json", Source: real(t, filepath.Join(npmRoot, "node_modules", "zod"))}},
		{"npm scoped not installed", npmRoot, "npm", "@scope/pkg", Dep{Version: "1.2.0", From: "package-lock.json"}},
		{"npm not in lockfile", npmRoot, "npm", "lodash", Dep{}},
		{"pnpm installed", pnpmRoot, "npm", "react", Dep{Version: "18.2.0", From: "pnpm-lock.yaml", Source: real(t, filepath.Join(pnpmRoot, "node_modules", "react"))}},
		{"pnpm peer suffix and scope", pnpmRoot, "npm", "@tanstack/react-query", Dep{Version: "5.40.0", From: "pnpm-lock.yaml"}},
		{"pnpm dev dependency", pnpmRoot, "npm", "typescript", Dep{Version: "5.4.5", From: "pnpm-lock.yaml"}},
		{"pnpm other importer ignored", pnpmRoot, "npm", "left-pad", Dep{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ix := BuildIndex(c.root, env)
			got := dep(t, ix, c.eco, c.dep)
			c.want.Name, c.want.Ecosystem = c.dep, c.eco
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %+v want %+v", got, c.want)
			}
		})
	}

	ix := BuildIndex(goRoot, env)
	for _, d := range ix.Deps {
		if d.Name == "golang.org/x/text" {
			t.Fatalf("indirect dependency listed: %+v", d)
		}
	}
	ix = BuildIndex(cargoRoot, env)
	for _, d := range ix.Deps {
		if d.Name == "core-lib" || d.Name == "fake" {
			t.Fatalf("workspace member or string content listed: %+v", d)
		}
	}
	for i := 1; i < len(ix.Deps); i++ {
		a, b := ix.Deps[i-1], ix.Deps[i]
		if a.Ecosystem > b.Ecosystem || (a.Ecosystem == b.Ecosystem && a.Name > b.Name) {
			t.Fatalf("deps not sorted: %s %s", a.Name, b.Name)
		}
	}
	if ix.Key == "" || ix.Key != IndexKey(cargoRoot) {
		t.Fatalf("key %q", ix.Key)
	}
	before := IndexKey(cargoRoot)
	write(t, filepath.Join(cargoRoot, "Cargo.lock"), "version = 3\n")
	if IndexKey(cargoRoot) == before {
		t.Fatal("key unchanged after lockfile change")
	}

	got := parsePnpm("lockfileVersion: 5.4\n\ndependencies:\n  react: 18.2.0_react@18\n  link-dep: link:../x\n\npackages:\n  /react/18.2.0:\n    dev: false\n")
	if want := (map[string]string{"react": "18.2.0", "link-dep": ""}); !reflect.DeepEqual(got, want) {
		t.Fatalf("pnpm v5: %v", got)
	}
	e := EnvFromOS()
	if e.Home == "" {
		t.Fatal("no home")
	}
	if got := (Env{Home: "/h"}).modCache(); got != filepath.Join("/h", "go", "pkg", "mod") {
		t.Fatalf("modcache %q", got)
	}
}

func testIndex() Index {
	return Index{Deps: []Dep{
		{Name: "github.com/go-chi/chi/v5", Ecosystem: "go", Version: "v5.0.12", From: "go.mod"},
		{Name: "github.com/spf13/cobra", Ecosystem: "go", Version: "v1.8.0", From: "go.mod"},
		{Name: "axum", Ecosystem: "cargo", Version: "0.7.5", From: "Cargo.lock", Source: "/reg/axum-0.7.5"},
		{Name: "hyper", Alias: "web-sys-x", Ecosystem: "cargo", Version: "1.3.1", From: "Cargo.lock"},
		{Name: "tokio", Ecosystem: "cargo", Version: "1.38.0", From: "Cargo.lock"},
		{Name: "serde-json", Ecosystem: "cargo"},
		{Name: "express", Ecosystem: "npm", Version: "4.18.2", From: "package-lock.json", Source: "/nm/express", Installed: "4.17.1"},
		{Name: "zod", Ecosystem: "npm", Version: "3.22.4", From: "package-lock.json"},
		{Name: "@scope/pkg", Ecosystem: "npm", Version: "1.2.0", From: "package-lock.json"},
	}}
}

func names(deps []Dep) []string {
	var out []string
	for _, d := range deps {
		out = append(out, d.Name)
	}
	return out
}

func TestTriggers(t *testing.T) {
	ix := testIndex()

	named := []struct {
		prompt string
		want   []string
	}{
		{"upgrade axum to 0.8", []string{"axum"}},
		{"Bump Express and zod please", []string{"express", "zod"}},
		{"what changed in tokio 1.38.0?", []string{"tokio"}},
		{"migrate from cobra to something else", []string{"github.com/spf13/cobra"}},
		{"chi v5.0.12 is it breaking", nil},
		{"upgrade chi/v5 now", nil},
		{"latest github.com/go-chi/chi/v5", []string{"github.com/go-chi/chi/v5"}},
		{"upgrade @scope/pkg", []string{"@scope/pkg"}},
		{"upgrade web-sys-x", []string{"hyper"}},
		{"explain how axum routing works", nil},
		{"upgrade the build pipeline to 2.0", nil},
		{"bump axum-core", nil},
		{"upgrade taxumx", nil},
		{"upgrade cobra.", []string{"github.com/spf13/cobra"}},
	}
	for _, c := range named {
		if got := names(ix.Named(c.prompt)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Named(%q) = %v want %v", c.prompt, got, c.want)
		}
	}

	imported := []struct {
		rel, text string
		want      []string
	}{
		{"main.go", "import (\n\t\"fmt\"\n\tchimw \"github.com/go-chi/chi/v5/middleware\"\n)\n", []string{"github.com/go-chi/chi/v5"}},
		{"cmd/x.go", "import \"github.com/spf13/cobra\"\n", []string{"github.com/spf13/cobra"}},
		{"main.go", "import \"github.com/go-chi/chi\"\n", nil},
		{"main.go", "x := \"github.com/spf13/cobra\" + y\n", nil},
		{"src/lib.rs", "use axum::{routing::get, Router};\nuse std::io;\npub use tokio::sync;\nextern crate serde_json;\n", []string{"axum", "tokio", "serde-json"}},
		{"src/lib.rs", "use web_sys_x::Body;\n", []string{"hyper"}},
		{"app.ts", "import express from 'express';\nimport { z } from \"zod/v4\";\nconst p = require('@scope/pkg/sub');\nconst m = await import('./local');\n", []string{"express", "zod", "@scope/pkg"}},
		{"app.mjs", "import 'zod';\n", []string{"zod"}},
		{"app.jsx", "import fs from 'node:fs';\n", nil},
		{"notes.md", "use axum::Router;\nimport x from 'express'\n", nil},
	}
	for _, c := range imported {
		if got := names(ix.Imported(c.rel, c.text)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Imported(%q, %q) = %v want %v", c.rel, c.text, got, c.want)
		}
	}

	for rel, want := range map[string]bool{
		"go.mod": true, "go.sum": true, "Cargo.toml": true, "crates/a/Cargo.lock": true,
		"web/package.json": true, "package-lock.json": true, "a/b/pnpm-lock.yaml": true,
		"main.go": false, "go.mod.bak": false, "package.json5": false,
	} {
		if IsManifest(rel) != want {
			t.Errorf("IsManifest(%q) != %v", rel, want)
		}
	}

	lines := []struct {
		d      Dep
		symbol string
		want   string
	}{
		{ix.Deps[2], "", "legion ground: axum 0.7.5 (Cargo.lock); installed source /reg/axum-0.7.5. Read the interface there, or the docs for this version, before the next edit that uses it."},
		{ix.Deps[4], "", "legion ground: tokio 1.38.0 (Cargo.lock); its source is not installed on this machine. Read the docs for this version before the next edit that uses it."},
		{ix.Deps[6], "", "legion ground: express lockfile 4.18.2 (package-lock.json), installed 4.17.1; installed source /nm/express. Read the interface there, or the docs for this version, before the next edit that uses it."},
		{ix.Deps[5], "", "legion ground: serde-json: version not resolved. Find the version in use before the next edit that uses it."},
		{ix.Deps[2], "axum::Server", "legion ground: axum 0.7.5 (Cargo.lock); installed source /reg/axum-0.7.5. Read the interface there, or the docs for this version, before the next edit that uses it. The failure names axum::Server; the version or interface in use is a possible cause, not a diagnosis."},
	}
	for _, c := range lines {
		got := Line(c.d, c.symbol)
		if got != c.want || strings.ContainsAny(got, "\n\r") {
			t.Errorf("Line:\n got %q\nwant %q", got, c.want)
		}
	}
}

func TestFailures(t *testing.T) {
	ix := testIndex()
	want := map[string]struct{ name, symbol string }{
		"go-undefined":            {"github.com/go-chi/chi/v5", "chi.NewMux"},
		"go-undefined-type":       {"github.com/go-chi/chi/v5", "mux.Foo"},
		"go-not-enough-arguments": {"github.com/go-chi/chi/v5", "chi.Walk"},
		"go-too-many-arguments":   {"github.com/go-chi/chi/v5", "chi.Walk"},
		"go-no-required-module":   {"github.com/go-chi/chi/v5", "github.com/go-chi/chi/v5/middleware"},
		"rust-E0599":              {"axum", "serve"},
		"rust-E0432":              {"axum", "axum::Server"},
		"rust-E0433":              {"axum", "axum::Server"},
		"rust-E0425":              {"tokio", "tokio::spawn_blocking_x"},
		"rust-E0061":              {"tokio", "tokio::time::timeout"},
		"typescript-TS2339":       {"express", "foo"},
		"typescript-TS2305":       {"express", "Foo"},
		"typescript-TS2307":       {"zod", "zod"},
		"typescript-TS2554":       {"zod", "params"},
		"python-AttributeError":   {"", ""},
		"python-ImportError":      {"", ""},
	}
	sigs := Signatures()
	if len(sigs) != len(want) {
		t.Fatalf("%d signatures, %d fixtures expected", len(sigs), len(want))
	}
	for _, s := range sigs {
		key := s.Lang + "-" + s.Code
		w, ok := want[key]
		if !ok {
			t.Fatalf("signature %s has no expectation", key)
		}
		data, err := os.ReadFile(filepath.Join("testdata", "failures", key+".txt"))
		if err != nil {
			t.Fatalf("signature %s has no fixture: %v", key, err)
		}
		hits := scanSignatures(string(data))
		if len(hits) == 0 {
			t.Fatalf("%s: fixture does not match its signature", key)
		}
		exampleHits := scanSignatures(s.Example)
		if len(exampleHits) == 0 {
			t.Fatalf("%s: example does not match its signature", key)
		}
		d, sym, ok := ix.Failure(string(data))
		if w.name == "" {
			if ok {
				t.Fatalf("%s: expected silence, got %s %s", key, d.Name, sym)
			}
			if hits[0].group("sym") != "fetch" || hits[0].group("mod") != "requests" {
				t.Fatalf("%s: extraction %v", key, hits[0].m)
			}
			continue
		}
		if !ok || d.Name != w.name || sym != w.symbol {
			t.Fatalf("%s: got %q %q %v want %q %q", key, d.Name, sym, ok, w.name, w.symbol)
		}
		line := Line(d, sym)
		if !strings.HasSuffix(line, "The failure names "+sym+"; the version or interface in use is a possible cause, not a diagnosis.") {
			t.Fatalf("%s: line %q", key, line)
		}
	}

	own, err := os.ReadFile(filepath.Join("testdata", "failures", "own-code.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(scanSignatures(string(own))) < 5 {
		t.Fatal("own-code fixture should be API-shaped")
	}
	if d, sym, ok := ix.Failure(string(own)); ok {
		t.Fatalf("own code produced %s %s", d.Name, sym)
	}

	ambiguous := Index{Deps: []Dep{
		{Name: "github.com/a/log", Ecosystem: "go"},
		{Name: "github.com/b/log", Ecosystem: "go"},
	}}
	if _, _, ok := ambiguous.Failure("./x.go:1:1: undefined: log.Fatalx"); ok {
		t.Fatal("two candidates must give no result")
	}
	if _, _, ok := (Index{}).Failure("anything"); ok {
		t.Fatal("empty index")
	}
}
