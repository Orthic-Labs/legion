package xtask

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pluginBranchTestTree(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	repo, tree := filepath.Join(base, "repo"), filepath.Join(base, "tree")
	files := map[string]string{
		filepath.Join(repo, ".claude-plugin", "marketplace.json"):         `{"name":"orthic-labs","owner":{"name":"Orthic Labs"},"plugins":[{"name":"legion","source":"./","version":"0.0.1"}]}`,
		filepath.Join(tree, "bin", "legion"):                              "\x7fELF program",
		filepath.Join(tree, "share", "legion", "release.json"):            `{"releaseVersion":"1.0.1","sourceRevision":"abc"}`,
		filepath.Join(tree, "plugin", "legion-release.json"):              `{"kind":"legion-plugin-release","releaseVersion":"1.0.1","sourceRevision":"abc"}`,
		filepath.Join(tree, "plugin", ".claude-plugin", "plugin.json"):    `{"name":"legion"}`,
		filepath.Join(tree, "plugin", "core", "hooks", "legion-hook"):     "exit 0\n",
		filepath.Join(tree, "plugin", "core", "hooks", "legion-hook.cmd"): "exit /b 0\r\n",
		filepath.Join(tree, "plugin", "hooks", "claude-hooks.json"):       `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"sh","args":["${CLAUDE_PLUGIN_ROOT}/core/hooks/legion-hook","claude","session_start"]}]}]}}`,
		filepath.Join(tree, "plugin", "skills", "review", "SKILL.md"):     "# review\n",
		filepath.Join(tree, "plugin", "__pycache__", "left.pyc"):          "cache",
	}
	for path, text := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return repo, tree
}

