// Package lgtask holds the logic of the Legion command line tools lg-task,
// lg-verify, lg-guard, lg-orders, lg-handoff, lg-decide and lg-doctor. The cmd
// mains only forward their arguments, streams and exit status to Run*.
package lgtask

import (
	"context"
	"database/sql/driver"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mattn/go-isatty"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

// Env is everything a command touches outside its own arguments, so tests can
// run commands against temporary directories and fake terminals.
type Env struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Getenv reads an environment variable (os.Getenv by default).
	Getenv func(string) string
	// Cwd is the start directory; empty means the process directory.
	Cwd string
	// Home is the user's home directory.
	Home string
	// Driver is the SQLite driver (modernc's, supplied by the cmd main).
	Driver driver.Driver
	// Terminal reports whether stdin and stdout are both terminals.
	Terminal func() bool
	// StdinTerminal reports whether stdin alone is a terminal.
	StdinTerminal func() bool
	// Ladder answers repository questions; GitEnv by default.
	Ladder ladder.Env
	// Decider and Classifier are the decision model clients of lg-decide.
	Decider    Decider
	Classifier Classifier
	// PluginRoot is the installed plugin root lg-doctor inspects.
	PluginRoot string
	Now        func() time.Time
}

// DefaultEnv wires an Env to the real process.
func DefaultEnv(drv driver.Driver) *Env {
	home, _ := os.UserHomeDir()
	e := &Env{
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv, Home: home, Driver: drv,
		Terminal: func() bool {
			return isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd())
		},
		StdinTerminal: func() bool { return isatty.IsTerminal(os.Stdin.Fd()) },
		Ladder:        ladder.GitEnv{HomeDir: home},
		Decider:       UnavailableDecider{},
		Classifier:    UnavailableClassifier{},
		Now:           time.Now,
	}
	e.PluginRoot = e.defaultPluginRoot()
	return e
}

func (e *Env) getenv(name string) string {
	if e.Getenv == nil {
		return os.Getenv(name)
	}
	return e.Getenv(name)
}

func (e *Env) now() time.Time {
	if e.Now == nil {
		return time.Now()
	}
	return e.Now()
}

func (e *Env) terminal() bool { return e.Terminal != nil && e.Terminal() }

func (e *Env) stdinTerminal() bool { return e.StdinTerminal != nil && e.StdinTerminal() }

func (e *Env) ctx() context.Context { return context.Background() }

func (e *Env) out(format string, args ...any) { fmt.Fprintf(e.Stdout, format, args...) }

func (e *Env) outln(text string) { fmt.Fprintln(e.Stdout, text) }

func (e *Env) errf(prog, format string, args ...any) {
	fmt.Fprintf(e.Stderr, "%s: %s\n", prog, fmt.Sprintf(format, args...))
}

// ladderEnv returns the repository services, defaulting to git.
func (e *Env) ladderEnv() ladder.Env {
	if e.Ladder != nil {
		return e.Ladder
	}
	return ladder.GitEnv{HomeDir: e.Home}
}

// Project is the project root: the project environment variables when the
// start directory is the process directory, else the git top level.
func (e *Env) Project() string {
	if e.Cwd == "" {
		return state.ProjectRoot("", e.getenv)
	}
	for _, name := range []string{"LEGION_PROJECT_DIR", "CLAUDE_PROJECT_DIR"} {
		if v := e.getenv(name); v != "" {
			return state.Slash(v)
		}
	}
	return state.ProjectRoot(e.Cwd, e.getenv)
}

// session is the chat session id of this process, if any.
func (e *Env) session() string {
	for _, name := range []string{"CLAUDE_SESSION_ID", "LEGION_SESSION_ID"} {
		if v := e.getenv(name); v != "" {
			return v
		}
	}
	return ""
}

// openRepo opens the repository store of proj for a lifecycle writer.
func (e *Env) openRepo(proj, writer string) (*lifecycle.Store, error) {
	return lifecycle.Open(e.ctx(), e.Driver, e.Home, proj, writer)
}

// existingRepo opens the repository store only when it already exists.
func (e *Env) existingRepo(proj string) *state.Store {
	st, err := state.ExistingRepo(e.ctx(), e.Driver, e.Home, proj)
	if err != nil || st == nil {
		return nil
	}
	return st
}

// openExistingLifecycle opens the repository store for reading only when it
// already exists; the result is nil otherwise.
func (e *Env) openExistingLifecycle(proj string) *lifecycle.Store {
	st := e.existingRepo(proj)
	if st == nil {
		return nil
	}
	ls := lifecycle.Wrap(e.ctx(), st, "lg-guard")
	ls.Proj = proj
	return ls
}

func (e *Env) defaultPluginRoot() string {
	for _, name := range []string{"LEGION_PLUGIN_ROOT", "CLAUDE_PLUGIN_ROOT"} {
		if v := e.getenv(name); v != "" {
			return v
		}
	}
	if exe, err := os.Executable(); err == nil {
		return pluginRootFrom(exe)
	}
	return ""
}

// pluginRootFrom finds the plugin root that holds the hook wiring, from the path
// of the running program. A checkout keeps hooks/ in a directory above the
// program, up to four levels. An installed release keeps it in plugin/ beside
// bin/, as <install>/current/plugin, and a program run through a launcher in the
// install root is one level above current: those are looked for only when the
// walk up finds no checkout, so a checkout is found exactly as before.
func pluginRootFrom(exe string) string {
	hasWiring := func(root string) bool {
		for _, name := range []string{"claude-hooks.json", "hooks.json"} {
			if _, err := os.Stat(joinPath(root, "hooks", name)); err == nil {
				return true
			}
		}
		return false
	}
	var up []string
	dir := exe
	for i := 0; i < 4; i++ {
		dir = parentDir(dir)
		up = append(up, dir)
		if hasWiring(dir) {
			return dir
		}
	}
	for _, dir := range up {
		for _, root := range []string{joinPath(dir, "plugin"), joinPath(dir, "current", "plugin")} {
			if hasWiring(root) {
				return root
			}
		}
	}
	return ""
}
