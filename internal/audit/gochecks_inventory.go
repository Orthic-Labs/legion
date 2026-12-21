package audit

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

func inventoryChecks() []ToolSpec {
	return []ToolSpec{
		{Check: "generic.source-accounting", Name: "legion", Go: accountSources},
		{Check: "architecture.structure", Name: "legion", Go: repoStructure},
		{Check: "legacy.quality.tool-coverage", Name: "legion", Go: repoCoverage},
		{Check: "legacy.react.hooks-config", Name: "legion", Go: repoHooks},
		{Check: "framework.backend", Name: "legion", Go: frameworkInventory("backend")},
		{Check: "framework.frontend", Name: "legion", Go: frameworkInventory("frontend")},
		{Check: "framework.nginx", Name: "legion", Go: inspectNginx},
		{Check: "framework.data", Name: "legion", Go: frameworkInventory("data")},
		{Check: "legacy.apple.platform", Name: "legion", Go: repoApplePlatform},
		{Check: "supply-chain.license-sbom-provenance", Name: "legion", Go: repoDistribution},
	}
}

var manifestBases = repoSet("package.json", "Cargo.toml", "pyproject.toml", "go.mod", "pom.xml", "composer.json", "requirements.txt", "Gemfile", "build.gradle", "build.gradle.kts", "pubspec.yaml", "Package.swift")

func repoCoverage(in toolPlanInput) ([]ToolFinding, []string, bool) {
	manifests := in.named(func(p string) bool { return manifestBases[path.Base(p)] })
	source := map[string][]string{}
	for _, p := range in.Paths {
		ext := repoExt(p)
		if !repoSourceExts[ext] {
			continue
		}
		family := ext
		switch ext {
		case "c", "cc", "cpp", "h", "hpp", "m", "mm":
			family = "code.c-family"
		case "php", "rb":
			family = "code.php-ruby"
		}
		source[family] = append(source[family], p)
	}
	in.observe("manifests", manifests)
	in.observe("sourcesByFamily", source)
	in.observe("frozenFiles", len(in.Paths))
	return nil, nil, true
}

var repoBarrel = regexp.MustCompile(`^export\s+(?:type\s+)?(?:\*|\{[^}]*\})\s+from\s+['"]`)
var symbolDecl = regexp.MustCompile(`(?m)^[ \t]*(?:export\s+|pub\s+|async\s+)*(?:fn|function|class|interface|struct|type|trait|protocol)\s+([A-Za-z_]\w*)`)

type structureFact struct {
	Path      string   `json:"path"`
	Lines     int      `json:"lines"`
	Barrel    bool     `json:"barrel,omitempty"`
	OverLimit bool     `json:"overReviewLimit,omitempty"`
	SingleUse []string `json:"singleOccurrenceCandidates,omitempty"`
}

func repoStructure(in toolPlanInput) ([]ToolFinding, []string, bool) {
	files := in.repoTexts(func(p string) bool { return repoSourceExts[repoExt(p)] && !repoGenerated(p) })
	occurrences := map[string]int{}
	for _, f := range files {
		for _, word := range repoWordRe.FindAllString(f.text, -1) {
			occurrences[word]++
		}
	}
	facts := make([]structureFact, 0, len(files))
	limit := repoDecompLimit(in)
	for _, f := range files {
		lines := repoSplitLines(f.text)
		row := structureFact{Path: f.path, Lines: len(lines), OverLimit: len(lines) > limit}
		if slices.Contains(repoJSExts, path.Ext(f.path)) {
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if line == "" || repoCommentLine(line) {
					continue
				}
				row.Barrel = repoBarrel.MatchString(line)
				if !row.Barrel {
					break
				}
			}
		}
		for _, m := range symbolDecl.FindAllStringSubmatch(f.text, -1) {
			if occurrences[m[1]] == 1 {
				row.SingleUse = append(row.SingleUse, m[1])
			}
		}
		facts = append(facts, row)
	}
	in.observe("structure", facts)
	in.observe("reviewLimit", limit)
	return nil, nil, len(facts) > 0
}

var hookBranch = regexp.MustCompile(`\b(?:if|for|while)\s*\(|\b(?:else|switch)\s*\{`)
var hookCall = regexp.MustCompile(`\buse(?:State|Effect|Context|Callback|Memo|Ref|Reducer|LayoutEffect)\s*\(`)

