package legioncli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUpdateProfilesAreRememberedOnceAndForgotten(t *testing.T) {
	root := t.TempDir()
	if got := updateProfilesRead(root); got != nil {
		t.Fatalf("no record reads as %v", got)
	}
	for _, dir := range []string{"/b", "", "/a", "/b"} {
		if err := updateProfileRemember(root, dir); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(updateProfilesRead(root), ","); got != ",/a,/b" {
		t.Fatalf("remembered %q", got)
	}
	if err := updateProfileForget(root, "/a"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(updateProfilesRead(root), ","); got != ",/b" {
		t.Fatalf("after forgetting /a: %q", got)
	}
	if err := os.WriteFile(filepath.Join(root, updateProfilesName), []byte(`{"kind":"other","claudeConfigDirs":["/x"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := updateProfilesRead(root); got != nil {
		t.Fatalf("a record of another kind reads as %v", got)
	}
}

func TestUpdateRegistersEveryRememberedClaudeProfile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	home := filepath.Join(base, "home")
	second := filepath.Join(base, "claude-b")
	stale := filepath.Join(base, "claude-c")
	gone := filepath.Join(base, "claude-gone")
	for _, dir := range []string{filepath.Join(home, ".claude"), second, stale} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(base, "calls.log")
	t.Setenv("LEGION_UPDATE_TEST_LOG", log)
	t.Setenv("LEGION_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	pub := updatePublisher(t, base)
	tree := func(name, version string) string {
		dir := updateTree(t, filepath.Join(base, name), version, version, false)
		fake := "#!/bin/sh\n" + updateFakeTools(version, false) + "echo \"" + version + " $* cfg=$CLAUDE_CONFIG_DIR\" >> \"$LEGION_UPDATE_TEST_LOG\"\n" +
			"seen=\"" + version + "\"\n[ \"$CLAUDE_CONFIG_DIR\" != \"" + stale + "\" ] || seen=0.0.1\n" +
			"echo '{\"hosts\":[{\"id\":\"claude-code\",\"detected\":true,\"state\":\"current\",\"installedVersion\":\"'\"$seen\"'\"}]}'\n"
		if err := os.WriteFile(filepath.Join(dir, "bin", "legion"), []byte(fake), 0o755); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	run := func(args ...string) (int, map[string]any, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := runUpdate(append(args, "--root", root, "--no-path"), &out, &errOut)
		var got map[string]any
		_ = json.Unmarshal(out.Bytes(), &got)
		return code, got, errOut.String()
	}
	if code, got, errOut := run(pub(tree("v1", "1.0.11"))...); code != 0 || got["status"] != "applied" {
		t.Fatalf("install: %d %v %s", code, got, errOut)
	}
	if got := strings.Join(updateProfilesRead(root), ","); got != "" || len(updateProfilesRead(root)) != 1 {
		t.Fatalf("the default profile was not remembered: %q", got)
	}
	for _, dir := range []string{second, stale, gone} {
		if err := updateProfileRemember(root, dir); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Remove(log)
	code, got, errOut := run(pub(tree("v2", "1.0.12"))...)
	if code != 0 || got["status"] != "applied" {
		t.Fatalf("a failing second profile must not undo the update: %d %v %s", code, got, errOut)
	}
	calls, _ := os.ReadFile(log)
	text := string(calls)
	if !strings.Contains(text, "1.0.12 --json setup refresh --confirm cfg=\n") {
		t.Fatalf("the profile the update runs in was not registered:\n%s", text)
	}
	if !strings.Contains(text, "1.0.12 --json setup refresh --confirm --client claude-code cfg="+second+"\n") {
		t.Fatalf("the second profile was not registered:\n%s", text)
	}
	if strings.Contains(text, "cfg="+gone) || strings.Count(text, "\n") != 3 {
		t.Fatalf("unexpected registrations:\n%s", text)
	}
	steps, _ := json.Marshal(got["steps"])
	for _, want := range []string{
		`"name":"harness registration, Claude Code the profile in ` + second + `","status":"ok"`,
		`"name":"harness registration, Claude Code the profile in ` + stale + `","status":"failed"`,
		`"name":"harness registration, Claude Code the profile in ` + gone + `","status":"skipped"`,
	} {
		if !strings.Contains(string(steps), want) {
			t.Fatalf("the steps do not show %s:\n%s", want, steps)
		}
	}
	if got := strings.Join(updateProfilesRead(root), ","); got != ","+second+","+stale {
		t.Fatalf("after the update the record is %q", got)
	}

	t.Setenv("CLAUDE_CONFIG_DIR", second)
	_ = os.Remove(log)
	if code, got, errOut := run(pub(tree("v3", "1.0.13"))...); code != 0 || got["status"] != "applied" {
		t.Fatalf("update from the second profile: %d %v %s", code, got, errOut)
	}
	calls, _ = os.ReadFile(log)
	if !strings.Contains(string(calls), "1.0.13 --json setup refresh --confirm --client claude-code cfg=\n") {
		t.Fatalf("an update run in the second profile did not register the default one:\n%s", calls)
	}
}

func TestUpdateFindsEveryClaudeProfileUnderTheHome(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, path := range []string{
		".claude/sessions/", ".claude/backups/old/.claude.json", ".claude/backups/old/projects/",
		"ClaudeProfiles/b/claude-config/.claude.json", "ClaudeProfiles/b/claude-config/projects/",
		"ClaudeProfiles/b-home/.claude/projects/", "ClaudeProfiles/b-home/.claude.json", ".claude-work/.claude.json", ".claude-work/sessions/",
		"Library/x/.claude.json", "Library/x/projects/", ".other/.claude.json", ".other/projects/",
		"repo/.claude/settings.json", "repo/.claude/sessions/", "ClaudeProfiles/b/.claude.json",
	} {
		full := filepath.Join(home, filepath.FromSlash(path))
		dir := filepath.Dir(full)
		if strings.HasSuffix(path, "/") {
			dir = full
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(path, "/") {
			if err := os.WriteFile(full, []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	work, config, second := filepath.Join(home, ".claude-work"), filepath.Join(home, "ClaudeProfiles", "b", "claude-config"), filepath.Join(home, "ClaudeProfiles", "b-home", ".claude")
	if got, want := strings.Join(updateProfilesAll(root), "|"), strings.Join([]string{"", work, second, config}, "|"); got != want {
		t.Fatalf("found %q, want %q", got, want)
	}
	if err := updateProfileRemove(root, config); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(updateProfilesAll(root), "|"); strings.Contains(got, config) {
		t.Fatalf("a profile Legion was removed from came back: %q", got)
	}
	if err := updateProfileRemember(root, config); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(updateProfilesAll(root), "|"); !strings.Contains(got, config) {
		t.Fatalf("a profile set up again is missing: %q", got)
	}
}
