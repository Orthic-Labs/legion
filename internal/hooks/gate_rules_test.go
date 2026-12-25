package hooks

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/testkit"
)

func hgGateRun(t *testing.T, proj, command string, cfg map[string]any) HookResult {
	t.Helper()
	if cfg == nil {
		cfg = DefaultHookConfig()
	}
	got, err := liveShellGateCfg(context.Background(), nil, Envelope{ProjectRoot: proj, Tool: &Tool{Kind: "shell", Command: &command}}, cfg)
	if err != nil {
		t.Fatalf("%q: %v", command, err)
	}
	return got
}

func hgExpectGate(t *testing.T, proj, command, decision, code string) HookResult {
	t.Helper()
	got := hgGateRun(t, proj, command, nil)
	if got.Decision != decision || (code != "" && got.Code != code) {
		t.Fatalf("%q: got decision=%q code=%v reason=%q, want %q %q", command, got.Decision, got.Code, got.Reason, decision, code)
	}
	return got
}

func TestGateDeniesHookBypass(t *testing.T) {
	proj := t.TempDir()
	for _, command := range []string{
		"git commit --no-verify -m x",
		"git commit -n -m x",
		"git push --no-verify",
		"HUSKY=0 git push origin feature",
		"git -c core.hooksPath=/dev/null commit -m x",
		"git config core.hooksPath /tmp/hooks",
		"git config --unset core.hooksPath",
		"git config --add core.hooksPath /tmp/hooks",
		"git config --get core.hooksPath --unset core.hooksPath",
		"git -c core.hooksPath=/dev/null config --get core.hooksPath",
		`sh -c 'git config core.hooksPath /tmp/hooks'`,
		"sh -u <<'SHEOF'\ngit -C \"$REPO\" config core.hooksPath /tmp/hooks\nSHEOF",
		`git config --get core.hooksPath && git config core.hooksPath /tmp/hooks`,
	} {
		hgExpectGate(t, proj, command, "deny", "hook_bypass")
	}
	// Read-only lookups of core.hooksPath do not change hook configuration.
	for _, command := range []string{
		"git config --get core.hooksPath",
		`git -C "$REPO" config --get core.hooksPath`,
		"git config --path --get core.hooksPath",
		"git config --local --get core.hooksPath",
		`HOOKS_PATH="$(git -C "$REPO" config --get core.hooksPath)"`,
		`sh -c 'git config --get core.hooksPath'`,
		"sh -u <<'SHEOF'\ngit -C \"$REPO\" config --get core.hooksPath\nSHEOF",
	} {
		if got := hgGateRun(t, proj, command, nil); got.Decision == "deny" {
			t.Fatalf("read-only lookup %q must not be denied: %+v", command, got)
		}
	}
	// The -m message is data, so a word "n" inside it is not a bypass.
	got := hgGateRun(t, proj, `git commit -m "fix: n is fine"`, nil)
	if got.Decision == "deny" {
		t.Fatalf("message text must not look like -n: %+v", got)
	}
}

// Git reads a unique prefix of --no-verify as the option itself, each subcommand
// by its own table. A message, a path or another option's value is data.
func TestGateReadsNoVerifyAsGitDoes(t *testing.T) {
	proj := t.TempDir()
	for _, command := range []string{
		`git commit --no-verif -m "fix"`,
		"git commit --no-veri -m x",
		"git push --no-verif",
		"git push origin main --no-verif",
		"git rebase --no-verif main",
		"git am -n fix.patch",
		"git am --no-v fix.patch",
		"git merge --no-verify topic",
		"git commit -nm x",
		"git commit -anm x",
		// -u and -S take a value only when it is attached, so the next word counts.
		"git commit -u --no-verify -m x",
		"git commit -S -n -m x",
	} {
		hgExpectGate(t, proj, command, "deny", "hook_bypass")
	}
	for _, command := range []string{
		`git commit -m "--no-verify removed"`,
		`git commit -m "--no-verify note"`,
		"git commit -m --no-verify",
		"git commit -am --no-verify",
		"git commit -man",
		"git commit --message=--no-verify",
		"git commit --trailer --no-verify -m x",
		`git commit -m "x" -- --no-verif.txt`,
		"git commit -m x -- --no-verify",
		"git push -n",
		"git push -o --no-verify",
		"git merge -n topic",
		"git merge --no-verify-signatures topic",
		"git rebase -n main",
		"git cherry-pick -n abc123",
	} {
		if got := hgGateRun(t, proj, command, nil); got.Decision == "deny" {
			t.Errorf("%q skips no hook and must not be denied: %+v", command, got)
		}
	}
}

