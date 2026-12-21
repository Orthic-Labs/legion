package audit

import (
	"encoding/json"
	"path"
	"strings"
)

// Native phases preserve the command obligations of the former family
// runner. Only the project owner executes them. A report can add obligations
// via its required matrix, but omitting a cell there cannot erase this floor.
func nativePhaseFloor(in toolPlanInput, files []string) map[string][]string {
	nearest := func(p string, names ...string) string {
		for dir := path.Dir(p); ; dir = path.Dir(dir) {
			for _, name := range names {
				if f := path.Join(dir, name); in.Has[f] {
					return f
				}
			}
			if dir == "." {
				return ""
			}
		}
	}
	pythonRoot := func(f string) string {
		return path.Dir(nearest(f, "pyproject.toml", "setup.py", "setup.cfg", "requirements.txt", "Pipfile"))
	}
	tests := map[string]bool{}
	for _, p := range files {
		if nativeFamily(p) != "language.python" {
			continue
		}
		parts := strings.Split(p, "/")
		for _, part := range parts {
			if part == "test" || part == "tests" || strings.HasPrefix(part, "test_") || strings.HasSuffix(part, "_test.py") {
				tests[pythonRoot(p)] = true
			}
		}
	}
	scripts := map[string][]string{}
	phases := func(f string) []string {
		switch nativeFamily(f) {
		case "language.javascript-typescript":
			pkg := nearest(f, "package.json")
			if list, ok := scripts[pkg]; ok {
				return list
			}
			// Script names alone determine requirements. Never run or retain bodies.
			list := []string{}
			if pkg != "" {
				raw, ok := in.text(pkg)
				var doc struct{ Scripts map[string]json.RawMessage }
				if !ok || json.Unmarshal([]byte(raw), &doc) != nil {
					list = append(list, "unreadable-package-manifest")
				} else {
					for _, aliases := range [][]string{{"types", "typecheck", "check"}, {"lint"}, {"test", "test:unit"}, {"build"}} {
						for _, name := range aliases {
							if _, declared := doc.Scripts[name]; declared {
								list = append(list, aliases[0])
								break
							}
						}
					}
				}
			}
			if len(list) == 0 {
				list = []string{"lint"}
			}
			scripts[pkg] = list
			return list
		case "language.python":
			if tests[pythonRoot(f)] {
				return []string{"compile", "test"}
			}
			return []string{"compile"}
		case "language.rust":
			return []string{"metadata", "check", "clippy", "test"}
		case "language.swift-objective-c":
			if nearest(f, "Package.swift") != "" {
				return []string{"build", "test"}
			}
			return []string{"typecheck"}
		case "language.shell-powershell":
			return []string{"syntax"}
		case "language.java-kotlin-scala":
			switch path.Base(nearest(f, "gradlew", "gradlew.bat", "mvnw", "mvnw.cmd", "pom.xml", "build.gradle", "build.gradle.kts")) {
			case "mvnw", "mvnw.cmd", "pom.xml":
				return []string{"verify"}
			case "gradlew", "gradlew.bat":
				return []string{"build", "test"}
			}
			if nearest(f, "gradlew", "gradlew.bat") != "" {
				return []string{"build", "test"}
			}
			return []string{"build"}
		case "language.dotnet":
			return []string{"restore", "build", "test"}
		case "language.php":
			if nearest(f, "composer.json") != "" {
				return []string{"composer-validate", "syntax"}
			}
			return []string{"syntax"}
		case "language.go":
			return []string{"test", "vet"}
		case "language.c-cpp":
			if nearest(f, "CMakeLists.txt") == "" && nearest(f, "Makefile", "makefile") != "" {
				return []string{"build-plan"}
			}
			return []string{"build"}
		case "language.ruby":
			if nearest(f, "Gemfile") != "" && nearest(f, "Rakefile") != "" {
				return []string{"syntax", "test"}
			}
			return []string{"syntax"}
		case "language.dart":
			return []string{"analyze", "test"}
		case "language.elixir-erlang":
			if path.Base(nearest(f, "mix.exs", "rebar.config")) == "rebar.config" {
				return []string{"test"}
			}
			return []string{"compile", "test"}
		}
		return nil
	}
	required := make(map[string][]string, len(files))
	for _, f := range files {
		required[f] = phases(f)
	}
	return required
}
