package audit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestHistoricalSourceRowsRetainEveryFamilyAndUnknownLanguage(t *testing.T) {
	root := repoFixture(t, map[string]string{
		"sub/main.cc": "int main() {}\n", "doc.md": "# Test\n", "lib/a.rb": "x = 3\n", "b.php": "<?php echo 2;\n",
		"tools/a.lua": "return 1\n", "ui/view.tsx": "const x = 'example'\n", "platform/h.hh": "// header\n",
	})
	files := frozenOf(t, root)
	all := map[string]bool{"code.c-family": true, "code.php-ruby": true, "generic.source-accounting": true, "native.family-suite": true}
	result := RunToolTable(context.Background(), root, files, ToolTableOptions{Applicable: all})
	for id, n := range map[string]int{"code.c-family": 2, "code.php-ruby": 2, "native.family-suite": 5, "generic.source-accounting": 6} {
		o := result.Outcomes[id]
		if !o.Active || len(o.Gaps) == 0 || o.Evidence == "" || len(result.Outputs[o.Evidence]) == 0 {
			t.Errorf("%s lost obligations: %+v", id, o)
			continue
		}
		var doc struct {
			Observations struct{ ExpectedInputs []string }
		}
		if err := json.Unmarshal(result.Outputs[o.Evidence], &doc); err != nil || len(doc.Observations.ExpectedInputs) != n {
			t.Errorf("%s inputs = %q, want %d, err %v", id, doc.Observations.ExpectedInputs, n, err)
		}
		if id == "generic.source-accounting" && !slices.Contains(o.Gaps, "missing-language-provider:lua") {
			t.Errorf("lost unknown source extension: %v", o.Gaps)
		}
	}
}

func TestNativePhaseFloorPreservesEachFamilyAndNestedProjects(t *testing.T) {
	root := repoFixture(t, map[string]string{
		"package.json":     `{"scripts":{"test":"not-executed","build":"not-executed"}}`,
		"ui/package.json":  `{"scripts":{"check":"not-executed","test:unit":"not-executed","lint":"not-executed"}}`,
		"bad/package.json": "{",
	})
	in := toolPlanInput{Root: root, Has: map[string]bool{}}
	for _, p := range []string{"package.json", "ui/package.json", "bad/package.json", "svc/pyproject.toml", "other/pyproject.toml", "mac/Package.swift", "jvm/gradlew", "jvm/app/build.gradle.kts", "jvm2/pom.xml", "web/composer.json", "ruby/Gemfile", "ruby/Rakefile", "old/Makefile", "beam/rebar.config"} {
		in.Has[p] = true
	}
	want := map[string]string{
		"app.ts": "test,build", "ui/src/app.ts": "types,lint,test", "bad/x.js": "unreadable-package-manifest",
		"svc/server.py": "compile,test", "svc/tests/test_server.py": "compile,test", "other/init.py": "compile",
		"lib.rs": "metadata,check,clippy,test", "mac/a.swift": "build,test", "ios/A.swift": "typecheck",
		"init.ps1": "syntax", "run.sh": "syntax", "jvm/app/main.kt": "build,test", "jvm2/App.java": "verify",
		"lib.cs": "restore,build,test", "web/index.php": "composer-validate,syntax", "main.go": "test,vet",
		"src/a.cpp": "build", "old/a.c": "build-plan", "ruby/a.rb": "syntax,test", "lib.dart": "analyze,test",
		"main.ex": "compile,test", "beam/main.erl": "test",
	}
	var paths []string
	for p := range want {
		paths = append(paths, p)
	}
	got := nativePhaseFloor(in, paths)
	for p, phases := range want {
		if strings.Join(got[p], ",") != phases {
			t.Errorf("%s requires %s, got %v", p, phases, got[p])
		}
	}
}