func TestGateDeniesLoosening(t *testing.T) {
	proj := t.TempDir()
	for _, command := range []string{
		"lg-guard unfreeze",
		"lg-guard careful off",
		"lg-guard approve abc12345",
		"lg-task close --force",
		"lg-task new --replace",
		"lg-install rollback",
		"python tools/lg-task.py new --replace",
	} {
		hgExpectGate(t, proj, command, "deny", "loosen")
	}
	hgExpectGate(t, proj, "lg-guard config show", "", "")
	hgExpectGate(t, proj, "lg-task show", "", "")
}

func TestGateProtectsLegionStateFromWrites(t *testing.T) {
	proj := t.TempDir()
	hgExpectGate(t, proj, "echo x > .legion/state/a.json", "deny", "protected")
	hgExpectGate(t, proj, "cp x .legion/config.json", "deny", "protected")
	hgExpectGate(t, proj, "sed -i s/a/b/ .env", "", "")
	hgExpectGate(t, proj, "cat .legion/state/a.json", "", "")
	hgExpectGate(t, proj, "git status", "", "")
}

// The recorded denial: a redirect to /dev/null made every argument of a read
// look like a write destination, and the bare .legion argument hit the policy.
func TestGateAllowsReadsOfLegionThatCarryARedirect(t *testing.T) {
	proj := t.TempDir()
	for _, command := range []string{
		`grep -rln '"tool_calls"' .legion tests/core/fixtures contracts/fixtures 2>/dev/null | head -5; grep -rn "PostToolBatch\|post_tool_batch" contracts/C04-hook-protocol.md | head -8`,
		"grep -rn pattern .legion 2>/dev/null",
		"ls -la .legion/ 2>/dev/null",
		"ls .legion 2>&1",
		"cat .legion/state/a.json 2>/dev/null",
		"find .legion -name '*.log' 2>/dev/null",
		"head -5 .legion/logs/a.log 2>/dev/null | sort",
	} {
		hgExpectGate(t, proj, command, "", "")
	}
}

func TestGateStillProtectsLegionWhenARedirectOrCompoundIsPresent(t *testing.T) {
	proj := t.TempDir()
	for _, command := range []string{
		"cp x .legion/config.json 2>/dev/null",
		"echo x > .legion/state/a.json 2>/dev/null",
		"grep x .legion/state/a 2>/dev/null > .legion/state/b",
		"grep x .legion; rm .legion/state/a.json",
		"sed -i s/a/b/ .legion/config.json",
		"rsync -a /tmp/x/ .legion/state/",
		"cp --target-directory=.legion/state a.json",
		"ln -s .legion/state/a /tmp/l",
		"cp -l .legion/state/a /tmp/l",
		"rsync --remove-source-files .legion/state/ /tmp/o/",
		"install src .legion/state/x -m 644",
		"cp -vt .legion/state a",
		"install -d .legion/state/n /tmp/x",
		"cp .legion/state/a.json /tmp/a.json 2>/dev/null",
		"python3 .legion/tasks/x.py 2>/dev/null",
		"find .legion -name x -delete 2>/dev/null",
	} {
		hgExpectGate(t, proj, command, "deny", "")
	}
}

