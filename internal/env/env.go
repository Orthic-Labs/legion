// Package env is the sole owner of process-environment reads.
package env

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var sessionVars = []string{"CODEX_THREAD_ID", "CLAUDE_CODE_SESSION_ID", "CLAUDE_SESSION_ID", "CODEX_SESSION_ID"}

// Secret prevents accidental credential disclosure in logs.
type Secret string

func (s Secret) Expose() string { return string(s) }
func (s Secret) IsEmpty() bool  { return len(s) == 0 }
func (Secret) String() string   { return "<redacted>" }
func (Secret) GoString() string { return "Secret(<redacted>)" }
func (Secret) Format(f fmt.State, verb rune) {
	switch verb {
	case 'v':
		if f.Flag('#') {
			_, _ = f.Write([]byte("Secret(<redacted>)"))
		} else {
			_, _ = f.Write([]byte("<redacted>"))
		}
	default:
		_, _ = f.Write([]byte("<redacted>"))
	}
}

type CISignals struct{ GithubActions, GithubRunID, RunnerOS, RunnerTemp string }

func (c CISignals) IsGithubActions() bool { return c.GithubActions == "true" }

// Env is a captured environment. Windows names are case-insensitive.
type Env struct {
	windows bool
	vars    map[string]string
	names   map[string]string
}

// Format exposes only snapshot size; environment values may be credentials.
func (e *Env) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = fmt.Fprintf(f, "env.Env{variables:%d}", len(e.vars))
		return
	}
	_, _ = fmt.Fprintf(f, "Env{variables:%d}", len(e.vars))
}

func New(pairs map[string]string) *Env { return NewFor(runtime.GOOS == "windows", pairs) }
func NewFor(windows bool, pairs map[string]string) *Env {
	e := &Env{windows: windows, vars: map[string]string{}, names: map[string]string{}}
	for k, v := range pairs {
		n := e.norm(k)
		e.vars[n] = v
		e.names[n] = k
	}
	return e
}
func Capture() *Env {
	p := map[string]string{}
	for _, v := range os.Environ() {
		if k, x, ok := strings.Cut(v, "="); ok {
			p[k] = x
		}
	}
	return New(p)
}
func (e *Env) norm(k string) string {
	if e.windows {
		return strings.ToUpper(k)
	}
	return k
}
func (e *Env) Value(name string) (string, bool)    { v, ok := e.vars[e.norm(name)]; return v, ok }
func (e *Env) NonEmpty(name string) (string, bool) { v, ok := e.Value(name); return v, ok && v != "" }
func (e *Env) IsSet(name string) bool              { _, ok := e.Value(name); return ok }
func (e *Env) Flag(name string) bool               { _, ok := e.NonEmpty(name); return ok }
func (e *Env) Secret(name string) (Secret, bool)   { v, ok := e.NonEmpty(name); return Secret(v), ok }
func (e *Env) All() map[string]string {
	out := map[string]string{}
	for n, v := range e.vars {
		out[e.names[n]] = v
	}
	return out
}
func (e *Env) AllUTF8() map[string]string { return e.All() }
func (e *Env) Path() (string, bool)       { return e.Value("PATH") }
func (e *Env) HomeDirs() []string {
	names := []string{"HOME", "USERPROFILE"}
	if e.windows {
		names = []string{"USERPROFILE", "HOME"}
	}
	out := []string{}
	for _, n := range names {
		if v, ok := e.NonEmpty(n); ok {
			found := false
			for _, x := range out {
				if x == v {
					found = true
				}
			}
			if !found {
				out = append(out, v)
			}
		}
	}
	return out
}
func (e *Env) Home() (string, bool) {
	d := e.HomeDirs()
	if len(d) > 0 {
		return d[0], true
	}
	return "", false
}
func (e *Env) HostClientHome() (string, bool) {
	h, ok := e.Home()
	if !ok && e.windows {
		d, dok := e.NonEmpty("HOMEDRIVE")
		p, pok := e.NonEmpty("HOMEPATH")
		if dok && pok {
			h = filepath.Join(d, p)
			ok = true
		}
	}
	if !ok || !filepath.IsAbs(h) || strings.Contains(filepath.ToSlash(h), "/../") || strings.HasPrefix(filepath.ToSlash(h), "../") {
		return "", false
	}
	return h, true
}
func (e *Env) ExistingInHome(rel string) (string, bool) {
	ds := e.HomeDirs()
	for _, d := range ds {
		p := filepath.Join(d, rel)
		if _, err := os.Stat(p); err == nil {
			return p, true
		}
	}
	if len(ds) > 0 {
		return filepath.Join(ds[0], rel), true
	}
	return "", false
}
func (e *Env) StateRoot() (string, bool)      { return e.Value("LEGION_STATE_ROOT") }
func (e *Env) LegacyStateDir() (string, bool) { return e.Value("LEGION_STATE_DIR") }
func (e *Env) HookStateRoot() (string, bool) {
	if v, ok := e.NonEmpty("LEGION_STATE_DIR"); ok {
		return v, true
	}
	if v, ok := e.NonEmpty("LEGION_STATE_ROOT"); ok {
		return filepath.Join(v, "hook-state"), true
	}
	return e.ExistingInHome(".legion")
}
func (e *Env) CodexHome() (string, bool)       { return e.Value("CODEX_HOME") }
func (e *Env) ClaudeConfigDir() (string, bool) { return e.Value("CLAUDE_CONFIG_DIR") }
func (e *Env) ArcaneKeyDir() (string, bool)    { return e.Value("ARCANE_KEY_DIR") }
func (e *Env) SessionID() (string, bool) {
	for _, n := range sessionVars {
		if v, ok := e.NonEmpty(n); ok {
			return v, true
		}
	}
	return "", false
}
func (e *Env) CI() CISignals {
	c := CISignals{}
	c.GithubActions, _ = e.Value("GITHUB_ACTIONS")
	c.GithubRunID, _ = e.Value("GITHUB_RUN_ID")
	c.RunnerOS, _ = e.Value("RUNNER_OS")
	c.RunnerTemp, _ = e.Value("RUNNER_TEMP")
	return c
}

var globalOnce sync.Once
var globalEnv *Env

func Global() *Env                           { globalOnce.Do(func() { globalEnv = Capture() }); return globalEnv }
func Value(n string) (string, bool)          { return Global().Value(n) }
func NonEmpty(n string) (string, bool)       { return Global().NonEmpty(n) }
func IsSet(n string) bool                    { return Global().IsSet(n) }
func Flag(n string) bool                     { return Global().Flag(n) }
func SecretValue(n string) (Secret, bool)    { return Global().Secret(n) }
func Home() (string, bool)                   { return Global().Home() }
func HostClientHome() (string, bool)         { return Global().HostClientHome() }
func HomeDirs() []string                     { return Global().HomeDirs() }
func ExistingInHome(r string) (string, bool) { return Global().ExistingInHome(r) }
func StateRoot() (string, bool)              { return Global().StateRoot() }
func LegacyStateDir() (string, bool)         { return Global().LegacyStateDir() }
func HookStateRoot() (string, bool)          { return Global().HookStateRoot() }
func SessionID() (string, bool)              { return Global().SessionID() }
func CI() CISignals                          { return Global().CI() }
func Path() (string, bool)                   { return Global().Path() }
