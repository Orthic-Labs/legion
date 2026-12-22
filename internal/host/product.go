package host

import (
	"os"
	"path/filepath"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

// PluginIdentityName is the file that names the release of a plugin copy.
const PluginIdentityName = "legion-release.json"

// Product is what the shared installer in RightKit needs to know about Legion.
// Each harness's own command is in that package.
func Product() plugininstall.Product {
	return plugininstall.Product{
		ID: "legion", DisplayName: "Legion", ClaudeMarketplace: "orthic-labs", CodexMarketplace: "legion",
		ReleaseFile: "share/legion/release.json", ProgressVariable: "LEGION_PROGRESS",
		Fingerprint: map[string][]string{
			"claude-code": {".claude-plugin/plugin.json", "hooks/claude-hooks.json", "rules/AGENTS.md"},
			"codex":       {".codex-plugin/plugin.json", "core/hooks/codex.json", "hooks.json"},
			"antigravity": {".antigravity-plugin/plugin.json", "hooks.json", "rules/AGENTS.md"},
		},
		HookLauncher: "core/hooks/legion-hook",
		GrokHooks: []plugininstall.HookEvent{
			{Event: "SessionStart", Name: "session_start", Timeout: 10}, {Event: "UserPromptSubmit", Name: "prompt", Timeout: 8},
			{Event: "PreToolUse", Name: "pre_tool", Timeout: 8}, {Event: "PostToolUse", Name: "post_tool", Timeout: 8},
			{Event: "PostToolUseFailure", Name: "post_tool", Timeout: 8}, {Event: "PreCompact", Name: "pre_compact", Timeout: 10},
			{Event: "SubagentStart", Name: "subagent_start", Timeout: 5},
		},
		// CodeRight refuses a call whose arguments do not fit in one environment
		// variable, so only commands are checked: with the edit tools here no larger
		// file or patch could be written. Its PostToolUse brings neither the
		// arguments nor the result, so it is not registered.
		CodeRightHooks: []plugininstall.HookEvent{
			{Event: "SessionStart", Name: "session_start", Timeout: 10}, {Event: "UserPromptSubmit", Name: "prompt", Timeout: 8},
			{Event: "PreToolUse", Name: "pre_tool", Matcher: "shell|powershell", Timeout: 8}, {Event: "Stop", Name: "stop", Timeout: 60},
			{Event: "PreCompact", Name: "pre_compact", Timeout: 10}, {Event: "SubagentStart", Name: "subagent_start", Timeout: 5},
		},
		CodexKeep: []string{"core/hooks/legion-hook", "core/hooks/legion-hook.cmd", PluginIdentityName},
		// Setup once wrote commands into Codex's user file that start a program here.
		DeadCodexHooks: "core/hooks",
		DeadMCPCommand: []string{"mcp", "server"},
	}
}

// DefaultHosts is the installer's descriptor list for Legion.
func DefaultHosts() []plugininstall.HostSpec { return Product().Hosts() }

// DetectCurrentFromExecutable returns the installed payload root when exe sits
// in <root>/bin and <root> carries a plugin directory; otherwise "".
func DetectCurrentFromExecutable(exe string) string {
	if exe == "" {
		return ""
	}
	bin := filepath.Dir(exe)
	if filepath.Base(bin) != "bin" {
		return ""
	}
	root := filepath.Dir(bin)
	if info, err := os.Stat(filepath.Join(root, "plugin")); err != nil || !info.IsDir() {
		return ""
	}
	return root
}
