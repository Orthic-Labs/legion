package legioncli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

const updateProfilesName = "claude-profiles.json"

type updateProfilesRecord struct {
	SchemaVersion int      `json:"schemaVersion"`
	Kind          string   `json:"kind"`
	ConfigDirs    []string `json:"claudeConfigDirs"`
	// Removed are the profiles the user took Legion out of; a search skips them.
	Removed []string `json:"removed,omitempty"`
}

func updateProfileKey(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(dir)
}

func updateProfileLabel(dir string) string {
	if dir == "" {
		return "the default profile"
	}
	return "the profile in " + dir
}

func updateProfilesRecordOf(root string) updateProfilesRecord {
	raw, err := os.ReadFile(filepath.Join(root, updateProfilesName))
	if err != nil {
		return updateProfilesRecord{}
	}
	var record updateProfilesRecord
	if json.Unmarshal(raw, &record) != nil || record.Kind != "legion-claude-profiles" {
		return updateProfilesRecord{}
	}
	return record
}

func updateProfilesRead(root string) []string { return updateProfilesRecordOf(root).ConfigDirs }

func updateProfilesWrite(root string, dirs, removed []string) error {
	seen := map[string]bool{}
	var kept []string
	for _, dir := range dirs {
		if !seen[dir] {
			seen[dir] = true
			kept = append(kept, dir)
		}
	}
	sort.Strings(kept)
	raw, err := json.MarshalIndent(updateProfilesRecord{SchemaVersion: 1, Kind: "legion-claude-profiles", ConfigDirs: kept, Removed: removed}, "", "  ")
	if err != nil {
		return err
	}
	temp := filepath.Join(root, updateProfilesName+".new")
	if err := os.WriteFile(temp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(temp, filepath.Join(root, updateProfilesName))
}

func updateProfileRemember(root, dir string) error {
	record := updateProfilesRecordOf(root)
	if slices.Contains(record.ConfigDirs, dir) && !slices.Contains(record.Removed, dir) {
		return nil
	}
	removed := slices.DeleteFunc(record.Removed, func(d string) bool { return d == dir })
	return updateProfilesWrite(root, append(record.ConfigDirs, dir), removed)
}

func updateProfileForget(root, dir string) error {
	var kept []string
	for _, known := range updateProfilesRead(root) {
		if known != dir {
			kept = append(kept, known)
		}
	}
	return updateProfilesWrite(root, kept, updateProfilesRecordOf(root).Removed)
}

// updateProfileRemove forgets a profile the user uninstalled Legion from and
// keeps a later search from adding it again.
func updateProfileRemove(root, dir string) error {
	if err := updateProfileForget(root, dir); err != nil {
		return err
	}
	record := updateProfilesRecordOf(root)
	if slices.Contains(record.Removed, dir) {
		return nil
	}
	return updateProfilesWrite(root, record.ConfigDirs, append(record.Removed, dir))
}

// updateProfileRemoved reports whether the user took Legion out of the profile
// this process runs in.
func updateProfileRemoved(root string) bool {
	return slices.Contains(updateProfilesRecordOf(root).Removed, updateProfileKey(os.Getenv("CLAUDE_CONFIG_DIR")))
}

// updateProfilesAll are the recorded profiles and the ones found on this
// machine, without those the user took Legion out of.
func updateProfilesAll(root string) []string {
	record := updateProfilesRecordOf(root)
	all := slices.Clone(record.ConfigDirs)
	if home, err := os.UserHomeDir(); err == nil {
		all = append(all, plugininstall.FindClaudeProfiles(home)...)
	}
	slices.Sort(all)
	all = slices.Compact(all)
	return slices.DeleteFunc(all, func(dir string) bool { return slices.Contains(record.Removed, dir) })
}

func updateProfileExists(dir string) bool {
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		dir = filepath.Join(home, ".claude")
	}
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

func updateClaudeDetected(raw string) bool {
	var got updateHostReport
	if json.Unmarshal([]byte(raw), &got) != nil {
		return false
	}
	for _, h := range got.Hosts {
		if h.ID == skillListingHost && h.Detected {
			return true
		}
	}
	return false
}

func updateProfileEnv(dir string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") {
			env = append(env, kv)
		}
	}
	if dir != "" {
		env = append(env, "CLAUDE_CONFIG_DIR="+dir)
	}
	return append(env, "LEGION_PROGRESS=1")
}

func (u *updateRun) registerProfiles(hostOp, name, version string) {
	here := updateProfileKey(os.Getenv("CLAUDE_CONFIG_DIR"))
	for _, dir := range updateProfilesAll(u.root) {
		if dir == here {
			continue
		}
		step := name + ", Claude Code " + updateProfileLabel(dir)
		if !updateProfileExists(dir) {
			_ = updateProfileForget(u.root, dir)
			u.step(step, "skipped", "the folder no longer exists, so Legion no longer refreshes it")
			continue
		}
		fmt.Fprintf(os.Stderr, "legion update: registering this release with Claude Code, %s\n", updateProfileLabel(dir))
		cmd := exec.Command(updateExe(u.current, "legion"), "--json", "setup", hostOp, "--confirm", "--client", skillListingHost)
		cmd.Env = updateProfileEnv(dir)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = io.MultiWriter(&stderr, os.Stderr)
		err := cmd.Run()
		out := stdout.String()
		if err != nil {
			u.step(step, "failed", strings.TrimSpace(out+"\n"+stderr.String()))
			continue
		}
		if problems := updateHostProblems(out, version); len(problems) > 0 {
			u.step(step, "failed", strings.Join(problems, "; "))
			continue
		}
		_ = updateProfileRemember(u.root, dir)
		u.step(step, "ok", updateHostSummary(out))
	}
}
