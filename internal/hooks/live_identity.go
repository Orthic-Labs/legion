package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const PluginRootEnv = "LEGION_PLUGIN_ROOT"

const PluginIdentityFile = "legion-release.json"

type HookIdentity struct {
	Exe             string `json:"exe"`
	RuntimeVersion  string `json:"runtime_version"`
	RuntimeRevision string `json:"runtime_revision"`
	RuntimeSHA256   string `json:"runtime_sha256,omitempty"`
	AssetsSHA256    string `json:"assets_sha256,omitempty"`
	PluginRoot      string `json:"plugin_root"`
	PluginVersion   string `json:"plugin_version"`
	PluginRevision  string `json:"plugin_revision"`
	Match           string `json:"match"`
}

type releaseIdentity struct {
	ReleaseVersion string `json:"releaseVersion"`
	SourceRevision string `json:"sourceRevision"`
	Runtime        struct {
		SHA256 string `json:"sha256"`
	} `json:"runtime"`
	AssetsSHA256 string `json:"declarativeAssetsSha256"`
}

func readReleaseIdentity(path string) releaseIdentity {
	var id releaseIdentity
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > 1<<20 || json.Unmarshal(raw, &id) != nil {
		return releaseIdentity{}
	}
	return id
}

func ResolveHookIdentity(exe, pluginRoot string) HookIdentity {
	id := HookIdentity{Exe: filepath.ToSlash(exe), PluginRoot: filepath.ToSlash(pluginRoot), Match: "unknown"}
	if exe != "" {
		rt := readReleaseIdentity(filepath.Join(filepath.Dir(filepath.Dir(exe)), "share", "legion", "release.json"))
		id.RuntimeVersion, id.RuntimeRevision, id.RuntimeSHA256, id.AssetsSHA256 = rt.ReleaseVersion, rt.SourceRevision, rt.Runtime.SHA256, rt.AssetsSHA256
	}
	if pluginRoot != "" {
		pl := readReleaseIdentity(filepath.Join(pluginRoot, PluginIdentityFile))
		id.PluginVersion, id.PluginRevision = pl.ReleaseVersion, pl.SourceRevision
	}
	switch {
	case id.RuntimeVersion == "" || pluginRoot == "":
	case id.PluginVersion == "":
		id.Match = "plugin-unidentified"
	case id.PluginVersion != id.RuntimeVersion:
		id.Match = "mismatch"
	case id.PluginRevision != "" && id.RuntimeRevision != "" && id.PluginRevision != id.RuntimeRevision:
		id.Match = "mismatch"
	default:
		id.Match = "match"
	}
	return id
}

func CurrentHookIdentity() HookIdentity {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	} else if real, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = real
	}
	return ResolveHookIdentity(exe, strings.TrimSpace(os.Getenv(PluginRootEnv)))
}

func identityLabel(version, revision string) string {
	if len(revision) > 12 {
		revision = revision[:12]
	}
	if revision == "" {
		return "legion " + version
	}
	return fmt.Sprintf("legion %s (%s)", version, revision)
}

func (id HookIdentity) Line() string {
	switch id.Match {
	case "mismatch":
		return fmt.Sprintf("!! version mismatch: the plugin at %s is %s and the hook program %s is %s. One of them is stale: run `legion setup repair`, then start a new session.",
			id.PluginRoot, identityLabel(id.PluginVersion, id.PluginRevision), id.Exe, identityLabel(id.RuntimeVersion, id.RuntimeRevision))
	case "plugin-unidentified":
		return fmt.Sprintf("!! the plugin at %s carries no release identity (a development checkout or an older copy); the hooks run from the installed %s at %s.",
			id.PluginRoot, identityLabel(id.RuntimeVersion, id.RuntimeRevision), id.Exe)
	}
	return ""
}

func liveHookIdentity(ctx context.Context, db *sql.DB, env Envelope) string {
	id := CurrentHookIdentity()
	if db != nil {
		_ = liveEmit(ctx, db, env, "hook_identity", id)
	}
	return id.Line()
}