func TestNativeEvidenceBindsPhaseFamilyAndCompileDatabase(t *testing.T) {
	root := repoFixture(t, map[string]string{"app.php": "<?php echo 2;\n", "lib.rb": "a = 1\n", "app.cpp": "int main() {}\n", "compile_commands.json": `[{"directory":".","file":"app.cpp","arguments":["clang++","-c","app.cpp"]}]`})
	files := frozenOf(t, root)
	hashes := map[string]string{}
	for _, f := range files.Files {
		hashes[f.Path] = f.Digest
	}
	zero := 0
	result := func(lang, phase, file string) targetResult {
		return targetResult{ID: lang + "-" + phase, Tool: "checker", Version: "1", Target: "app", Variant: "debug", Configuration: "cfg", Phase: phase, Framework: lang, Status: "complete", TestStatus: "pass", Command: []string{"checker"}, ExitCode: &zero, Inputs: map[string]string{file: hashes[file]}, Diagnostics: []targetDiagnostic{}}
	}
	run := func(id string, results []targetResult) ToolOutcome {
		t.Helper()
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "audit"), 0700); err != nil {
			t.Fatal(err)
		}
		doc := targetReport{SchemaVersion: 1, Kind: "legion-target-report", Check: id, Commit: "c", Tree: "t", Workspace: "app", Results: results}
		for _, r := range results {
			doc.Required = append(doc.Required, r.ID)
		}
		b, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		name := "audit/" + id + ".json"
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
		g := GateFacts{Tree: "t", commit: "c", reads: map[string][]string{"app": {"."}}, Workspaces: map[string]GateWorkspace{"app": {}}, reports: map[string][]gateReport{id: {{folder: dir, path: name, digest: bytesDigest(b), workspace: "app", step: "build:1"}}}}
		return RunToolTable(context.Background(), root, files, ToolTableOptions{Applicable: map[string]bool{id: true}, Gate: g}).Outcomes[id]
	}
	require := func(id string, data []targetResult, want bool) {
		t.Helper()
		o := run(id, data)
		if !o.Active || o.Evidence == "" || (len(o.Gaps) == 0) != want {
			t.Fatalf("%s want complete %t: %+v", id, want, o)
		}
	}
	var php []targetResult
	for _, p := range []string{"package", "type", "test", "security"} {
		php = append(php, result("language.php", p, "app.php"), result("language.ruby", p, "lib.rb"))
	}
	php = append(php, result("language.ruby", "ruby-lint", "lib.rb"))
	require("code.php-ruby", php, false)
	php = append(php, result("language.php", "lint", "app.php"))
	require("code.php-ruby", php, true)
	php[0].Inputs["app.php"] = strings.Repeat("0", 64)
	require("code.php-ruby", php, false)

	var cpp []targetResult
	for _, p := range []string{"compiler", "lint", "analyzer", "sanitizer", "test"} {
		cpp = append(cpp, result("language.c-cpp", p, "app.cpp"))
	}
	require("code.c-family", cpp, false)
	cpp[0].Inputs["compile_commands.json"] = hashes["compile_commands.json"]
	require("code.c-family", cpp, true)
	cpp[3].Variant = "different-configuration"
	require("code.c-family", cpp, false)
	cpp[3].Variant = "debug"
	cpp[3].TestStatus = "failed"
	require("code.c-family", cpp, false)

	native := []targetResult{result("language.c-cpp", "compile", "app.cpp"), result("language.php", "test", "app.php")}
	native[1].Inputs["lib.rb"] = hashes["lib.rb"]
	require("native.family-suite", native, false)
	native = append(native, result("language.ruby", "test", "lib.rb"))
	require("native.family-suite", native, false)
	native = append(native, result("language.c-cpp", "build", "app.cpp"), result("language.php", "syntax", "app.php"), result("language.ruby", "syntax", "lib.rb"))
	require("native.family-suite", native, true)
	native[5].Framework = "language.php"
	require("native.family-suite", native, false)
}