func repoHooks(in toolPlanInput) ([]ToolFinding, []string, bool) {
	var found []ToolFinding
	var configs, calls []string
	for _, f := range in.repoTexts(func(p string) bool {
		return strings.Contains(path.Base(p), "eslint") || path.Base(p) == "package.json" || slices.Contains(repoJSExts, path.Ext(p))
	}) {
		if strings.Contains(path.Base(f.path), "eslint") || path.Base(f.path) == "package.json" {
			if strings.Contains(f.text, "react-hooks") {
				configs = append(configs, f.path)
			}
			continue
		}
		depth := 0
		for i, line := range repoSplitLines(f.text) {
			t := strings.TrimSpace(line)
			if repoCommentLine(t) || t == "" {
				continue
			}
			branch := hookBranch.FindStringIndex(t)
			call := hookCall.FindStringIndex(t)
			if call != nil {
				calls = append(calls, fmt.Sprintf("%s:%d", f.path, i+1))
				if depth > 0 || branch != nil && branch[0] < call[0] {
					found = append(found, repoFinding("conditional-hook-candidate", "low", f.path, i+1, "Check the hook call order across this branch against the React lint results."))
				}
			}
			if branch != nil && depth == 0 && strings.Contains(t, "{") {
				depth = strings.Count(t[branch[0]:], "{") - strings.Count(t[branch[0]:], "}")
			} else if depth > 0 {
				depth += strings.Count(t, "{") - strings.Count(t, "}")
			}
			if depth < 0 {
				depth = 0
			}
		}
	}
	in.observe("hookCalls", calls)
	in.observe("hookPolicyReferences", configs)
	return found, nil, len(calls) > 0 || len(configs) > 0
}

type frameworkSite struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
	Kind string `json:"kind"`
}

var backendSite = regexp.MustCompile(`(?i)(?:@\w+\.(get|post|put|delete|patch|route)|\b(?:router|app|server|mux|http|r)\.(get|post|put|patch|delete|route|handlefunc|handle))\s*\(\s*["'/]`)
var dataSite = regexp.MustCompile(`(?i)(?:@(?:Table|Entity)\b|\bmodel\s+[A-Za-z_]\w*\s*\{|\b(?:CREATE\s+(?:TEMPORARY\s+)?(?:TABLE|VIEW)|(?:pg|mysql|sqlite)Table|models\.Model|DeclarativeBase|CREATE INDEX)\b)`)
var browserFamilies = repoSet("react", "next", "nuxt", "vue", "svelte", "sveltekit", "remix", "astro", "angular", "solid", "preact", "qwik")
var serverFamilies = repoSet("go-web", "rust-web", "ktor", "spring", "django", "flask", "fastapi", "rails", "laravel", "express", "fastify", "hono", "nest", "aspnet", "koa", "axum", "actix-web", "rocket", "warp", "gin", "echo", "chi", "gorilla/mux")

func frameworkInventory(kind string) func(toolPlanInput) ([]ToolFinding, []string, bool) {
	return func(in toolPlanInput) ([]ToolFinding, []string, bool) {
		var sites []frameworkSite
		var families []string
		for _, p := range in.Paths {
			base := path.Base(p)
			if manifestBases[base] {
				if text, ok := in.text(p); ok {
					for _, dep := range inventoryDependencies(base, []byte(text)) {
						family := frameworkFamily(dep)
						if family == "" {
							family = strings.ToLower(dep)
						}
						if kind == "frontend" && browserFamilies[family] || kind == "backend" && serverFamilies[family] {
							families = append(families, family)
							sites = append(sites, frameworkSite{p, 0, family})
						}
					}
				}
				continue
			}
			if repoGenerated(p) || repoIsTest(p) {
				continue
			}
			ext := repoExt(p)
			if kind == "frontend" {
				if slices.Contains([]string{"jsx", "tsx", "svelte", "vue", "astro"}, ext) || strings.HasSuffix(p, ".component.ts") {
					sites = append(sites, frameworkSite{p, 0, "component"})
				}
				continue
			}
			if !repoSourceExts[ext] && ext != "prisma" {
				continue
			}
			if kind == "data" && ext == "sql" {
				sites = append(sites, frameworkSite{p, 0, "sql"})
			}
			text, ok := in.text(p)
			if !ok {
				continue
			}
			re := backendSite
			if kind == "data" {
				re = dataSite
			}
			for i, line := range repoSplitLines(text) {
				if !repoCommentLine(strings.TrimSpace(line)) && re.MatchString(line) {
					sites = append(sites, frameworkSite{p, i + 1, kind})
				}
			}
		}
		in.observe("frameworks", sortedUniqueStrings(families))
		in.observe("sites", sites)
		return nil, nil, len(sites) > 0
	}
}

