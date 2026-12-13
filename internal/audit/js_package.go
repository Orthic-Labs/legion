package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// JSPackageManifestMaxBytes mirrors javascript_native.rs MAX_SOURCE_BYTES.
// package.json is metadata only; its bytes are never executed.
const JSPackageManifestMaxBytes = 512 * 1024

var (
	ErrJSPackageManifest      = errors.New("javascript package manifest rejected")
	ErrJSPackageManifestLimit = errors.New("javascript package manifest exceeds limit")
)

// JSFrameworkFact is a declaration from one package.json. A manifest range is
// not a resolved or version-proof dependency.
type JSFrameworkFact struct {
	Framework     string
	PackageName   string
	PackageDir    string
	ManifestRange string
	LockedVersion string
	Lockfile      string
	VersionProven bool
	Gaps          []string
}

// JSPackageManifest contains only facts that can be read from package.json.
// It makes no type-check, lint, test, build, or coverage claim.
type JSPackageManifest struct {
	Dir                   string
	PackageManager        string
	PackageManagerVersion string
	PackageManagerProven  bool
	BuildScriptDeclared   bool
	TestScriptDeclared    bool
	Frameworks            []JSFrameworkFact
}

// JSPackageFacts is the in-memory, data-only package context used by the JS
// planner. It makes no claim that a linter ran or that coverage exists.
type JSPackageFacts struct {
	Dir                   string
	PackageManager        string
	PackageManagerVersion string
	PackageManagerProven  bool
	BuildScriptDeclared   bool
	TestScriptDeclared    bool
	Frameworks            []JSFrameworkFact
	Lockfile              string
	ApplicableRepoConfigs []string
	SDKGaps               []string
	Gaps                  []string
}

var jsFrameworkPackages = []struct {
	framework string
	name      string
}{
	{framework: "qwik", name: "@builder.io/qwik"},
	{framework: "qwik-city", name: "@builder.io/qwik-city"},
	{framework: "react", name: "react"},
	{framework: "react-dom", name: "react-dom"},
	{framework: "next", name: "next"},
}

