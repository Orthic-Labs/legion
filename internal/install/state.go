// Package install is the Go port of bin/lg-install: git hook wiring, PATH
// launchers and the rollback history. Host registration (Claude, Codex, agy,
// Pi, Muse ...) moved to `legion setup`; this package keeps only what is not a
// host's own plugin store. It reads and writes the same state file the Python
// tool used (~/.legion/install/state.json), so an install recorded by one can
// be rolled back by the other.
package install

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/host"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

// HistoryLimit is how many installs rollback can reach.
const HistoryLimit = 20

// ShimMark tags every launcher this tool writes so uninstall removes only its own.
const ShimMark = "LG_SHIM=legion"

// GitRunner runs git in dir. Tests inject a fake so no repository is touched.
type GitRunner func(dir string, args ...string) (stdout string, code int, err error)

// Env is everything the installer reads from the outside world.
type Env struct {
	Home   string // user home: ~/.legion/install lives under it
	Root   string // installed payload root (holds bin/)
	Cwd    string
	GOOS   string
	PATH   string
	Git    GitRunner
	Now    func() time.Time
	Stdout io.Writer
	Stderr io.Writer
	// LookPath finds a program on PATH (exec.LookPath in production).
	LookPath func(string) (string, error)
	// HostEnv builds the host-registration environment for refresh-hosts,
	// uninstall <host> and doctor.
	HostEnv func() plugininstall.HostEnv
}

// NewEnv builds the production environment. root may be empty when the tool
// was not started from an installed payload.
func NewEnv(root string, stdout, stderr io.Writer) (Env, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Env{}, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return Env{}, err
	}
	return Env{Home: home, Root: root, Cwd: cwd, GOOS: runtime.GOOS, PATH: os.Getenv("PATH"), Git: osGit, Now: time.Now, Stdout: stdout, Stderr: stderr,
		LookPath: exec.LookPath,
		HostEnv:  func() plugininstall.HostEnv { return plugininstall.NewOSHostEnv(host.Product(), home, root) },
	}, nil
}

func osGit(dir string, args ...string) (string, int, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return out.String(), exit.ExitCode(), nil
		}
		return "", 127, err
	}
	return out.String(), 0, nil
}

func slash(path string) string { return strings.ReplaceAll(path, "\\", "/") }

func (e Env) installDir() string { return filepath.Join(e.Home, ".legion", "install") }
func (e Env) statePath() string  { return filepath.Join(e.installDir(), "state.json") }
func (e Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e Env) println(format string, args ...any) {
	if e.Stdout != nil {
		fmt.Fprintf(e.Stdout, format+"\n", args...)
	}
}

func (e Env) errorln(format string, args ...any) {
	if e.Stderr != nil {
		fmt.Fprintf(e.Stderr, format+"\n", args...)
	}
}

// ReleaseVersion reads the installed release's version.
func (e Env) ReleaseVersion() string {
	for _, c := range []struct{ rel, key string }{{"share/legion/release.json", "releaseVersion"}, {"release/version.json", "version"}} {
		raw, err := os.ReadFile(filepath.Join(e.Root, filepath.FromSlash(c.rel)))
		if err != nil {
			continue
		}
		var doc map[string]any
		if json.Unmarshal(raw, &doc) == nil {
			if v, ok := doc[c.key].(string); ok && v != "" {
				return v
			}
		}
	}
	return "unknown"
}

// Action is one recorded effect of an install.
type Action struct {
	Op        string  `json:"op"`
	Path      string  `json:"path,omitempty"`
	Backup    *string `json:"backup,omitempty"`
	Repo      string  `json:"repo,omitempty"`
	PriorMode *int    `json:"prior_mode,omitempty"`
}

// Entry is one history record. Fields this port does not know are kept, so an
// entry the Python tool wrote survives a round trip.
type Entry struct {
	ID      string
	At      int64
	Kind    string
	Label   string
	Version string
	Root    string
	Actions []Action
	extra   map[string]json.RawMessage
}

type entryWire struct {
	ID      string   `json:"id"`
	At      int64    `json:"at"`
	Kind    string   `json:"kind"`
	Label   string   `json:"label"`
	Version string   `json:"version"`
	Root    string   `json:"root"`
	Actions []Action `json:"actions"`
}

func (e *Entry) UnmarshalJSON(data []byte) error {
	var wire entryWire
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	for _, known := range []string{"id", "at", "kind", "label", "version", "root", "actions"} {
		delete(all, known)
	}
	*e = Entry{ID: wire.ID, At: wire.At, Kind: wire.Kind, Label: wire.Label, Version: wire.Version, Root: wire.Root, Actions: wire.Actions}
	if len(all) > 0 {
		e.extra = all
	}
	return nil
}

