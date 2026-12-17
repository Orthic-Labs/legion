package host

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// InstalledProjectionInputs derives the six native projections from an
// installed release bound to executable. Empty clientID selects all clients.
// It never substitutes repository or development assets.
func InstalledProjectionInputs(executable, home, clientID string) ([]ClientProjectionInput, error) {
	if hasTraversal(executable) || hasTraversal(home) {
		return nil, fmt.Errorf("installed paths contain traversal")
	}
	executable = filepath.Clean(executable)
	home = filepath.Clean(home)
	if !filepath.IsAbs(executable) || !filepath.IsAbs(home) || hasTraversal(executable) || hasTraversal(home) {
		return nil, fmt.Errorf("installed projection inputs require absolute safe executable and home")
	}
	name := "legion"
	if runtime.GOOS == "windows" {
		name = "legion.exe"
	}
	current := filepath.Dir(filepath.Dir(executable))
	if filepath.Base(current) != "current" || filepath.Base(filepath.Dir(executable)) != "bin" || !strings.EqualFold(filepath.Base(executable), name) {
		return nil, fmt.Errorf("executable is not stable installed current/bin/legion")
	}
	installRoot := filepath.Dir(current)
	if err := verifyProjectionReleasePaths(installRoot, executable); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(executable); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("installed executable unavailable")
	}
	manifest, err := readProjectionFile(current, "share/legion/release.json")
	if err != nil {
		return nil, fmt.Errorf("installed release manifest unavailable: %w", err)
	}
	var release struct {
		ReleaseVersion          string `json:"releaseVersion"`
		DeclarativeAssetsSHA256 string `json:"declarativeAssetsSha256"`
	}
	if err := json.Unmarshal(manifest, &release); err != nil || strings.TrimSpace(release.ReleaseVersion) == "" || strings.TrimSpace(release.DeclarativeAssetsSHA256) == "" {
		return nil, fmt.Errorf("installed release manifest has incomplete identity")
	}
	if _, err := hex.DecodeString(release.DeclarativeAssetsSHA256); err != nil || len(release.DeclarativeAssetsSHA256) != 64 {
		return nil, fmt.Errorf("installed release has invalid asset digest")
	}
	assets := filepath.Join(current, "share", "legion", "assets")
	skillIDs, err := installedSkillIDs(current)
	if err != nil {
		return nil, err
	}
	stateRoot, err := installedStateRoot(home)
	if err != nil {
		return nil, err
	}
	hostConfigRoot := home
	plugin := filepath.Join(current, "plugin")
	generation := release.ReleaseVersion + ":" + release.DeclarativeAssetsSHA256
	profiles := []struct {
		id, projection, target string
		executable, explicit   bool
		source                 string
	}{
		{"claude-code", "native-plugin", filepath.Join(home, ".claude", "skills", "legion"), true, false, plugin},
		{"codex", "agent-plugins-with-explicit-sidecar", filepath.Join(home, ".codex", "plugins", "legion"), true, true, plugin},
		{"cursor", "agent-plugins-with-thin-sidecar", filepath.Join(home, ".cursor", "plugins", "legion"), true, false, plugin},
		// Pi alone has no plugin mechanism, so only Pi gets skill copies, and only in its own
		// directory. The shared ~/.agents/skills is read by plugin hosts (Codex, Antigravity),
		// which already receive these skills from the plugin, so aliases there are duplicates.
		{"pi", "skills-only", filepath.Join(home, ".pi", "agent", "skills"), false, true, filepath.Join(assets, "skills")},
		{"antigravity", "agent-plugins-portable-core", filepath.Join(home, ".antigravity", "plugins", "legion"), true, false, plugin},
		{"devin", "devin-user", devinConfigRoot(home), true, false, plugin},
	}
	inputs := make([]ClientProjectionInput, 0, len(profiles))
	for _, p := range profiles {
		if clientID != "" && clientID != p.id {
			continue
		}
		in := ClientProjectionInput{ClientID: p.id, Projection: p.projection, SourceRoot: p.source, TargetRoot: p.target, StateRoot: stateRoot, Origin: ProjectionOriginInstalled, Executable: executable, InstallRoot: installRoot, Generation: generation, ExecutableRegistration: p.executable, ExplicitOnly: p.explicit, SkillIDs: append([]string(nil), skillIDs...), HostConfigRoot: hostConfigRoot}
		if err := ValidateProjectionInput(in); err != nil {
			return nil, err
		}
		inputs = append(inputs, in)
	}
	if clientID != "" && len(inputs) == 0 {
		return nil, fmt.Errorf("unsupported client projection target %s", clientID)
	}
	return inputs, nil
}

