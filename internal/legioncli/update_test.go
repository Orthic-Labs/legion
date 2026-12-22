package legioncli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func updateTree(t *testing.T, dir, version, pluginVersion string, pathFails bool) string {
	t.Helper()
	write := func(rel, body string, mode os.FileMode) {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	identity := func(v string) string {
		return fmt.Sprintf(`{"releaseVersion":%q,"sourceRevision":"rev-%s"}`, v, v)
	}
	write("share/legion/release.json", identity(version), 0o644)
	write("plugin/legion-release.json", identity(pluginVersion), 0o644)
	write(filepath.ToSlash(filepath.Join("bin", filepath.Base(updateExe(dir, "legion")))), "#!/bin/sh\n"+updateFakeTools(version, pathFails)+"echo \""+version+" $*\" >> \"$LEGION_UPDATE_TEST_LOG\"\necho '{\"hosts\":[{\"id\":\"claude-code\",\"detected\":true,\"state\":\"current\",\"installedVersion\":\""+version+"\"}]}'\n", 0o755)
	return dir
}

// updateFakeTools is the part of a stand-in `legion` that answers the tool
// subcommands the update runs on a release tree: `hook identity`, `install path`
// and `install refresh-git`. They are not logged in calls.log, which keeps to
// harness registration; LEGION_UPDATE_TEST_TOOLS, when set, records them.
func updateFakeTools(version string, pathFails bool) string {
	fail := ""
	if pathFails {
		fail = "[ \"$2\" != path ] || { echo 'the new release cannot write its launchers' >&2; exit 7; }\n"
	}
	return "case \"$1\" in\nhook) [ -z \"$LEGION_UPDATE_TEST_TOOLS\" ] || echo \"" + version + " $*\" >> \"$LEGION_UPDATE_TEST_TOOLS\"; echo '{\"match\":\"match\"}'; exit 0;;\n" +
		"install) [ -z \"$LEGION_UPDATE_TEST_TOOLS\" ] || echo \"" + version + " $*\" >> \"$LEGION_UPDATE_TEST_TOOLS\"\n" + fail + "echo 'wrote 1 launcher'; exit 0;;\nesac\n"
}

// updatePublisher serves a folder as the published releases of the test, points
// the updater at it and returns a function that publishes a release tree there
// and gives the arguments that install it. Legion installs only a published
// release, so every tree a test installs goes through it.
func updatePublisher(t *testing.T, base string) func(tree string) []string {
	t.Helper()
	site := filepath.Join(base, "site")
	if err := os.MkdirAll(site, 0o755); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.FileServer(http.Dir(site)))
	t.Cleanup(server.Close)
	t.Setenv("LEGION_RELEASE_BASE", server.URL)
	// An update looks for Claude Code profiles under the home folder.
	t.Setenv("HOME", filepath.Join(base, "home"))
	t.Setenv("USERPROFILE", filepath.Join(base, "home"))
	t.Setenv("LEGION_RELEASE", "")
	t.Setenv("LEGION_VERSION", "")
	return func(tree string) []string {
		t.Helper()
		var id updateIdentity
		raw, err := os.ReadFile(filepath.Join(tree, "share", "legion", "release.json"))
		if err != nil || json.Unmarshal(raw, &id) != nil {
			t.Fatalf("the tree %s has no release identity: %v", tree, err)
		}
		publishRelease(t, site, "download/v"+id.Version, id.Version, tree)
		return []string{"--release", "v" + id.Version}
	}
}

