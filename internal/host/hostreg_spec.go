package host

// This file holds the ONE descriptor list that drives host registration.
// Adding a harness is adding one HostSpec to DefaultHosts: discovery, status,
// install, refresh and uninstall all read the same entry. The commands below
// were each run by hand against the real CLI before they were written down;
// a host without a verified command carries ManualReason and is reported,
// never guessed at.

// Operations understood by RunHostOperation.
const (
	OpInstall   = "install"
	OpRefresh   = "refresh"
	OpUninstall = "uninstall"
	// OpRepair removes a registration and makes it again. Refresh uses the
	// harness's own update where one is known; repair is for a registration
	// that update cannot mend.
	OpRepair = "repair"
)

// Host states reported by ProbeHost.
const (
	StateCurrent     = "current"
	StateStale       = "stale"
	StateAbsent      = "absent"
	StateNotDetected = "not-detected"
	StateUnmanaged   = "unmanaged"
	StateUnreadable  = "unreadable"
)

// Probe kinds (see hostreg_probe.go) and stray kinds (hostreg_stray.go).
const (
	ProbeClaudePlugins = "claude-plugins"
	ProbeCodexConfig   = "codex-config"
	ProbePluginCopy    = "plugin-copy"
	ProbePiPackages    = "pi-packages"
	ProbeOwnedFile     = "owned-file"

	StrayClaudeNonUserScope = "claude-nonuser-scope"
	StrayJSONDeadMCP        = "json-dead-mcp"
	StrayPiLegacyPackage    = "pi-legacy-package"
	StrayCodexDeadHook      = "codex-dead-hook"
)

// HostCommand is one argv template. {current}, {plugin} and {home} are
// replaced at plan time; the first element names a binary resolved on PATH.
// Tolerate marks a step whose failure (for example "not installed") is not an
// error.
type HostCommand struct {
	Argv     []string `json:"argv"`
	Tolerate bool     `json:"tolerate,omitempty"`
	Note     string   `json:"note,omitempty"`
}

// HostProbe says how to read a host's registration state without running its
// CLI. File, Directory are relative to the user's home, slash separated.
type HostProbe struct {
	Kind        string   `json:"kind"`
	File        string   `json:"file,omitempty"`
	Key         string   `json:"key,omitempty"`
	Marketplace string   `json:"marketplace,omitempty"`
	Directory   string   `json:"directory,omitempty"`
	VersionFile string   `json:"versionFile,omitempty"`
	Fingerprint []string `json:"fingerprint,omitempty"`
	// InPlace marks a harness measured to read the plugin from the registered
	// marketplace directory, not from the copy it keeps in its own store. While
	// the marketplace points at the installed release, that copy says nothing
	// about what the harness loads, so it is not compared.
	InPlace bool `json:"inPlace,omitempty"`
	// RecordsVersion marks a harness that keeps its own installed-version
	// record apart from what it loads. A confirmed registration must leave
	// that record at the release version, even when it is missing.
	RecordsVersion bool `json:"recordsVersion,omitempty"`
}

// HostStray names one kind of leftover registration to detect and remove.
type HostStray struct {
	Kind string `json:"kind"`
	File string `json:"file"`
	Key  string `json:"key,omitempty"`
}

// HostSpec is the single per-host descriptor.
type HostSpec struct {
	ID           string
	DisplayName  string
	Mechanism    string
	Aliases      []string
	ExplicitOnly bool
	// SessionEnv lists environment-variable groups; a group whose variables are
	// all set marks the running session as this host.
	SessionEnv [][]string
	// Binary is the host CLI looked up on PATH. ConfigDirs are home-relative
	// directories whose presence shows the host is installed.
	Binary     string
	ConfigDirs []string
	// BinaryPlaces are home-relative files tried when Binary is not on PATH: a
	// desktop app can install its CLI without adding it there.
	BinaryPlaces []string
	// BinaryCommand is the home-relative program the harness's installer puts on
	// the user's PATH. It says which package is in use when PATH cannot.
	BinaryCommand string
	// BinaryPackageRoot locates a versioned desktop CLI under the home directory.
	BinaryPackageRoot string
	// SharesStoreWith names a host whose plugin store this host reads, so a
	// run that already registered that host covers this one.
	SharesStoreWith string
	// ManualReason, when set, means no verified registration command exists.
	ManualReason string
	Install      []HostCommand
	Refresh      []HostCommand
	// Repair replaces Refresh for OpRepair. Empty means Refresh.
	Repair    []HostCommand
	Uninstall []HostCommand
	Probe     HostProbe
	Stray     []HostStray
	// OwnedFile replaces the commands for a harness that is registered by a file.
	OwnedFile *HostFile
}

const (
	claudeMarketplaceName = "orthic-labs"
	claudePluginKey       = "legion@" + claudeMarketplaceName
	codexMarketplaceName  = "legion"
	codexPluginKey        = "legion@" + codexMarketplaceName
)

