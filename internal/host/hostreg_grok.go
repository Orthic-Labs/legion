package host

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// HostFile is a registration that is one file Legion owns whole. The harness
// reads it by itself, so no harness command runs. The content is made for the
// installed release each time, and a file that differs is written again: an
// update that moves the launcher replaces the path.
type HostFile struct {
	Rel     string                            `json:"rel"`
	Content func(env HostEnv) ([]byte, error) `json:"-"`
}

// grokHooks is Grok Build's user hook file. Grok reads Claude Code's plugins and
// takes Legion's skills from there, but not the hooks. Files in ~/.grok/hooks are
// always trusted, and the commands name `current`, so an update changes nothing here.
func grokHooks(env HostEnv) ([]byte, error) {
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

func probeOwnedFile(spec HostSpec, env HostEnv) hostProbeResult {
	var r hostProbeResult
	got, err := os.ReadFile(env.ConfigPath(spec.OwnedFile.Rel))
	if errors.Is(err, os.ErrNotExist) {
		return r
	}
	want, wantErr := spec.OwnedFile.Content(env)
	if r.Err = errors.Join(err, wantErr); r.Err != nil {
		return r
	}
	r.Registered, r.Scope, r.Version = true, "user", env.SourceVersion()
	if !bytes.Equal(got, want) {
		r.Stale = true
		r.Evidence = append(r.Evidence, spec.OwnedFile.Rel+" does not start the hooks of "+env.pluginDir())
	}
	return r
}

func writeOwnedFile(spec HostSpec, env HostEnv) error {
	raw, err := spec.OwnedFile.Content(env)
	if err != nil {
		return err
	}
	path := env.ConfigPath(spec.OwnedFile.Rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp := path + ".new"
	if err := os.WriteFile(temp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(temp, path)
}
