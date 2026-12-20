package audit

import (
	"encoding/json"
	"path"
	"slices"
	"sort"
	"strings"
)

// SourceCoverageChecks accounts for historical provider IDs outside the 100
// selectable base rows. They share the ordinary table and evidence index.
func SourceCoverageChecks() []string {
	return []string{"generic.source-accounting", "native.family-suite", "code.c-family", "code.php-ruby"}
}

// Canonical family IDs come from the runtime registry. Keep non-native
// languages visible in accounting without inventing a compiler for markup.
func nativeFamily(p string) string {
	switch repoExt(p) {
	case "js", "jsx", "mjs", "cjs", "ts", "tsx", "cts", "mts", "astro", "vue", "svelte":
		return "language.javascript-typescript"
	case "py", "pyi":
		return "language.python"
	case "rs":
		return "language.rust"
	case "swift", "m", "mm":
		return "language.swift-objective-c"
	case "sh", "bash", "zsh", "ps1", "psm1":
		return "language.shell-powershell"
	case "java", "kt", "kts", "scala":
		return "language.java-kotlin-scala"
	case "cs", "fs", "fsx", "vb":
		return "language.dotnet"
	case "php", "phtml":
		return "language.php"
	case "go":
		return "language.go"
	case "c", "cc", "cpp", "cxx", "h", "hh", "hpp", "hxx":
		return "language.c-cpp"
	case "rb", "erb":
		return "language.ruby"
	case "dart":
		return "language.dart"
	case "ex", "exs", "erl", "hrl":
		return "language.elixir-erlang"
	}
	return ""
}

func sourceInputs(in toolPlanInput, id string) []string {
	return in.named(func(p string) bool {
		family := nativeFamily(p)
		switch id {
		case "code.c-family":
			return family == "language.c-cpp"
		case "code.php-ruby":
			return family == "language.php" || family == "language.ruby"
		case "native.family-suite":
			return family != ""
		case "generic.source-accounting":
			ext := repoExt(p)
			return family != "" || languageByExtension["."+ext] != "" || otherSource[ext]
		}
		return false
	})
}

var otherSource = repoSet("bat", "vbs", "nsh", "nsi", "sql", "html", "css", "graphql", "gql")

func accountSources(in toolPlanInput) ([]ToolFinding, []string, bool) {
	expected := sourceInputs(in, "generic.source-accounting")
	if len(expected) == 0 {
		return nil, nil, false
	}
	families := map[string][]string{}
	uncovered := map[string][]string{}
	for _, p := range expected {
		family := nativeFamily(p)
		ext := repoExt(p)
		switch {
		case family != "":
			families[family] = append(families[family], p)
		case otherSource[ext]:
			families["source."+ext] = append(families["source."+ext], p)
		default:
			uncovered[ext] = append(uncovered[ext], p)
		}
	}
	var gaps []string
	for ext := range uncovered {
		gaps = append(gaps, "missing-language-provider:"+ext)
	}
	sort.Strings(gaps)
	in.observe("expectedInputs", expected)
	in.observe("families", families)
	in.observe("uncovered", uncovered)
	return nil, gaps, true
}

func familyPhases(id, family string) []string {
	switch id {
	case "code.c-family":
		return []string{"compiler", "lint", "analyzer", "sanitizer", "test"}
	case "code.php-ruby":
		lint := "lint"
		if family == "language.ruby" {
			lint = "ruby-lint"
		}
		return []string{"package", lint, "type", "test", "security"}
	}
	return nil
}