// DefaultHosts returns a fresh copy of the descriptor list.
func DefaultHosts() []HostSpec {
	claude := claudeStoreHost("claude-code", "Claude Code", "claude-native-plugin", "claude", []string{"claude"}, ".claude")
	claude.SessionEnv = [][]string{{"CLAUDECODE", "CLAUDE_CODE_SESSION_ID"}}
	claude.Repair = claude.Refresh
	claude.Refresh = []HostCommand{
		{Argv: []string{"claude", "plugin", "marketplace", "add", "{current}"}, Tolerate: true, Note: "keep the marketplace pointed at the stable current; an update alone would keep an older folder"},
		{Argv: []string{"claude", "plugin", "marketplace", "update", claudeMarketplaceName}, Tolerate: true},
		{Argv: []string{"claude", "plugin", "update", claudePluginKey, "--scope", "user"}, Note: "Claude Code's own update records the new version; it reads the plugin from current"},
	}
	claude.Probe.InPlace = true
	claude.Stray = []HostStray{{Kind: StrayClaudeNonUserScope, File: ".claude/plugins/installed_plugins.json", Key: claudePluginKey}}

	codex := HostSpec{
		ID: "codex", DisplayName: "Codex", Mechanism: "codex-agent-plugins", ExplicitOnly: true,
		Aliases:    []string{"openai-codex"},
		SessionEnv: [][]string{{"CODEX_THREAD_ID"}, {"CODEX_SESSION_ID"}},
		Binary:     "codex", ConfigDirs: []string{".codex"},
		BinaryCommand:     "AppData/Local/Programs/OpenAI/Codex/bin/codex.exe",
		BinaryPackageRoot: ".codex/packages",
		BinaryPlaces:      []string{"AppData/Local/OpenAI/Codex/bin/codex.exe"},
		Install: []HostCommand{
			{Argv: []string{"codex", "plugin", "marketplace", "add", "{current}"}, Tolerate: true, Note: "register the Legion marketplace"},
			{Argv: []string{"codex", "plugin", "add", codexPluginKey}, Note: "install the plugin"},
		},
		Refresh: []HostCommand{
			{Argv: []string{"codex", "plugin", "marketplace", "add", "{current}"}, Tolerate: true, Note: "keep the marketplace pointed at the stable current"},
			{Argv: []string{"codex", "plugin", "add", codexPluginKey}, Note: "codex replaces its copy with the version at current"},
		},
		Repair: []HostCommand{
			{Argv: []string{"codex", "plugin", "marketplace", "add", "{current}"}, Tolerate: true, Note: "keep the marketplace pointed at the stable current"},
			{Argv: []string{"codex", "plugin", "remove", codexPluginKey}, Tolerate: true, Note: "drop the cached plugin copy"},
			{Argv: []string{"codex", "plugin", "add", codexPluginKey}, Note: "reinstall from current"},
		},
		Uninstall: []HostCommand{
			{Argv: []string{"codex", "plugin", "remove", codexPluginKey}, Tolerate: true},
			{Argv: []string{"codex", "plugin", "marketplace", "remove", codexMarketplaceName}, Tolerate: true},
		},
		Probe: HostProbe{Kind: ProbeCodexConfig, File: ".codex/config.toml", Key: codexPluginKey, Marketplace: codexMarketplaceName,
			Directory: ".codex/plugins/cache/" + codexMarketplaceName + "/legion", Fingerprint: []string{".codex-plugin/plugin.json", "core/hooks/codex.json", "hooks.json"}},
		Stray: []HostStray{{Kind: StrayCodexDeadHook, File: ".codex/hooks.json"}},
	}

	agy := HostSpec{
		ID: "antigravity", DisplayName: "Antigravity", Mechanism: "antigravity-agent-plugins-portable-core",
		Aliases: []string{"agy", "gemini"},
		Binary:  "agy", ConfigDirs: []string{".gemini"},
		Install: []HostCommand{
			{Argv: []string{"agy", "plugin", "install", "{plugin}"}, Note: "agy copies the plugin directory"},
		},
		Refresh: []HostCommand{
			{Argv: []string{"agy", "plugin", "uninstall", "legion"}, Tolerate: true, Note: "agy documents install, uninstall, enable, disable and list, and no upgrade; its copy is removed and made again"},
			{Argv: []string{"agy", "plugin", "install", "{plugin}"}, Note: "copy the current plugin again"},
		},
		Uninstall: []HostCommand{
			{Argv: []string{"agy", "plugin", "uninstall", "legion"}, Tolerate: true},
		},
		Probe: HostProbe{Kind: ProbePluginCopy, Directory: ".gemini/config/plugins/legion", VersionFile: ".antigravity-plugin/plugin.json",
			Fingerprint: []string{".antigravity-plugin/plugin.json", "hooks.json", "rules/AGENTS.md"}},
		Stray: []HostStray{{Kind: StrayJSONDeadMCP, File: ".gemini/settings.json", Key: "legion"}},
	}

	pi := HostSpec{
		ID: "pi", DisplayName: "Pi", Mechanism: "pi-skills-only", ExplicitOnly: true,
		Binary: "pi", ConfigDirs: []string{".pi"},
		Install: []HostCommand{
			{Argv: []string{"pi", "install", "{plugin}"}},
		},
		Refresh: []HostCommand{
			{Argv: []string{"pi", "remove", "{plugin}"}, Tolerate: true},
			{Argv: []string{"pi", "install", "{plugin}"}},
		},
		Uninstall: []HostCommand{
			{Argv: []string{"pi", "remove", "{plugin}"}, Tolerate: true},
		},
		Probe: HostProbe{Kind: ProbePiPackages, File: ".pi/agent/settings.json"},
		Stray: []HostStray{{Kind: StrayPiLegacyPackage, File: ".pi/agent/settings.json"}},
	}

	muse := claudeStoreHost("muse", "Muse", "muse-claude-store", "muse", []string{"muse-code"}, ".muse")
	muse.SharesStoreWith = "claude-code"

	cursor := HostSpec{
		ID: "cursor", DisplayName: "Cursor", Mechanism: "cursor-agent-plugins", ConfigDirs: []string{".cursor"},
		ManualReason: "Cursor has no verified plugin registration command; Legion does not guess one",
	}
	devin := HostSpec{
		ID: "devin", DisplayName: "Devin", Mechanism: "devin-user-surfaces", ConfigDirs: []string{".config/devin", "AppData/Roaming/devin"},
		ManualReason: "Devin has no verified plugin registration command; Legion does not guess one",
	}

	grok := HostSpec{
		ID: "grok", DisplayName: "Grok Build", Mechanism: "grok-user-hooks", Aliases: []string{"grok-build"},
		Binary: "grok", ConfigDirs: []string{".grok"},
		OwnedFile: &HostFile{Rel: ".grok/hooks/legion.json", Content: grokHooks},
		Probe:     HostProbe{Kind: ProbeOwnedFile, File: ".grok/hooks/legion.json"},
	}
	coderight := HostSpec{
		ID: "coderight", DisplayName: "CodeRight", Mechanism: "coderight-user-config",
		Binary: "coderight", ConfigDirs: []string{".coderight"},
		OwnedFile: &HostFile{Rel: ".coderight/config.toml", Content: codeRightHooks, Without: codeRightWithout, Same: codeRightSame},
		Probe:     HostProbe{Kind: ProbeOwnedFile, File: ".coderight/config.toml"},
	}
	return []HostSpec{claude, codex, cursor, pi, agy, devin, muse, grok, coderight}
}