func TestThePluginBranchHoldsThePluginFolderAloneAndTheMarketplacePointsAtItByRef(t *testing.T) {
	repo, tree := pluginBranchTestTree(t)
	out := filepath.Join(t.TempDir(), "out")
	opts := PluginBranchOptions{Repo: repo, Tree: tree, Out: out, Repository: "Orthic-Labs/legion"}
	result, err := PluginBranch(opts)
	if err != nil {
		t.Fatal(err)
	}
	if result.Ref != "plugin" || result.ReleaseVersion != "1.0.1" || result.SourceRevision != "abc" || result.Files != 6 || len(result.TreeSHA256) != 64 {
		t.Fatalf("the record: %+v", result)
	}
	for _, absent := range []string{"bin", "share", "plugin", "__pycache__"} {
		if _, err := os.Stat(filepath.Join(out, "branch", absent)); err == nil {
			t.Fatalf("the branch folder holds %s", absent)
		}
	}
	for _, present := range []string{"legion-release.json", ".claude-plugin/plugin.json", "core/hooks/legion-hook", "skills/review/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(out, "branch", filepath.FromSlash(present))); err != nil {
			t.Fatalf("the branch folder lacks %s", present)
		}
	}
	var market struct {
		Plugins []struct {
			Name    string            `json:"name"`
			Version string            `json:"version"`
			Source  map[string]string `json:"source"`
		} `json:"plugins"`
	}
	raw, err := os.ReadFile(filepath.Join(out, "marketplace.json"))
	if err != nil || json.Unmarshal(raw, &market) != nil || len(market.Plugins) != 1 {
		t.Fatalf("the marketplace file: %v %s", err, raw)
	}
	entry := market.Plugins[0]
	if entry.Version != "1.0.1" || entry.Source["source"] != "github" || entry.Source["repo"] != "Orthic-Labs/legion" || entry.Source["ref"] != "plugin" {
		t.Fatalf("the marketplace entry: %+v", entry)
	}
	before, _ := os.ReadFile(filepath.Join(repo, ".claude-plugin", "marketplace.json"))
	if !strings.Contains(string(before), `"source":"./"`) {
		t.Fatal("the repository's own marketplace file was changed")
	}
	if _, err := VerifyPluginBranch(out); err != nil {
		t.Fatalf("a fresh output verifies: %v", err)
	}
	again, err := PluginBranch(PluginBranchOptions{Repo: repo, Tree: tree, Out: filepath.Join(t.TempDir(), "again"), Repository: "Orthic-Labs/legion"})
	if err != nil || again.TreeSHA256 != result.TreeSHA256 {
		t.Fatalf("two runs give two folders: %v %s %s", err, again.TreeSHA256, result.TreeSHA256)
	}
	if _, err := PluginBranch(opts); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("an existing output is not replaced unasked: %v", err)
	}
	opts.Force = true
	if _, err := PluginBranch(opts); err != nil {
		t.Fatalf("--force replaces an output of this command: %v", err)
	}
	if err := os.WriteFile(filepath.Join(out, "branch", "skills", "review", "SKILL.md"), []byte("# changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyPluginBranch(out); err == nil || !strings.Contains(err.Error(), "does not match its record") {
		t.Fatalf("a changed branch folder: %v", err)
	}
	if _, err := PluginBranch(opts); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(out, "plugin-branch.json")
	written, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte(strings.Replace(string(written), `"branch": "branch"`, `"branch": "../elsewhere"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyPluginBranch(out); err == nil || !strings.Contains(err.Error(), "is not a plugin branch record") {
		t.Fatalf("a record that points outside the output: %v", err)
	}
	if _, err := PluginBranch(opts); err == nil || !strings.Contains(err.Error(), "was not made by this command") {
		t.Fatalf("--force over a record this command did not write: %v", err)
	}
	other := filepath.Join(t.TempDir(), "kept")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"plugin-branch.json": "notes\n", "kept.txt": "work\n"} {
		if err := os.WriteFile(filepath.Join(other, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	opts.Out = other
	if _, err := PluginBranch(opts); err == nil || !strings.Contains(err.Error(), "was not made by this command") {
		t.Fatalf("--force over a folder that only holds a file of the record's name: %v", err)
	}
	if _, err := os.Stat(filepath.Join(other, "kept.txt")); err != nil {
		t.Fatal("--force removed a folder this command did not make")
	}
}

func TestThePluginBranchRefusesWhatItMustNotCarry(t *testing.T) {
	repo, tree := pluginBranchTestTree(t)
	run := func(change func(*PluginBranchOptions)) error {
		opts := PluginBranchOptions{Repo: repo, Tree: tree, Out: filepath.Join(t.TempDir(), "out"), Repository: "Orthic-Labs/legion"}
		change(&opts)
		_, err := PluginBranch(opts)
		if err != nil {
			if _, statErr := os.Stat(filepath.Join(opts.Out, "branch")); statErr == nil {
				t.Fatalf("a refused run left a branch folder: %v", err)
			}
		}
		return err
	}
	if err := run(func(o *PluginBranchOptions) { o.Ref = "main" }); err == nil || !strings.Contains(err.Error(), "never main") {
		t.Fatalf("main as the plugin branch: %v", err)
	}
	if err := run(func(o *PluginBranchOptions) { o.Ref = "a..b" }); err == nil {
		t.Fatal("a ref with two dots was accepted")
	}
	if err := run(func(o *PluginBranchOptions) { o.Repository = "https://github.com/Orthic-Labs/legion" }); err == nil || !strings.Contains(err.Error(), "owner/name") {
		t.Fatalf("a repository that is not owner/name: %v", err)
	}
	if err := run(func(o *PluginBranchOptions) { o.Tree = repo }); err == nil || !strings.Contains(err.Error(), "not an assembled release tree") {
		t.Fatalf("a folder that is not a release tree: %v", err)
	}
	program := filepath.Join(tree, "plugin", "core", "hooks", "helper")
	if err := os.WriteFile(program, []byte("MZ\x90\x00 a program"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := run(func(o *PluginBranchOptions) {}); err == nil || !strings.Contains(err.Error(), "compiled program") {
		t.Fatalf("a compiled program in the plugin: %v", err)
	}
	for _, magic := range []string{"\xca\xfe\xba\xbf", "\xbf\xba\xfe\xca", "\x00asm", "\x7fELF", "\xcf\xfa\xed\xfe"} {
		if err := os.WriteFile(program, []byte(magic+" a program"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := run(func(o *PluginBranchOptions) {}); err == nil || !strings.Contains(err.Error(), "compiled program") {
			t.Fatalf("a compiled program that begins %q: %v", magic, err)
		}
	}
	if err := os.Remove(program); err != nil {
		t.Fatal(err)
	}
	hooks := filepath.Join(tree, "plugin", "hooks", "claude-hooks.json")
	if err := os.WriteFile(hooks, []byte(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"cmd","args":["/d","/c","${CLAUDE_PLUGIN_ROOT}\\core\\hooks\\legion-hook.cmd","claude","session_start"]}]}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(func(o *PluginBranchOptions) {}); err == nil || !strings.Contains(err.Error(), "assembled for Windows") {
		t.Fatalf("a Windows tree: %v", err)
	}
}
