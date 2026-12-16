package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// HostRunner runs one host CLI command. Production code uses the OS runner;
// tests inject a recorder so no real CLI or home directory is ever touched.
type HostRunner interface {
	Run(argv []string) HostRunResult
}

// HostRunResult is the observed outcome of one command.
type HostRunResult struct {
	Output   string
	ExitCode int
	Err      error
}

// HostEnv carries every external input of registration: paths, PATH lookup
// and command execution. Host configuration is read and written under Home,
// or under the folder ConfigRoots names for its top folder.
type HostEnv struct {
	Home        string
	Current     string // stable installed payload root (marketplaces live here)
	PluginDir   string // defaults to Current/plugin
	ConfigRoots map[string]string
	Progress    io.Writer
	LookPath    func(string) (string, error)
	Run         HostRunner
	Now         func() time.Time
}

// NewOSHostEnv builds the production environment.
func NewOSHostEnv(home, current string) HostEnv {
	return HostEnv{Home: home, Current: current, ConfigRoots: ConfigRootsFromEnvironment(), Progress: ProgressWriter(os.Getenv, os.Stderr), LookPath: exec.LookPath, Run: osHostRunner{timeout: 3 * time.Minute}, Now: time.Now}
}

func ProgressWriter(getenv func(string) string, stderr *os.File) io.Writer {
	if getenv("LEGION_PROGRESS") == "1" {
		return stderr
	}
	if info, err := stderr.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
		return stderr
	}
	return nil
}

func ConfigRootsFromEnvironment() map[string]string {
	roots := map[string]string{}
	for top, name := range map[string]string{".claude": "CLAUDE_CONFIG_DIR", ".codex": "CODEX_HOME"} {
		if dir := strings.TrimSpace(os.Getenv(name)); dir != "" {
			roots[top] = dir
		}
	}
	return roots
}

func (env HostEnv) ConfigPath(rel string) string {
	slashed := filepath.ToSlash(rel)
	top, rest, _ := strings.Cut(slashed, "/")
	if dir := env.ConfigRoots[top]; dir != "" {
		return filepath.Join(dir, filepath.FromSlash(rest))
	}
	return hostPath(env.Home, rel)
}

type osHostRunner struct{ timeout time.Duration }

func (r osHostRunner) Run(argv []string) HostRunResult {
	if len(argv) == 0 {
		return HostRunResult{ExitCode: -1, Err: errors.New("empty command")}
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	res := HostRunResult{Output: buf.String()}
	if err != nil {
		res.Err = err
		res.ExitCode = -1
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			res.ExitCode = exit.ExitCode()
		}
	}
	return res
}

func (e HostEnv) pluginDir() string {
	if e.PluginDir != "" {
		return e.PluginDir
	}
	if e.Current == "" {
		return ""
	}
	return filepath.Join(e.Current, "plugin")
}

func (e HostEnv) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// SourceVersion reads the version the installed payload declares.
func (e HostEnv) SourceVersion() string {
	if dir := e.pluginDir(); dir != "" {
		if v := manifestVersion(filepath.Join(dir, ".claude-plugin", "plugin.json")); v != "" {
			return v
		}
	}
	if e.Current != "" {
		raw, err := os.ReadFile(filepath.Join(e.Current, "share", "legion", "release.json"))
		if err == nil {
			var m struct {
				ReleaseVersion string `json:"releaseVersion"`
			}
			if json.Unmarshal(raw, &m) == nil {
				return m.ReleaseVersion
			}
		}
	}
	return ""
}

func manifestVersion(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var m struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	return m.Version
}

// hostPath joins a home-relative slash path.
func hostPath(home, rel string) string {
	return filepath.Join(home, filepath.FromSlash(rel))
}

// hostSamePath compares two filesystem paths the way the platform does,
// ignoring a Windows extended-length prefix and trailing separators.
func hostSamePath(a, b string) bool {
	a, b = hostCleanPath(a), hostCleanPath(b)
	if a == "" || b == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func hostCleanPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimPrefix(p, `\\?\`)
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

// expandHostArgv substitutes placeholders and checks none remains empty.
func expandHostArgv(argv []string, env HostEnv) ([]string, error) {
	repl := strings.NewReplacer("{current}", env.Current, "{plugin}", env.pluginDir(), "{home}", env.Home)
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = repl.Replace(a)
		if out[i] == "" {
			return nil, fmt.Errorf("argument %d of %q expands to an empty path", i, argv[0])
		}
	}
	return out, nil
}