// claudeStoreHost describes a harness that uses Claude Code's plugin store
// and CLI grammar (Claude Code itself and Muse).
func claudeStoreHost(id, display, mechanism, binary string, aliases []string, configDir string) HostSpec {
	return HostSpec{
		ID: id, DisplayName: display, Mechanism: mechanism, Aliases: aliases,
		Binary: binary, ConfigDirs: []string{configDir},
		Install: []HostCommand{
			{Argv: []string{binary, "plugin", "marketplace", "add", "{current}"}, Tolerate: true, Note: "register the marketplace at the stable current"},
			{Argv: []string{binary, "plugin", "install", claudePluginKey, "--scope", "user"}, Note: "install at user scope"},
		},
		Refresh: []HostCommand{
			{Argv: []string{binary, "plugin", "marketplace", "update", claudeMarketplaceName}, Tolerate: true},
			{Argv: []string{binary, "plugin", "uninstall", claudePluginKey, "--scope", "user"}, Tolerate: true, Note: "a same-version update would keep the old cache"},
			{Argv: []string{binary, "plugin", "install", claudePluginKey, "--scope", "user"}},
		},
		Uninstall: []HostCommand{
			{Argv: []string{binary, "plugin", "uninstall", claudePluginKey, "--scope", "user"}, Tolerate: true},
			{Argv: []string{binary, "plugin", "marketplace", "remove", claudeMarketplaceName}, Tolerate: true},
		},
		Probe: HostProbe{Kind: ProbeClaudePlugins, File: ".claude/plugins/installed_plugins.json", Key: claudePluginKey, Marketplace: claudeMarketplaceName,
			Fingerprint: []string{".claude-plugin/plugin.json", "hooks/claude-hooks.json", "rules/AGENTS.md"}, RecordsVersion: true},
	}
}

// FindHost resolves an id or alias.
func FindHost(specs []HostSpec, name string) (HostSpec, bool) {
	for _, s := range specs {
		if s.ID == name {
			return s, true
		}
		for _, a := range s.Aliases {
			if a == name {
				return s, true
			}
		}
	}
	return HostSpec{}, false
}
