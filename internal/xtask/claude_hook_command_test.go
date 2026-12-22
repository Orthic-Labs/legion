package xtask

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The assembled command is started as Claude Code starts it, without a shell,
// from an install path that holds a space. The launcher must see the release and
// exactly the host and the event: `legion hook` refuses a third argument.
func TestTheAssembledClaudeHookCommandNamesItsRelease(t *testing.T) {
	plugin := filepath.Join(t.TempDir(), "Orthic Labs", "plugin")
	writeAssembleFile(t, plugin, assembleClaudeHooksRel, `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"sh","args":["${CLAUDE_PLUGIN_ROOT}/core/hooks/legion-hook","claude","stop"]}]}]}}`)
	writeAssembleFile(t, plugin, "core/hooks/legion-hook", "printf '%s\\n' \"[$LEGION_HOOK_LOADED][$*]\"\n")
	writeAssembleFile(t, plugin, "core/hooks/legion-hook.cmd", "@echo off\r\necho [%LEGION_HOOK_LOADED%][%*]\r\n")
	if err := assembleClaudeHooks(plugin, "1.2.3", runtime.GOOS); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(plugin, filepath.FromSlash(assembleClaudeHooksRel)))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string
				Args    []string
			}
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	hook := doc.Hooks["Stop"][0].Hooks[0]
	for i, arg := range hook.Args {
		hook.Args[i] = strings.ReplaceAll(arg, "${CLAUDE_PLUGIN_ROOT}", plugin)
	}
	out, err := exec.Command(hook.Command, hook.Args...).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "[1.2.3][claude stop]" {
		t.Fatalf("%s %q: %v %q", hook.Command, hook.Args, err, out)
	}
}
