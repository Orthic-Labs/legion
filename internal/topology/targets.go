package topology

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

type targetRule struct {
	kind string
	re   *regexp.Regexp
}

var targetRules = []targetRule{
	{"website", regexp.MustCompile(`(?:^|/)(?:public/)?index\.html$|astro\.config|hugo\.(?:toml|yaml)|_config\.yml`)},
	{"web-app", regexp.MustCompile(`next\.config|vite\.config|react-scripts|svelte\.config|nuxt\.config`)},
	{"api-service", regexp.MustCompile(`fastapi|express|koa|nestjs|openapi\.(?:json|ya?ml)|routes?/`)},
	{"worker", regexp.MustCompile(`worker\.(?:js|ts)|bullmq|celery|cloudflare.*worker|wrangler\.toml`)},
	{"serverless-function", regexp.MustCompile(`serverless\.ya?ml|functions?/[^/]+\.(?:js|ts|py)|lambda`)},
	{"desktop-app", regexp.MustCompile(`tauri\.conf\.json|electron-builder|electron\.js|\.csproj.*winexe`)},
	{"ios-app", regexp.MustCompile(`\.xcodeproj|Info\.plist|Package\.swift`)},
	{"android-app", regexp.MustCompile(`build\.gradle|AndroidManifest\.xml`)},
	{"mobile-extension", regexp.MustCompile(`(?:share|notification|widget).*extension|NSExtension`)},
	{"cli", regexp.MustCompile(`"bin"\s*:|(?:^|/)bin/[^/]+$|commander|click\.command`)},
	{"library-sdk", regexp.MustCompile(`"exports"\s*:|(?:^|/)lib/index\.|pyproject\.toml|Cargo\.toml`)},
	{"browser-extension", regexp.MustCompile(`(?:extension|browser-extension)/manifest\.json|browser\.runtime|chrome\.runtime|"manifest_version"`)},
	{"editor-extension", regexp.MustCompile(`"engines"\s*:\s*\{[^}]*"vscode"|vscode\.commands|extension\.ts`)},
	{"plugin-system", regexp.MustCompile(`plugins?/|plugin-api|registerPlugin`)},
	{"data-pipeline", regexp.MustCompile(`airflow|dagster|dbt_project|pipelines?/|etl`)},
	{"infrastructure", regexp.MustCompile(`terraform|cloudformation|pulumi|kustomization|helmfile`)},
	{"ai-agent-system", regexp.MustCompile(`agents?/|langchain|autogen|tool_calls?|mcp-server`)},
	{"embedded-firmware", regexp.MustCompile(`platformio\.ini|\.ino$|zephyr|firmware/|stm32`)},
	{"smart-contract", regexp.MustCompile(`\.sol$|hardhat\.config|foundry\.toml|anchor\.toml`)},
	{"documentation-product", regexp.MustCompile(`mkdocs|docusaurus|docs/.*\.md$|vitepress`)},
}

func portablePath(s string) string {
	s = strings.ReplaceAll(s, "\\", "/")
	for strings.HasPrefix(s, "./") {
		s = s[2:]
	}
	return strings.ReplaceAll(s, "//", "/")
}

func targetID(kind, root string, entries []string) string {
	normalized := make([]string, len(entries))
	for i, entry := range entries {
		normalized[i] = portablePath(entry)
	}
	sort.Strings(normalized)
	return "target:" + hexHash(compact([]any{kind, portablePath(root), normalized}))[:20]
}

