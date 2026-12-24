package xtask

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/gatetools"
)

type assembleRequirement struct {
	Class      string `json:"class"`
	Capability string `json:"capability"`
}

// assembleCatalog builds the catalog `legion status` reads: the skills of the
// library manifest and the commands under skills/. Every field comes from a
// skill's own files and the capability registry, so the shipped status cannot
// name a requirement that a skill dropped.
func assembleCatalog(repo string) (map[string]any, error) {
	var registry struct {
		Capabilities map[string]map[string]any `json:"capabilities"`
	}
	if err := assembleReadJSON(filepath.Join(repo, "src", "registry", "capabilities.json"), &registry); err != nil {
		return nil, err
	}
	detail := func(skill, id string) (map[string]any, error) {
		c, ok := registry.Capabilities[id]
		if !ok {
			return nil, fmt.Errorf("assemble: skill %s requires %q, which src/registry/capabilities.json does not declare", skill, id)
		}
		return map[string]any{"id": id, "degradation": c["degradation"], "remedy": c["remedy"], "probe": c["probe"]}, nil
	}
	bundles := []any{}
	seen := map[string]bool{}
	add := func(id, description, domain, dir string, explicit bool, effects, requirements []string) error {
		if seen[id] {
			return fmt.Errorf("assemble: two skills are named %q", id)
		}
		seen[id] = true
		details := []any{}
		for _, r := range requirements {
			d, err := detail(id, r)
			if err != nil {
				return err
			}
			details = append(details, d)
		}
		scoped, err := assembleScopedRequirements(dir, func(r string) (map[string]any, error) { return detail(id, r) })
		if err != nil {
			return err
		}
		kind, discoverability := "capability", "public"
		if explicit {
			kind, discoverability = "entrypoint", "explicit"
		}
		bundles = append(bundles, map[string]any{
			"id": id, "name": id, "description": description, "kind": kind, "discoverability": discoverability, "domain": domain,
			"effects": effects, "hostRequirements": requirements, "hostRequirementDetails": details, "scopedRequirementDetails": scoped,
			"source": "skills/" + id + "/SKILL.md", "manifest": nil,
		})
		return nil
	}

	var library struct {
		Skills []struct {
			ID           string   `json:"id"`
			Path         string   `json:"path"`
			Domain       string   `json:"domain"`
			Description  string   `json:"description"`
			Explicit     bool     `json:"disable_model_invocation"`
			Effects      []string `json:"effects"`
			Requirements []string `json:"host_requirements"`
		} `json:"skills"`
	}
	if err := assembleReadJSON(filepath.Join(repo, "skill-library", "library", "manifest.json"), &library); err != nil {
		return nil, err
	}
	for _, s := range library.Skills {
		dir := filepath.Join(repo, "skill-library", filepath.FromSlash(s.Path))
		if err := add(s.ID, s.Description, s.Domain, dir, s.Explicit, assembleNoNil(s.Effects), assembleNoNil(s.Requirements)); err != nil {
			return nil, err
		}
	}

	commands, err := os.ReadDir(filepath.Join(repo, "skills"))
	if err != nil {
		return nil, fmt.Errorf("assemble: %w", err)
	}
	for _, e := range commands {
		dir := filepath.Join(repo, "skills", e.Name())
		raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("assemble: %w", err)
		}
		front, _ := gatetools.SplitFrontmatter(string(gatetools.LibNormalize(raw)))
		meta, err := gatetools.LibParseYAML(front)
		if err != nil {
			return nil, fmt.Errorf("assemble: skills/%s/SKILL.md: %w", e.Name(), err)
		}
		description, _ := meta["description"].(string)
		explicit, _ := meta["disable-model-invocation"].(bool)
		requirements, err := assembleCommandRequirements(dir)
		if err != nil {
			return nil, err
		}
		if err := add(e.Name(), description, "core", dir, explicit, []string{}, requirements); err != nil {
			return nil, err
		}
	}
	sort.Slice(bundles, func(i, j int) bool {
		return bundles[i].(map[string]any)["id"].(string) < bundles[j].(map[string]any)["id"].(string)
	})
	return map[string]any{
		"schemaVersion": 2,
		"generatedFrom": []string{"skill-library/library/manifest.json", "skills/*/SKILL.md", "src/registry/capabilities.json"},
		"bundles":       bundles,
	}, nil
}

// assembleCommandRequirements are the capabilities a command's dependencies.json
// declares. A command without the file, an alias for one, requires none itself.
func assembleCommandRequirements(dir string) ([]string, error) {
	var declared struct {
		Resources []assembleRequirement `json:"resources"`
	}
	err := assembleReadJSON(filepath.Join(dir, "dependencies.json"), &declared)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	out := []string{}
	for _, r := range declared.Resources {
		if r.Class == "HOST_CAPABILITY" {
			out = append(out, r.Capability)
		}
	}
	return out, nil
}

// assembleScopedRequirements are the capabilities one route of a skill needs, from
// references/route-resources.json: {"workflows": {"xcode-build-test": [...]}}.
func assembleScopedRequirements(dir string, detail func(string) (map[string]any, error)) ([]any, error) {
	var sections map[string]json.RawMessage
	err := assembleReadJSON(filepath.Join(dir, "references", "route-resources.json"), &sections)
	if errors.Is(err, fs.ErrNotExist) {
		return []any{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []any{}
	for section, raw := range sections {
		var routes map[string][]assembleRequirement
		if section == "schema_version" {
			continue
		}
		if err := json.Unmarshal(raw, &routes); err != nil {
			return nil, fmt.Errorf("assemble: %s: %s: %w", filepath.ToSlash(dir), section, err)
		}
		kind := strings.TrimSuffix(section, "s")
		for route, resources := range routes {
			for _, r := range resources {
				if r.Class != "HOST_CAPABILITY" {
					continue
				}
				d, err := detail(r.Capability)
				if err != nil {
					return nil, err
				}
				d["scope"], d["scopeKind"] = kind+":"+route, kind
				out = append(out, d)
			}
		}
	}
	slices.SortFunc(out, func(a, b any) int {
		x, y := a.(map[string]any), b.(map[string]any)
		return strings.Compare(x["scope"].(string)+"\x00"+x["id"].(string), y["scope"].(string)+"\x00"+y["id"].(string))
	})
	return out, nil
}

func assembleNoNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func assembleReadJSON(path string, into any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("assemble: %w", err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("assemble: %s: %w", filepath.ToSlash(path), err)
	}
	return nil
}