func (e Entry) MarshalJSON() ([]byte, error) {
	out := map[string]json.RawMessage{}
	for k, v := range e.extra {
		out[k] = v
	}
	set := func(key string, value any) error {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		out[key] = raw
		return nil
	}
	actions := e.Actions
	if actions == nil {
		actions = []Action{}
	}
	for key, value := range map[string]any{"id": e.ID, "at": e.At, "kind": e.Kind, "label": e.Label, "version": e.Version, "root": e.Root, "actions": actions} {
		if err := set(key, value); err != nil {
			return nil, err
		}
	}
	return json.Marshal(out) // map keys are sorted, so output is stable
}

// State is the install history file.
type State struct {
	V       int     `json:"v"`
	History []Entry `json:"history"`
}

// LoadState reads the history. A missing or malformed file is an empty history,
// as the Python tool treated it; a file that is not JSON at all is an error.
func (e Env) LoadState() (State, error) {
	raw, err := os.ReadFile(e.statePath())
	if os.IsNotExist(err) {
		return State{V: 1, History: []Entry{}}, nil
	}
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, fmt.Errorf("%s does not parse: %w", slash(e.statePath()), err)
	}
	if st.History == nil {
		st = State{V: 1, History: []Entry{}}
	}
	return st, nil
}

// SaveState writes the history atomically.
func (e Env) SaveState(st State) error {
	if st.History == nil {
		st.History = []Entry{}
	}
	encoded, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(e.statePath(), append(encoded, '\n'), 0o644)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if mode == 0 {
		mode = 0o644
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Txn records the effects of one install so rollback can reverse them.
type Txn struct {
	env     *Env
	Kind    string
	Label   string
	Dry     bool
	ID      string
	Actions []Action
	count   int
}

// NewTxn starts a transaction. With dry set nothing is written.
func (e *Env) NewTxn(kind, label string, dry bool) *Txn {
	return &Txn{env: e, Kind: kind, Label: label, Dry: dry, ID: strconv.FormatInt(e.now().UnixNano(), 10)}
}

func (t *Txn) backupDir() string { return filepath.Join(t.env.installDir(), "backups", t.ID) }

func (t *Txn) stash() (rel, dest string, err error) {
	t.count++
	rel = strconv.Itoa(t.count)
	dest = filepath.Join(t.backupDir(), rel)
	return rel, dest, os.MkdirAll(filepath.Dir(dest), 0o755)
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o600)
}

// WriteFile writes data to path, keeping a backup of a regular file it replaces.
func (t *Txn) WriteFile(path string, data []byte, mode os.FileMode) error {
	if t.Dry {
		t.env.println("would write %s", slash(path))
		return nil
	}
	var backup *string
	info, err := os.Lstat(path)
	switch {
	case err == nil && info.Mode()&os.ModeSymlink != 0:
		if err := os.Remove(path); err != nil {
			return err
		}
	case err == nil && info.Mode().IsRegular():
		rel, dest, err := t.stash()
		if err != nil {
			return err
		}
		if err := copyFile(path, dest); err != nil {
			return err
		}
		backup = &rel
	case err == nil:
		return fmt.Errorf("%s exists and is not a file", slash(path))
	case !os.IsNotExist(err):
		return err
	}
	if err := writeAtomic(path, data, mode); err != nil {
		return err
	}
	if mode != 0 {
		if err := os.Chmod(path, mode); err != nil {
			return err
		}
	}
	t.Actions = append(t.Actions, Action{Op: "file", Path: slash(path), Backup: backup})
	t.env.println("wrote %s", slash(path))
	return nil
}

// RemoveFile deletes a regular file, keeping a backup.
func (t *Txn) RemoveFile(path string) error {
	if t.Dry {
		t.env.println("would remove %s", slash(path))
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	rel, dest, err := t.stash()
	if err != nil {
		return err
	}
	if err := copyFile(path, dest); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	t.Actions = append(t.Actions, Action{Op: "file", Path: slash(path), Backup: &rel})
	t.env.println("removed %s", slash(path))
	return nil
}

// NoteGit records that a repository's core.hooksPath was changed.
func (t *Txn) NoteGit(repo string) {
	t.Actions = append(t.Actions, Action{Op: "git", Repo: slash(repo)})
}

// Commit appends the transaction to the history. A dry run records nothing.
func (t *Txn) Commit() error {
	if t.Dry {
		return nil
	}
	st, err := t.env.LoadState()
	if err != nil {
		return err
	}
	st.V = 1
	st.History = append(st.History, Entry{ID: t.ID, At: t.env.now().Unix(), Kind: t.Kind, Label: t.Label,
		Version: t.env.ReleaseVersion(), Root: slash(t.env.Root), Actions: t.Actions})
	for len(st.History) > HistoryLimit {
		dropped := st.History[0]
		st.History = st.History[1:]
		if dropped.ID != "" {
			os.RemoveAll(filepath.Join(t.env.installDir(), "backups", dropped.ID))
		}
	}
	return t.env.SaveState(st)
}