func installedSkillIDs(current string) ([]string, error) {
	data, err := readProjectionFile(current, "share/legion/assets/registry/index.json")
	if err != nil {
		return nil, fmt.Errorf("installed catalog unavailable: %w", err)
	}
	var catalog struct {
		SchemaVersion int `json:"schemaVersion"`
		Bundles       []struct {
			ID       string  `json:"id"`
			Source   string  `json:"source"`
			Manifest *string `json:"manifest"`
		} `json:"bundles"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		return nil, fmt.Errorf("installed catalog invalid: %w", err)
	}
	if catalog.SchemaVersion < 1 || len(catalog.Bundles) == 0 {
		return nil, fmt.Errorf("installed catalog has no schema or bundles")
	}
	seen := map[string]bool{}
	ids := make([]string, 0, len(catalog.Bundles))
	for _, entry := range catalog.Bundles {
		if !safeProjectionPath(entry.ID) || strings.Contains(entry.ID, "/") || seen[entry.ID] || !safeProjectionPath(entry.Source) || entry.Manifest != nil && !safeProjectionPath(*entry.Manifest) {
			return nil, fmt.Errorf("installed catalog contains unsafe or duplicate bundle")
		}
		seen[entry.ID] = true
		ids = append(ids, entry.ID)
	}
	sort.Strings(ids)
	return ids, nil
}

func devinConfigRoot(home string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(home, "AppData", "Roaming", "devin")
	}
	return filepath.Join(home, ".config", "devin")
}

func installedStateRoot(home string) (string, error) {
	if configured := strings.TrimSpace(os.Getenv("LEGION_STATE_ROOT")); configured != "" {
		if !filepath.IsAbs(configured) || hasTraversal(configured) {
			return "", fmt.Errorf("LEGION_STATE_ROOT must be an absolute safe path")
		}
		return filepath.Clean(configured), nil
	}
	if runtime.GOOS == "windows" {
		if root := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); root != "" {
			return filepath.Join(root, "Legion"), nil
		}
		return filepath.Join(home, "AppData", "Local", "Legion"), nil
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "Legion"), nil
	}
	if root := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); root != "" {
		return filepath.Join(root, "Legion"), nil
	}
	return filepath.Join(home, ".local", "share", "Legion"), nil
}

// Resolve the active tree before reading the first release-controlled byte.
// Only current may redirect to a different release within this installation.
func verifyProjectionReleasePaths(install, exe string) error {
	current := filepath.Join(install, "current")
	resolvedInstall, err := filepath.EvalSymlinks(install)
	if err != nil {
		return fmt.Errorf("installation unavailable: %w", err)
	}
	resolvedCurrent, err := filepath.EvalSymlinks(current)
	if err != nil {
		return fmt.Errorf("current release unavailable: %w", err)
	}
	resolvedExe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return fmt.Errorf("installed executable unavailable: %w", err)
	}
	for _, path := range []string{install, current, exe, resolvedInstall, resolvedCurrent, resolvedExe} {
		if forbiddenProductionPath(path) || projectionCheckout(path) {
			return fmt.Errorf("installed projection cannot read a development checkout")
		}
	}
	if (!pathWithin(resolvedCurrent, resolvedInstall) && !projectionBindingEqual(&current, &resolvedCurrent, &install)) || !pathWithin(resolvedExe, resolvedCurrent) {
		return fmt.Errorf("installed executable or current release outside product root")
	}
	return nil
}

func projectionCheckout(path string) bool {
	for dir := filepath.Clean(path); ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			for _, name := range []string{"Cargo.toml", "package.json"} {
				if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
					return true
				}
			}
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
}