// Compilation databases are evidence only. Never execute a recorded command.
// Resolve each entry against the frozen repository, never the host filesystem.
func databaseSources(in toolPlanInput, r targetResult) map[string]bool {
	sources := map[string]bool{}
	for name := range r.Inputs {
		if path.Base(name) != "compile_commands.json" {
			continue
		}
		text, ok := in.text(name)
		if !ok {
			continue
		}
		var rows []struct {
			Directory, File, Command string
			Arguments                []string
		}
		if json.Unmarshal([]byte(text), &rows) != nil {
			continue
		}
		for _, row := range rows {
			if row.File == "" || row.Directory == "" || (strings.TrimSpace(row.Command) == "" && len(row.Arguments) == 0) {
				continue
			}
			if path.IsAbs(row.File) || path.IsAbs(row.Directory) || strings.ContainsAny(row.Directory+row.File, "\\:") {
				continue
			}
			f := path.Join(row.Directory, row.File)
			if safeReasoningPath(f) && r.Inputs[f] != "" && nativeFamily(f) == "language.c-cpp" {
				sources[f] = true
			}
		}
	}
	return sources
}

// Neither an unrelated passing workspace nor a second language listed as
// context in Inputs proves any phase for that language.
func inspectFamilies(in toolPlanInput, id string) ([]ToolFinding, []string, bool) {
	expected := sourceInputs(in, id)
	wanted := map[string]bool{}
	for _, p := range expected {
		wanted[p] = true
	}
	covered := map[string]map[string]bool{}
	type targetScope struct{ workspace, target, variant, configuration string }
	cells := map[string]map[targetScope]map[string]bool{}
	var native map[string][]string
	if id == "native.family-suite" {
		native = nativePhaseFloor(in, expected)
		in.observe("requiredPhases", native)
	}
	var issues []string
	found, gaps, ran := inspectTargetReports(in, id, expected, func(r targetResult) {
		phases := familyPhases(id, r.Framework)
		if id == "native.family-suite" {
			phases = []string{"compile", "compiler", "build", "type", "typecheck", "lint", "test", "package", "analyzer", "sanitizer", "security", "types", "metadata", "check", "clippy", "syntax", "verify", "restore", "composer-validate", "vet", "build-plan", "analyze"}
		}
		if !slices.Contains(phases, r.Phase) || r.Framework == "" || ((r.Phase == "test" || r.Phase == "sanitizer") && r.TestStatus != "pass") {
			issues = append(issues, "missing-or-invalid-family-phase:"+r.ID)
			return
		}
		var db map[string]bool
		if id == "code.c-family" && r.Phase == "compiler" {
			db = databaseSources(in, r)
		}
		matched := false
		for p := range r.Inputs {
			if nativeFamily(p) != r.Framework || !wanted[p] {
				continue
			}
			matched = true
			if covered[p] == nil {
				covered[p] = map[string]bool{}
			}
			if db != nil && !db[p] && !slices.Contains([]string{"h", "hh", "hpp", "hxx"}, repoExt(p)) {
				issues = append(issues, "compile-database-missing:"+p)
				continue
			}
			if db != nil && len(db) == 0 {
				issues = append(issues, "empty-compile-database:"+r.ID)
				continue
			}
			covered[p][r.Phase] = true
			if cells[p] == nil {
				cells[p] = map[targetScope]map[string]bool{}
			}
			cell := targetScope{r.ownerWorkspace, r.Target, r.Variant, r.Configuration}
			if cells[p][cell] == nil {
				cells[p][cell] = map[string]bool{}
			}
			cells[p][cell][r.Phase] = true
		}
		if !matched {
			issues = append(issues, "family-input-mismatch:"+r.ID)
		}
	})
	if !ran || len(in.gate.reports[id]) == 0 {
		return found, gaps, ran
	}
	missing := map[string][]string{}
	for _, p := range expected {
		required := familyPhases(id, nativeFamily(p))
		if native != nil {
			required = native[p]
			if len(required) == 0 {
				missing["unknown-native-family"] = append(missing["unknown-native-family"], p)
			}
		}
		for _, phase := range required {
			complete := covered[p][phase]
			for _, observed := range cells[p] {
				complete = complete && observed[phase]
			}
			if !complete {
				missing[phase] = append(missing[phase], p)
			}
		}
	}
	for phase := range missing {
		issues = append(issues, "family-phase-uncovered:"+phase)
	}
	in.observe("coveredPhases", covered)
	in.observe("missingPhases", missing)
	return found, append(gaps, issues...), true
}
