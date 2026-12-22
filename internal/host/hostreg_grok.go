package host

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// HostFile is a registration in a file the harness reads by itself, so no
// harness command runs. The content is made for the installed release each time,
// and a file that differs is written again: an update that moves the launcher
// replaces the path.
type HostFile struct {
	Rel string `json:"rel"`
	// Content returns the whole file with Legion's registration in it.
	Content func(env HostEnv, existing []byte) ([]byte, error) `json:"-"`
	// Without returns the file without it. Nil: Legion owns the whole file.
	Without func(existing []byte) ([]byte, error) `json:"-"`
	// Same compares two states of the file. Nil: byte for byte.
	Same func(a, b []byte) bool `json:"-"`
}

// grokHooks is Grok Build's user hook file. Grok reads Claude Code's plugins and
// takes Legion's skills from there, but not the hooks. Files in ~/.grok/hooks are
// always trusted, and the commands name `current`, so an update changes nothing here.
func grokHooks(env HostEnv, _ []byte) ([]byte, error) {
	launcher := filepath.ToSlash(filepath.Join(env.pluginDir(), "core", "hooks", "legion-hook"))
	hooks := map[string]any{}
	for _, e := range []struct {
		event, name string
		timeout     int
	}{
		{"SessionStart", "session_start", 10}, {"UserPromptSubmit", "prompt", 8}, {"PreToolUse", "pre_tool", 8},
		{"PostToolUse", "post_tool", 8}, {"PostToolUseFailure", "post_tool", 8},
		{"PreCompact", "pre_compact", 10}, {"SubagentStart", "subagent_start", 5},
	} {
		command := `sh "` + launcher + `" grok ` + e.name
		if runtime.GOOS == "windows" {
			// This form means the same to cmd, to PowerShell and to a direct start.
			command = `cmd /d /c "` + filepath.FromSlash(launcher) + `.cmd" grok ` + e.name
		}
		hooks[e.event] = []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command, "timeout": e.timeout}}}}
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(map[string]any{"hooks": hooks}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (f *HostFile) same(a, b []byte) bool {
	return bytes.Equal(a, b) || f.Same != nil && f.Same(a, b)
}

func probeOwnedFile(spec HostSpec, env HostEnv) hostProbeResult {
	var r hostProbeResult
	got, err := os.ReadFile(env.ConfigPath(spec.OwnedFile.Rel))
	if errors.Is(err, os.ErrNotExist) {
		return r
	}
	if r.Err = err; r.Err != nil {
		return r
	}
	if spec.OwnedFile.Without != nil {
		rest, err := spec.OwnedFile.Without(got)
		if r.Err = err; r.Err != nil || bytes.Equal(rest, got) {
			return r
		}
	}
	want, err := spec.OwnedFile.Content(env, got)
	if r.Err = err; r.Err != nil {
		return r
	}
	r.Registered, r.Scope, r.Version = true, "user", env.SourceVersion()
	if !spec.OwnedFile.same(got, want) {
		r.Stale = true
		r.Evidence = append(r.Evidence, spec.OwnedFile.Rel+" does not start the hooks of "+env.pluginDir())
	}
	return r
}

func writeOwnedFile(spec HostSpec, env HostEnv) error {
	path := env.ConfigPath(spec.OwnedFile.Rel)
	existing, err := os.ReadFile(path)
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return err
	}
	next, err := spec.OwnedFile.Content(env, existing)
	if err != nil || !missing && spec.OwnedFile.same(next, existing) {
		return err
	}
	if !missing && spec.OwnedFile.Without != nil {
		return hostWriteWithBackup(path, existing, next, env)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp := path + ".new"
	if err := os.WriteFile(temp, next, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

func removeOwnedFile(spec HostSpec, env HostEnv) error {
	path := env.ConfigPath(spec.OwnedFile.Rel)
	if spec.OwnedFile.Without == nil {
		return os.Remove(path)
	}
	existing, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	next, err := spec.OwnedFile.Without(existing)
	if err != nil || bytes.Equal(next, existing) {
		return err
	}
	return hostWriteWithBackup(path, existing, next, env)
}
