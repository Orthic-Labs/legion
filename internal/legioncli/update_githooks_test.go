package legioncli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// updateRefreshTree is a release tree whose legion stands in for the real one:
// `hook identity` matches, `install path` writes a launcher, `install refresh-git
// --json` prints refresh and exits refreshExit, and any other call is a harness
// registration that prints hosts and exits hostsExit. refresh-git without --json
// fails, so a test that passes proves the updater asked for the JSON.
func updateRefreshTree(t *testing.T, tree, version, refresh string, refreshExit int, hosts string, hostsExit int) string {
	t.Helper()
	write := func(name, body string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(tree, "bin", name), []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("legion.refresh", refresh, 0o644)
	write("legion.json", hosts, 0o644)
	write("legion", fmt.Sprintf(`#!/bin/sh
case "$1" in
hook) echo '{"match":"match"}'; exit 0;;
install)
  if [ "$2" = refresh-git ]; then
    [ "$3" = --json ] || { echo 'refresh-git was not asked for json' >&2; exit 9; }
    cat "$0.refresh"; exit %d
  fi
  echo 'wrote 1 launcher'; exit 0;;
esac
echo "%s $*" >> "$LEGION_UPDATE_TEST_LOG"
cat "$0.json"
exit %d
`, refreshExit, version, hostsExit), 0o755)
	return tree
}

func updateGitHooksReport(results ...string) string {
	return `{"kind":"legion-git-hooks-refresh","repos":[` + strings.Join(results, ",") + `]}`
}

func updateGitHookResult(repo, status, detail, repair string) string {
	raw, _ := json.Marshal(map[string]any{"repo": repo, "status": status, "detail": detail, "repair": repair})
	return string(raw)
}

func TestAnUpdateThatCannotRefreshAGitHookIsDegradedAndNamesTheRepairNeverOk(t *testing.T) {
	notOwned := updateGitHookResult("/work/app", "skipped-not-owned", "pre-commit in /work/app/.git/legion/hooks is not a hook Legion wrote", "move that file aside, then run legion install git --repair --repo '/work/app'")
	refreshed := updateGitHookResult("/work/lib", "refreshed", "", "")
	t.Run("a hook that is not Legion's", func(t *testing.T) {
		h := newUpdateHarness(t)
		h.install("1.0.11")
		v2 := updateRefreshTree(t, h.tree("1.0.12"), "1.0.12", updateGitHooksReport(refreshed, notOwned), 1, updateHostsJSON("claude-code", "current", "1.0.12", true), 0)
		code, got, errOut := h.run("--from", v2, "--confirm")
		if code != 0 || got["status"] != "installed-with-unrefreshed-git-hooks" || h.version("current") != "1.0.12" {
			t.Fatalf("the release stands, and the result says its hooks do not: code=%d status=%v current=%q\n%s", code, got["status"], h.version("current"), errOut)
		}
		list, _ := got["gitHooks"].([]any)
		if len(list) != 1 {
			t.Fatalf("one repository is left unrefreshed: %v", got["gitHooks"])
		}
		entry, _ := list[0].(map[string]any)
		if entry["repo"] != "/work/app" || entry["status"] != "skipped-not-owned" || !strings.Contains(fmt.Sprint(entry["repair"]), "legion install git --repair --repo '/work/app'") {
			t.Fatalf("the repository is named with its status and repair: %v", entry)
		}
		for _, want := range []string{"/work/app", "skipped-not-owned", "legion install git --repair --repo '/work/app'", "were not brought to this release"} {
			if !strings.Contains(errOut, want) {
				t.Fatalf("stderr does not say %q:\n%s", want, errOut)
			}
		}
		if strings.Contains(errOut, "/work/lib") {
			t.Fatalf("a repository that was refreshed is listed as a problem:\n%s", errOut)
		}
		steps := updateStepsNamed(got, "git hooks")
		if len(steps) != 1 || !strings.HasPrefix(steps[0], "degraded: ") || !strings.Contains(steps[0], "refreshed in 1 of 2") {
			t.Fatalf("the git hooks step says degraded, not ok: %v", steps)
		}
	})
	t.Run("a refresh that failed outright", func(t *testing.T) {
		h := newUpdateHarness(t)
		h.install("1.0.11")
		v2 := updateRefreshTree(t, h.tree("1.0.12"), "1.0.12", "panic: cannot open the install history\n", 3, updateHostsJSON("claude-code", "current", "1.0.12", true), 0)
		code, got, errOut := h.run("--from", v2, "--confirm")
		if code != 0 || got["status"] != "installed-with-unrefreshed-git-hooks" {
			t.Fatalf("an unreadable result is degraded, never ok: code=%d status=%v\n%s", code, got["status"], errOut)
		}
		list, _ := got["gitHooks"].([]any)
		entry, _ := list[0].(map[string]any)
		if len(list) != 1 || entry["status"] != "failed" || entry["repair"] != "legion install refresh-git" || !strings.Contains(fmt.Sprint(entry["detail"]), "cannot open the install history") {
			t.Fatalf("gitHooks = %v", got["gitHooks"])
		}
		if !strings.Contains(errOut, "legion install refresh-git") {
			t.Fatalf("the repair is not on stderr:\n%s", errOut)
		}
	})
	t.Run("a fresh install with a refresh that failed", func(t *testing.T) {
		h := newUpdateHarness(t)
		v1 := updateRefreshTree(t, h.tree("1.0.11"), "1.0.11", "no\n", 2, updateHostsJSON("claude-code", "current", "1.0.11", true), 0)
		if code, got, _ := h.run("--from", v1, "--confirm"); code != 0 || got["status"] != "installed-with-unrefreshed-git-hooks" {
			t.Fatalf("code=%d status=%v", code, got["status"])
		}
	})
	t.Run("both a harness and a hook are left", func(t *testing.T) {
		h := newUpdateHarness(t)
		h.install("1.0.11")
		v2 := h.tree("1.0.12")
		updateRefreshTree(t, v2, "1.0.12", updateGitHooksReport(notOwned), 1, updatePiBroken("1.0.12"), 1)
		code, got, errOut := h.run("--from", v2, "--confirm")
		if code != 0 || got["status"] != "installed-degraded" {
			t.Fatalf("code=%d status=%v\n%s", code, got["status"], errOut)
		}
		if len(updateUnregisteredOf(got)) != 1 || got["gitHooks"] == nil {
			t.Fatalf("both lists are reported: %v", got)
		}
		if !strings.Contains(errOut, "pi: ") || !strings.Contains(errOut, "/work/app") {
			t.Fatalf("stderr names both:\n%s", errOut)
		}
	})
	t.Run("a repository that is gone or was rolled back is not a degraded update", func(t *testing.T) {
		h := newUpdateHarness(t)
		h.install("1.0.11")
		quiet := updateGitHooksReport(updateGitHookResult("/work/gone", "skipped-missing", "the repository is not at this path any more", ""),
			updateGitHookResult("/work/off", "skipped-not-installed", "Legion's git hooks are not installed here (no chain.json)", ""), refreshed)
		v2 := updateRefreshTree(t, h.tree("1.0.12"), "1.0.12", quiet, 0, updateHostsJSON("claude-code", "current", "1.0.12", true), 0)
		code, got, errOut := h.run("--from", v2, "--confirm")
		if code != 0 || got["status"] != "applied" || got["gitHooks"] != nil {
			t.Fatalf("code=%d status=%v\n%s", code, got["status"], errOut)
		}
	})
}

// updateHooksFixture is a home and a root in which an installed release of the
// earlier layout stands.
func updateHooksFixture(t *testing.T) (root, home, base string, run func(args ...string) (int, map[string]any, string)) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(base, "Orthic Labs", "Legion")
	home = filepath.Join(base, "home")
	t.Setenv("LEGION_UPDATE_TEST_LOG", filepath.Join(base, "calls.log"))
	t.Setenv("LEGION_UPDATE_TEST_TOOLS", filepath.Join(base, "tools.log"))
	t.Setenv("LEGION_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	run = func(args ...string) (int, map[string]any, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := runUpdate(append(args, "--root", root), &out, &errOut)
		var got map[string]any
		_ = json.Unmarshal(out.Bytes(), &got)
		return code, got, errOut.String()
	}
	return root, home, base, run
}