// ParseJSPackageManifest parses package.json bytes without I/O or execution.
// Unknown package.json fields are retained only as ignored input, matching the
// Rust Value parser; duplicate top-level fields, malformed JSON, non-objects,
// and trailing data are rejected.
func ParseJSPackageManifest(dir string, raw []byte) (JSPackageManifest, error) {
	if len(raw) == 0 || len(raw) > JSPackageManifestMaxBytes {
		if len(raw) > JSPackageManifestMaxBytes {
			return JSPackageManifest{}, ErrJSPackageManifestLimit
		}
		return JSPackageManifest{}, ErrJSPackageManifest
	}
	if err := ValidateEvidenceJSON(raw); err != nil {
		return JSPackageManifest{}, fmt.Errorf("%w: %v", ErrJSPackageManifest, err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return JSPackageManifest{}, fmt.Errorf("%w: manifest is not an object", ErrJSPackageManifest)
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return JSPackageManifest{}, fmt.Errorf("%w: %v", ErrJSPackageManifest, err)
	}
	declared := map[string]string{}
	for _, key := range []string{"dependencies", "devDependencies", "peerDependencies"} {
		var deps map[string]json.RawMessage
		if data := fields[key]; data != nil && json.Unmarshal(data, &deps) == nil {
			for name, value := range deps {
				var version string
				// json.Unmarshal(null, &string) succeeds with "". Rust's
				// as_str() does not; null ranges must never become facts.
				if len(bytes.TrimSpace(value)) > 0 && bytes.TrimSpace(value)[0] == '"' && json.Unmarshal(value, &version) == nil {
					if _, exists := declared[name]; !exists {
						declared[name] = version
					}
				}
			}
		}
	}
	facts := make([]JSFrameworkFact, 0, len(jsFrameworkPackages))
	for _, candidate := range jsFrameworkPackages {
		if version, ok := declared[candidate.name]; ok {
			facts = append(facts, JSFrameworkFact{
				Framework: candidate.framework, PackageName: candidate.name,
				PackageDir: dir, ManifestRange: version,
			})
		}
	}
	var packageManager string
	if data := fields["packageManager"]; data != nil {
		_ = json.Unmarshal(data, &packageManager)
	}
	version, proven := ParseJSPnpmPackageManager(packageManager)
	var scripts map[string]json.RawMessage
	if data := fields["scripts"]; data != nil && json.Unmarshal(data, &scripts) != nil {
		scripts = nil
	}
	declaredScript := func(name string) bool {
		var script string
		value, ok := scripts[name]
		return ok && json.Unmarshal(value, &script) == nil && strings.TrimSpace(script) != ""
	}
	buildScript, testScript := declaredScript("build"), declaredScript("test")
	return JSPackageManifest{Dir: dir, PackageManager: packageManager,
		PackageManagerVersion: version, PackageManagerProven: proven,
		BuildScriptDeclared: buildScript, TestScriptDeclared: testScript,
		Frameworks: facts}, nil
}

var jsRepoConfigNames = map[string]bool{
	"biome.json": true, "biome.jsonc": true, "oxlintrc.json": true,
	".oxlintrc.json": true, "eslint.config.js": true, "eslint.config.mjs": true,
	"eslint.config.cjs": true, "eslint.config.ts": true, "eslint.config.mts": true,
	"eslint.config.cts": true, ".eslintrc": true, ".eslintrc.js": true,
	".eslintrc.cjs": true, ".eslintrc.json": true, ".eslintrc.yml": true,
	".eslintrc.yaml": true,
}

var jsLockfileNames = []string{"pnpm-lock.yaml", "package-lock.json", "yarn.lock"}

// AggregateJSPackageFacts reads only supplied bytes, retaining every selected
// owner even when its manifest is missing or unreadable. Files are keyed by
// repository-relative path; no filesystem or version inference is performed.
func AggregateJSPackageFacts(selection JSSelection, files map[string][]byte) []JSPackageFacts {
	out := make([]JSPackageFacts, 0, len(selection.Units))
	for _, unit := range selection.Units {
		pkg := JSPackageFacts{Dir: unit.Dir}
		manifestPath := unit.Dir + "/package.json"
		if unit.Dir == "" {
			manifestPath = "package.json"
		}
		raw, ok := files[manifestPath]
		if !ok {
			pkg.Gaps = append(pkg.Gaps, jsGap("javascript-manifest-unreadable:"+jsLabel(unit.Dir)))
			pkg.SDKGaps = append(pkg.SDKGaps, "javascript-manifest-unreadable:"+unit.Dir)
		} else if manifest, err := ParseJSPackageManifest(unit.Dir, raw); err != nil {
			pkg.Gaps = append(pkg.Gaps, jsGap("javascript-manifest-unreadable:"+jsLabel(unit.Dir)))
			pkg.SDKGaps = append(pkg.SDKGaps, "javascript-manifest-unreadable:"+unit.Dir)
		} else {
			pkg.PackageManager = manifest.PackageManager
			pkg.PackageManagerVersion = manifest.PackageManagerVersion
			pkg.PackageManagerProven = manifest.PackageManagerProven
			pkg.BuildScriptDeclared = manifest.BuildScriptDeclared
			pkg.TestScriptDeclared = manifest.TestScriptDeclared
			if !manifest.PackageManagerProven {
				pkg.SDKGaps = append(pkg.SDKGaps, "javascript-package-manager-unproven:"+unit.Dir)
			} else {
				if !manifest.BuildScriptDeclared {
					pkg.SDKGaps = append(pkg.SDKGaps, "javascript-script-missing:build:"+unit.Dir)
				}
				if !manifest.TestScriptDeclared {
					pkg.SDKGaps = append(pkg.SDKGaps, "javascript-script-missing:test:"+unit.Dir)
				}
			}
			pkg.Frameworks = append(pkg.Frameworks, manifest.Frameworks...)
		}
		for path := range files {
			name := jsName(path)
			if !jsRepoConfigNames[name] {
				continue
			}
			if _, excluded := jsExcludedSegment(path); excluded {
				continue
			}
			dir := jsDirOf(path)
			if dir == "" || dir == unit.Dir || (dir != "" && strings.HasPrefix(unit.Dir, dir+"/")) {
				pkg.ApplicableRepoConfigs = append(pkg.ApplicableRepoConfigs, path)
			}
		}
		sort.Strings(pkg.ApplicableRepoConfigs)
		for candidate := unit.Dir; ; candidate = jsDirOf(candidate) {
			for _, name := range jsLockfileNames {
				path := name
				if candidate != "" {
					path = candidate + "/" + name
				}
				if _, exists := files[path]; !exists {
					continue
				}
				pkg.Lockfile = path
				for i := range pkg.Frameworks {
					fact := &pkg.Frameworks[i]
					fact.Lockfile = path
					if len(files[path]) == 0 || len(files[path]) > JSPackageManifestMaxBytes || !utf8.Valid(files[path]) {
						fact.Gaps = append(fact.Gaps, jsGap("framework-lockfile-unreadable"))
						continue
					}
					versions := jsLockedVersions(name, string(files[path]), fact.PackageName)
					switch len(versions) {
					case 0:
						fact.Gaps = append(fact.Gaps, jsGap("framework-version-unlocked"))
					case 1:
						fact.LockedVersion = versions[0]
						fact.VersionProven = true
					default:
						fact.Gaps = append(fact.Gaps, jsGap("framework-version-ambiguous"))
					}
				}
				break
			}
			if pkg.Lockfile != "" || candidate == "" {
				break
			}
		}
		if pkg.Lockfile == "" {
			for i := range pkg.Frameworks {
				pkg.Frameworks[i].Gaps = append(pkg.Frameworks[i].Gaps, jsGap("framework-lockfile-missing"))
			}
		}
		out = append(out, pkg)
	}
	return out
}

func jsLockedVersions(lockfileName, text, packageName string) []string {
	escaped := regexp.QuoteMeta(packageName)
	pattern := `(?m)^\s*'?/?` + escaped + `@(\d+\.\d+\.\d+[^\s'":(]*)`
	if lockfileName == "package-lock.json" {
		pattern = `"node_modules/` + escaped + `"\s*:\s*\{[^}]*?"version"\s*:\s*"(\d+\.\d+\.\d+[^"\n]*)"`
	}
	if lockfileName == "yarn.lock" {
		pattern = `(?m)^"?` + escaped + `@[^\n]*\n\s+version:?\s+"?(\d+\.\d+\.\d+[^"\s]*)`
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	for _, match := range re.FindAllStringSubmatch(text, -1) {
		if len(match) > 1 {
			seen[match[1]] = true
		}
	}
	versions := make([]string, 0, len(seen))
	for version := range seen {
		versions = append(versions, version)
	}
	sort.Strings(versions)
	return versions
}

// JSFrameworkNames returns stable framework names detected in manifest.
func JSFrameworkNames(manifest JSPackageManifest) []string {
	names := make([]string, 0, len(manifest.Frameworks))
	for _, fact := range manifest.Frameworks {
		names = append(names, fact.Framework)
	}

	return names
}
