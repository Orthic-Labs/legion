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

const (
	updateProfileDepth = 4
	updateProfileDirs  = 20000
)

// updateProfileSkip are folders that hold no Claude Code profile. Reading some of
// them makes macOS ask the user for access.
var updateProfileSkip = map[string]bool{
	"Library": true, "AppData": true, "Applications": true, "Desktop": true, "Documents": true, "Downloads": true,
	"Movies": true, "Music": true, "Pictures": true, "Public": true, "Videos": true, "node_modules": true,
	"backups": true, "cache": true, "plugins": true, "go": true,
}

// updateProfilesFind looks for Claude Code configuration folders under the home
// folder. One holds sessions or projects, and .claude.json with them or, for a
// .claude folder in a home folder, beside it. That file is what tells a profile
// from the .claude folder of a repository. The user's own default profile is "".
func updateProfilesFind(home string) []string {
	var found []string
	left := updateProfileDirs
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		has := map[string]bool{}
		for _, e := range entries {
			has[e.Name()] = true
		}
		if dir != home && (has["sessions"] || has["projects"]) && (has[".claude.json"] || dir == filepath.Join(home, ".claude") || filepath.Base(dir) == ".claude" && updateFileExists(filepath.Join(filepath.Dir(dir), ".claude.json"))) {
			if dir == filepath.Join(home, ".claude") {
				dir = ""
			}
			found = append(found, dir)
			if dir == "" {
				return
			}
		}
		if depth == 0 {
			return
		}
		for _, e := range entries {
			name := e.Name()
			if left--; left < 0 {
				return
			}
			hidden := strings.HasPrefix(name, ".") && name != ".claude" && !strings.HasPrefix(name, ".claude-")
			if e.IsDir() && !hidden && !updateProfileSkip[name] {
				walk(filepath.Join(dir, name), depth-1)
			}
		}
	}
	walk(filepath.Clean(home), updateProfileDepth)
	return found
}

func updateFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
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
		all = append(all, updateProfilesFind(home)...)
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
