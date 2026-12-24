package xtask

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/skills"
)

var (
	assembleRefLink    = regexp.MustCompile(`\]\(\s*<?([^)\s<>]+)`)
	assembleRefDef     = regexp.MustCompile(`(?m)^[ \t]{0,3}\[[^\]\n]+\]:[ \t]*<?([^\s<>]+)`)
	assembleRefToken   = regexp.MustCompile("(?m)(?:^|[\\s(\\[\"'`=])((?:\\.{1,2}/|library/)[^\\s)\\]\"'`<>,;|]*)")
	assembleRefRooted  = regexp.MustCompile("(?m)(?:^|[\\s(\\[\"'`=])(skills/[A-Za-z0-9_-]+/[^\\s)\\]\"'`<>,;|]*)")
	assembleRefScheme  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	assembleRefLineNum = regexp.MustCompile(`:[0-9]+(-[0-9]+)?$`)
)

const assembleRefLibraryPrefix = "library/"

type assembleRef struct {
	start, end int
	target     string
}

func assembleMaskFences(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	fence := ""
	for _, line := range strings.SplitAfter(text, "\n") {
		trimmed := strings.TrimSpace(line)
		marker := ""
		if strings.HasPrefix(trimmed, "```") {
			marker = "```"
		} else if strings.HasPrefix(trimmed, "~~~") {
			marker = "~~~"
		}
		switch {
		case fence == "" && marker != "":
			fence = marker
			b.WriteString(assembleBlank(line))
		case fence != "":
			if marker == fence {
				fence = ""
			}
			b.WriteString(assembleBlank(line))
		default:
			b.WriteString(line)
		}
	}
	return b.String()
}

func assembleBlank(line string) string {
	out := []byte(line)
	for i, c := range out {
		if c != '\n' {
			out[i] = ' '
		}
	}
	return string(out)
}

func assembleExtractRefs(text string) []assembleRef {
	masked := assembleMaskFences(text)
	seen := map[int]bool{}
	var refs []assembleRef
	add := func(start, end int, linkForm bool) {
		raw := masked[start:end]
		if assembleRefScheme.MatchString(raw) {
			return
		}
		if i := strings.IndexByte(raw, '#'); i >= 0 {
			raw = raw[:i]
		}
		if i := strings.IndexByte(raw, '?'); i >= 0 && linkForm {
			raw = raw[:i]
		}
		for {
			trimmed := strings.TrimRight(raw, ".,:;!")
			trimmed = assembleRefLineNum.ReplaceAllString(trimmed, "")
			if trimmed == raw {
				break
			}
			raw = trimmed
		}
		if raw == "" || seen[start] || assembleRefScheme.MatchString(raw) || strings.HasPrefix(raw, "/") {
			return
		}
		if strings.ContainsAny(raw, "*{}$<>%\\") || strings.Contains(raw, "...") || strings.Contains(raw, "…") {
			return
		}
		library := strings.HasPrefix(raw, assembleRefLibraryPrefix) && strings.Count(raw, "/") >= 2 && path.Ext(raw) != ""
		if !linkForm && !strings.HasPrefix(raw, "../") && !library && !strings.EqualFold(path.Ext(raw), ".md") {
			return
		}
		seen[start] = true
		refs = append(refs, assembleRef{start: start, end: start + len(raw), target: raw})
	}
	for _, m := range assembleRefLink.FindAllStringSubmatchIndex(masked, -1) {
		add(m[2], m[3], true)
	}
	for _, m := range assembleRefDef.FindAllStringSubmatchIndex(masked, -1) {
		add(m[2], m[3], true)
	}
	for _, m := range assembleRefToken.FindAllStringSubmatchIndex(masked, -1) {
		add(m[2], m[3], false)
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].start < refs[j].start })
	return refs
}

func assembleExtractRooted(text string) []string {
	masked := assembleMaskFences(text)
	seen := map[string]bool{}
	var out []string
	for _, m := range assembleRefRooted.FindAllStringSubmatch(masked, -1) {
		raw := m[1]
		if i := strings.IndexByte(raw, '#'); i >= 0 {
			raw = raw[:i]
		}
		for {
			trimmed := assembleRefLineNum.ReplaceAllString(strings.TrimRight(raw, ".,:;!"), "")
			if trimmed == raw {
				break
			}
			raw = trimmed
		}
		if path.Ext(raw) == "" || seen[raw] || strings.ContainsAny(raw, "*{}$<>%\\") || strings.Contains(raw, "...") || strings.Contains(raw, "…") || strings.Contains(raw, "/../") {
			continue
		}
		seen[raw] = true
		out = append(out, raw)
	}
	return out
}

func assembleRefResolve(root, file, target string) (string, bool) {
	resolved := filepath.Join(filepath.Dir(file), filepath.FromSlash(target))
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return filepath.ToSlash(rel), false
	}
	return filepath.ToSlash(rel), true
}