func TestRollingBackToTheEarlierLayoutSaysHowToUpgradeAgain(t *testing.T) {
	for _, discard := range []bool{false, true} {
		t.Run(fmt.Sprintf("discard=%v", discard), func(t *testing.T) {
			root, _, base, run := updateHooksFixture(t)
			old := updateLegacyTreeOf(t, filepath.Join(base, "v1.0.9"), "1.0.9")
			fresh := updateTree(t, filepath.Join(base, "v1.0.10"), "1.0.10", "1.0.10", false)
			if code, got, errOut := run("--from", old, "--confirm"); code != 0 || got["status"] != "applied" {
				t.Fatalf("install of the earlier layout: %d %v %s", code, got, errOut)
			}
			if code, got, errOut := run("--from", fresh, "--confirm"); code != 0 || got["status"] != "applied" {
				t.Fatalf("upgrade: %d %v %s", code, got, errOut)
			}
			args := []string{"--rollback", "--confirm"}
			if discard {
				args = append(args, "--discard")
			}
			code, got, errOut := run(args...)
			if code != 0 || got["status"] != "applied" {
				t.Fatalf("rollback: %d %v %s", code, got, errOut)
			}
			advice, _ := got["reupgrade"].(map[string]any)
			if advice["version"] != "1.0.10" {
				t.Fatalf("the result carries the way forward: %v", got["reupgrade"])
			}
			commands := fmt.Sprint(advice["commands"])
			pinned := "releases/download/v1.0.10/install.sh"
			for _, want := range []string{"cannot install release 1.0.10", "refuses a release of one program", pinned, "releases/download/v1.0.10/install.ps1"} {
				if !strings.Contains(errOut, want) {
					t.Fatalf("the rollback does not say %q:\n%s", want, errOut)
				}
			}
			kept := filepath.Join(root, "previous")
			if discard {
				if strings.Contains(errOut, "update --from") {
					t.Fatalf("the tree was deleted, yet a command names it:\n%s", errOut)
				}
				return
			}
			program := filepath.Join(kept, "bin", "legion")
			if !strings.Contains(errOut, `'`+program+`' update --from '`+kept+`'`) || !strings.Contains(errOut, `--root '`+root+`' --confirm`) || !strings.Contains(commands, program) {
				t.Fatalf("the new release's own program is named with its tree and root:\n%s", errOut)
			}
			// The command works: run by the new program, from the earlier install state.
			if code, got, errOut := run("--from", kept, "--confirm"); code != 0 || got["status"] != "applied" {
				t.Fatalf("rolling forward from the earlier layout with the new program: %d %v %s", code, got, errOut)
			}
			if id, err := updateReadIdentity(filepath.Join(root, "current")); err != nil || id.Version != "1.0.10" {
				t.Fatalf("release 1.0.10 is current again: %+v %v", id, err)
			}
			if id, err := updateReadIdentity(filepath.Join(root, "previous")); err != nil || id.Version != "1.0.9" {
				t.Fatalf("the earlier release is previous again: %+v %v", id, err)
			}
		})
	}
}

