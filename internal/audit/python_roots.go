package audit

import (
	"sort"
	"strings"
)

// PythonRootEvidence describes one package declaration found in a validated
// inventory. It records paths only; manifest contents are deliberately absent.
type PythonRootEvidence struct {
	Directory    string
	ManifestPath string
	SourcePaths  []string
}

// PythonEnvironmentEvidence records environment/dependency declarations. A
// path does not prove that its environment is active or that dependencies are
// installed.
type PythonEnvironmentEvidence struct {
	Path string
}

// PythonTestConfigEvidence records test configuration files without parsing
// their values. Unknown remains explicit when a config exists but its caller
// supplied mention fact is absent.
type PythonTestConfigEvidence struct {
	Path     string
	Known    bool
	Mentions bool
}

// PythonRootDiscovery is deterministic evidence derived solely from a
// digest-bound PythonScope and caller-supplied config facts. Nested projects
// remain separate, with each source assigned to its nearest root.
type PythonRootDiscovery struct {
	Roots       []PythonRootEvidence
	Environment []PythonEnvironmentEvidence
	TestConfigs []PythonTestConfigEvidence
	Unknown     []string
}

var pythonEnvironmentFiles = map[string]bool{
	"Pipfile":      true,
	"Pipfile.lock": true,
	"poetry.lock":  true,
	"uv.lock":      true,
}

// DiscoverPythonRoots returns package-root, environment and test-config path
// evidence from scope. It does not read files, parse TOML, infer pytest use or
// claim execution. Invalid/unsealed paths are retained as unknown evidence.
func DiscoverPythonRoots(scope PythonScope, facts PythonConfigFacts) PythonRootDiscovery {
	out := PythonRootDiscovery{}
	if !scope.DigestVerified {
		out.Unknown = append(out.Unknown, "python-scope-unverified")
		return out
	}
	rootFiles := map[string]string{}
	rootDirs := map[string]bool{}
	for _, e := range scope.Entries {
		name, dir := kotlinNameOf(e.Path), kotlinDirOf(e.Path)
		isEnv := pythonEnvironmentFiles[name] || strings.HasPrefix(name, "requirements") && strings.HasSuffix(name, ".txt")
		if !isEnv && !pythonPytestConfigFiles[name] && kotlinExtension(e.Path) != "py" {
			continue
		}
		if !pythonStagePathOK(e.Path) || !kotlinIsSHA256(e.Digest) {
			if pythonStagePathOK(e.Path) && kotlinNameOf(e.Path) == "pyproject.toml" {
				rootDirs[kotlinDirOf(e.Path)] = false
			}
			out.Unknown = append(out.Unknown, "python-path-or-digest:"+e.Path)
			continue
		}
		if name == "pyproject.toml" {
			rootFiles[dir] = e.Path
			rootDirs[dir] = true
		}
		if isEnv {
			out.Environment = append(out.Environment, PythonEnvironmentEvidence{Path: e.Path})
		}
		if pythonPytestConfigFiles[name] {
			mention, known := facts.PytestConfigMentions[e.Path]
			out.TestConfigs = append(out.TestConfigs, PythonTestConfigEvidence{Path: e.Path, Known: known, Mentions: known && mention})
		}
	}
	for _, missing := range PythonMissingFacts(scope.Entries, facts) {
		out.Unknown = append(out.Unknown, missing)
	}
	sources, unowned := pythonRootSources(scope.Entries, rootDirs)
	for _, path := range unowned {
		out.Unknown = append(out.Unknown, "python-source-without-root:"+path)
	}
	for dir, manifest := range rootFiles {
		out.Roots = append(out.Roots, PythonRootEvidence{Directory: dir, ManifestPath: manifest, SourcePaths: sources[dir]})
	}
	sort.Slice(out.Roots, func(i, j int) bool { return out.Roots[i].Directory < out.Roots[j].Directory })
	sort.Slice(out.Environment, func(i, j int) bool { return out.Environment[i].Path < out.Environment[j].Path })
	sort.Slice(out.TestConfigs, func(i, j int) bool { return out.TestConfigs[i].Path < out.TestConfigs[j].Path })
	out.Unknown = kotlinSortDedup(out.Unknown)
	return out
}

func pythonRootSources(entries []PythonEntry, roots map[string]bool) (map[string][]string, []string) {
	out := map[string][]string{}
	var unowned []string
	for _, e := range entries {
		if kotlinExtension(e.Path) != "py" || !pythonStagePathOK(e.Path) || !kotlinIsSHA256(e.Digest) {
			continue
		}
		for dir := kotlinDirOf(e.Path); ; dir = kotlinDirOf(dir) {
			sealed, found := roots[dir]
			if sealed {
				out[dir] = append(out[dir], e.Path)
				break
			}
			if found || dir == "" {
				unowned = append(unowned, e.Path)
				break
			}
		}
	}
	for dir := range out {
		sort.Strings(out[dir])
	}
	return out, unowned
}
