package hooks

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// squeezeRows is n distinct lines (no two adjacent lines match once digits are
// normalised, and none reads as noise, a pass or a failure signal).
func squeezeRows(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "row %c%c%c\n", 'a'+rune(i/676%26), 'a'+rune(i/26%26), 'a'+rune(i%26))
	}
	return b.String()
}

func squeezeEnv(root, command, output string) Envelope {
	return Envelope{ProjectRoot: root, Tool: &Tool{Kind: "shell", Command: &command, Output: &output}}
}

func writeSqueezeConfig(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".legion"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".legion", "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Outside Git there is no repository to keep the log in: it goes under the
// user's own Legion folder, the long output is still shortened, and a normal
// folder is not an error.
func TestSqueezeOutsideGitShortensAndKeepsTheLogInTheUsersFolder(t *testing.T) {
	home, folder := t.TempDir(), t.TempDir()
	output := strings.Repeat("normal line\n", 2000)
	got, err := liveSqueezePostCfg(context.Background(), nil, squeezeEnv(folder, "printf lines", output), LoadHookConfig(home, folder), home)
	if err != nil {
		t.Fatalf("a non-git folder is not an error: %v", err)
	}
	text, ok := got.ReplaceOutput.(string)
	if !ok || len(text) >= len(output) || !strings.Contains(text, "output squeezed") {
		t.Fatalf("output was not shortened: %#v", got.ReplaceOutput)
	}
	logs, err := os.ReadDir(filepath.Join(home, ".legion", "logs"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("the log belongs under the user's Legion folder: %v %v", logs, err)
	}
	full, err := os.ReadFile(filepath.Join(home, ".legion", "logs", logs[0].Name()))
	if err != nil || string(full) != output {
		t.Fatalf("the full output must be kept: %v", err)
	}
	if !strings.Contains(text, filepath.ToSlash(filepath.Join(home, ".legion", "logs"))) {
		// EvalSymlinks may rewrite the temp root; the log name is what matters.
		if !strings.Contains(text, logs[0].Name()) {
			t.Fatalf("the note must point at the kept log: %q", text)
		}
	}
	if _, err := os.Stat(filepath.Join(folder, ".legion")); !os.IsNotExist(err) {
		t.Fatalf("no .legion folder may be created in a non-git folder: %v", err)
	}
}

// No project at all (the host's directory was unusable): user defaults still
// load and the output is still shortened.
func TestSqueezeWithNoProjectUsesTheUsersDefaults(t *testing.T) {
	home := t.TempDir()
	writeSqueezeConfig(t, home, `{"squeeze":{"head":2,"tail":3}}`)
	cfg := LoadHookConfig(home, "")
	if settings, ok := liveSqueezeSettings(cfg); !ok || settings.head != 2 || settings.tail != 3 {
		t.Fatalf("user defaults must load without a repository: %+v %v", settings, ok)
	}
	got, err := liveSqueezePostCfg(context.Background(), nil, squeezeEnv("", "printf rows", squeezeRows(2000)), cfg, home)
	if err != nil || got.ReplaceOutput == nil {
		t.Fatalf("result=%#v err=%v", got, err)
	}
	text := got.ReplaceOutput.(string)
	if !strings.Contains(text, "row aab") || strings.Contains(text, "row aac") {
		t.Fatalf("the user's head=2 must be honoured: %q", text)
	}
}

func TestSqueezeDisabledLeavesTheOutputUntouched(t *testing.T) {
	output := squeezeRows(2000)
	home, folder, repo := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Run("user layer, outside git", func(t *testing.T) {
		writeSqueezeConfig(t, home, `{"squeeze":{"enabled":false}}`)
		got, err := liveSqueezePostCfg(context.Background(), nil, squeezeEnv(folder, "printf rows", output), LoadHookConfig(home, folder), home)
		if err != nil || got.ReplaceOutput != nil {
			t.Fatalf("disabled must not replace: %#v %v", got, err)
		}
		if _, err := os.Stat(filepath.Join(home, ".legion", "logs")); !os.IsNotExist(err) {
			t.Fatalf("disabled must not write a log: %v", err)
		}
	})
	t.Run("repository layer", func(t *testing.T) {
		cleanHome := t.TempDir()
		writeSqueezeConfig(t, repo, `{"squeeze":{"enabled":false}}`)
		got, err := liveSqueezePostCfg(context.Background(), nil, squeezeEnv(repo, "printf rows", output), LoadHookConfig(cleanHome, repo), cleanHome)
		if err != nil || got.ReplaceOutput != nil {
			t.Fatalf("a repository's disabled must not replace: %#v %v", got, err)
		}
		if _, err := os.Stat(filepath.Join(repo, ".legion", "logs")); !os.IsNotExist(err) {
			t.Fatalf("disabled must not write a log: %v", err)
		}
	})
	t.Run("repository turns it back on over a disabled user default", func(t *testing.T) {
		userHome, project := t.TempDir(), t.TempDir()
		writeSqueezeConfig(t, userHome, `{"squeeze":{"enabled":false}}`)
		writeSqueezeConfig(t, project, `{"squeeze":{"enabled":true}}`)
		got, err := liveSqueezePostCfg(context.Background(), nil, squeezeEnv(project, "printf rows", output), LoadHookConfig(userHome, project), userHome)
		if err != nil || got.ReplaceOutput == nil {
			t.Fatalf("the repository layer wins over the user layer: %#v %v", got, err)
		}
	})
}

// The limits come from the merged settings: the user layer sets them, and the
// repository layer overrides what it names.
func TestSqueezeHonoursConfiguredLimitsFromUserAndRepository(t *testing.T) {
	home, project := t.TempDir(), t.TempDir() // project is not a git repository
	writeSqueezeConfig(t, home, `{"squeeze":{"max_chars":3000,"head":3,"tail":4}}`)
	output := squeezeRows(2000)

	cfg := LoadHookConfig(home, project)
	if s, ok := liveSqueezeSettings(cfg); !ok || s.max != 3000 || s.head != 3 || s.tail != 4 {
		t.Fatalf("user layer: %+v", s)
	}
	got, err := liveSqueezePostCfg(context.Background(), nil, squeezeEnv(project, "printf rows", output), cfg, home)
	if err != nil || got.ReplaceOutput == nil {
		t.Fatalf("result=%#v err=%v", got, err)
	}
	text := got.ReplaceOutput.(string)
	for _, want := range []string{"row aaa", "row aab", "row aac", "[1993 lines omitted]", "row cyu", "row cyv", "row cyw", "row cyx"} {
		if !strings.Contains(text, want) {
			t.Fatalf("head=3 tail=4 want %q in %q", want, text)
		}
	}
	if strings.Contains(text, "row aad") || strings.Contains(text, "row cyt") {
		t.Fatalf("lines outside head=3 and tail=4 must be omitted: %q", text)
	}

	writeSqueezeConfig(t, project, `{"squeeze":{"head":5}}`)
	cfg = LoadHookConfig(home, project)
	if s, _ := liveSqueezeSettings(cfg); s.head != 5 || s.max != 3000 || s.tail != 4 {
		t.Fatalf("repository layer overrides head only: %+v", s)
	}
	got, err = liveSqueezePostCfg(context.Background(), nil, squeezeEnv(project, "printf rows", output), cfg, home)
	if err != nil {
		t.Fatal(err)
	}
	text = got.ReplaceOutput.(string)
	if !strings.Contains(text, "row aae") || strings.Contains(text, "row aaf") || !strings.Contains(text, "[1991 lines omitted]") {
		t.Fatalf("head=5 from the repository layer: %q", text)
	}
}

func TestSqueezeBelowTheConfiguredLimitIsLeftAlone(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	writeSqueezeConfig(t, home, `{"squeeze":{"max_chars":100000}}`)
	got, err := liveSqueezePostCfg(context.Background(), nil, squeezeEnv(project, "printf rows", squeezeRows(2000)), LoadHookConfig(home, project), home)
	if err != nil || got.ReplaceOutput != nil {
		t.Fatalf("a raised limit must keep this output whole: %#v %v", got, err)
	}
}

func TestSqueezeHonoursConfiguredExemptions(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	output := squeezeRows(2000)
	run := func(cfgJSON, command string) HookResult {
		t.Helper()
		dir := t.TempDir()
		writeSqueezeConfig(t, dir, cfgJSON)
		got, err := liveSqueezePostCfg(context.Background(), nil, squeezeEnv(project, command, output), LoadHookConfig(dir, project), home)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := run(`{"squeeze":{"exempt":["^printf"]}}`, "printf rows"); got.ReplaceOutput != nil {
		t.Fatal("a configured exemption must leave the output alone")
	}
	if got := run(`{"squeeze":{"exempt":["^printf"]}}`, "cat file"); got.ReplaceOutput == nil {
		t.Fatal("replacing the exemption list drops the built-in cat exemption")
	}
	if got := run(`{"squeeze":{"exempt":[]}}`, "cat file"); got.ReplaceOutput == nil {
		t.Fatal("an empty exemption list exempts no command by name")
	}
	if got := run(`{"squeeze":{"exempt":[]}}`, "printf rows # no-squeeze"); got.ReplaceOutput != nil {
		t.Fatal("the opt-out marker is honoured whatever the list holds")
	}
	if got := run(`{"squeeze":{"exempt":[]}}`, "legion ctx"); got.ReplaceOutput != nil {
		t.Fatal("legion's own digests are never squeezed")
	}
	if got := run(`{}`, "cat file"); got.ReplaceOutput != nil {
		t.Fatal("the default exemptions apply when nothing overrides them")
	}
}