func assembleRefExists(root, file, target string) bool {
	if _, inside := assembleRefResolve(root, file, target); !inside {
		return false
	}
	_, err := os.Lstat(filepath.Join(filepath.Dir(file), filepath.FromSlash(target)))
	return err == nil
}

func assembleMarkdownFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) && p == dir {
				return filepath.SkipAll
			}
			return err
		}
		if d.Type().IsRegular() && strings.EqualFold(filepath.Ext(p), ".md") {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

func assembleRefOwner(plugin, file string) string {
	rel, err := filepath.Rel(plugin, file)
	if err != nil {
		return filepath.Base(file)
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) >= 2 {
		return parts[1]
	}
	return parts[0]
}

// assembleCheckSourceReferences refuses a library whose documents name a file
// of the package that is not there, before the layout is flattened.
func assembleCheckSourceReferences(library string, sources map[string]string) error {
	if len(sources) == 0 {
		return nil
	}
	tree, err := skills.ReadDocTree(library)
	if err != nil {
		return fmt.Errorf("assemble: %w", err)
	}
	var folders []string
	for _, dir := range sources {
		rel, err := filepath.Rel(library, dir)
		if err != nil {
			return fmt.Errorf("assemble: %w", err)
		}
		folders = append(folders, filepath.ToSlash(rel))
	}
	problems, err := assembleMissingDocRefs(tree, folders)
	if err != nil {
		return err
	}
	return assembleRefProblems(problems, "the skill library")
}

func assembleRefProblem(file, target string) string {
	return fmt.Sprintf("%s references %q, which no file in the package answers to", file, target)
}

func assembleMissingDocRefs(tree skills.DocTree, folders []string) ([]string, error) {
	sort.Strings(folders)
	var problems []string
	for _, folder := range folders {
		for _, file := range tree.Files(folder) {
			refs, err := tree.Refs(folder, file)
			if err != nil {
				return nil, fmt.Errorf("assemble: %w", err)
			}
			for _, ref := range refs {
				if ref.Path == "" {
					problems = append(problems, assembleRefProblem(file, ref.Target))
				}
			}
		}
	}
	return problems, nil
}

// assembleSchemeRefs finds legion-skill:// links. No host opens one: a link in
// a shipped file is a path.
func assembleSchemeRefs(plugin string) ([]string, error) {
	var problems []string
	for _, top := range []string{"skills", "roster"} {
		dir := filepath.Join(plugin, top)
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) && p == dir {
					return filepath.SkipAll
				}
				return err
			}
			if !d.Type().IsRegular() {
				return nil
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if i := bytes.Index(raw, []byte("legion-skill://")); i >= 0 {
				rel, _ := filepath.Rel(plugin, p)
				problems = append(problems, fmt.Sprintf("%s:%d holds a legion-skill:// link", filepath.ToSlash(rel), 1+bytes.Count(raw[:i], []byte("\n"))))
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("assemble: %w", err)
		}
	}
	return problems, nil
}

func assembleCheckPluginReferences(plugin string) error {
	problems, err := assembleSchemeRefs(plugin)
	if err != nil {
		return err
	}
	tree, err := skills.ReadDocTree(plugin)
	if err != nil {
		return fmt.Errorf("assemble: %w", err)
	}
	var folders []string
	entries, err := os.ReadDir(filepath.Join(plugin, "skills"))
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("assemble: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			folders = append(folders, "skills/"+e.Name())
		}
	}
	missing, err := assembleMissingDocRefs(tree, folders)
	if err != nil {
		return err
	}
	reported := map[string]bool{}
	for _, top := range []string{"skills", "roster"} {
		files, err := assembleMarkdownFiles(filepath.Join(plugin, top))
		if err != nil {
			return fmt.Errorf("assemble: %w", err)
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				return fmt.Errorf("assemble: %w", err)
			}
			rel, _ := filepath.Rel(plugin, file)
			for _, ref := range assembleExtractRefs(string(raw)) {
				resolved, inside := assembleRefResolve(plugin, file, ref.target)
				switch {
				case !inside:
					reported[assembleRefProblem(filepath.ToSlash(rel), ref.target)] = true
					problems = append(problems, fmt.Sprintf("plugin %s %q: %s references %q, which resolves to %s, outside the plugin folder", top, assembleRefOwner(plugin, file), filepath.ToSlash(rel), ref.target, resolved))
				case !assembleRefExists(plugin, file, ref.target):
					reported[assembleRefProblem(filepath.ToSlash(rel), ref.target)] = true
					problems = append(problems, fmt.Sprintf("plugin %s %q: %s references %q, which resolves to %s, and the plugin does not contain it", top, assembleRefOwner(plugin, file), filepath.ToSlash(rel), ref.target, resolved))
				}
			}
			for _, target := range assembleExtractRooted(string(raw)) {
				_, atRoot := os.Lstat(filepath.Join(plugin, filepath.FromSlash(target)))
				_, beside := os.Lstat(filepath.Join(filepath.Dir(file), filepath.FromSlash(target)))
				if atRoot != nil && beside != nil {
					reported[assembleRefProblem(filepath.ToSlash(rel), target)] = true
					problems = append(problems, fmt.Sprintf("plugin %s %q: %s references %q, and the plugin does not contain it", top, assembleRefOwner(plugin, file), filepath.ToSlash(rel), target))
				}
			}
		}
	}
	for _, m := range missing {
		if !reported[m] {
			problems = append(problems, m)
		}
	}
	return assembleRefProblems(problems, "the assembled plugin")
}