func discoverTargets(projection M) []any {
	files := make([]string, 0)
	for _, item := range arr(projection["files"]) {
		if s := str(item); s != "" {
			files = append(files, s)
		}
	}
	manifests := arr(projection["manifests"])
	depKeys := dependencyNames(projection)
	manifestView := make([]any, 0, len(manifests))
	for _, item := range manifests {
		m := obj(item)
		view := M{}
		for _, key := range []string{"name", "bin", "exports", "engines", "manifest_version", "background", "permissions", "type"} {
			view[key] = m[key]
		}
		manifestView = append(manifestView, view)
	}
	packages := make([]any, 0)
	for _, item := range arr(projection["packages"]) {
		if s := str(item); s != "" {
			packages = append(packages, s)
		} else {
			packages = append(packages, str(obj(item)["name"]))
		}
	}
	structured := M{
		"manifests":    manifestView,
		"dependencies": depKeys,
		"packages":     packages,
		"scripts":      keys(obj(projection["scripts"])),
		"entrypoints":  projection["entrypoints"],
		"buildOutputs": projection["buildOutputs"],
		"deployments":  projection["deployments"],
	}
	text := string(compact(structured))
	results := make([]any, 0)
	for _, rule := range targetRules {
		evidence := make([]string, 0)
		for _, path := range files {
			if rule.re.MatchString(path) {
				evidence = append(evidence, path)
			}
		}
		if rule.re.MatchString(text) {
			evidence = append(evidence, "projection")
		}
		sort.Strings(evidence)
		evidence = slices.Compact(evidence)
		if len(evidence) == 0 {
			continue
		}
		root := "."
		if evidence[0] != "projection" {
			p := strings.LastIndex(evidence[0], "/")
			if p > 0 {
				root = evidence[0][:p]
			}
		}
		value := M{
			"id":                  targetID(rule.kind, root, evidence),
			"kind":                rule.kind,
			"facets":              []any{},
			"root":                root,
			"entrypoints":         arr(projection["entrypoints"]),
			"buildOutputs":        arr(projection["buildOutputs"]),
			"distributions":       []any{},
			"environments":        []any{},
			"componentIds":        []any{},
			"stackIds":            []any{},
			"relations":           []any{},
			"confidence":          "medium",
			"classificationBasis": "observed",
			"detectorVersion":     "1.0.0",
			"evidencePaths":       stringsToAny(evidence),
			"conflicts":           []any{},
			"binding":             nil,
		}
		if len(evidence) != 1 || evidence[0] != "projection" {
			value["confidence"] = "high"
		}
		value["digest"] = digest(value)
		results = append(results, value)
	}
	for _, output := range arr(projection["buildOutputs"]) {
		path := str(output)
		if path == "" {
			path = str(obj(output)["path"])
		}
		if targetEvidenceContains(results, path) {
			continue
		}
		value := M{
			"id":                  targetID("unknown-deliverable", path, []string{path}),
			"kind":                "unknown-deliverable",
			"facets":              []any{},
			"root":                path,
			"entrypoints":         []any{},
			"buildOutputs":        []any{path},
			"distributions":       []any{},
			"environments":        []any{},
			"componentIds":        []any{},
			"stackIds":            []any{},
			"relations":           []any{},
			"confidence":          "medium",
			"classificationBasis": "observed",
			"detectorVersion":     "1.0.0",
			"evidencePaths":       []any{path},
			"conflicts":           []any{},
			"binding":             nil,
		}
		value["digest"] = digest(value)
		results = append(results, value)
	}
	sort.Slice(results, func(i, j int) bool { return str(obj(results[i])["id"]) < str(obj(results[j])["id"]) })
	return results
}

func buildPortfolio(candidates []any) M {
	byID := map[string]M{}
	duplicate := 0
	for _, raw := range candidates {
		target := normalizeTarget(raw)
		id := str(target["id"])
		if _, ok := byID[id]; ok {
			duplicate++
		}
		byID[id] = target
	}
	ids := keys(byID)
	targets := make([]any, 0, len(ids))
	unknown := []any{}
	for _, id := range ids {
		targets = append(targets, byID[id])
		if str(byID[id]["kind"]) == "unknown-deliverable" {
			unknown = append(unknown, id)
		}
	}
	conflicts := []any{}
	for _, target := range targets {
		tm := obj(target)
		for _, conflict := range arr(tm["conflicts"]) {
			if s, ok := conflict.(string); ok {
				conflicts = append(conflicts, M{"targetId": tm["id"], "kind": s})
			} else {
				c := M{}
				for key, value := range obj(conflict) {
					c[key] = value
				}
				c["targetId"] = tm["id"]
				conflicts = append(conflicts, c)
			}
		}
	}
	value := M{
		"schemaVersion": 1,
		"kind":          "legion-product-portfolio",
		"targets":       targets,
		"relations":     []any{},
		"conflicts":     conflicts,
		"coverage": M{
			"expectedDeliverables": len(targets),
			"classifiedTargets":    len(targets) - len(unknown),
			"duplicateCandidates":  duplicate,
			"conflicts":            len(conflicts),
			"unknownDeliverables":  unknown,
		},
		"binding": nil,
	}
	value["digest"] = digest(value)
	return value
}

func normalizeTarget(raw any) M {
	in := obj(raw)
	out := M{}
	for k, v := range in {
		if k != "digest" {
			out[k] = v
		}
	}
	for _, k := range []string{"facets", "entrypoints", "buildOutputs", "distributions", "environments", "componentIds", "stackIds", "relations", "confidence", "classificationBasis", "detectorVersion", "evidencePaths", "conflicts", "binding"} {
		if _, ok := out[k]; !ok {
			out[k] = []any{}
		}
	}
	out["digest"] = digest(out)
	return out
}

func stringsToAny(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}
func targetEvidenceContains(items []any, path string) bool {
	for _, item := range items {
		m := obj(item)
		for _, p := range arr(m["evidencePaths"]) {
			if str(p) == path {
				return true
			}
		}
	}
	return false
}