func TestUpdateInstallsUpgradesAndRollsBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	log := filepath.Join(base, "calls.log")
	t.Setenv("LEGION_UPDATE_TEST_LOG", log)
	t.Setenv("LEGION_HOME", "")
	pub := updatePublisher(t, base)
	run := func(args ...string) (int, map[string]any, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := runUpdate(append(args, "--root", root), &out, &errOut)
		var got map[string]any
		_ = json.Unmarshal(out.Bytes(), &got)
		return code, got, errOut.String()
	}
	version := func(slot string) string {
		id, err := updateReadIdentity(filepath.Join(root, slot))
		if err != nil {
			return ""
		}
		return id.Version
	}
	slots := func() string {
		entries, _ := os.ReadDir(root)
		var names []string
		for _, e := range entries {
			if e.Name() != updateProfilesName {
				names = append(names, e.Name())
			}
		}
		return strings.Join(names, ",")
	}
	v1 := updateTree(t, filepath.Join(base, "v1"), "1.0.11", "1.0.11", false)
	v2 := updateTree(t, filepath.Join(base, "v2"), "1.0.12", "1.0.12", false)
	v3 := updateTree(t, filepath.Join(base, "v3"), "1.0.13", "1.0.13", true)
	mixed := updateTree(t, filepath.Join(base, "mixed"), "1.0.14", "1.0.13", false)

	if code, got, errOut := run(pub(v1)...); code != 0 || got["status"] != "applied" || version("current") != "1.0.11" || slots() != "current" {
		t.Fatalf("fresh install: %d %v %q %s", code, got, slots(), errOut)
	}
	if code, got, errOut := run(pub(v2)...); code != 0 || got["status"] != "applied" || version("current") != "1.0.12" || version("previous") != "1.0.11" || slots() != "current,previous" {
		t.Fatalf("upgrade: %d %v %q %s", code, got, slots(), errOut)
	}
	if code, _, errOut := run(pub(mixed)...); code != 1 || !strings.Contains(errOut, "the tree is mixed") || version("current") != "1.0.12" {
		t.Fatalf("a mixed tree is refused before anything changes: %d %s", code, errOut)
	}
	code, got, errOut := run(pub(v3)...)
	if code != 1 || got["status"] != "rolled-back" || !strings.Contains(errOut, "rolled back") {
		t.Fatalf("failed upgrade: %d %v %s", code, got, errOut)
	}
	if version("current") != "1.0.12" || version("previous") != "1.0.11" || slots() != "current,previous" {
		t.Fatalf("after the rollback: current %s, previous %s, slots %q", version("current"), version("previous"), slots())
	}
	calls, _ := os.ReadFile(log)
	if !strings.HasSuffix(strings.TrimSpace(string(calls)), "1.0.12 --json setup refresh --confirm") {
		t.Fatalf("the restored release registers itself again:\n%s", calls)
	}
	if strings.Contains(string(calls), "1.0.13 ") {
		t.Fatalf("the failed release never reached the harnesses:\n%s", calls)
	}
	if code, got, errOut := run("--rollback"); code != 0 || got["status"] != "applied" || version("current") != "1.0.11" || version("previous") != "1.0.12" {
		t.Fatalf("rollback on request: %d %v %s", code, got, errOut)
	}
	v5 := updateTree(t, filepath.Join(base, "v5"), "1.0.15", "1.0.15", false)
	if code, got, errOut := run(pub(v5)...); code != 0 || got["status"] != "applied" || version("current") != "1.0.15" || version("previous") != "1.0.11" || version("older") != "1.0.12" {
		t.Fatalf("two earlier releases are kept: %d %v %q %s", code, got, slots(), errOut)
	}
	if code, _, _ := run(append(pub(v5), "--discard")...); code != 2 {
		t.Fatalf("--discard without --rollback: %d", code)
	}
	if code, got, errOut := run("--rollback", "--discard"); code != 0 || got["status"] != "applied" || version("current") != "1.0.11" || version("previous") != "1.0.12" || slots() != "current,previous" {
		t.Fatalf("rollback that discards: %d %v %q %s", code, got, slots(), errOut)
	}
}

func updateArchive(t *testing.T, tree, archive string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	err := filepath.WalkDir(tree, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(tree, path)
		info, _ := d.Info()
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Name: "legion/" + filepath.ToSlash(rel), Mode: int64(info.Mode().Perm()), Size: int64(len(raw))}); err != nil {
			return err
		}
		_, err = tw.Write(raw)
		return err
	})
	if err != nil || tw.Close() != nil || zw.Close() != nil {
		t.Fatalf("archive: %v", err)
	}
	if err := os.WriteFile(archive, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return hex.EncodeToString(sum[:])
}