func repoApplePlatform(in toolPlanInput) ([]ToolFinding, []string, bool) {
	sources := in.repoTexts(func(p string) bool { return slices.Contains([]string{"swift", "m", "mm"}, repoExt(p)) })
	var found []ToolFinding
	for _, f := range sources {
		for i, line := range repoSplitLines(f.text) {
			if !repoCommentLine(strings.TrimSpace(line)) && repoAnyOf(line, []string{"import UIKit", "import AppKit", "import SwiftUI", "@objc"}) {
				found = append(found, repoFinding("apple.platform-api", "medium", f.path, i+1, "Confirm the platform API against the file's target membership and minimum deployment version."))
				break
			}
		}
	}
	in.observe("platformFiles", in.named(func(p string) bool {
		return path.Base(p) == "Package.swift" || path.Base(p) == "project.pbxproj" || path.Ext(p) == ".plist" || path.Ext(p) == ".entitlements"
	}))
	return found, nil, len(sources) > 0
}

func repoDistribution(in toolPlanInput) ([]ToolFinding, []string, bool) {
	var licenses, provenance, boms, manifests []string
	var gaps []string
	for _, p := range in.Paths {
		name := strings.ToLower(path.Base(p))
		switch {
		case strings.HasPrefix(name, "license") || strings.HasPrefix(name, "licence") || name == "copying":
			licenses = append(licenses, p)
		case strings.HasSuffix(name, ".intoto.jsonl") || strings.Contains(name, "provenance") && strings.HasSuffix(name, ".json"):
			text, ok := in.text(p)
			if !ok {
				continue
			}
			valid := false
			if strings.HasSuffix(name, ".jsonl") {
				for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
					var envelope struct{ Payload, PayloadType, PredicateType string }
					valid = json.Unmarshal([]byte(line), &envelope) == nil && (envelope.PredicateType != "" || envelope.Payload != "" && envelope.PayloadType != "")
					if !valid {
						break
					}
				}
			} else {
				var doc struct {
					PredicateType string
					Subject       []json.RawMessage
				}
				valid = json.Unmarshal([]byte(text), &doc) == nil && doc.PredicateType != "" && len(doc.Subject) > 0
			}
			if !valid {
				gaps = append(gaps, "unrecognized-provenance:"+p)
			} else {
				provenance = append(provenance, p)
			}
		case strings.HasSuffix(name, ".spdx.json") || strings.HasSuffix(name, ".cdx.json") || name == "bom.json" || name == "sbom.json":
			text, ok := in.text(p)
			if !ok {
				continue
			}
			var doc struct {
				SpdxVersion, BomFormat string
				Packages, Components   []json.RawMessage
			}
			if json.Unmarshal([]byte(text), &doc) != nil || !(strings.HasPrefix(doc.SpdxVersion, "SPDX-") && doc.Packages != nil || doc.BomFormat == "CycloneDX" && doc.Components != nil) {
				gaps = append(gaps, "unrecognized-sbom:"+p)
			} else {
				boms = append(boms, p)
			}
		case manifestBases[path.Base(p)]:
			manifests = append(manifests, p)
		}
	}
	if len(manifests) == 0 && len(licenses)+len(boms)+len(provenance) == 0 {
		return nil, nil, false
	}
	if len(licenses) == 0 {
		gaps = append(gaps, "license-evidence-missing")
	}
	if len(provenance) == 0 {
		gaps = append(gaps, "provenance-evidence-missing")
	}
	if len(boms) == 0 {
		gaps = append(gaps, "sbom-evidence-missing")
	}
	sort.Strings(gaps)
	in.observe("licenses", licenses)
	in.observe("sboms", boms)
	in.observe("provenance", provenance)
	in.observe("manifests", manifests)
	in.observe("scope", "tracked document structure only; signature and release admission belong to the release pipeline")
	return nil, gaps, true
}
