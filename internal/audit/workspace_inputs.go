package audit

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode/utf8"
)

func ResolveGoWorkspaceUses(workspace string, dirs []string) (GoWorkspaceUse, error) {
	if err := goWorkspacePath(workspace, "go.work"); err != nil {
		return GoWorkspaceUse{}, fmt.Errorf("audit: workspace %q: %w", workspace, err)
	}
	base := path.Dir(workspace)
	uses := make([]string, 0, len(dirs))
	seen := make(map[string]struct{}, len(dirs))
	for i, d := range dirs {
		mod, err := resolveGoWorkspaceDir(base, d)
		if err != nil {
			return GoWorkspaceUse{}, fmt.Errorf("audit: workspace %q use %d %q: %w", workspace, i, d, err)
		}
		if _, dup := seen[mod]; dup {
			return GoWorkspaceUse{}, fmt.Errorf("audit: workspace %q use %d %q: duplicate", workspace, i, d)
		}
		seen[mod] = struct{}{}
		uses = append(uses, mod)
	}
	return GoWorkspaceUse{Workspace: workspace, Uses: uses}, nil
}

func resolveGoWorkspaceDir(base, d string) (string, error) {
	switch {
	case d == "":
		return "", errors.New("empty path")
	case !utf8.ValidString(d):
		return "", errors.New("not valid UTF-8")
	case strings.IndexByte(d, 0) >= 0:
		return "", errors.New("NUL byte")
	case strings.ContainsAny(d, `\:`):
		return "", errors.New("backslash or drive path")
	case strings.HasPrefix(d, "/"):
		return "", errors.New("absolute path")
	}
	dir := path.Join(base, d)
	if dir == ".." || strings.HasPrefix(dir, "../") {
		return "", errors.New("escapes root")
	}
	mod := path.Join(dir, "go.mod")
	if err := goWorkspacePath(mod, "go.mod"); err != nil {
		return "", err
	}
	return mod, nil
}