func assembleRefProblems(problems []string, where string) error {
	if len(problems) == 0 {
		return nil
	}
	total := len(problems)
	const shown = 40
	extra := ""
	if total > shown {
		extra = fmt.Sprintf("\nassemble: and %d more broken references", total-shown)
		problems = problems[:shown]
	}
	return fmt.Errorf("assemble: %d broken required reference(s) in %s:\nassemble: %s%s", total, where, strings.Join(problems, "\nassemble: "), extra)
}

func assembleLibrarySources(library string) (map[string]string, error) {
	sources := map[string]string{}
	domains, err := os.ReadDir(library)
	if os.IsNotExist(err) {
		return sources, nil
	}
	if err != nil {
		return nil, err
	}
	for _, d := range domains {
		if !d.IsDir() || d.Name() == "_shared" {
			continue
		}
		members, err := os.ReadDir(filepath.Join(library, d.Name()))
		if err != nil {
			return nil, err
		}
		for _, m := range members {
			if !m.IsDir() {
				continue
			}
			if _, taken := sources[m.Name()]; taken {
				continue
			}
			sources[m.Name()] = filepath.Join(library, d.Name(), m.Name())
		}
	}
	return sources, nil
}

func assembleRewriteFlattenedReferences(library, skills string, sources map[string]string, commands map[string]bool) error {
	names := make([]string, 0, len(sources))
	for name := range sources {
		if !commands[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	delivered := func(source string) (string, bool) {
		rel, err := filepath.Rel(library, source)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return "", false
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		switch {
		case parts[0] == "_shared":
			return filepath.Join(skills, "_shared", filepath.FromSlash(strings.Join(parts[1:], "/"))), true
		case len(parts) >= 2 && sources[parts[1]] == filepath.Join(library, parts[0], parts[1]) && !commands[parts[1]]:
			return filepath.Join(skills, parts[1], filepath.FromSlash(strings.Join(parts[2:], "/"))), true
		}
		return "", false
	}
	for _, name := range names {
		skillDir := filepath.Join(skills, name)
		files, err := assembleMarkdownFiles(skillDir)
		if err != nil {
			return fmt.Errorf("assemble: %w", err)
		}
		for _, file := range files {
			rel, _ := filepath.Rel(skillDir, file)
			sourceFile := filepath.Join(sources[name], rel)
			raw, err := os.ReadFile(file)
			if err != nil {
				return fmt.Errorf("assemble: %w", err)
			}
			text := string(raw)
			refs := assembleExtractRefs(text)
			changed := false
			for i := len(refs) - 1; i >= 0; i-- {
				ref := refs[i]
				if assembleRefExists(skills, file, ref.target) {
					continue
				}
				sourceTarget := filepath.Join(filepath.Dir(sourceFile), filepath.FromSlash(ref.target))
				if strings.HasPrefix(ref.target, assembleRefLibraryPrefix) {
					sourceTarget = filepath.Join(library, filepath.FromSlash(strings.TrimPrefix(ref.target, assembleRefLibraryPrefix)))
				}
				if _, err := os.Lstat(sourceTarget); err != nil {
					continue
				}
				target, ok := delivered(sourceTarget)
				if !ok {
					continue
				}
				fixed, err := filepath.Rel(filepath.Dir(file), target)
				if err != nil {
					continue
				}
				fixed = filepath.ToSlash(fixed)
				if strings.HasPrefix(ref.target, "./") && !strings.HasPrefix(fixed, ".") {
					fixed = "./" + fixed
				}
				if strings.HasSuffix(ref.target, "/") && !strings.HasSuffix(fixed, "/") {
					fixed += "/"
				}
				if path.Clean(fixed) == path.Clean(ref.target) {
					continue
				}
				text = text[:ref.start] + fixed + text[ref.end:]
				changed = true
			}
			if changed {
				if err := assembleWriteBytes(file, []byte(text), 0o644); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func assemblePluginRoster(repo, plugin string) error {
	roles, err := os.ReadDir(filepath.Join(repo, "roster"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("assemble: %w", err)
	}
	for _, role := range roles {
		if !role.IsDir() {
			continue
		}
		src := filepath.Join(repo, "roster", role.Name(), "DOCTRINE.md")
		if _, err := os.Lstat(src); err != nil {
			continue
		}
		if err := assembleCopyFile(src, filepath.Join(plugin, "roster", role.Name(), "DOCTRINE.md"), 0o644); err != nil {
			return err
		}
	}
	return nil
}
