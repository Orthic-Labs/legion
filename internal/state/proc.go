package state

import (
	"bytes"
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Command returns a command that runs in dir without opening a console
// window on Windows.
func Command(ctx context.Context, dir, name string, args ...string) *exec.Cmd {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	hideWindow(cmd)
	return cmd
}

// Slash turns backslashes into forward slashes, like store.slash.
func Slash(path string) string { return strings.ReplaceAll(path, "\\", "/") }

// GitRun runs git in dir with an optional environment, standard input and
// timeout. It returns stdout, the exit code (-1 when git did not run) and the
// start or timeout error.
func GitRun(dir string, timeout time.Duration, env []string, input []byte, args ...string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := Command(ctx, dir, "git", args...)
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return stdout.Bytes(), exit.ExitCode(), nil
	}
	if err != nil {
		return stdout.Bytes(), -1, err
	}
	return stdout.Bytes(), 0, nil
}

// Git runs git in dir and returns stdout as text. ok is false for a
// non-zero exit, a timeout or a start failure, like store.git_run.
func Git(dir string, timeout time.Duration, args ...string) (string, bool) {
	if out, ok := RepoFact(context.Background(), dir, args); ok {
		return out, true
	}
	out, code, err := GitRun(dir, timeout, nil, nil, args...)
	if err != nil || code != 0 {
		return "", false
	}
	return decodeLossy(out), true
}

func decodeLossy(raw []byte) string {
	if utf8.Valid(raw) {
		return string(raw)
	}
	return strings.ToValidUTF8(string(raw), "�")
}

// ProjectRoot resolves the project directory like lg.project_root: with no
// cwd the LEGION_PROJECT_DIR or CLAUDE_PROJECT_DIR variable wins, otherwise
// the git top level of the start directory, otherwise the start directory.
// The result uses forward slashes.
func ProjectRoot(cwd string, getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if cwd == "" {
		if v := getenv("LEGION_PROJECT_DIR"); v != "" {
			return Slash(v)
		}
		if v := getenv("CLAUDE_PROJECT_DIR"); v != "" {
			return Slash(v)
		}
	}
	start := cwd
	if start == "" {
		wd, err := os.Getwd()
		if err != nil {
			return ""
		}
		start = wd
	}
	if top, ok := Git(start, 5*time.Second, "rev-parse", "--show-toplevel"); ok {
		if top = strings.TrimSpace(top); top != "" {
			return Slash(top)
		}
	}
	return Slash(start)
}

// GitCommonDir returns the absolute git common directory of proj, or "" when
// proj is not inside a repository.
func GitCommonDir(proj string) string {
	if out, ok := Git(proj, 5*time.Second, "rev-parse", "--path-format=absolute", "--git-common-dir"); ok {
		if v := strings.TrimSpace(out); v != "" && filepath.IsAbs(v) {
			return filepath.Clean(v)
		}
	}
	out, ok := Git(proj, 5*time.Second, "rev-parse", "--git-common-dir")
	if !ok {
		return ""
	}
	raw := strings.TrimSpace(out)
	if raw == "" {
		return ""
	}
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(proj, raw)
	}
	return filepath.Clean(raw)
}

// RepoScopeKey is the 16-hex key naming a repository: the hash of its git
// common directory, or of the project path when it is not a repository.
func RepoScopeKey(proj, commonDir string) string {
	p := HostPlatform()
	if commonDir != "" {
		if key, err := RepoKey(p, commonDir); err == nil {
			return key
		}
	}
	text, err := NormalizedAbs(p, proj)
	if err != nil {
		return digest16(proj)
	}
	return digest16(text)
}

// OpenRepo opens, creating when absent, the repository store of proj.
func OpenRepo(ctx context.Context, drv driver.Driver, home, proj string) (*Store, error) {
	return CreateOrOpenRepo(ctx, drv, HostPlatform(), home, proj, GitCommonDir(proj))
}

// ExistingRepo opens the repository store of proj only when its file already
// exists; a missing store is (nil, nil), like store.existing_repo.
func ExistingRepo(ctx context.Context, drv driver.Driver, home, proj string) (*Store, error) {
	common := GitCommonDir(proj)
	path, err := RepoDBPath(HostPlatform(), home, proj, common)
	if err != nil {
		return nil, err
	}
	if _, statErr := os.Lstat(path); statErr != nil {
		return nil, nil
	}
	return OpenExistingRepo(ctx, drv, HostPlatform(), home, proj, common)
}

// OpenUser opens, creating when absent, the user-wide store.
func OpenUser(ctx context.Context, drv driver.Driver, home string) (*Store, error) {
	return CreateOrOpenUser(ctx, drv, HostPlatform(), home)
}
