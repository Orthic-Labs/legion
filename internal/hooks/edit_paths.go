package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"runtime"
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
	if env.Host == HostCodeRight && env.Native != nil {
		if env.Tool != nil && env.Tool.Kind == "shell" {
			return nil, nil
		}
		var edits []struct {
			Path    string `json:"path"`
			MovedTo string `json:"moved_to"`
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
			if edit.MovedTo != "" {
				if rel, err = relativeEditPath(edit.MovedTo, projectRoot); err != nil {
					return nil, err
				}
				paths = append(paths, rel)
			}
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
		path, e := writePath(in)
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
			if isAllowedExternalEdit(env, p) {
				continue
			}
			return nil, e
		}
		out = append(out, rel)
	}
	sort.Strings(out)
	return out, nil
}

// scratchRootsFor are the workspace's sanctioned run-output locations (workspace
// rules: run output goes under D:\scratch or /Volumes/D/scratch). Each host has
// one: a Windows drive path never names a POSIX location and a /Volumes path
// never names one on Windows, so a root is honoured only where it means what it
// says. An edit outside the project and inside a root is not guarded; a path
// inside the project is always guarded.
func scratchRootsFor(goos string) []string {
	if goos == "windows" {
		return []string{"D:/scratch"}
	}
	return []string{"/Volumes/D/scratch"}
}

// inScratchRoot reports whether path is absolute and lexically inside a scratch
// root. A relative path never qualifies: it resolves against the project.
func inScratchRoot(path string) bool {
	if strings.ContainsAny(path, "|\x00") {
		return false
	}
	if !isAbsoluteLexical(lexicalInput(path, runtime.GOOS), runtime.GOOS) {
		return false
	}
	for _, root := range scratchRootsFor(runtime.GOOS) {
		if rel, err := relativeEditPathFor(path, root, runtime.GOOS); err == nil && rel != "." {
			return true
		}
	}
	return false
}

func editPath(in map[string]json.RawMessage) (string, error) {
	return pathFromInput(in, []string{"file_path", "path", "Path", "notebook_path", "TargetFile"})
}

func writePath(in map[string]json.RawMessage) (string, error) {
	// notebook_path belongs to notebook edit tools, never ordinary writes.
	return pathFromInput(in, []string{"file_path", "path", "Path", "TargetFile"})
}

