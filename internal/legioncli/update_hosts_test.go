package legioncli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func updateScripted(t *testing.T, tree, version, extra, body string) {
	t.Helper()
	script := "#!/bin/sh\n" + updateFakeTools(version, false) + "echo \"" + version + " $*\" >> \"$LEGION_UPDATE_TEST_LOG\"\n" + extra + "\necho '" + body + "'\n"
	if err := os.WriteFile(filepath.Join(tree, "bin", "legion"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

type updateHarness struct {
	t    *testing.T
	base string
	root string
	pub  func(tree string) []string
}

func newUpdateHarness(t *testing.T) *updateHarness {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	t.Setenv("LEGION_UPDATE_TEST_LOG", filepath.Join(base, "calls.log"))
	t.Setenv("LEGION_HOME", "")
	return &updateHarness{t: t, base: base, root: filepath.Join(base, "Orthic Labs", "Legion"), pub: updatePublisher(t, base)}
}

// from publishes tree as a release and gives the arguments that install it.
func (h *updateHarness) from(tree string) []string {
	h.t.Helper()
	return h.pub(tree)
}

func (h *updateHarness) run(args ...string) (int, map[string]any, string) {
	h.t.Helper()
	var out, errOut bytes.Buffer
	code := runUpdate(append(args, "--root", h.root), &out, &errOut)
	var got map[string]any
	_ = json.Unmarshal(out.Bytes(), &got)
	return code, got, errOut.String()
}

func (h *updateHarness) version(slot string) string {
	id, err := updateReadIdentity(filepath.Join(h.root, slot))
	if err != nil {
		return ""
	}
	return id.Version
}

func (h *updateHarness) tree(version string) string {
	return updateTree(h.t, filepath.Join(h.base, "tree-"+version), version, version, false)
}

func (h *updateHarness) install(version string) {
	h.t.Helper()
	if code, got, errOut := h.run(h.from(h.tree(version))...); code != 0 || got["status"] != "applied" {
		h.t.Fatalf("install %s: %d %v %s", version, code, got, errOut)
	}
}

func updateHostsJSON(id, state, installed string, detected bool) string {
	return fmt.Sprintf(`{"hosts":[{"id":%q,"detected":%t,"state":%q,"installedVersion":%q}]}`, id, detected, state, installed)
}

func TestUpdateIsNotAppliedWhileADetectedHarnessReadsBackWrong(t *testing.T) {
	cases := map[string]string{
		"stale":                  updateHostsJSON("claude-code", "stale", "1.0.11", true),
		"absent":                 updateHostsJSON("claude-code", "absent", "", true),
		"unreadable":             updateHostsJSON("claude-code", "unreadable", "", true),
		"current but old":        updateHostsJSON("claude-code", "current", "1.0.11", true),
		"current but old record": `{"hosts":[{"id":"claude-code","detected":true,"state":"current","installedVersion":"1.0.12","recordedVersion":"1.0.11"}]}`,
		"current but no record":  `{"hosts":[{"id":"claude-code","detected":true,"state":"current","installedVersion":"1.0.12","recordsVersion":true}]}`,
		"status failed":          `{"status":"failed","hosts":[]}`,
		"no host list":           `not json`,
		"every host is old":      `{"hosts":[{"id":"claude-code","detected":true,"state":"stale"},{"id":"codex","detected":true,"state":"stale"}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			h := newUpdateHarness(t)
			h.install("1.0.11")
			v2 := h.tree("1.0.12")
			updateScripted(t, v2, "1.0.12", "", body)
			code, got, errOut := h.run(h.from(v2)...)
			if code != 1 || got["status"] != "rolled-back" || !strings.Contains(errOut, "rolled back") {
				t.Fatalf("a wrong readback is not applied: %d %v %s", code, got, errOut)
			}
			if h.version("current") != "1.0.11" {
				t.Fatalf("the previous release is current again, got %q", h.version("current"))
			}
			calls, _ := os.ReadFile(filepath.Join(h.base, "calls.log"))
			if !strings.HasSuffix(strings.TrimSpace(string(calls)), "1.0.11 --json setup refresh --confirm") {
				t.Fatalf("the restored release registers itself again:\n%s", calls)
			}
		})
	}
}

func TestUpdateIgnoresHarnessesItDoesNotManage(t *testing.T) {
	h := newUpdateHarness(t)
	h.install("1.0.11")
	v2 := h.tree("1.0.12")
	body := `{"hosts":[` +
		`{"id":"claude-code","detected":true,"state":"current","installedVersion":"1.0.12"},` +
		`{"id":"codex","detected":false,"state":"not-detected"},` +
		`{"id":"cursor","detected":true,"state":"unmanaged"},` +
		`{"id":"pi","detected":true,"state":"absent"}],` +
		`"steps":[{"host":"pi","kind":"skip","status":"skipped"}]}`
	updateScripted(t, v2, "1.0.12", "", body)
	code, got, errOut := h.run(h.from(v2)...)
	if code != 0 || got["status"] != "applied" || h.version("current") != "1.0.12" {
		t.Fatalf("undetected, unmanaged and skipped harnesses do not fail an update: %d %v %s", code, got, errOut)
	}
	if left := updateStepsNamed(got, "harness not registered"); len(left) != 1 || !strings.Contains(left[0], "the detected harness pi reads back absent") {
		t.Fatalf("the detected harness that was skipped is named, and no other: %v", left)
	}
}

func updateStepsNamed(got map[string]any, name string) []string {
	var out []string
	steps, _ := got["steps"].([]any)
	for _, raw := range steps {
		step, _ := raw.(map[string]any)
		if step["name"] == name {
			out = append(out, fmt.Sprint(step["status"], ": ", step["detail"]))
		}
	}
	return out
}

func TestUpdateNamesADetectedHarnessItCouldNotRegister(t *testing.T) {
	h := newUpdateHarness(t)
	h.install("1.0.11")
	v2 := h.tree("1.0.12")
	body := `{"hosts":[` +
		`{"id":"claude-code","detected":true,"state":"current","installedVersion":"1.0.12"},` +
		`{"id":"antigravity","detected":true,"state":"stale","installedVersion":"1.0.11"},` +
		`{"id":"cursor","detected":true,"state":"unmanaged"}],` +
		`"steps":[{"host":"claude-code","kind":"command","status":"ok"},` +
		`{"host":"antigravity","kind":"skip","status":"skipped","detail":"agy is not on PATH; its registration commands cannot run"},` +
		`{"host":"cursor","kind":"skip","status":"skipped","detail":"registered by hand"}]}`
	updateScripted(t, v2, "1.0.12", "", body)
	code, got, errOut := h.run(h.from(v2)...)
	if code != 0 || got["status"] != "applied" {
		t.Fatalf("a harness that could not be reached does not fail the update: %d %v %s", code, got, errOut)
	}
	left := updateStepsNamed(got, "harness not registered")
	if len(left) != 1 || !strings.Contains(left[0], "skipped: the detected harness antigravity reads back stale and no command was run for it: agy is not on PATH") {
		t.Fatalf("the update does not say which detected harness it left stale: %v", left)
	}
}

func TestUpdateReportsIncompleteWhenClaudeRecordStaysStaleAfterRefresh(t *testing.T) {
	h := newUpdateHarness(t)
	h.install("1.0.11")
	v2 := h.tree("1.0.12")
	body := `{"hosts":[` +
		`{"id":"claude-code","detected":true,"state":"current","installedVersion":"1.0.12","recordedVersion":"1.0.11"},` +
		`{"id":"antigravity","detected":true,"state":"current","installedVersion":"1.0.12"}],` +
		`"steps":[{"host":"claude-code","kind":"command","status":"ok"},` +
		`{"host":"antigravity","kind":"command","status":"ok"}]}`
	updateScripted(t, v2, "1.0.12", "", body)
	code, got, errOut := h.run(h.from(v2)...)
	if code != 0 || got["status"] != updateStatusUnregistered {
		t.Fatalf("status = %v (exit %d), want %s when Claude's record stays stale: %s", got["status"], code, updateStatusUnregistered, errOut)
	}
	if !strings.Contains(errOut, "claude-code") || !strings.Contains(errOut, "1.0.11") || !strings.Contains(errOut, "1.0.12") {
		t.Fatalf("warning must name claude-code and both versions: %s", errOut)
	}
}

func TestAFailedFirstInstallRemovesTheRegistrationItBegan(t *testing.T) {
	body := `{"status":"failed","hosts":[{"id":"claude-code","detected":true,"state":"current","installedVersion":"1.0.11"},{"id":"codex","detected":true,"state":"current","installedVersion":"1.0.11"}],` +
		`"steps":[{"host":"claude-code","kind":"command","status":"ok"},{"host":"codex","kind":"command","status":"ok"},{"host":"pi","kind":"skip","status":"skipped"}]}`
	t.Run("removed", func(t *testing.T) {
		h := newUpdateHarness(t)
		v1 := h.tree("1.0.11")
		updateScripted(t, v1, "1.0.11", "", body)
		code, got, errOut := h.run(h.from(v1)...)
		if code != 1 || got["status"] != "rolled-back" {
			t.Fatalf("a first install whose host operation fails without naming a harness is rolled back: %d %v %s", code, got, errOut)
		}
		if _, err := os.Stat(filepath.Join(h.root, "current")); err == nil {
			t.Fatal("the failed tree is still current")
		}
		calls, _ := os.ReadFile(filepath.Join(h.base, "calls.log"))
		if !strings.HasSuffix(strings.TrimSpace(string(calls)), "1.0.11 --json setup uninstall --client claude-code,codex --confirm") {
			t.Fatalf("the registration the install began is not removed:\n%s", calls)
		}
		if done := updateStepsNamed(got, "rollback"); len(done) != 1 || !strings.Contains(done[0], "ok: nothing was installed before; the failed tree is removed; the registration this install began in claude-code,codex is removed") {
			t.Fatalf("the rollback does not say what it removed: %v", done)
		}
	})
	t.Run("not removed", func(t *testing.T) {
		h := newUpdateHarness(t)
		v1 := h.tree("1.0.11")
		updateScripted(t, v1, "1.0.11", "case \"$*\" in *uninstall*) echo 'cannot uninstall' >&2; exit 9;; esac", body)
		code, got, errOut := h.run(h.from(v1)...)
		if code != 1 || got["status"] != "recovery-failed" {
			t.Fatalf("a registration that could not be removed is not a clean rollback: %d %v %s", code, got, errOut)
		}
		if !strings.Contains(errOut, "the registration this install began in claude-code,codex could not be removed") || !strings.Contains(errOut, "remove Legion in that harness, or install again") {
			t.Fatalf("the error does not say what is left and what to do: %s", errOut)
		}
	})
	t.Run("nothing begun", func(t *testing.T) {
		h := newUpdateHarness(t)
		v1 := h.tree("1.0.11")
		updateScripted(t, v1, "1.0.11", "", `{"status":"failed","hosts":[],"steps":[{"host":"claude-code","kind":"skip","status":"skipped"}]}`)
		code, got, errOut := h.run(h.from(v1)...)
		if code != 1 || got["status"] != "rolled-back" {
			t.Fatalf("%d %v %s", code, got, errOut)
		}
		calls, _ := os.ReadFile(filepath.Join(h.base, "calls.log"))
		if strings.Contains(string(calls), "uninstall") {
			t.Fatalf("no harness command ran, so nothing is uninstalled:\n%s", calls)
		}
	})
}

func updateScriptedReport(t *testing.T, tree, version string, exit int, report string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(tree, "bin", "legion.json"), []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	updateScripted(t, tree, version, "cat \"$0.json\"\nexit "+strconv.Itoa(exit), "")
}

func updatePiBroken(version string) string {
	return `{"status":"failed","hosts":[` +
		`{"id":"claude-code","detected":true,"state":"current","installedVersion":"` + version + `"},` +
		`{"id":"antigravity","detected":true,"state":"current","installedVersion":"` + version + `"},` +
		`{"id":"pi","detected":true,"state":"absent"}],` +
		`"steps":[{"host":"claude-code","kind":"command","status":"ok"},{"host":"antigravity","kind":"command","status":"ok"},` +
		`{"host":"pi","kind":"command","argv":["/usr/bin/pi","install","legion"],"status":"failed","exitCode":1,"output":"warming up\nError: cannot find module pi-cli"}]}`
}

func updateUnregisteredOf(got map[string]any) []map[string]any {
	var out []map[string]any
	list, _ := got["unregistered"].([]any)
	for _, raw := range list {
		entry, _ := raw.(map[string]any)
		out = append(out, entry)
	}
	return out
}

func TestOneHarnessThatWillNotRegisterDoesNotUndoTheInstall(t *testing.T) {
	for _, op := range []string{"install", "refresh"} {
		t.Run(op, func(t *testing.T) {
			h := newUpdateHarness(t)
			if op == "refresh" {
				h.install("1.0.11")
			}
			v2 := h.tree("1.0.12")
			updateScriptedReport(t, v2, "1.0.12", 1, updatePiBroken("1.0.12"))
			code, got, errOut := h.run(h.from(v2)...)
			if code != 0 || got["status"] != "installed-with-unregistered-hosts" {
				t.Fatalf("one broken harness leaves the install standing: %d %v %s", code, got, errOut)
			}
			if h.version("current") != "1.0.12" {
				t.Fatalf("the new release is current, got %q", h.version("current"))
			}
			calls, _ := os.ReadFile(filepath.Join(h.base, "calls.log"))
			if !strings.HasSuffix(strings.TrimSpace(string(calls)), "1.0.12 --json setup "+op+" --confirm") || strings.Contains(string(calls), "uninstall") {
				t.Fatalf("nothing is restored and no registration is undone:\n%s", calls)
			}
			missing := updateUnregisteredOf(got)
			if len(missing) != 1 || missing[0]["id"] != "pi" || missing[0]["state"] != "absent" || missing[0]["repair"] != "legion setup repair --client pi --confirm" {
				t.Fatalf("the harness that failed is named with its repair command: %v", missing)
			}
			observed := fmt.Sprint(missing[0]["observed"])
			if !strings.Contains(observed, "reads back absent") || !strings.Contains(observed, "`pi install legion` exited 1: Error: cannot find module pi-cli") || strings.Contains(observed, "warming up") {
				t.Fatalf("what was observed is the state and the last line of the failing command: %s", observed)
			}
			left := updateStepsNamed(got, "harness not registered")
			if len(left) != 1 || !strings.HasPrefix(left[0], "failed: pi: reads back absent") || !strings.Contains(left[0], "repair: legion setup repair --client pi --confirm") {
				t.Fatalf("the step names the harness and the repair: %v", left)
			}
			if !strings.Contains(errOut, "pi: reads back absent") || !strings.Contains(errOut, "legion setup repair --client pi --confirm") || strings.Contains(errOut, "rolled back") {
				t.Fatalf("the failure is printed on stderr: %s", errOut)
			}
			registration := updateStepsNamed(got, "harness registration")
			if len(registration) != 1 || !strings.HasPrefix(registration[0], "ok: claude-code current 1.0.12; antigravity current 1.0.12") {
				t.Fatalf("the harnesses that registered are still reported as registered: %v", registration)
			}
		})
	}
}

func TestAHarnessLauncherThatCannotRunIsReportedWithItsReason(t *testing.T) {
	h := newUpdateHarness(t)
	h.install("1.0.11")
	v2 := h.tree("1.0.12")
	updateScriptedReport(t, v2, "1.0.12", 1, `{"status":"failed","hosts":[{"id":"claude-code","detected":true,"state":"current","installedVersion":"1.0.12"},{"id":"pi","detected":true,"state":"absent"}],`+
		`"steps":[{"host":"claude-code","kind":"command","status":"ok"},`+
		`{"host":"pi","kind":"command","argv":["C:/Tools/pi.cmd","install","legion"],"status":"failed","exitCode":-1,"detail":"exec: pi.cmd: executable file not found in PATH"}]}`)
	code, got, errOut := h.run(h.from(v2)...)
	missing := updateUnregisteredOf(got)
	if code != 0 || len(missing) != 1 || !strings.Contains(fmt.Sprint(missing[0]["observed"]), "its launcher `pi.cmd install legion` could not run: exec: pi.cmd: executable file not found in PATH") {
		t.Fatalf("a launcher that cannot run is reported with that reason, not as a bare absent: %d %v %s", code, missing, errOut)
	}
}

func TestUpdateIsRolledBackWhenNoDetectedHarnessRegisters(t *testing.T) {
	h := newUpdateHarness(t)
	h.install("1.0.11")
	v2 := h.tree("1.0.12")
	updateScriptedReport(t, v2, "1.0.12", 1, `{"status":"failed","hosts":[{"id":"claude-code","detected":true,"state":"absent"},{"id":"pi","detected":true,"state":"absent"}],`+
		`"steps":[{"host":"claude-code","kind":"command","argv":["claude","plugin","install"],"status":"failed","exitCode":1,"output":"claude: broken"},`+
		`{"host":"pi","kind":"command","argv":["pi","install"],"status":"failed","exitCode":1,"output":"pi: broken"}]}`)
	code, got, errOut := h.run(h.from(v2)...)
	if code != 1 || got["status"] != "rolled-back" || !strings.Contains(errOut, "no detected harness registered with this release (claude-code, pi)") || !strings.Contains(errOut, "rolled back") {
		t.Fatalf("a release no harness accepts is rolled back: %d %v %s", code, got, errOut)
	}
	if h.version("current") != "1.0.11" {
		t.Fatalf("the previous release is current again, got %q", h.version("current"))
	}
	if left := updateStepsNamed(got, "harness not registered"); len(left) != 2 || !strings.Contains(left[1], "pi: reads back absent; its command `pi install` exited 1: pi: broken") {
		t.Fatalf("each failing harness is named even when the install is rolled back: %v", left)
	}
}

func TestUpdateIsRolledBackWhenSetupCrashes(t *testing.T) {
	h := newUpdateHarness(t)
	h.install("1.0.11")
	v2 := h.tree("1.0.12")
	updateScripted(t, v2, "1.0.12", "echo 'panic: setup crashed' >&2\nexit 2", "")
	code, got, errOut := h.run(h.from(v2)...)
	if code != 1 || got["status"] != "rolled-back" || !strings.Contains(errOut, "rolled back") || h.version("current") != "1.0.11" {
		t.Fatalf("a setup that crashed is rolled back: %d %v %s", code, got, errOut)
	}
}

func TestARollbackOnRequestStandsWhileOneHarnessWillNotRegister(t *testing.T) {
	h := newUpdateHarness(t)
	h.install("1.0.11")
	h.install("1.0.12")
	updateScriptedReport(t, filepath.Join(h.root, "previous"), "1.0.11", 1, updatePiBroken("1.0.11"))
	code, got, errOut := h.run("--rollback")
	if code != 0 || got["status"] != "installed-with-unregistered-hosts" || h.version("current") != "1.0.11" {
		t.Fatalf("a rollback on request with one harness that will not register stands: %d %v %s", code, got, errOut)
	}
	if missing := updateUnregisteredOf(got); len(missing) != 1 || missing[0]["id"] != "pi" {
		t.Fatalf("the rollback names the harness: %v", missing)
	}
}

func TestRollbackRunsTheSelectedCodexWhenItIsNotOnPath(t *testing.T) {
	for _, tc := range []string{"explicit", "automatic"} {
		t.Run(tc, func(t *testing.T) {
			h := newUpdateHarness(t)
			home := t.TempDir()
			t.Setenv("HOME", home)
			h.install("1.0.11")
			if tc == "explicit" {
				h.install("1.0.12")
			}
			seen := filepath.Join(h.base, "codex-seen")
			slot := "current"
			if tc == "explicit" {
				slot = "previous"
			}
			// The old release finds and runs Codex via PATH, not a package probe.
			updateScripted(t, filepath.Join(h.root, slot), "1.0.11", "codex.exe plugin add legion@legion > '"+seen+"' || exit 1", updateHostsJSON("codex", "current", "1.0.11", true))
			for i, name := range []string{"0.179.0", "0.99.0"} {
				exe := filepath.Join(home, ".codex", "packages", "standalone", "releases", name, "bin", "codex.exe")
				if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(exe, []byte("#!/bin/sh\nprintf '%s %s' '"+name+"' \"$*\"\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				when := time.Unix(int64(1000+i), 0)
				if err := os.Chtimes(exe, when, when); err != nil {
					t.Fatal(err)
				}
			}

			t.Setenv("PATH", "/usr/bin:/bin")
			if tc == "explicit" {
				if code, got, errOut := h.run("--rollback"); code != 0 || got["status"] != "applied" {
					t.Fatalf("rollback: %d %v %s", code, got, errOut)
				}
			} else {
				v2 := h.tree("1.0.12")
				updateScripted(t, v2, "1.0.12", "", `{"status":"failed","hosts":[]}`)
				if code, got, errOut := h.run(h.from(v2)...); code != 1 || got["status"] != "rolled-back" {
					t.Fatalf("automatic rollback: %d %v %s", code, got, errOut)
				}
			}
			if h.version("current") != "1.0.11" {
				t.Fatal("rollback did not restore the prior release")
			}
			if raw, err := os.ReadFile(seen); err != nil || string(raw) != "0.179.0 plugin add legion@legion" {
				t.Fatalf("rollback ran %q, want selected Codex registration; read error %v", raw, err)
			}
			if got := os.Getenv("PATH"); got != "/usr/bin:/bin" {
				t.Fatalf("rollback modified caller PATH: %q", got)
			}
		})
	}
}

func TestAnUpdateStandsWhenCodexIsTheOnlyHarnessAndCannotBeSelected(t *testing.T) {
	const why = `"put the intended codex on PATH"`
	for name, step := range map[string]string{
		"this release":   `{"host":"codex","kind":"command","status":"failed","detail":` + why + `}`,
		"release 1.0.18": `{"host":"codex","kind":"skip","status":"skipped","detail":"codex is not on PATH"}`,
	} {
		t.Run(name, func(t *testing.T) {
			h := newUpdateHarness(t)
			h.install("1.0.11")
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("PATH", "/usr/bin:/bin")
			for _, family := range []string{"standalone", "app-server-daemon"} {
				exe := filepath.Join(home, ".codex", "packages", family, "releases", "0.179.0", "bin", "codex.exe")
				if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(exe, nil, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			v2 := h.tree("1.0.12")
			updateScriptedReport(t, v2, "1.0.12", 0, `{"status":"complete","hosts":[{"id":"codex","detected":true,"state":"absent"}],"steps":[`+step+`]}`)
			code, got, errOut := h.run(h.from(v2)...)
			if code != 0 || got["status"] != "installed-with-unregistered-hosts" || h.version("current") != "1.0.12" {
				t.Fatalf("update: %d %v %s", code, got, errOut)
			}
			if missing := updateUnregisteredOf(got); len(missing) != 1 || missing[0]["id"] != "codex" {
				t.Fatalf("Codex is not reported: %v", missing)
			}
			if left := updateStepsNamed(got, "harness not registered"); len(left) != 1 || !strings.Contains(left[0], "put the intended codex on PATH") {
				t.Fatalf("Codex is not named once: %v", left)
			}
		})
	}
}

func TestNoRollbackDependsOnACodexThatCannotBeSelected(t *testing.T) {
	for _, tc := range []string{"explicit", "automatic"} {
		t.Run(tc, func(t *testing.T) {
			h := newUpdateHarness(t)
			home := t.TempDir()
			t.Setenv("HOME", home)
			h.install("1.0.11")
			if tc == "explicit" {
				h.install("1.0.12")
			}
			write := func(rel, body string) {
				full := filepath.Join(home, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			write(".codex/config.toml", "[plugins.\"legion@legion\"]\nenabled = true\n")
			write(".codex/packages/standalone/releases/0.179.0/bin/codex.exe", "")
			write(".codex/packages/app-server-daemon/releases/0.179.0/bin/codex.exe", "")
			t.Setenv("PATH", "/usr/bin:/bin")
			var code int
			var got map[string]any
			var errOut string
			if tc == "explicit" {
				if code, got, errOut = h.run("--rollback"); code != 0 || got["status"] != "installed-with-unregistered-hosts" {
					t.Fatalf("rollback: %d %v %s", code, got, errOut)
				}
				if missing := updateUnregisteredOf(got); len(missing) != 1 || missing[0]["id"] != "codex" {
					t.Fatalf("Codex is not reported: %v", missing)
				}
			} else {
				v2 := h.tree("1.0.12")
				updateScripted(t, v2, "1.0.12", "", `{"status":"failed","hosts":[]}`)
				if code, got, errOut = h.run(h.from(v2)...); code != 1 || got["status"] != "rolled-back" {
					t.Fatalf("automatic rollback: %d %v %s", code, got, errOut)
				}
				if done := updateStepsNamed(got, "rollback"); len(done) != 1 || !strings.Contains(done[0], "registered again, except codex") {
					t.Fatalf("the rollback says %v", done)
				}
			}
			if h.version("current") != "1.0.11" {
				t.Fatalf("current is %q, want 1.0.11", h.version("current"))
			}
			calls, _ := os.ReadFile(filepath.Join(h.base, "calls.log"))
			if !strings.HasSuffix(strings.TrimSpace(string(calls)), "1.0.11 --json setup refresh --confirm") {
				t.Fatalf("the restored release did not register the other harnesses:\n%s", calls)
			}
			if left := updateStepsNamed(got, "harness not registered"); len(left) != 1 || !strings.Contains(left[0], "put the intended codex on PATH") {
				t.Fatalf("Codex is not named: %v", left)
			}
		})
	}
}

func TestUpdateSaysWhenTheRecoveryFailed(t *testing.T) {
	h := newUpdateHarness(t)
	v1 := h.tree("1.0.11")
	updateScripted(t, v1, "1.0.11", "case \"$*\" in *refresh*) echo 'cannot refresh' >&2; exit 9;; esac", updateHostsJSON("claude-code", "current", "1.0.11", true))
	if code, got, errOut := h.run(h.from(v1)...); code != 0 || got["status"] != "applied" {
		t.Fatalf("install: %d %v %s", code, got, errOut)
	}
	v2 := updateTree(t, filepath.Join(h.base, "v2"), "1.0.12", "1.0.12", true)
	code, got, errOut := h.run(h.from(v2)...)
	if code != 1 || got["status"] != "recovery-failed" {
		t.Fatalf("a failed recovery is not a rollback: %d %v %s", code, got, errOut)
	}
	if strings.Contains(errOut, "was rolled back") || !strings.Contains(errOut, "recovery failed") || !strings.Contains(errOut, "legion setup refresh --confirm") {
		t.Fatalf("the error says what state the install is in and what to run: %s", errOut)
	}
	if h.version("current") != "1.0.11" {
		t.Fatalf("the previous tree is back even though its registration failed: %q", h.version("current"))
	}
}

func TestUpdateSaysWhatIsCurrentWhenThePreviousReleaseIsMissing(t *testing.T) {
	h := newUpdateHarness(t)
	h.install("1.0.11")
	u := &updateRun{root: h.root, current: filepath.Join(h.root, "current"), previous: filepath.Join(h.root, "previous")}
	err := u.restore(true)
	if err == nil || !strings.Contains(err.Error(), "still current") || !strings.Contains(err.Error(), "legion update --rollback") {
		t.Fatalf("restore reports what it could not do: %v", err)
	}
	if h.version("current") != "1.0.11" {
		t.Fatalf("the failed release is put back where it was: %q", h.version("current"))
	}
}

func TestUpdateHandOffDecision(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Legion")
	for _, slot := range []string{"current", "previous", "older", "helper", "download"} {
		if err := os.MkdirAll(filepath.Join(root, slot, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	other := t.TempDir()
	cases := []struct {
		name string
		exe  string
		want bool
	}{
		{"inside current", filepath.Join(root, "current", "bin", "legion"), true},
		{"inside previous", filepath.Join(root, "previous", "bin", "legion"), true},
		{"inside older", filepath.Join(root, "older", "bin", "legion"), true},
		{"a helper next to them", filepath.Join(root, "helper", "legion-1"), false},
		{"the download", filepath.Join(root, "download", "tree", "bin", "legion"), false},
		{"a folder that only starts like current", filepath.Join(root, "current-new", "bin", "legion"), false},
		{"another tree", filepath.Join(other, "bin", "legion"), false},
		{"no program path", "", false},
		{"current itself", filepath.Join(root, "current"), false},
	}
	for _, c := range cases {
		if got := updateInsideInstall(c.exe, root); got != c.want {
			t.Errorf("%s: updateInsideInstall = %v, want %v", c.name, got, c.want)
		}
	}
	link := filepath.Join(t.TempDir(), "Legion")
	if err := os.Symlink(root, link); err == nil {
		if !updateInsideInstall(filepath.Join(link, "current", "bin", "legion"), root) {
			t.Error("a program that is gone, reached through a link, is inside current")
		}
		if !updateInsideInstall(filepath.Join(root, "current", "bin", "legion"), link) {
			t.Error("a root given through a link still holds its current")
		}
		if updateInsideInstall(filepath.Join(link, "helper", "legion-1"), root) {
			t.Error("a helper reached through a link is outside the slots")
		}
	}
	if err := os.WriteFile(filepath.Join(root, "current", "bin", "legion"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !updateInsideInstall(filepath.Join(root, "current", "bin", "legion"), root) {
		t.Error("a program that exists in current is inside it")
	}

	oldHands, oldExe := updateHandsOff, updateExecutable
	defer func() { updateHandsOff, updateExecutable = oldHands, oldExe }()
	updateExecutable = func() string { return filepath.Join(root, "current", "bin", "legion") }
	updateHandsOff = false
	if updateMustHandOff(root) {
		t.Error("nothing is handed off where a running program can be renamed")
	}
	updateHandsOff = true
	if !updateMustHandOff(root) {
		t.Error("a program inside current hands off where its folder cannot be renamed")
	}
	updateExecutable = func() string { return filepath.Join(other, "bin", "legion") }
	if updateMustHandOff(root) {
		t.Error("a program outside the installation does the work itself")
	}
}

func updateWaitForLog(t *testing.T, log, want string) string {
	t.Helper()
	var text string
	for try := 0; try < 100; try++ {
		raw, _ := os.ReadFile(log)
		text = string(raw)
		if strings.Contains(text, want) {
			return text
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%q never reached the log:\n%s", want, text)
	return text
}

func TestUpdateHandsOffFromTheInstalledProgram(t *testing.T) {
	h := newUpdateHarness(t)
	h.install("1.0.11")
	h.install("1.0.12")
	oldHands, oldExe := updateHandsOff, updateExecutable
	defer func() { updateHandsOff, updateExecutable = oldHands, oldExe }()
	installed := filepath.Join(h.root, "current", "bin", "legion")
	updateHandsOff = true
	updateExecutable = func() string { return installed }
	log := filepath.Join(h.base, "calls.log")
	if err := os.MkdirAll(updateHelperDir(h.root), 0o755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(updateHelperDir(h.root), "legion-1")
	if err := os.WriteFile(stale, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	code, got, errOut := h.run("--rollback", "--discard", "--no-hosts")
	if code != 0 || got["status"] != "handed-off" {
		t.Fatalf("rollback from the installed program: %d %v %s", code, got, errOut)
	}
	if h.version("current") != "1.0.12" || h.version("previous") != "1.0.11" {
		t.Fatalf("the installed program moved nothing itself: current %q previous %q", h.version("current"), h.version("previous"))
	}
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("an old helper was not cleaned")
	}
	helper := filepath.Join(updateHelperDir(h.root), "legion-"+strconv.Itoa(os.Getpid()))
	if _, err := os.Stat(helper); err != nil {
		t.Fatalf("the helper is a copy of the running program outside current: %v", err)
	}
	text := updateWaitForLog(t, log, "update --rollback --root "+updateResolved(h.root)+" --wait-pid "+strconv.Itoa(os.Getpid())+" --discard --no-hosts")
	if !strings.Contains(text, "1.0.12 update --rollback") {
		t.Fatalf("the helper is the running program:\n%s", text)
	}

	v3 := h.tree("1.0.13")
	code, got, errOut = h.run(append(h.from(v3), "--no-path")...)
	if code != 0 || got["status"] != "handed-off" || h.version("current") != "1.0.12" {
		t.Fatalf("an update by the installed program: %d %v %s", code, got, errOut)
	}
	text = updateWaitForLog(t, log, "1.0.12 update --release v1.0.13 --root "+updateResolved(h.root)+" --wait-pid "+strconv.Itoa(os.Getpid())+" --no-path")
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, " update ") && (strings.Contains(line, "--from") || strings.Contains(line, "--confirm")) {
			t.Fatalf("the helper is started with no option that installs a folder:\n%s", text)
		}
	}
	if _, err := os.Stat(filepath.Join(h.root, "download")); err == nil {
		t.Fatal("the installed program downloaded the release itself instead of leaving it to the helper")
	}

	updateExecutable = func() string { return filepath.Join(h.base, "outside", "legion") }
	if code, got, errOut := h.run(h.from(v3)...); code != 0 || got["status"] != "applied" || h.version("current") != "1.0.13" {
		t.Fatalf("a program outside the installation installs by itself: %d %v %s", code, got, errOut)
	}
	if code, got, errOut := h.run("--rollback"); code != 0 || got["status"] != "applied" || h.version("current") != "1.0.12" {
		t.Fatalf("a program outside the installation rolls back by itself: %d %v %s", code, got, errOut)
	}
}

func TestUpdateHelperWaitsForTheProgramThatStartedIt(t *testing.T) {
	h := newUpdateHarness(t)
	h.install("1.0.11")
	h.install("1.0.12")
	oldHands, oldExe := updateHandsOff, updateExecutable
	defer func() { updateHandsOff, updateExecutable = oldHands, oldExe }()
	updateHandsOff = true
	updateExecutable = func() string { return filepath.Join(h.root, "helper", "legion-1") }
	code, got, errOut := h.run("--rollback", "--no-hosts", "--wait-pid", "999999")
	if code != 0 || got["status"] != "applied" || h.version("current") != "1.0.11" || h.version("previous") != "1.0.12" {
		t.Fatalf("the helper rolls back: %d %v %s", code, got, errOut)
	}
	v3 := h.tree("1.0.13")
	if code, got, errOut := h.run(append(h.from(v3), "--wait-pid", "999999")...); code != 0 || got["status"] != "applied" || h.version("current") != "1.0.13" {
		t.Fatalf("the helper downloads, verifies and installs the release itself: %d %v %s", code, got, errOut)
	}
	if code, _, _ := h.run("--check", "--wait-pid", "1"); code != 2 {
		t.Fatalf("--wait-pid does not go with --check: %d", code)
	}
}
