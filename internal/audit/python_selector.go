package audit

import (
	"sort"
	"strings"
)

// Port of the pure selection, nested-root and explicit-gap rules of
// engine/crates/legion-audit/src/native_providers/code/python.rs (extension
// "py"), tools.rs (select_entries, dirs_named, plan_python tool gating) and
// python_commands.rs (stage input checks, extend gating, MAX_ROOTS).
// It reads no file, runs no process, builds no argv and claims no coverage.
// Reuses the Kotlin selector helpers for names, directories, extensions,
// sha256 shape and sorted de-duplication.

// PythonSelectorLimitations lists what this port does not prove.
var PythonSelectorLimitations = []string{
	"selection and gaps are computed from the supplied inventory entries and caller facts only: nothing here proves python, ruff, mypy, pytest or build exists or ran",
	"Rust has no exclusion list for Python; ruff/mypy config exclusions are unknown to this code, so every planned lint command carries a lint-scope-unproven note and gap (Rust emits no type-scope note)",
	"frozen digests are checked for sha256 shape and duplicates only; byte hashing, symlink, size and stage-inventory checks need file access and are not ported",
	"pyproject.toml parsing and pytest-in-config detection are not ported: the caller supplies PythonManifestFacts and PytestConfigMentions, and a missing fact is a named gap, never a guess",
	"argv, environment, wheel inspection, mypy and ruff output parsing and exit classification are not ported; a planned tool is not coverage",
	"compile coverage is a plan only: Runnable true denotes planning, never that files were validated or checked",
	"an unread pyproject.toml is reported as python-package-manifest-malformed like Rust; the missing caller fact stays explicit in the unplanned-root gap and the scope's missing-fact list",
}

const (
	PythonProviderID = "code.python"

	pythonMaxFiles = 4096
	pythonMaxRoots = 6

	pythonReasonNoConfig    = "no-config"
	pythonReasonNoManifest  = "no-manifest"
	pythonReasonNoTests     = "no-tests-or-config"
	pythonReasonNoBackend   = "python-package-backend-not-declared"
	pythonReasonFrozenInput = "python-frozen-input-incomplete"
	pythonReasonRootLimit   = "python-package-root-limit"
	pythonReasonMalformed   = "python-package-manifest-malformed"
	pythonReasonMetadata    = "python-package-declared-backend-or-static-metadata-unavailable"
	pythonReasonZeroFiles   = "python-zero-files-selected"

	pythonNoteLintScope = "lint-scope-unproven"
)

// PythonToolIDs is the frozen tool order of the Rust LanguageConfig.
var PythonToolIDs = []string{"compile", "lint", "type", "test", "package"}

var pythonProjectFiles = map[string]bool{
	"pyproject.toml": true, "ruff.toml": true, ".ruff.toml": true, "setup.py": true,
	"setup.cfg": true, "requirements.txt": true, "Pipfile": true,
}

var pythonPytestConfigFiles = map[string]bool{
	"pyproject.toml": true, "pytest.ini": true, "tox.ini": true, "setup.cfg": true,
}

// PythonProviderSelectorExtensions is the frozen denominator selector.
func PythonProviderSelectorExtensions() []string { return []string{"py"} }

// PythonEntry is one inventory entry. Digest "" means no digest was frozen.
type PythonEntry struct {
	Path   string
	Digest string
}

// PythonManifestFacts is what the caller learned by reading and parsing one
// pyproject.toml. Missing facts for a package root are a named gap.
type PythonManifestFacts struct {
	Malformed         bool // unreadable, oversize or not valid TOML
	BackendValid      bool // build-system requires/build-backend/backend-path all valid
	StaticMetadataSet bool // [project] has string name and version
}

// PythonInputs is the whole pure input.
type PythonInputs struct {
	Entries []PythonEntry
	// PytestConfigMentions maps a config file path to whether its text
	// contains "pytest". Absent means not read.
	PytestConfigMentions map[string]bool
	// Manifests maps a pyproject.toml directory ("" is the root) to its facts.
	Manifests map[string]PythonManifestFacts
}

// PythonToolDecision records whether a tool would be planned and why not.
type PythonToolDecision struct {
	Planned bool
	Reason  string // set when not planned (Rust not_planned reason)
}

// PythonPlan is the selection, nested scopes, tool decisions and gaps.
// Gaps is sorted, de-duplicated and provider-prefixed; Notes keeps Rust order.
type PythonPlan struct {
	Selected    []string            // sorted .py paths
	ProjectDirs []string            // sorted dirs holding a project file
	Scopes      map[string][]string // nearest project dir ("" root) -> selected paths
	// DigestShapesValid: entry count, path shape, sha256 digest shape and
	// uniqueness passed. It proves no bytes were hashed or read.
	DigestShapesValid     bool
	Tools                 map[string]PythonToolDecision
	PackageRootsPlanned   []string
	PackageRootsUnplanned map[string]string
	Notes                 []string
	Gaps                  []string
	// Runnable means only that the plan selected at least one .py file and
	// passed the shape checks. It is planning, not file validation or coverage.
	Runnable bool
}