func pathFromInput(in map[string]json.RawMessage, keys []string) (string, error) {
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
			if chosen != "" && path.Clean(lexicalInput(chosen, runtime.GOOS)) != path.Clean(lexicalInput(s, runtime.GOOS)) {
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
		if to, moved := strings.CutPrefix(line, "*** Move to: "); moved && len(out) > 0 {
			if to = strings.TrimSpace(to); to == "" {
				return nil, errors.New("hooks: patch contains empty path")
			}
			out = append(out, to)
		} else if strings.HasPrefix(line, "*** ") {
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
	return relativeEditPathFor(path, projectRoot, runtime.GOOS)
}

// relativeEditPathFor mirrors lg._split_parts lexically. It intentionally does
// not stat or otherwise touch the filesystem.
func relativeEditPathFor(path, projectRoot, platform string) (string, error) {
	p := lexicalInput(path, platform)
	r := lexicalInput(projectRoot, platform)
	if !isAbsoluteLexical(p, platform) {
		p = strings.TrimRight(r, "/") + "/" + p
	}
	pp, ps, _ := splitLexical(p, platform)
	rp, rs, _ := splitLexical(r, platform)
	if platform == "windows" {
		for i := range ps {
			ps[i] = winSegment(ps[i])
		}
		for i := range rs {
			rs[i] = winSegment(rs[i])
		}
	}
	fold := func(s string) string { return s }
	if platform == "windows" || platform == "darwin" {
		fold = strings.ToLower
	}
	if fold(pp) != fold(rp) || len(ps) < len(rs) {
		return "", fmt.Errorf("hooks: edit path %q is outside project root", path)
	}
	for i := range rs {
		if fold(ps[i]) != fold(rs[i]) {
			return "", fmt.Errorf("hooks: edit path %q is outside project root", path)
		}
	}
	if len(ps) == len(rs) {
		return ".", nil
	}
	return strings.Join(ps[len(rs):], "/"), nil
}

func lexicalInput(s, platform string) string {
	p := strings.ReplaceAll(s, "\\", "/")
	if platform == "windows" {
		if strings.HasPrefix(p, "//?/UNC/") {
			p = "//" + p[8:]
		} else if strings.HasPrefix(p, "//?/") {
			p = p[4:]
		}
		for _, prefix := range []string{"/mnt/", "/"} {
			rest, ok := strings.CutPrefix(p, prefix)
			if !ok || len(rest) == 0 || (len(rest) > 1 && rest[1] != '/') {
				continue
			}
			if c := rest[0]; (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
				p = rest[:1] + ":" + rest[1:]
				if len(rest) == 1 {
					p += "/"
				}
				break
			}
		}
		if len(p) >= 2 && p[1] == ':' {
			p = strings.ToLower(p[:1]) + p[1:]
		}
	}
	return p
}

func isAbsoluteLexical(p, platform string) bool {
	return strings.HasPrefix(p, "/") || (len(p) >= 3 && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) && p[1] == ':' && p[2] == '/')
}

func splitLexical(p, platform string) (string, []string, bool) {
	prefix, rest, unc := "", p, false
	if platform == "windows" && strings.HasPrefix(p, "//") {
		unc = true
		bits := strings.Split(strings.TrimPrefix(p, "//"), "/")
		if len(bits) >= 2 {
			prefix = "//" + bits[0] + "/" + bits[1]
			rest = strings.Join(bits[2:], "/")
		} else {
			prefix = p
			rest = ""
		}
	} else if len(p) >= 2 && p[1] == ':' {
		prefix, rest = p[:2], p[2:]
	}
	stack := []string{}
	for _, s := range strings.Split(rest, "/") {
		if s == "" || s == "." {
			continue
		}
		if s == ".." {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		stack = append(stack, s)
	}
	return prefix, stack, unc
}

func winSegment(s string) string {
	if i := strings.IndexByte(s, ':'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimRight(s, ". ")
}

func inArtifactRoot(env Envelope, p string) bool {
	if env.Host != HostAgy || strings.TrimSpace(env.ArtifactDir) == "" {
		return false
	}
	if strings.ContainsAny(p, "|\x00") || strings.ContainsAny(env.ArtifactDir, "|\x00") {
		return false
	}
	if !isAbsoluteLexical(lexicalInput(env.ArtifactDir, runtime.GOOS), runtime.GOOS) {
		return false
	}
	if !isAbsoluteLexical(lexicalInput(p, runtime.GOOS), runtime.GOOS) {
		return false
	}
	rel, err := relativeEditPathFor(p, env.ArtifactDir, runtime.GOOS)
	return err == nil && rel != "."
}

func isAllowedExternalEdit(env Envelope, p string) bool {
	if inScratchRoot(p) && scratchResolvesInside(p) {
		return true
	}
	return inArtifactRoot(env, p) && artifactResolvesInside(env, p)
}

func scratchOnlyEdit(env Envelope) bool {
	if env.Tool == nil || env.Tool.Input == nil {
		return false
	}
	in := env.Tool.Input
	var raw []string
	switch strings.ToLower(env.Tool.Kind) {
	case "patch":
		text, ok := firstString(in, "command", "patch", "input")
		if !ok {
			return false
		}
		paths, err := patchPaths(text)
		if err != nil {
			return false
		}
		raw = paths
	case "edit":
		p, err := editPath(in)
		if err != nil {
			return false
		}
		raw = []string{p}
	case "write":
		p, err := writePath(in)
		if err != nil {
			return false
		}
		raw = []string{p}
	default:
		return false
	}
	if len(raw) == 0 {
		return false
	}
	for _, p := range raw {
		if !isAllowedExternalEdit(env, p) {
			return false
		}
	}
	return true
}