func TestInstallScriptDownloadsVerifiesAndInstalls(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is the macOS and Linux installer")
	}
	for _, tool := range []string{"sh", "tar", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed: %v", tool, err)
		}
	}
	base := t.TempDir()
	archive := filepath.Join(base, "legion-1.0.11-test.tar.gz")
	tree := updateTree(t, filepath.Join(base, "v1"), "1.0.11", "1.0.11", false)
	if err := os.Remove(filepath.Join(tree, "bin", "legion")); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", filepath.Join(tree, "bin", "legion"), "../../cmd/legion").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	sum := updateArchive(t, tree, archive)
	script, err := filepath.Abs(filepath.Join("..", "..", "packaging", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	label := map[string]string{"darwin/arm64": "macos-aarch64", "linux/amd64": "linux-x86_64", "linux/arm64": "linux-aarch64"}[runtime.GOOS+"/"+runtime.GOARCH]
	if _, err := exec.LookPath("curl"); err != nil || label == "" {
		t.Logf("the download journey is not run here: curl %v, platform label %q", err, label)
		return
	}
	releases := filepath.Join(base, "releases")
	if err := os.MkdirAll(releases, 0o755); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.FileServer(http.Dir(releases)))
	defer server.Close()
	t.Setenv("LEGION_RELEASE_BASE", server.URL)
	t.Setenv("LEGION_RELEASE", "")
	t.Setenv("LEGION_VERSION", "")
	run := func(root string, args ...string) (int, string) {
		t.Helper()
		cmd := exec.Command("sh", append([]string{script}, append(args, "--root", root, "--no-hosts", "--non-interactive")...)...)
		cmd.Env = append(os.Environ(), "HOME="+filepath.Join(base, "home"), "TMPDIR="+base, "LEGION_HOME=", "LEGION_UPDATE_TEST_LOG="+filepath.Join(base, "calls.log"))
		out, err := cmd.CombinedOutput()
		code := 0
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return code, string(out)
	}
	// publish writes the release the installer and then the updater read: the
	// archive, its line in SHA256SUMS (digest, which a wrong one makes a mismatch)
	// and the release record.
	publish := func(tag, version, digest string) {
		t.Helper()
		dir := filepath.Join(releases, "download", tag)
		if tag == "latest" {
			dir = filepath.Join(releases, "latest", "download")
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		name := "legion-" + version + "-" + label + ".tar.gz"
		raw, err := os.ReadFile(archive)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		sums := strings.Repeat("1", 64) + "  legion-" + version + "-windows-x86_64.zip\n" + digest + "  " + name + "\n"
		if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(sums), 0o644); err != nil {
			t.Fatal(err)
		}
		record, _ := json.Marshal(map[string]any{
			"schemaVersion": 1, "kind": "legion-release-archives", "releaseVersion": version, "sourceRevision": "rev-" + version,
			"archives": []map[string]any{{"file": name, "goos": runtime.GOOS, "goarch": runtime.GOARCH, "sha256": sum}},
		})
		if err := os.WriteFile(filepath.Join(dir, updateRecordName), record, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fresh := filepath.Join(base, "downloaded", "Legion")
	if code, out := run(fresh); code != 1 || !strings.Contains(out, "no Legion release could be read") {
		t.Fatalf("with no release published: %d %s", code, out)
	}
	publish("latest", "1.0.11", sum)
	publish("v1.0.11", "1.0.11", sum)
	publish("v0.9.0", "0.9.0", strings.Repeat("0", 64))
	if code, out := run(fresh, "--release", "v0.9.0"); code != 1 || !strings.Contains(out, "checksum mismatch") {
		t.Fatalf("a downloaded archive that does not match SHA256SUMS: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(fresh, "current")); err == nil {
		t.Fatal("a release that failed its checksum was installed")
	}
	if code, out := run(fresh); code != 0 || !strings.Contains(out, `"status": "applied"`) || !strings.Contains(out, "downloading "+server.URL) {
		t.Fatalf("download and install: %d %s", code, out)
	}
	if id, err := updateReadIdentity(filepath.Join(fresh, "current")); err != nil || id.Version != "1.0.11" {
		t.Fatalf("downloaded identity: %+v %v", id, err)
	}
	if left, _ := filepath.Glob(filepath.Join(base, "legion-install.*")); len(left) != 0 {
		t.Fatalf("the download leaves no work directory: %v", left)
	}
}

// updateLegacyTreeOf is a release tree of 1.0.9 or earlier: a program for each
// tool beside legion. Its lg-hook and lg-install are stand-ins, and
// LEGION_UPDATE_TEST_TOOLS records the calls made to the latter.
func updateLegacyTreeOf(t *testing.T, dir, version string) string {
	t.Helper()
	updateTree(t, dir, version, version, false)
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, "bin", name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("lg-hook", "#!/bin/sh\necho '{\"match\":\"match\"}'\n")
	write("lg-install", "#!/bin/sh\n[ -z \"$LEGION_UPDATE_TEST_TOOLS\" ] || echo \""+version+" lg-install $*\" >> \"$LEGION_UPDATE_TEST_TOOLS\"\necho 'wrote 2 tools'\n")
	write("lg-guard", "#!/bin/sh\nexit 0\n")
	return dir
}

func TestUpdateFromAnEarlierLayoutRemovesItsProgramsAndRegistersAgain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not installed: %v", err)
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "Orthic Labs", "Legion")
	home := filepath.Join(base, "home")
	log, tools := filepath.Join(base, "calls.log"), filepath.Join(base, "tools.log")
	t.Setenv("LEGION_UPDATE_TEST_LOG", log)
	t.Setenv("LEGION_UPDATE_TEST_TOOLS", tools)
	t.Setenv("LEGION_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	pub := updatePublisher(t, base)
	run := func(args ...string) (int, map[string]any, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := runUpdate(append(args, "--root", root), &out, &errOut)
		var got map[string]any
		_ = json.Unmarshal(out.Bytes(), &got)
		return code, got, errOut.String()
	}
	version := func(slot string) string {
		id, err := updateReadIdentity(filepath.Join(root, slot))
		if err != nil {
			return ""
		}
		return id.Version
	}
	read := func(path string) string {
		raw, _ := os.ReadFile(path)
		return string(raw)
	}
	stepNames := func(got map[string]any) string {
		var names []string
		steps, _ := got["steps"].([]any)
		for _, s := range steps {
			if m, ok := s.(map[string]any); ok {
				names = append(names, fmt.Sprint(m["name"]))
			}
		}
		return strings.Join(names, ",")
	}

	old := updateLegacyTreeOf(t, filepath.Join(base, "v1.0.9"), "1.0.9")
	fresh := updateTree(t, filepath.Join(base, "v1.0.10"), "1.0.10", "1.0.10", false)
	// A file of an earlier layout that came along into the new tree's bin.
	if err := os.WriteFile(filepath.Join(fresh, "bin", "lg-guard"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	if code, got, errOut := run(pub(old)...); code != 0 || got["status"] != "applied" || version("current") != "1.0.9" {
		t.Fatalf("install of the earlier layout: %d %v %s", code, got, errOut)
	}
	if !updateLegacyTree(filepath.Join(root, "current")) {
		t.Fatal("the earlier release is not recognised as the earlier layout")
	}
	// A repository whose git hooks this installation wrote.
	repo := filepath.Join(base, "repo")
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	chain := filepath.Join(repo, ".git", "legion", "hooks", "chain.json")
	if err := os.MkdirAll(filepath.Dir(chain), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(chain, []byte(`{"v":1,"previous_local":null,"previous_effective":"x","installed_at":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(home, ".legion", "install", "state.json")
	if err := os.MkdirAll(filepath.Dir(state), 0o755); err != nil {
		t.Fatal(err)
	}
	history := fmt.Sprintf(`{"v":1,"history":[{"id":"1","at":1,"kind":"git","label":%q,"version":"1.0.9","root":"r","actions":[{"op":"git","repo":%q}]}]}`, filepath.ToSlash(repo), filepath.ToSlash(repo))
	if err := os.WriteFile(state, []byte(history), 0o644); err != nil {
		t.Fatal(err)
	}

	code, got, errOut := run(pub(fresh)...)
	if code != 0 || got["status"] != "applied" || version("current") != "1.0.10" || version("previous") != "1.0.9" {
		t.Fatalf("upgrade: %d %v %s", code, got, errOut)
	}
	leftover, _ := filepath.Glob(filepath.Join(root, "current", "bin", "lg-*"))
	if len(leftover) != 0 {
		t.Fatalf("lg-* programs are left in bin: %v", leftover)
	}
	if !strings.Contains(stepNames(got), "earlier programs") {
		t.Fatalf("the removal of the stale programs is not reported: %s", stepNames(got))
	}
	if !strings.HasSuffix(strings.TrimSpace(read(log)), "1.0.10 --json setup refresh --confirm") {
		t.Fatalf("the new release registers itself with each harness:\n%s", read(log))
	}
	calls := read(tools)
	for _, want := range []string{"1.0.10 hook identity", "1.0.10 install path", "1.0.10 install refresh-git"} {
		if !strings.Contains(calls, want) {
			t.Fatalf("the update did not run %q on the new release:\n%s", want, calls)
		}
	}
	if strings.Contains(calls, "1.0.10 lg-install") {
		t.Fatalf("the new release was asked for a program it does not have:\n%s", calls)
	}

	mine := filepath.Join(repo, ".git", "legion", "hooks", "pre-commit")
	mineText := "#!/bin/sh\n# a person's hook, kept in Legion's hook folder\nnpx lint-staged\n"
	if err := os.WriteFile(mine, []byte(mineText), 0o755); err != nil {
		t.Fatal(err)
	}
	code, got, errOut = run("--rollback")
	if code != 0 || got["status"] != "applied" || version("current") != "1.0.9" {
		t.Fatalf("rollback to the earlier layout: %d %v %s", code, got, errOut)
	}
	calls = read(tools)
	if !strings.Contains(calls, "1.0.9 lg-install path") {
		t.Fatalf("the rollback did not give the earlier release its launchers back:\n%s", calls)
	}
	// The earlier release's repair overwrites every file in the hook folder, a hook
	// a person wrote included; the rollback does not run it, and the hook stays.
	if strings.Contains(calls, "lg-install git") {
		t.Fatalf("the rollback ran the earlier release's git repair, which overwrites hooks a person wrote:\n%s", calls)
	}
	if got := read(mine); got != mineText {
		t.Fatalf("the hook a person wrote was changed by the rollback:\n%s", got)
	}
	if !strings.Contains(stepNames(got), "git hooks") {
		t.Fatalf("the rollback does not report what it did with the git hooks: %s", stepNames(got))
	}
}

func TestAFailedUpgradeFromAnEarlierLayoutGivesItsLaunchersAndGitHooksBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "Orthic Labs", "Legion")
	home := filepath.Join(base, "home")
	tools := filepath.Join(base, "tools.log")
	t.Setenv("LEGION_UPDATE_TEST_LOG", filepath.Join(base, "calls.log"))
	t.Setenv("LEGION_UPDATE_TEST_TOOLS", tools)
	t.Setenv("LEGION_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	pub := updatePublisher(t, base)
	run := func(args ...string) (int, map[string]any, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := runUpdate(append(args, "--root", root), &out, &errOut)
		var got map[string]any
		_ = json.Unmarshal(out.Bytes(), &got)
		return code, got, errOut.String()
	}
	old := updateLegacyTreeOf(t, filepath.Join(base, "v1.0.9"), "1.0.9")
	fresh := updateTree(t, filepath.Join(base, "v1.0.10"), "1.0.10", "1.0.10", false)
	// The new release's harness registration fails after its launchers and git
	// hooks were already written.
	updateScripted(t, fresh, "1.0.10", "case \"$*\" in *refresh*) echo 'cannot refresh' >&2; exit 9;; esac", updateHostsJSON("claude-code", "current", "1.0.10", true))
	if code, got, errOut := run(pub(old)...); code != 0 || got["status"] != "applied" {
		t.Fatalf("install of the earlier layout: %d %v %s", code, got, errOut)
	}
	code, got, errOut := run(pub(fresh)...)
	if code != 1 || got["status"] != "rolled-back" {
		t.Fatalf("the failed upgrade is rolled back: %d %v %s", code, got, errOut)
	}
	if id, err := updateReadIdentity(filepath.Join(root, "current")); err != nil || id.Version != "1.0.9" {
		t.Fatalf("the earlier release is current again: %+v %v", id, err)
	}
	raw, _ := os.ReadFile(tools)
	calls := string(raw)
	first := strings.Index(calls, "1.0.10 install path")
	if first < 0 || strings.Count(calls, "1.0.9 lg-install path") < 2 || strings.LastIndex(calls, "1.0.9 lg-install path") < first {
		t.Fatalf("the launchers the failed release removed are written again by the release that is back:\n%s", calls)
	}
}