func TestAFailedUpgradeRolledBackToTheEarlierLayoutSaysHowToUpgradeAgain(t *testing.T) {
	root, _, base, run := updateHooksFixture(t)
	old := updateLegacyTreeOf(t, filepath.Join(base, "v1.0.9"), "1.0.9")
	fresh := updateTree(t, filepath.Join(base, "v1.0.10"), "1.0.10", "1.0.10", false)
	updateScripted(t, fresh, "1.0.10", "case \"$*\" in *refresh*) echo 'cannot refresh' >&2; exit 9;; esac", updateHostsJSON("claude-code", "current", "1.0.10", true))
	if code, got, errOut := run("--from", old, "--confirm"); code != 0 || got["status"] != "applied" {
		t.Fatalf("install of the earlier layout: %d %v %s", code, got, errOut)
	}
	code, got, errOut := run("--from", fresh, "--confirm")
	if code != 1 || got["status"] != "rolled-back" {
		t.Fatalf("the failed upgrade is rolled back: %d %v %s", code, got, errOut)
	}
	for _, want := range []string{"cannot install release 1.0.10", `'` + filepath.Join(fresh, "bin", "legion") + `' update --from '` + fresh + `'`, `--root '` + root + `' --confirm`, "releases/download/v1.0.10/install.sh"} {
		if !strings.Contains(errOut, want) {
			t.Fatalf("the rolled-back upgrade does not say %q:\n%s", want, errOut)
		}
	}
	if advice, _ := got["reupgrade"].(map[string]any); advice["version"] != "1.0.10" {
		t.Fatalf("result = %v", got)
	}
}

