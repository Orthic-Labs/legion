package host

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const (
	codeRightBegin = "# >>> legion hooks (written by legion setup; do not edit) >>>"
	codeRightEnd   = "# <<< legion hooks <<<"
)

// codeRightEvents are the hooks Legion registers. CodeRight hands a hook the
// tool's arguments in one environment variable and refuses the call when they do
// not fit (32 KiB on Windows, 120 KiB elsewhere), so write_file, which carries a
// whole file, is left out: with it no larger file could be written.
var codeRightEvents = []struct {
	event, name, matcher string
	timeout              int
}{
	{"SessionStart", "session_start", "", 10}, {"UserPromptSubmit", "prompt", "", 8},
	{"PreToolUse", "pre_tool", "shell|powershell|edit_file|apply_patch", 8}, {"PostToolUse", "post_tool", "", 8},
	{"Stop", "stop", "", 60}, {"PreCompact", "pre_compact", "", 10}, {"SubagentStart", "subagent_start", "", 5},
}

// codeRightCommand is one string CodeRight gives to sh -c or cmd /C. On Windows
// that call escapes a double quote in a way cmd does not read, so the path is
// escaped with carets instead. A PreToolUse hook that cannot start refuses the
// tool, so sh first looks whether Legion is still there.
func codeRightCommand(plugin, name, goos string) string {
	launcher := filepath.ToSlash(plugin) + "/core/hooks/legion-hook"
	if goos != "windows" {
		return `[ ! -f "` + launcher + `" ] || sh "` + launcher + `" coderight ` + name
	}
	var path strings.Builder
	for _, r := range strings.ReplaceAll(launcher, "/", `\`) + ".cmd" {
		if strings.ContainsRune(" &()^<>|,;=", r) {
			path.WriteByte('^')
		}
		path.WriteRune(r)
	}
	return path.String() + " coderight " + name
}

func codeRightHooks(env HostEnv, existing []byte) ([]byte, error) {
	rest, err := codeRightWithout(existing)
	if err != nil {
		return nil, err
	}
	if bytes.Contains(rest, []byte("legion-hook")) {
		return nil, errors.New("config.toml starts legion-hook outside the block legion setup writes; remove those hooks by hand")
	}
	var block bytes.Buffer
	block.WriteString(codeRightBegin + "\n")
	for _, e := range codeRightEvents {
		command, err := tomlString(codeRightCommand(env.pluginDir(), e.name, runtime.GOOS))
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&block, "[[hooks.%s]]\n", e.event)
		if e.matcher != "" {
			fmt.Fprintf(&block, "matcher = %q\n", e.matcher)
		}
		fmt.Fprintf(&block, "command = %s\ntimeout = %d\n", command, e.timeout)
	}
	block.WriteString(codeRightEnd + "\n")
	next := append([]byte{}, rest...)
	if len(next) > 0 && !bytes.HasSuffix(next, []byte("\n")) {
		next = append(next, '\n')
	}
	next = append(next, block.Bytes()...)
	var doc map[string]any
	if err := toml.Unmarshal(next, &doc); err != nil {
		return nil, fmt.Errorf("config.toml cannot take Legion's hooks and is left as it is: %w", err)
	}
	return next, nil
}

// codeRightWithout returns the file without Legion's block.
func codeRightWithout(existing []byte) ([]byte, error) {
	begin := bytes.Index(existing, []byte(codeRightBegin))
	if begin < 0 {
		return existing, nil
	}
	end := bytes.Index(existing[begin:], []byte(codeRightEnd))
	if end < 0 {
		return nil, errors.New("config.toml holds the start of Legion's block and not its end; remove the block by hand")
	}
	after := bytes.TrimPrefix(bytes.TrimPrefix(existing[begin+end+len(codeRightEnd):], []byte("\r")), []byte("\n"))
	return append(append([]byte{}, existing[:begin]...), after...), nil
}

// tomlString writes a TOML basic string; its escapes are those of JSON.
func tomlString(text string) (string, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	err := enc.Encode(text)
	return strings.TrimSpace(out.String()), err
}
