package devcli

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Orthic-Labs/legion/internal/gatetools"
	"github.com/Orthic-Labs/legion/internal/skills"
)

type dependencyResource struct {
	Class      string `json:"class"`
	Path       string `json:"path"`
	Capability string `json:"capability"`
}

// dependencyProblems compares a skill's dependencies.json with its files: each
// declared path is there, inside the library; each document of the package that
// SKILL.md or a GUIDE.md names is declared; and the host capabilities are those
// of the frontmatter. Another skill's files are that skill's to declare.
func dependencyProblems(base string, tree skills.DocTree, folder string, resources []dependencyResource) ([]string, error) {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, folder+": "+fmt.Sprintf(format, args...))
	}
	declared := map[string]bool{}
	var hosts []string
	for _, r := range resources {
		switch r.Class {
		case "PACKAGE_INTERNAL":
			p := path.Join(folder, r.Path)
			if r.Path == "" || path.IsAbs(r.Path) || strings.Contains(r.Path, "\\") || !filepath.IsLocal(filepath.FromSlash(p)) {
				add("dependencies.json path %q leaves the skill library", r.Path)
				continue
			}
			if _, err := os.Stat(filepath.Join(base, filepath.FromSlash(p))); err != nil {
				add("dependencies.json names %q, which is not there", r.Path)
				continue
			}
			declared[p] = true
		case "HOST_CAPABILITY":
			hosts = append(hosts, r.Capability)
		}
	}
	covered := func(p string) bool {
		for ; p != "." && p != "/"; p = path.Dir(p) {
			if declared[p] {
				return true
			}
		}
		return false
	}
	reported := map[string]bool{}
	for _, file := range tree.Files(folder) {
		if name := path.Base(file); name != "SKILL.md" && name != "GUIDE.md" {
			continue
		}
		refs, err := tree.Refs(folder, file)
		if err != nil {
			return nil, err
		}
		for _, ref := range refs {
			switch {
			case ref.Path == "":
				add("%s names %q, which is not there", strings.TrimPrefix(file, folder+"/"), ref.Target)
			case ref.Path == folder+"/SKILL.md" || reported[ref.Path] || covered(ref.Path):
			case strings.HasPrefix(ref.Path, folder+"/") || strings.HasPrefix(ref.Path, "_shared/"):
				reported[ref.Path] = true
				add("%s names %q, which dependencies.json does not declare", strings.TrimPrefix(file, folder+"/"), ref.Target)
			}
		}
	}
	text, err := gatetools.ReadText(filepath.Join(base, filepath.FromSlash(folder), "SKILL.md"))
	if os.IsNotExist(err) {
		return problems, nil
	}
	if err != nil {
		return nil, err
	}
	front, _ := gatetools.SplitFrontmatter(text)
	meta, err := gatetools.LibParseYAML(front)
	if err != nil {
		return nil, fmt.Errorf("%s: SKILL.md: %w", folder, err)
	}
	metadata, _ := meta["metadata"].(map[string]any)
	legion, _ := metadata["legion"].(map[string]any)
	var required []string
	list, _ := legion["host_requirements"].([]any)
	for _, v := range list {
		if name, ok := v.(string); ok {
			required = append(required, name)
		}
	}
	slices.Sort(hosts)
	slices.Sort(required)
	if !slices.Equal(hosts, required) {
		add("dependencies.json declares the host capabilities %v and SKILL.md requires %v", hosts, required)
	}
	return problems, nil
}