func TestTheUpgradeAgainCommandIsInTheFormOfTheShell(t *testing.T) {
	t.Run("PowerShell on Windows: the call operator and single quotes", func(t *testing.T) {
		got := updateReupgradeCommand("windows", `C:\Users\Ann Lee\AppData\Local\Orthic Labs\Legion\previous\bin\legion.exe`, `C:\Users\Ann Lee\AppData\Local\Orthic Labs\Legion\previous`, `C:\Users\Ann Lee\AppData\Local\Orthic Labs\Legion`)
		want := `& 'C:\Users\Ann Lee\AppData\Local\Orthic Labs\Legion\previous\bin\legion.exe' update --from 'C:\Users\Ann Lee\AppData\Local\Orthic Labs\Legion\previous' --root 'C:\Users\Ann Lee\AppData\Local\Orthic Labs\Legion' --confirm`
		if got != want {
			t.Fatalf("got  %s\nwant %s", got, want)
		}
		if got := updateReupgradeCommand("windows", `C:\Ann's\legion.exe`, `C:\Ann's`, `C:\Ann’s`); got != `& 'C:\Ann''s\legion.exe' update --from 'C:\Ann''s' --root 'C:\Ann’’s' --confirm` {
			t.Fatalf("a quote in a path is doubled: %s", got)
		}
	})
	t.Run("sh elsewhere: single quotes, no call operator", func(t *testing.T) {
		for _, goos := range []string{"darwin", "linux"} {
			got := updateReupgradeCommand(goos, "/opt/Orthic Labs/Legion/previous/bin/legion", "/opt/Orthic Labs/Legion/previous", "/opt/Orthic Labs/Legion")
			want := `'/opt/Orthic Labs/Legion/previous/bin/legion' update --from '/opt/Orthic Labs/Legion/previous' --root '/opt/Orthic Labs/Legion' --confirm`
			if got != want {
				t.Fatalf("%s: got  %s\nwant %s", goos, got, want)
			}
		}
		if got := updateReupgradeCommand("linux", "/a/it's/legion", "/a/it's", "/a"); got != `'/a/it'\''s/legion' update --from '/a/it'\''s' --root '/a' --confirm` {
			t.Fatalf("a quote in a path is closed, escaped and reopened: %s", got)
		}
	})
}

func TestAReleaseOfOneProgramIsToldFromTheEarlierLayoutByItsIdentity(t *testing.T) {
	base := t.TempDir()
	tree := func(name, version string, hook bool) string {
		dir := updateTree(t, filepath.Join(base, name), version, version, false)
		if hook {
			for _, program := range []string{"lg-hook", "lg-install"} {
				if err := os.WriteFile(filepath.Join(dir, "bin", program), []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
		}
		return dir
	}
	if one := tree("one", "1.0.10", true); updateLegacyTree(one) {
		t.Fatal("a 1.0.10 tree that still holds an lg-hook is not the earlier layout")
	} else if _, err := updateReadIdentity(one); err != nil {
		t.Fatalf("it needs only legion: %v", err)
	}
	if earlier := tree("earlier", "1.0.9", true); !updateLegacyTree(earlier) {
		t.Fatal("a 1.0.9 tree with its programs is the earlier layout")
	}
	missing := tree("missing", "1.0.9", false)
	if !updateLegacyTree(missing) {
		t.Fatal("a 1.0.9 tree is the earlier layout whatever bin holds")
	}
	if _, err := updateReadIdentity(missing); err == nil || !strings.Contains(err.Error(), "lg-hook") {
		t.Fatalf("a 1.0.9 tree without its lg-hook is refused, naming the program: %v", err)
	}
	if dev := tree("dev", "0.0.0", false); updateLegacyTree(dev) {
		t.Fatal("a development build of one program is not the earlier layout")
	}
}