func TestAFrozenPathIsProtectedOnEditsNotInTheShell(t *testing.T) {
	proj := t.TempDir()
	if err := os.WriteFile(filepath.Join(proj, "frozen-paths.json"), []byte(`{"frozen":[{"path":"gen/*","why":"it is generated"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	hgExpectGate(t, proj, "echo x > gen/a.go", "", "")
	got := hgGuardRun(t, nil, hgEditEnv(proj, "write", "Write", map[string]any{"file_path": filepath.Join(proj, "gen", "a.go"), "content": "x"}))
	if got.Decision != "deny" || got.Code != "frozen_path" || !strings.Contains(got.Reason, "frozen-authorisations.json") {
		t.Fatalf("reason must name the authorisation record: %q", got.Reason)
	}
}

func TestGateDisabledByOwnerConfigIsSilent(t *testing.T) {
	cfg := DefaultHookConfig()
	hgSetPath(cfg, "gate.enabled", false)
	if got := hgGateRun(t, t.TempDir(), "git commit --no-verify -m x", cfg); got.Decision != "" {
		t.Fatalf("a disabled gate decides nothing: %+v", got)
	}
}

func TestGateNotesRiskWithoutDeciding(t *testing.T) {
	got := hgExpectGate(t, t.TempDir(), "npm publish", "", "")
	if !strings.Contains(got.Context, "publishes a release or package") {
		t.Fatalf("context: %q", got.Context)
	}
	got = hgGateRun(t, t.TempDir(), "sudo ls && kubectl delete pod x", nil)
	if strings.Count(got.Context, " and ") != 1 {
		t.Fatalf("at most two notes are joined: %q", got.Context)
	}
}

// ---- tests that need git ----------------------------------------------------

func hgGitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v\n%s%s", args, err, out, stderr.String())
	}
	return string(out)
}

// hgTestRepo makes a repository with one committed file. The test is skipped
// when git is not available.
func hgTestRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not installed: %v", err)
	}
	return testkit.Repo(t, "one-file", func(dir string) {
		hgGitIn(t, dir, "init", "-q")
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		hgGitIn(t, dir, "add", "a.txt")
		hgGitIn(t, dir, "commit", "-q", "-m", "init")
	})
}

func TestGitParts(t *testing.T) {
	e := ParseShellEntries("git -C repo -c core.pager=cat push --force origin +HEAD:main")[0]
	g := hgGitPartsOf(e)
	if !g.ok || g.sub != "push" || !hgSameStrings(g.configs, []string{"core.pager=cat"}) {
		t.Fatalf("git parts: %+v", g)
	}
	if hgGitPartsOf(ParseShellEntries("ls")[0]).ok {
		t.Fatal("only git entries have git parts")
	}
}

// Legion ships as one executable: every lg-<tool> is now `legion <tool>`. The
// owner-only commands must stay owner-only whichever way the call is spelled,
// so the new forms are held to the rules of the old.
func TestGateDeniesLooseningThroughTheOneExecutable(t *testing.T) {
	proj := t.TempDir()
	for _, command := range []string{
		"legion guard unfreeze",
		"legion guard careful off",
		"legion guard plan off",
		"legion guard approve abc12345",
		"legion guard config set --user gate.rules '[]'",
		"legion guard signer enroll",
		"legion guard reset-failures all",
		"legion task close --force",
		"legion task new --replace",
		"legion task confirm",
		"legion task amend",
		"legion task off",
		"legion install rollback",
		"legion install uninstall path",
		"legion install git --rollback",
		`"/Users/me/Library/Application Support/Orthic Labs/Legion/current/bin/legion" guard approve abc12345`,
		"./bin/legion task close --force",
		"~/.local/bin/legion.exe guard unfreeze",
		`"C:\Legion\current\bin\legion.exe" guard approve abc12345`,
		`"/opt/Orthic Labs/Legion/current/bin/legion" guard approve abc12345`,
		"cd repo && legion guard unfreeze",
		"true; legion task off",
		"FOO=1 legion guard approve abc12345",
		"env FOO=1 legion guard approve abc12345",
		"nohup legion guard approve abc12345",
		`sh -c "legion guard approve abc12345"`,
		`bash -c 'cd x && legion task new --replace'`,
		"echo $(legion guard approve abc12345)",
		"legion --json guard approve abc12345",
		"legion GUARD approve abc12345",
		`legion "guard" approve abc12345`,
	} {
		hgExpectGate(t, proj, command, "deny", "loosen")
	}
	for _, command := range []string{
		"legion guard config show",
		"legion guard status",
		"legion guard pending",
		"legion task show",
		"legion task list",
		"legion task new fix --accept 'c :: true'",
		"legion verify --status",
		"legion install doctor",
		"legion hook identity",
		"legion update --check",
		"legion audit verify .audit/run",
	} {
		hgExpectGate(t, proj, command, "", "")
	}
}

// The reason names the command the way it was typed, so the owner sees the
// command to run in their own terminal.
func TestGateLooseningReasonNamesTheCommandAsSpelled(t *testing.T) {
	proj := t.TempDir()
	for command, want := range map[string]string{
		"legion guard approve abc12345":       "legion guard approve",
		"/x/bin/legion task close --force":    "legion task close --force",
		"legion install uninstall path":       "legion install uninstall",
		"legion guard plan off":               "legion guard plan off",
		"lg-guard approve abc12345":           "lg-guard approve",
		"/x/bin/lg-task new --replace":        "lg-task new --replace",
		"python tools/lg-task.py off":         "lg-task off",
		"legion --json task new --replace -x": "legion task new --replace",
	} {
		got := hgGateRun(t, proj, command, nil)
		if got.Decision != "deny" || got.Code != "loosen" || !strings.Contains(got.Reason, want) {
			t.Errorf("%q: decision=%q code=%v reason=%q, want a denial naming %q", command, got.Decision, got.Code, got.Reason, want)
		}
	}
}

func TestLegionToolRecognitionCoversEveryTool(t *testing.T) {
	for _, tool := range []string{"hook", "guard", "task", "verify", "ctx", "decide", "doctor", "files", "hunks", "risk", "ci", "squeeze", "stats", "orders", "handoff",
		"council", "route", "seo", "research", "apple", "install", "host", "foundation", "conflicts", "hotspots", "mobile-build", "brand-identity", "skill-evidence", "verify-skills", "telemetry"} {
		entries := ParseShellEntries("legion " + tool + " --help")
		if len(entries) != 1 {
			t.Fatalf("%s: entries = %+v", tool, entries)
		}
		if got, args := hgLegionTool(entries[0]); got != "lg-"+tool || len(args) != 1 || args[0] != "--help" {
			t.Errorf("%s: tool=%q args=%v", tool, got, args)
		}
		if hgArgsWrite(entries[0]) {
			t.Errorf("%s: a legion tool does not write through its arguments, as lg-%s did not", tool, tool)
		}
		if got, _ := hgLgTool(ParseShellEntries("lg-" + tool + " --help")[0]); got != "lg-"+tool {
			t.Errorf("%s: the old form is no longer recognised: %q", tool, got)
		}
	}
	for _, command := range []string{"legion update --check", "legion setup refresh", "legion audit .", "legion", "legion --version", "legion keys", "legionella guard approve"} {
		entries := ParseShellEntries(command)
		if len(entries) != 1 {
			t.Fatalf("%q: entries = %+v", command, entries)
		}
		if got, _ := hgLegionTool(entries[0]); got != "" {
			t.Errorf("%q is no tool but was read as %q", command, got)
		}
	}
	if !hgArgsWrite(ParseShellEntries("legion update --root x")[0]) {
		t.Error("a legion command that is no tool keeps the default: it may write through its arguments")
	}
}

// The frozen-path records at the repository root are Legion's policy in every
// form a shell command takes, whether or not the list names them.
func TestGateProtectsTheFrozenPathRecordsInEveryForm(t *testing.T) {
	proj := t.TempDir()
	if err := os.WriteFile(filepath.Join(proj, "frozen-paths.json"), []byte(`{"frozen":[{"path":"gen/*","why":"it is generated"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"docs", ".git/legion/hooks"} {
		if err := os.MkdirAll(filepath.Join(proj, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, record := range []string{"frozen-paths.json", "frozen-authorisations.json", "frozen-paths.lock"} {
		for _, form := range []string{
			"echo '{}' > §", "echo '{}' >§", "echo x >> ./§", "echo x | tee §", "cat > § <<'EOF'\n{}\nEOF",
			"rm §", "rm -f a.txt §", "mv § old.json", "mv new.json §", "mv /tmp/§ .", "cp new.json §", "cp /tmp/§ .", "cp -t . /tmp/§", "cp -vt . /tmp/§",
			"cp --target-directory=. /tmp/§", "install new.json § -m 644", "rsync -t new.json §", "sed -i s/a/b/ §", "perl -pi -e s/a/b/ §", "dd if=a of=§", "truncate -s 0 §",
			"curl -o § https://example.com/x", "sort -o § a.txt", "find . -name § -delete", "find . -name § -exec rm {} +",
			"git checkout HEAD~1 -- §", "git restore §", "git rm §", "git mv § x", "git -C docs rm ../§",
			"Set-Content -Path § -Value x", "Copy-Item new.json -Destination §", "Remove-Item §",
			`bash -c "echo x > §"`, "sh <<'EOF'\nrm §\nEOF", "bash <<< 'rm §'", "echo 'rm §' | sh", `eval "rm §"`, "sudo rm §", "env A=1 rm §", "timeout 5 rm §",
			"echo $(rm §)", "echo `rm §`", "find . -exec rm § ';'", "true && rm §", "(rm §)", "cd docs && rm ../§", "bash -c 'cd docs'; rm §",
			"cat new.json>§", "echo x>§", "cat new.json>>§", "make 2>§", "make&>§", "cat >§<<EOF\n{}\nEOF", "tee §<new.json", "cat <<<'{}'>§", "echo x >| §", "echo x >|§", "echo x >&§", "echo x >& §", "cmd /c del §", "pwsh -Command Remove-Item §", `echo "x">§`, "sed -Ei s/a/b/ §", "sed --in-place=.bak s/a/b/ §", "sed -i.bak s/a/b/ §",
			"if true; then rm §; fi", "if rm §; then echo x; fi", "for f in a b; do rm §; done", "while true; do echo x > §; done", "! rm §", "case x in x) rm § ;; esac",
		} {
			hgExpectGate(t, proj, strings.ReplaceAll(form, "§", record), "deny", "protected")
		}
		hgExpectGate(t, proj, "rm "+filepath.ToSlash(filepath.Join(proj, record)), "deny", "protected")
	}
	// The same forms reach Legion's other policy and state.
	for _, form := range []string{"cp -t .legion /tmp/config.json", "curl -o .legion/config.json https://example.com/x", "sort -o .legion/config.json a", "find .legion -name x -exec rm {} +", `bash -c "echo x > .legion/state/a"`, "cd docs && rm ../.legion/config.json",
		"echo x>.legion/config.json", "cd .git && rm -rf legion", "cd .git/legion && rm -rf hooks", "if true; then rm -rf .legion; fi"} {
		hgExpectGate(t, proj, form, "deny", "protected")
	}
}

// A name in data decides nothing, a read is a read, and a file of the same name
// elsewhere is not the record.
func TestGateAllowsLiteralMentionsOfLegionsPolicy(t *testing.T) {
	proj := t.TempDir()
	for _, name := range []string{"frozen-paths.json", "frozen-authorisations.json", ".legion/config.json", ".legion/state/a.json"} {
		for _, form := range []string{
			"cat §", "jq . §", "grep -n path § 2>/dev/null", "git diff -- §", "git add §", "git log -- §", "git show HEAD:§", "echo §", "echo 'rm §'",
			`git commit -m "change §"`, `git commit -m §`, "git commit -F - <<'EOF'\nrm §\nEOF", "cat > notes.md <<'EOF'\necho x > §\nEOF", "echo 'see §' > notes.md",
			`gh pr create --title § --body "§ is policy; do not rm §"`, "gh pr comment 1 -b §", `curl -d '{"path":"§"}' https://example.com`, "curl https://example.com/blob/main/§",
			`printf '%s\n' "echo > §"`, `bash -c "cat §"`, `ssh mac "cat §"`, "find . -name § -exec cat {} +", "sed -i 's/x/see §/' notes.md",
			`python3 -c "print('§')"`, "python3 - <<'EOF'\nprint('§')\nEOF", "rg § docs", "ls # rm §",
			"if [ -f § ]; then echo yes; fi", "[[ -f § ]] && echo yes", "if [[ -f § ]]; then cat §; fi", `for f in § docs/*; do cat "$f"; done`, "while read -r l; do echo $l; done < §",
			"if (Test-Path §) { Get-Content § }", "foreach ($f in §) { Get-Content $f }", "python3 -m json.tool < §", "node show.js <§", "tee copy.json < §", "tee copy.json <§", "cmd /c type §", "make 2>&1 <§", "make >&2", "if grep -q x §; then echo a>b.txt; fi",
		} {
			hgExpectGate(t, proj, strings.ReplaceAll(form, "§", name), "", "")
		}
	}
	hgExpectAll(t, proj, "", "", "rm docs/frozen-paths.json", "echo x > docs/frozen-paths.json", "cp frozen-paths.json /tmp/copy.json", "python3 -m json.tool frozen-paths.json", "rm frozen-paths.json.bak", "echo x > my-frozen-paths.json", "legion-dev frozen-paths check")
}

// Reading the hooks path, and an n that belongs to a value, skip no hook; the
// words of the shell's own syntax hide no command that does.
func TestGateTellsReadingTheHooksPathFromChangingIt(t *testing.T) {
	proj := t.TempDir()
	hgExpectAll(t, proj, "", "", "git config core.hooksPath", "git config --global core.hooksPath", "git config get core.hooksPath", "git config --get-all core.hooksPath",
		"git config --list | grep -i core.hooksPath", "git config -l --show-origin | grep hooksPath", "git config --get-regexp 'core.*'", `echo "$(git config --list | grep core.hooksPath)"`,
		"git config user.name x", "git commit -uno -m x", "git commit -unormal -m x", "git commit -mnote", "if git commit -m x; then echo done; fi",
		`"$CLI" commit -n 5`, "$(which mytool) push --no-verify", "$TOOL merge --no-verify", "`command -v hg` commit -n", "${DIGIT} commit -n",
		`cmd /c git commit -m "docs: never use --no-verify"`, `pwsh -Command git commit -m "never --no-verify"`, `git submodule foreach git commit -m "never --no-verify"`)
	hgExpectAll(t, proj, "deny", "hook_bypass", "git config core.hooksPath /tmp/none", "git config set core.hooksPath /tmp/none", "git config --unset core.hooksPath", "git config --file .git/config core.hooksPath x",
		"git config --add core.hooksPath x", "git -c core.hooksPath=/dev/null commit -m x", "$(command -v git) config core.hooksPath x", "git commit -n -m x",
		"$(which git) push --no-verify", "`command -v git` commit -n -m x", `"$GIT" commit --no-verify -m x`, "${GIT_BIN} push --no-verify", "${GIT:-git} push --no-verify", "$(command -v /usr/bin/git) commit -n -m x", "git commit -an -m x",
		"if true; then git commit --no-verify -m x; fi", "for i in 1 2; do git push --no-verify; done", "git push --no-verify>log.txt",
		"cmd /c git config core.hooksPath x", "pwsh -Command git config core.hooksPath x", `powershell -Command "git commit --no-verify"`, "git --config-env=core.hooksPath=V commit -m x", "git --config-env core.hooksPath=V commit -m x",
		"xcrun git config core.hooksPath x", "xcrun --sdk macosx git commit --no-verify", "stdbuf -o L git push --no-verify", "git submodule foreach 'git config core.hooksPath x'", "git submodule foreach --recursive git commit --no-verify",
		"if true; then HUSKY=0 git commit -m x; fi")
}

// A drive-qualified cd is a Windows path on every system; elsewhere a backslash
// stays the shell's escape.
func TestDriveCDKeepsWindowsSeparators(t *testing.T) {
	for command, want := range map[string]string{
		`cd D:\scratch\linked && ls`:       `D:\scratch\linked`,
		`cd d:\ && ls`:                     `d:\`,
		`cd "D:\my checkout\linked" && ls`: `D:\my checkout\linked`,
		`cd my\ checkout && ls`:            `my checkout`,
		`cd /tmp/a\ b && ls`:               `/tmp/a b`,
	} {
		got := ParseShellEntries(command)
		if len(got) != 2 || got[0].Exe != "cd" || len(got[0].Argv) != 1 || got[0].Argv[0] != want || got[1].Exe != "ls" {
			t.Errorf("%q: %+v", command, got)
		}
	}
}

func TestTheOwnersAuthorisationOpensTheListAndNeverItself(t *testing.T) {
	proj := t.TempDir()
	auth := `{"authorisations":[{"paths":["frozen-paths.json","frozen-authorisations.json"],"by":"owner","words":"change it","where":"here","until":"2999-01-01"}]}`
	if err := os.WriteFile(filepath.Join(proj, "frozen-authorisations.json"), []byte(auth), 0o644); err != nil {
		t.Fatal(err)
	}
	hgExpectGate(t, proj, "echo x > frozen-paths.json", "", "")
	hgExpectGate(t, proj, "echo x > frozen-authorisations.json", "deny", "protected")
	for path, want := range map[string]string{"frozen-paths.json": "", "frozen-authorisations.json": "policy", "frozen-paths.lock": "policy", "docs/frozen-paths.json": ""} {
		if got, _ := hgPathState(path, proj, DefaultHookConfig()); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
}

// A path under the home folder is judged where it is, not by its spelling.
func TestGateReadsAPathUnderTheHomeFolder(t *testing.T) {
	home := hgRealpath(t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	proj := filepath.Join(home, "proj")
	if err := os.MkdirAll(filepath.Join(proj, ".git", "legion"), 0o755); err != nil {
		t.Fatal(err)
	}
	hgExpectAll(t, proj, "", "", "echo A=1 > ~/proj/.env", "rm ~/proj/.git/index.lock", "rm ~/other/a.txt")
	hgExpectAll(t, proj, "deny", "protected", "rm -rf ~/proj/.git/legion", "rm ~/proj/frozen-paths.json", "rm ~/.legion/state/a", "echo x > ~/proj/.legion/config.json")
}
