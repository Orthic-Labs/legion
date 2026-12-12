package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// NormalizedEditPaths returns the repository-relative paths represented by an
// edit tool call. It is deliberately lexical: approval calculation must not
// read, follow, or modify files.
func NormalizedEditPaths(env Envelope, projectRoot string) ([]string, error) {
	if strings.TrimSpace(projectRoot) == "" {
		return nil, errors.New("hooks: empty project root")
	}
	if env.Host == HostCodeRight {
		if env.Tool != nil && env.Tool.Kind == "shell" {
			return nil, nil
		}
		var edits []struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(env.Native["edits"], &edits); err != nil || len(edits) == 0 {
			return nil, errors.New("hooks: missing native edit list")
		}
		paths := make([]string, 0, len(edits))
		for _, edit := range edits {
			rel, err := relativeEditPath(edit.Path, projectRoot)
			if err != nil || rel != edit.Path || rel == "." {
				return nil, errors.New("hooks: expected normalized native edit path")
			}
			paths = append(paths, rel)
		}
		sort.Strings(paths)
		return paths, nil
	}
	if env.Tool == nil {
		return []string{}, nil
	}
	kind := strings.ToLower(env.Tool.Kind)
	if kind == "" {
		kind = ToolKind(env.Tool.Name)
	}
	if kind != "edit" && kind != "write" && kind != "patch" {
		if kind == "shell" || kind == "web" || kind == "mcp" || kind == "other" || kind == "none" {
			return []string{}, nil
		}
		return nil, fmt.Errorf("hooks: unsupported edit tool kind %q", kind)
	}
	in := env.Tool.Input
	if in == nil {
		return nil, errors.New("hooks: edit tool has no input")
	}
	var raw []string
	var err error
	switch kind {
	case "patch":
		text, ok := firstString(in, "command", "patch", "input")
		if !ok {
			return nil, errors.New("hooks: patch input is missing or not a string")
		}
		raw, err = patchPaths(text)
	case "edit":
		path, e := editPath(in)
		if e != nil {
			return nil, e
		}
		raw = []string{path}
	case "write":
		path, e := editPath(in)
		if e != nil {
			return nil, e
		}
		raw = []string{path}
	}
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(raw))

	for _, p := range raw {
		rel, e := relativeEditPath(p, projectRoot)
		if e != nil {
			return nil, e
		}
		out = append(out, rel)
	}
	sort.Strings(out)
	return out, nil
}

func editPath(in map[string]json.RawMessage) (string, error) {
	keys := []string{"file_path", "path", "Path", "notebook_path", "TargetFile"}
	var chosen string
	for _, key := range keys {
		if v, ok := in[key]; ok {
			s, good := asString(v)
			if !good {
				return "", fmt.Errorf("hooks: edit path %q is not a string", key)
			}
			if strings.TrimSpace(s) == "" {
				continue
			}
			if chosen != "" && filepath.Clean(strings.ReplaceAll(chosen, "\\", "/")) != filepath.Clean(strings.ReplaceAll(s, "\\", "/")) {
				return "", errors.New("hooks: ambiguous edit paths")
			}
			chosen = s
		}
	}
	if chosen == "" {
		return "", errors.New("hooks: edit path is missing")
	}
	return chosen, nil
}

func firstString(in map[string]json.RawMessage, keys ...string) (string, bool) {
	var chosen string
	for _, key := range keys {
		if v, ok := in[key]; ok {
			s, good := asString(v)
			if !good {
				return "", false
			}
			if chosen != "" && chosen != s {
				return "", false
			}
			chosen = s
		}
	}
	return chosen, chosen != ""
}

func patchPaths(text string) ([]string, error) {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "*** ") {
			const marker = " File: "
			at := strings.Index(line, marker)
			if at >= 0 && (strings.HasPrefix(line, "*** Add File: ") || strings.HasPrefix(line, "*** Update File: ") || strings.HasPrefix(line, "*** Delete File: ")) {
				p := strings.TrimSpace(line[at+len(marker):])
				if p == "" {
					return nil, errors.New("hooks: patch contains empty path")
				}
				out = append(out, p)
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("hooks: patch contains no supported file paths")
	}
	return out, nil
}

func relativeEditPath(path, projectRoot string) (string, error) {
	if strings.ContainsAny(path, "|\x00") {
		return "", errors.New("hooks: ambiguous approval path")
	}
	p := filepath.Clean(filepath.FromSlash(strings.ReplaceAll(path, "\\", "/")))
	r := filepath.Clean(filepath.FromSlash(strings.ReplaceAll(projectRoot, "\\", "/")))
	if !filepath.IsAbs(p) {
		p = filepath.Join(r, p)
	}
	rel, err := filepath.Rel(r, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("hooks: edit path %q is outside project root", path)
	}
	return filepath.ToSlash(rel), nil
}
