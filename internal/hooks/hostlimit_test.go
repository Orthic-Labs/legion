package hooks

import (
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/host"
)

// Every registration must give the hook program more time than it gives itself:
// a host that stops it first gets no answer.
func TestTheHookProgramEndsBeforeItsHostStopsWaiting(t *testing.T) {
	tools := []string{"Bash", "PowerShell", "Skill", "Edit", "Write", "MultiEdit", "NotebookEdit", "WebFetch", "WebSearch", "mcp__x__y",
		"shell", "shell_command", "powershell", "apply_patch", "run_command", "write_file", "edit_file"}
	checked := 0
	check := func(name, event, matcher string, seconds int) {
		t.Helper()
		payloads := [][]byte{nil}
		for _, tool := range tools {
			if matcher == "" || regexp.MustCompile("^(?:"+matcher+")$").MatchString(tool) {
				payloads = append(payloads, []byte(`{"tool_name":"`+tool+`","toolCall":{"name":"`+tool+`","args":{}},"tool_input":{}}`))
			}
		}
		if len(payloads) == 1 {
			t.Errorf("%s %s: no tool here matches %q", name, event, matcher)
		}
		for _, raw := range payloads {
			checked++
			if limit := HostLimit(name, event, raw, time.Hour); limit >= time.Duration(seconds)*time.Second {
				t.Errorf("%s %s %s: runs for %s, and the host waits %d s", name, event, raw, limit, seconds)
			}
		}
	}

	type entry struct {
		Command string
		Args    []string
		Timeout int
		Matcher string
		Hooks   []entry
	}
	started := regexp.MustCompile(`legion-hook"? (claude|codex|agy) (\w+)`)
	for _, file := range []string{"../../hooks/hooks.json", "../../core/hooks/codex.json", "../../hooks.json"} {
		var doc struct{ Hooks, Legion map[string]json.RawMessage }
		raw, err := os.ReadFile(file)
		if err != nil || json.Unmarshal(raw, &doc) != nil {
			t.Fatalf("%s: %v", file, err)
		}
		events := doc.Hooks
		if events == nil {
			events = doc.Legion
		}
		before := checked
		for event, value := range events {
			var groups []entry
			if json.Unmarshal(value, &groups) != nil {
				continue // "enabled": true
			}
			for _, group := range groups {
				hooks := group.Hooks
				if hooks == nil {
					hooks = []entry{group}
				}
				for _, hook := range hooks {
					found := started.FindStringSubmatch(strings.Join(append([]string{hook.Command}, hook.Args...), " "))
					if found == nil {
						t.Fatalf("%s %s: no hook program in %+v", file, event, hook)
					}
					matcher := ""
					if strings.Contains(event, "ToolUse") {
						matcher = group.Matcher
					}
					check(found[1], found[2], matcher, hook.Timeout)
				}
			}
		}
		if checked == before {
			t.Fatalf("%s: nothing was checked", file)
		}
	}

	raw, err := os.ReadFile("../../adapters/templates/muse-plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	muse := regexp.MustCompile(`core/hooks/muse/(\w+)\.sh"\], "timeoutMs": (\d+)000\}`).FindAllStringSubmatch(string(raw), -1)
	if len(muse) != strings.Count(string(raw), "timeoutMs") {
		t.Fatalf("read %d of the Muse hooks", len(muse))
	}
	for _, hook := range muse {
		seconds, _ := strconv.Atoi(hook[2])
		check(HostMuse, hook[1], "", seconds)
	}
	product := host.Product()
	for _, hook := range product.GrokHooks {
		check(HostGrok, hook.Name, hook.Matcher, hook.Timeout)
	}
	for _, hook := range product.CodeRightHooks {
		check(HostCodeRight, hook.Name, hook.Matcher, hook.Timeout)
	}
}
