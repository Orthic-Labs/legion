package lgtask

import (
	"strings"
	"testing"
)

func TestCodexHookTrust(t *testing.T) {
	const pulse = `{"key":"pulse@pulse:hooks/codex.json:stop:0:0","trustStatus":"untrusted"}`
	for _, c := range []struct{ name, hooks, level, text string }{
		{"changed since it was trusted", `{"key":"legion@legion:core/hooks/codex.json:stop:0:0","trustStatus":"modified"},{"key":"legion@legion:core/hooks/codex.json:pre_tool_use:0:0","trustStatus":"trusted"},` + pulse, "warn", "skips 1 of 2"},
		{"trusted, with another plugin's hook untrusted", `{"key":"legion@legion:core/hooks/codex.json:stop:0:0","trustStatus":"trusted"},` + pulse, "ok", "all 1"},
		{"not listed", pulse, "warn", "no Legion hooks"},
	} {
		level, text := codexHookTrust([]byte(`{"data":[{"cwd":"/w","hooks":[` + c.hooks + `],"warnings":[],"errors":[]}]}`))
		if level != c.level || !strings.Contains(text, c.text) {
			t.Errorf("%s: %s %q", c.name, level, text)
		}
	}
	if level, _ := codexHookTrust([]byte("no")); level != "info" {
		t.Errorf("an unreadable answer: %s", level)
	}
}
