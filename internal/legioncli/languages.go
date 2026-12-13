package legioncli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	maxLanguageDepth    = 6
	maxLanguageEntries  = 50000
	maxLanguageEvidence = 5
	maxLanguageManifest = 1 << 20
)

var languageSkipDirs = map[string]bool{
	".git": true, ".audit": true, ".build": true, ".next": true, ".venv": true,
	"DerivedData": true, "Pods": true, "__pycache__": true, "build": true,
	"dist": true, "node_modules": true, "target": true, "vendor": true,
	"venv": true, "tests": true, "test": true, "fixtures": true,
	"__fixtures__": true, "examples": true, "bench": true, "migration": true,
	"testdata": true, "third_party": true, ".github": true,
}

type languageScan struct {
	found            map[string][]string
	entriesSeen      int
	entriesTruncated bool
	depthLimited     bool
}

type languageFamily struct {
	id, kind  string
	providers []string
}

var languageFamilies = []languageFamily{
	{"language.rust", "language", []string{"code.rust", "security.rust-advisories", "security.rust-policy", "security.rust-unsafe", "stack.rust-outdated", "quality.rust-unused-deps", "code.rust.targets", "architecture.structure", "security.surface-model", "security.attack-path-synthesis", "security.chain-adjudication"}},
	{"language.javascript", "language", []string{"code.javascript", "security.node-dependencies", "security.js-licenses", "stack.node-outdated", "code.javascript.native", "architecture.structure", "security.surface-model", "security.attack-path-synthesis", "security.chain-adjudication"}},
	{"language.typescript", "language", []string{"code.javascript", "code.javascript.native", "quality.types", "security.surface-model", "security.attack-path-synthesis", "security.chain-adjudication"}},
	{"language.swift", "language", []string{"quality.swift-lint", "apple.platform", "code.mobile", "code.apple.targets"}},
	{"language.python", "language", []string{"code.python", "security.python-dependencies", "security.surface-model", "security.attack-path-synthesis", "security.chain-adjudication"}},
	{"language.kotlin", "language", []string{"code.kotlin.detekt-source", "code.kotlin.detekt-typed", "code.android.lint"}},
	{"framework.react", "framework", []string{"react.hooks-config", "framework.frontend"}},
	{"framework.next", "framework", []string{"framework.frontend"}},
	{"framework.tauri", "framework", []string{"tauri.capabilities", "tauri.contract-mirror", "security.surface-model", "security.attack-path-synthesis", "security.chain-adjudication"}},
	{"framework.android", "framework", []string{"code.android.lint"}},
	{"framework.nginx", "framework", []string{"framework.nginx"}},
}

func (s *languageScan) note(id, rel string) {
	for _, x := range s.found[id] {
		if x == rel {
			return
		}
	}
	if len(s.found[id]) < maxLanguageEvidence {
		s.found[id] = append(s.found[id], rel)
	}
}

func manifestText(path string) (string, bool) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxLanguageManifest {
		return "", false
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(info, st) {
		return "", false
	}
	b, err := io.ReadAll(io.LimitReader(f, maxLanguageManifest+1))
	return string(b), err == nil && len(b) <= maxLanguageManifest && utf8.Valid(b)
}

func mentionsTauri(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "[dependencies.tauri") || strings.HasPrefix(trimmed, "[build-dependencies.tauri") {
			return true
		}
		if strings.HasPrefix(trimmed, "tauri") && len(trimmed) > 5 && strings.Contains(" =-.", trimmed[5:6]) {
			return true
		}
	}
	return false
}

