package audit

import (
	"encoding/json"
	"path"
	"sort"
	"strings"
)

// LanguageScope is one source language that Classify leaves unclassified but
// the inventory counts as first-party source (inventorySourcePath). It records
// which registry providers name the language and which of those the Go build
// can actually execute, so a reader can tell provider-backed languages from
// inventory-only ones.
type LanguageScope struct {
	Language            string   `json:"language"`
	Extensions          []string `json:"extensions"`
	Files               []string `json:"files"`
	Providers           []string `json:"providers"`
	ExecutableProviders []string `json:"executableProviders"`
	Lenses              []string `json:"lenses"`
	Status              string   `json:"status"`
}

// Language coverage statuses.
const (
	LanguageExecutable    = "executable-provider"
	LanguageRegistered    = "registered-provider-not-executable"
	LanguageInventoryOnly = "inventory-and-lens-only"
)

// AuditScope extends Scope with the languages Classify does not bucket. Scope
// itself is unchanged so existing consumers keep their exact output; audit runs
// use ClassifyAudit.
type AuditScope struct {
	Scope
	Languages     []LanguageScope `json:"languages"`
	InventoryOnly []string        `json:"inventory_only_languages"`
}

var languageByExtension = map[string]string{
	".astro": "astro", ".bash": "shell", ".sh": "shell", ".zsh": "shell",
	".c": "c-cpp", ".h": "c-cpp", ".cc": "c-cpp", ".cpp": "c-cpp", ".cxx": "c-cpp", ".hh": "c-cpp", ".hpp": "c-cpp",
	".m": "objective-c", ".mm": "objective-c",
	".cs": "csharp", ".dart": "dart", ".erb": "ruby", ".rb": "ruby",
	".erl": "erlang", ".ex": "elixir", ".exs": "elixir",
	".fs": "fsharp", ".fsx": "fsharp", ".hs": "haskell", ".html": "html",
	".java": "java", ".jl": "julia", ".kt": "kotlin", ".kts": "kotlin",
	".lua": "lua", ".php": "php", ".phtml": "php", ".pl": "perl", ".pm": "perl",
	".ps1": "powershell", ".psm1": "powershell", ".r": "r", ".scala": "scala",
	".svelte": "svelte", ".swift": "swift", ".vb": "vb", ".vue": "vue",
}

// nativeExecutableProviders are the registry providers the Go build executes
// itself. Every other planned provider is settled with an explicit
// provider-execution-unavailable gap; it is never reported as passed.
var nativeExecutableProviders = map[string]bool{
	"security.scanner-shellcheck":          true,
	"code.javascript.native":               true,
	"code.python":                          true,
	"docs.contract":                        true,
	"imported.sarif":                       true,
	"legacy.visual.core":                   true,
	"governance.policy":                    true,
	"governance.capability-ownership":      true,
	"legacy.infrastructure.internal-suite": true,
	"legacy.data.internal-suite":           true,
	"legacy.accessibility.internal-suite":  true,
	"legacy.framework.major-suite":         true,
}

// NativeExecutableProvider reports whether the Go build has an executor.
func NativeExecutableProvider(id string) bool { return nativeExecutableProviders[id] }

// ClassifyAudit runs Classify and then gives every extension that the inventory
// counts as source (but Classify does not scope) a language scope. Files that
// stay unclassified are those the inventory does not treat as source either.
func ClassifyAudit(paths []string) (AuditScope, error) {
	base, err := Classify(paths)
	if err != nil {
		return AuditScope{}, err
	}
	out := AuditScope{Scope: base, Languages: []LanguageScope{}, InventoryOnly: []string{}}
	byLanguage := map[string]*LanguageScope{}
	remaining := make([]string, 0, len(base.Unclassified))
	for _, p := range base.Unclassified {
		ext := strings.ToLower(path.Ext(path.Base(p)))
		language, ok := languageByExtension[ext]
		if !ok || !inventorySourcePath(p) {
			remaining = append(remaining, p)
			continue
		}
		entry := byLanguage[language]
		if entry == nil {
			entry = &LanguageScope{Language: language, Extensions: []string{}, Files: []string{}, Providers: []string{}, ExecutableProviders: []string{}, Lenses: []string{}}
			byLanguage[language] = entry
		}
		entry.Files = append(entry.Files, p)
		if !containsText(entry.Extensions, ext) {
			entry.Extensions = append(entry.Extensions, ext)
		}
		out.Classified++
	}
	out.Unclassified = remaining
	specs, specErr := LoadNativeDefaultProviderSpecs()
	lenses := []string{}
	if specErr == nil {
		for _, spec := range specs {
			if spec.Selectable && spec.Role == "adjudicator" && strings.HasPrefix(spec.ID, "reasoning.") && selectorOp(spec.Selector) == "sourceFilesAtLeast" {
				lenses = append(lenses, spec.ID)
			}
		}
	}
	names := make([]string, 0, len(byLanguage))
	for name := range byLanguage {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		entry := byLanguage[name]
		sort.Strings(entry.Files)
		sort.Strings(entry.Extensions)
		entry.Lenses = append(entry.Lenses, lenses...)
		if specErr == nil {
			for _, spec := range specs {
				if !spec.Selectable {
					continue
				}
				for _, ext := range selectorExtensions(spec.Selector) {
					if containsText(entry.Extensions, "."+ext) {
						entry.Providers = append(entry.Providers, spec.ID)
						if nativeExecutableProviders[spec.ID] {
							entry.ExecutableProviders = append(entry.ExecutableProviders, spec.ID)
						}
						break
					}
				}
			}
		}
		switch {
		case len(entry.ExecutableProviders) > 0:
			entry.Status = LanguageExecutable
		case len(entry.Providers) > 0:
			entry.Status = LanguageRegistered
		default:
			entry.Status = LanguageInventoryOnly
		}
		if entry.Status != LanguageExecutable {
			out.InventoryOnly = append(out.InventoryOnly, name)
		}
		out.Languages = append(out.Languages, *entry)
	}
	return out, nil
}

func containsText(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func selectorOp(raw json.RawMessage) string {
	var selector struct {
		Op string `json:"op"`
	}
	if json.Unmarshal(raw, &selector) != nil {
		return ""
	}
	return selector.Op
}

// selectorExtensions returns every extension (lower case, no dot) a selector
// tree names, including nested any/all selectors.
func selectorExtensions(raw json.RawMessage) []string {
	var node struct {
		Extensions []string          `json:"extensions"`
		Selectors  []json.RawMessage `json:"selectors"`
	}
	if json.Unmarshal(raw, &node) != nil {
		return nil
	}
	out := make([]string, 0, len(node.Extensions))
	for _, ext := range node.Extensions {
		out = append(out, strings.ToLower(strings.TrimPrefix(ext, ".")))
	}
	for _, child := range node.Selectors {
		out = append(out, selectorExtensions(child)...)
	}
	return out
}
