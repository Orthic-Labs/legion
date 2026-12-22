package host

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const (
	codeRightBegin = "# >>> legion hooks (written by legion setup; do not edit) >>>"
	codeRightEnd   = "# <<< legion hooks <<<"
)

// codeRightEvents are the hooks Legion registers. CodeRight hands a hook the
// tool's arguments in one environment variable and refuses the call when they do
// not fit (32 KiB on Windows, 120 KiB elsewhere), so only commands are checked:
// with the edit tools here no larger file or patch could be written. PostToolUse
// brings neither the arguments nor the result, so it is not registered.
var codeRightEvents = []struct {
	event, name, matcher string
	timeout              int
}{
	{"SessionStart", "session_start", "", 10}, {"UserPromptSubmit", "prompt", "", 8},
	{"PreToolUse", "pre_tool", "shell|powershell", 8}, {"Stop", "stop", "", 60}, {"PreCompact", "pre_compact", "", 10}, {"SubagentStart", "subagent_start", "", 5},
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

// codeRightWithout returns the file without Legion's hooks. CodeRight writes the
// file anew when it saves a setting, which keeps the hooks and drops comments,
// the marks of the block among them. The hooks are then found by their command,
// and the file, which has no layout of the user's left, is written anew too.
func codeRightWithout(existing []byte) ([]byte, error) {
	rest := existing
	if begin := bytes.Index(rest, []byte(codeRightBegin)); begin >= 0 {
		end := bytes.Index(rest[begin:], []byte(codeRightEnd))
		if end < 0 {
			return nil, errors.New("config.toml holds the start of Legion's block and not its end; remove the block by hand")
		}
		after := bytes.TrimPrefix(bytes.TrimPrefix(rest[begin+end+len(codeRightEnd):], []byte("\r")), []byte("\n"))
		rest = append(append([]byte{}, rest[:begin]...), after...)
	}
	if !bytes.Contains(rest, []byte("legion-hook")) {
		return rest, nil
	}
	var doc map[string]any
	if err := toml.Unmarshal(rest, &doc); err != nil {
		return nil, fmt.Errorf("config.toml is not valid TOML and is left as it is: %w", err)
	}
	hooks, _ := doc["hooks"].(map[string]any)
	found := false
	for event, value := range hooks {
		entries, ok := value.([]any)
		if !ok {
			continue
		}
		kept := slices.DeleteFunc(slices.Clone(entries), func(entry any) bool {
			table, _ := entry.(map[string]any)
			command, _ := table["command"].(string)
			return strings.Contains(strings.ReplaceAll(command, `\`, "/"), "/core/hooks/legion-hook") && strings.Contains(command, " coderight ")
		})
		if len(kept) == len(entries) {
			continue
		}
		found = true
		if hooks[event] = kept; len(kept) == 0 {
			delete(hooks, event)
		}
	}
	if !found {
		return rest, nil
	}
	if len(hooks) == 0 {
		delete(doc, "hooks")
	}
	return toml.Marshal(doc)
}

// codeRightSame compares what the two files say, not how they are laid out.
func codeRightSame(a, b []byte) bool {
	var left, right map[string]any
	return toml.Unmarshal(a, &left) == nil && toml.Unmarshal(b, &right) == nil && reflect.DeepEqual(left, right)
}

// tomlString writes a TOML basic string; its escapes are those of JSON.
func tomlString(text string) (string, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	err := enc.Encode(text)
	return strings.TrimSpace(out.String()), err
}