func (s *languageScan) visitFile(name, path, rel string) {
	switch name {
	case "Cargo.toml":
		text, readable := manifestText(path)
		s.note("language.rust", rel)
		if readable && mentionsTauri(text) {
			s.note("framework.tauri", rel)
		}
	case "package.json":
		text, readable := manifestText(path)
		s.note("language.javascript", rel)
		var manifest map[string]any
		if readable && json.Unmarshal([]byte(text), &manifest) == nil {
			deps := map[string]bool{}
			for _, key := range []string{"dependencies", "devDependencies", "peerDependencies"} {
				if obj, ok := manifest[key].(map[string]any); ok {
					for dep := range obj {
						deps[dep] = true
					}
				}
			}
			if deps["typescript"] {
				s.note("language.typescript", rel)
			}
			if deps["react"] || deps["react-dom"] {
				s.note("framework.react", rel)
			}
			if deps["next"] {
				s.note("framework.next", rel)
			}
			for dep := range deps {
				if strings.HasPrefix(dep, "@tauri-apps/") {
					s.note("framework.tauri", rel)
					break
				}
			}
		}
	case "tsconfig.json":
		s.note("language.typescript", rel)
	case "tauri.conf.json", "tauri.conf.json5", "Tauri.toml":
		s.note("framework.tauri", rel)
	case "Package.swift":
		s.note("language.swift", rel)
	case "build.gradle.kts", "settings.gradle.kts":
		s.note("language.kotlin", rel)
	case "AndroidManifest.xml":
		s.note("framework.android", rel)
	case "nginx.conf":
		s.note("framework.nginx", rel)
	case "pyproject.toml", "requirements.txt", "setup.py", "Pipfile":
		s.note("language.python", rel)
	}
}

func scanLanguages(root string) languageScan {
	s := languageScan{found: map[string][]string{}}
	pending := []struct {
		path  string
		depth int
	}{{root, 0}}
	for len(pending) > 0 {
		item := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		entries, err := os.ReadDir(item.path)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if s.entriesSeen >= maxLanguageEntries {
				s.entriesTruncated = true
				return s
			}
			s.entriesSeen++
			name := entry.Name()
			path := filepath.Join(item.path, name)
			rel, err := filepath.Rel(root, path)
			if err != nil {
				rel = path
			}
			rel = filepath.ToSlash(rel)
			if entry.IsDir() {
				slashed := "/" + rel + "/"
				if languageSkipDirs[name] || strings.HasPrefix(name, ".") || strings.Contains(slashed, "/tests/") || strings.Contains(slashed, "/fixtures/") {
					continue
				}
				if strings.HasSuffix(name, ".xcodeproj") || strings.HasSuffix(name, ".xcworkspace") {
					s.note("language.swift", rel)
					continue
				}
				if item.depth+1 > maxLanguageDepth {
					s.depthLimited = true
					continue
				}
				pending = append(pending, struct {
					path  string
					depth int
				}{path, item.depth + 1})
			} else if entry.Type().IsRegular() {
				s.visitFile(name, path, rel)
			}
		}
	}
	return s
}

func languageRegistryIDs() (map[string]bool, error) {
	v, err := load("providers.json")
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	providers, ok := v["providers"].([]any)
	if !ok {
		return nil, fmt.Errorf("provider registry has no providers")
	}
	for _, raw := range providers {
		p, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if selectable, ok := p["selectable"].(bool); ok && !selectable {
			continue
		}
		id, _ := p["id"].(string)
		ids[strings.TrimPrefix(id, "legacy.")] = true
	}
	return ids, nil
}

func languages(root string) (map[string]any, error) {
	root = abs(root)
	scan := scanLanguages(root)
	registry, err := languageRegistryIDs()
	if err != nil {
		return nil, err
	}
	rows := make([]any, 0)
	for _, family := range languageFamilies {
		if _, ok := scan.found[family.id]; !ok {
			continue
		}
		providers := make([]any, 0)
		for _, id := range family.providers {
			if registry[id] {
				providers = append(providers, id)
			}
		}
		rows = append(rows, map[string]any{"id": family.id, "kind": family.kind, "qualification": "unproven", "providers": providers, "evidence": scan.found[family.id]})
	}
	return map[string]any{"schemaVersion": 1, "kind": "legion-languages", "repository": map[string]any{"root": root}, "languages": rows, "scan": map[string]any{"entriesSeen": scan.entriesSeen, "entriesTruncated": scan.entriesTruncated, "depthLimited": scan.depthLimited}}, nil
}
