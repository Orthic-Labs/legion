package skills

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// DocRef is one local Markdown file that a skill document names, as a link or in
// backticks with a folder (`references/x.md`). Path is the file it resolves to,
// relative to the tree, or "" when the tree does not hold it.
type DocRef struct {
	File, Target, Path string
}

var (
	docRefRE = regexp.MustCompile("`((?:[A-Za-z0-9_.-]+/)+[A-Za-z0-9_.-]+\\.md)(?:#[^`\\s]*|:[0-9]+(?:-[0-9]+)?)?`" +
		`|\]\(\s*<?([^)\s<>#]+\.md)(?:#[^)]*)?>?\s*\)`)
	docFenceRE = regexp.MustCompile("(?ms)^[ \t]*(```|~~~).*?(?:^[ \t]*(?:```|~~~)[ \t]*$|\\z)")
)

// docRefRoots are the folders a skill's own references start with: a path under
// one of them is the package's, whether or not the file is there.
var docRefRoots = map[string]bool{"references": true, "specialists": true, "_shared": true, "library": true, "skills": true}

// DocTree is a tree of skill documents: skill-library/library with its domains,
// or the flattened skills folder of the plugin.
type DocTree struct {
	root  string
	files []string
}

// ReadDocTree lists the Markdown files under root.
func ReadDocTree(root string) (DocTree, error) {
	tree := DocTree{root: root}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() && strings.EqualFold(filepath.Ext(p), ".md") {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			tree.files = append(tree.files, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(tree.files)
	return tree, err
}

// Files are the Markdown files of one skill folder, relative to the tree. The
// evals of a skill quote prompts and are no instructions.
func (t DocTree) Files(skill string) []string {
	var out []string
	for _, f := range t.files {
		if strings.HasPrefix(f, skill+"/") && !strings.HasPrefix(f, skill+"/evals/") {
			out = append(out, f)
		}
	}
	return out
}

// Refs reads the local Markdown references of one document. A reference resolves
// from the document's folder or from its skill's folder. One that does not is
// returned with no Path only when it is the package's own: it starts with a dot
// folder or a skill's folder, or is the tail of a file the tree holds. Any other
// path (docs/product.md, artifacts/plan.md) is an example in the user's project.
func (t DocTree) Refs(skill, file string) ([]DocRef, error) {
	raw, err := os.ReadFile(filepath.Join(t.root, filepath.FromSlash(file)))
	if err != nil {
		return nil, err
	}
	text := docFenceRE.ReplaceAllString(string(raw), "")
	seen := map[string]bool{}
	var out []DocRef
	for _, m := range docRefRE.FindAllStringSubmatch(text, -1) {
		target, link := m[1], false
		if target == "" {
			target, link = m[2], true
		}
		if seen[target] || strings.Contains(target, "://") || strings.HasPrefix(target, "/") || strings.ContainsAny(target, "*{}$") {
			continue
		}
		seen[target] = true
		ref := DocRef{File: file, Target: target}
		bases := []string{path.Dir(file), skill}
		if top, _, _ := strings.Cut(target, "/"); top == "skills" || top == "agents" || top == "roster" {
			bases = append(bases, "") // the plugin's own root
		}
		for _, base := range bases {
			p := path.Join(base, target)
			if p == ".." || strings.HasPrefix(p, "../") {
				continue
			}
			if info, err := os.Stat(filepath.Join(t.root, filepath.FromSlash(p))); err == nil && info.Mode().IsRegular() {
				ref.Path = p
				break
			}
		}
		if ref.Path == "" && !link && !t.owns(target) {
			continue
		}
		out = append(out, ref)
	}
	return out, nil
}

func (t DocTree) owns(target string) bool {
	first, _, _ := strings.Cut(target, "/")
	if first == "." || first == ".." || docRefRoots[first] {
		return true
	}
	for _, f := range t.files {
		if strings.HasSuffix(f, "/"+target) || f == target {
			return true
		}
	}
	return false
}