func pythonRelative(path string) bool {
	if path == "" || strings.HasPrefix(path, "/") || strings.ContainsAny(path, "\\\x00") {
		return false
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// SelectPythonFiles ports select_entries for extension "py": the ASCII-
// lowercased text after the last '.' of the file name, sorted by path.
func SelectPythonFiles(entries []PythonEntry) []PythonEntry {
	var out []PythonEntry
	for _, e := range entries {
		if kotlinExtension(e.Path) == "py" {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func pythonDirsNamed(entries []PythonEntry, match func(string) bool) []string {
	set := map[string]bool{}
	for _, e := range entries {
		if match(kotlinNameOf(e.Path)) {
			set[kotlinDirOf(e.Path)] = true
		}
	}
	dirs := make([]string, 0, len(set))
	for d := range set {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	return dirs
}

// pythonStageGap ports python_commands::stage input checks in entry order.
func pythonStageGap(entries []PythonEntry) string {
	if len(entries) == 0 || len(entries) > pythonMaxFiles {
		return "python-input-count"
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if !pythonRelative(e.Path) {
			return "python-input-path"
		}
		if !kotlinIsSHA256(e.Digest) || seen[e.Path] {
			return "python-frozen-digest-or-duplicate"
		}
		seen[e.Path] = true
	}
	return ""
}

func pythonHasTests(entries []PythonEntry) bool {
	for _, e := range entries {
		p := e.Path
		if kotlinExtension(p) == "py" && strings.HasSuffix(p, ".py") &&
			(strings.HasPrefix(p, "test_") || strings.HasPrefix(p, "tests/") || strings.HasPrefix(p, "test/")) {
			return true
		}
	}
	return false
}

// PlanPythonSelection ports the pure part of plan_python and extend. Nothing
// is executed; tool decisions mirror Rust gating and every unknown is a gap.
func PlanPythonSelection(in PythonInputs) PythonPlan {
	gap := func(kind string) string { return kotlinGap(PythonProviderID, kind) }
	sel := SelectPythonFiles(in.Entries)
	plan := PythonPlan{
		Scopes:                map[string][]string{},
		Tools:                 map[string]PythonToolDecision{},
		PackageRootsUnplanned: map[string]string{},
	}
	projectDirs := pythonDirsNamed(in.Entries, func(n string) bool { return pythonProjectFiles[n] })
	plan.ProjectDirs = projectDirs
	for _, e := range sel {
		plan.Selected = append(plan.Selected, e.Path)
		best, found := "", false
		for _, d := range projectDirs {
			if d == "" || strings.HasPrefix(e.Path, d+"/") {
				if !found || len(d) > len(best) {
					best, found = d, true
				}
			}
		}
		plan.Scopes[best] = append(plan.Scopes[best], e.Path)
	}
	var gaps []string
	if len(sel) == 0 {
		gaps = append(gaps, gap(pythonReasonZeroFiles))
	}
	if reason := pythonStageGap(in.Entries); reason != "" {
		plan.Notes = append(plan.Notes, reason)
		gaps = append(gaps, gap(reason))
		for _, t := range PythonToolIDs {
			plan.Tools[t] = PythonToolDecision{Reason: pythonReasonFrozenInput}
		}
		plan.Gaps = kotlinSortDedup(gaps)
		return plan
	}
	plan.DigestShapesValid = true

	if len(sel) > 0 {
		plan.Tools["compile"] = PythonToolDecision{Planned: true}
	} else {
		plan.Tools["compile"] = PythonToolDecision{Reason: pythonReasonZeroFiles}
	}

	configured := len(projectDirs) > 0
	if configured {
		plan.Tools["lint"] = PythonToolDecision{Planned: true}
		plan.Notes = append(plan.Notes, pythonNoteLintScope)
		gaps = append(gaps, gap(pythonNoteLintScope))
		plan.Tools["type"] = PythonToolDecision{Planned: true}
	} else {
		plan.Tools["lint"] = PythonToolDecision{Reason: pythonReasonNoManifest}
		plan.Tools["type"] = PythonToolDecision{Reason: pythonReasonNoConfig}
	}

	tests := pythonHasTests(in.Entries)
	configuredTests := false
	var unread []string
	for _, e := range in.Entries {
		if !pythonPytestConfigFiles[kotlinNameOf(e.Path)] {
			continue
		}
		mention, known := in.PytestConfigMentions[e.Path]
		if !known {
			unread = append(unread, e.Path)
		} else if mention {
			configuredTests = true
		}
	}
	if tests || configuredTests {
		plan.Tools["test"] = PythonToolDecision{Planned: true}
	} else {
		plan.Tools["test"] = PythonToolDecision{Reason: pythonReasonNoTests}
		for _, p := range unread {
			gaps = append(gaps, gap("python-test-config-unread:"+p))
		}
	}

	packages := pythonDirsNamed(in.Entries, func(n string) bool { return n == "pyproject.toml" })
	pkg := PythonToolDecision{}
	if len(packages) == 0 {
		pkg.Reason = pythonReasonNoBackend
	}
	for i, dir := range packages {
		if i >= pythonMaxRoots {
			plan.Notes = append(plan.Notes, pythonReasonRootLimit)
			pkg.Reason = pythonReasonRootLimit
			for _, d := range packages[i:] {
				plan.PackageRootsUnplanned[d] = pythonReasonRootLimit
				gaps = append(gaps, gap("python-package-root-unplanned:"+d))
			}
			break
		}
		facts, known := in.Manifests[dir]
		reason := ""
		switch {
		case !known:
			// Rust maps an unreadable manifest to malformed; the caller's
			// missing fact stays explicit through the unplanned-root gap.
			reason = pythonReasonMalformed
		case facts.Malformed:
			reason = pythonReasonMalformed
		case !facts.BackendValid || !facts.StaticMetadataSet:
			reason = pythonReasonMetadata
		}
		if reason != "" {
			pkg.Reason = reason
			plan.PackageRootsUnplanned[dir] = reason
			gaps = append(gaps, gap("python-package-root-unplanned:"+dir))
			continue
		}
		plan.PackageRootsPlanned = append(plan.PackageRootsPlanned, dir)
	}
	pkg.Planned = len(plan.PackageRootsPlanned) > 0
	plan.Tools["package"] = pkg

	plan.Runnable = len(sel) > 0
	plan.Gaps = kotlinSortDedup(gaps)
	return plan
}
