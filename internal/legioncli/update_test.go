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
	write("bin/lg-hook", "#!/bin/sh\necho '{\"match\":\"match\"}'\n", 0o755)
	if pathFails {
		write("bin/lg-install", "#!/bin/sh\necho 'the new release cannot write its launchers' >&2\nexit 7\n", 0o755)
	} else {
		write("bin/lg-install", "#!/bin/sh\necho 'wrote 2 tools'\n", 0o755)
	}
	write("bin/legion", "#!/bin/sh\necho \""+version+" $*\" >> \"$LEGION_UPDATE_TEST_LOG\"\necho '{\"hosts\":[{\"id\":\"claude-code\",\"detected\":true,\"state\":\"current\",\"installedVersion\":\""+version+"\"}]}'\n", 0o755)
	return dir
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
	v1 := updateTree(t, filepath.Join(base, "v1"), "1.0.1", "1.0.1", false)
	v2 := updateTree(t, filepath.Join(base, "v2"), "1.0.2", "1.0.2", false)
	v3 := updateTree(t, filepath.Join(base, "v3"), "1.0.3", "1.0.3", true)
	mixed := updateTree(t, filepath.Join(base, "mixed"), "1.0.4", "1.0.3", false)

	if code, got, _ := run("--from", v1); code != 0 || got["status"] != "planned" || slots() != "" {
		t.Fatalf("a plan changes nothing: %d %v %q", code, got, slots())
	}
	if code, got, errOut := run("--from", v1, "--confirm"); code != 0 || got["status"] != "applied" || version("current") != "1.0.1" || slots() != "current" {
		t.Fatalf("fresh install: %d %v %q %s", code, got, slots(), errOut)
	}
	if code, got, errOut := run("--from", v2, "--confirm"); code != 0 || got["status"] != "applied" || version("current") != "1.0.2" || version("previous") != "1.0.1" || slots() != "current,previous" {
		t.Fatalf("upgrade: %d %v %q %s", code, got, slots(), errOut)
	}
	if code, _, errOut := run("--from", mixed, "--confirm"); code != 1 || !strings.Contains(errOut, "the tree is mixed") || version("current") != "1.0.2" {
		t.Fatalf("a mixed tree is refused before anything changes: %d %s", code, errOut)
	}
	code, got, errOut := run("--from", v3, "--confirm")
	if code != 1 || got["status"] != "rolled-back" || !strings.Contains(errOut, "rolled back") {
		t.Fatalf("failed upgrade: %d %v %s", code, got, errOut)
	}
	if version("current") != "1.0.2" || version("previous") != "1.0.1" || slots() != "current,previous" {
		t.Fatalf("after the rollback: current %s, previous %s, slots %q", version("current"), version("previous"), slots())
	}
	calls, _ := os.ReadFile(log)
	if !strings.HasSuffix(strings.TrimSpace(string(calls)), "1.0.2 --json setup refresh --confirm") {
		t.Fatalf("the restored release registers itself again:\n%s", calls)
	}
	if strings.Contains(string(calls), "1.0.3 ") {
		t.Fatalf("the failed release never reached the harnesses:\n%s", calls)
	}
	if code, got, errOut := run("--rollback", "--confirm"); code != 0 || got["status"] != "applied" || version("current") != "1.0.1" || version("previous") != "1.0.2" {
		t.Fatalf("rollback on request: %d %v %s", code, got, errOut)
	}
	v5 := updateTree(t, filepath.Join(base, "v5"), "1.0.5", "1.0.5", false)
	if code, got, errOut := run("--from", v5, "--confirm"); code != 0 || got["status"] != "applied" || version("current") != "1.0.5" || version("previous") != "1.0.1" || version("older") != "1.0.2" {
		t.Fatalf("two earlier releases are kept: %d %v %q %s", code, got, slots(), errOut)
	}
	if code, _, _ := run("--from", v5, "--discard", "--confirm"); code != 2 {
		t.Fatalf("--discard without --rollback: %d", code)
	}
	if code, got, errOut := run("--rollback", "--discard", "--confirm"); code != 0 || got["status"] != "applied" || version("current") != "1.0.1" || version("previous") != "1.0.2" || slots() != "current,previous" {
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

func TestInstallScriptVerifiesUnpacksAndInstalls(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is the macOS and Linux installer")
	}
	for _, tool := range []string{"sh", "tar", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed: %v", tool, err)
		}
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	archive := filepath.Join(base, "legion-1.0.1-test.tar.gz")
	tree := updateTree(t, filepath.Join(base, "v1"), "1.0.1", "1.0.1", false)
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
	run := func(args ...string) (int, string) {
		t.Helper()
		cmd := exec.Command("sh", append([]string{script}, args...)...)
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
	installed := func() bool {
		_, err := os.Stat(filepath.Join(root, "current"))
		return err == nil
	}
	if code, out := run("--release", "v1", "--archive", archive); code != 2 || !strings.Contains(out, "does not go with") {
		t.Fatalf("--release with --archive: %d %s", code, out)
	}
	if code, out := run("--archive", archive, "--root", root, "--no-hosts", "--non-interactive"); code != 1 || !strings.Contains(out, "no checksum") || installed() {
		t.Fatalf("an archive with no checksum: %d %s", code, out)
	}
	if code, out := run("--archive", archive, "--sha256", strings.Repeat("0", 64), "--root", root, "--no-hosts", "--non-interactive"); code != 1 || !strings.Contains(out, "checksum mismatch") || installed() {
		t.Fatalf("a wrong checksum: %d %s", code, out)
	}
	if err := os.WriteFile(archive+".sha256", []byte(sum+"  legion-1.0.1-test.tar.gz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := run("--archive", archive, "--root", root, "--no-hosts", "--non-interactive"); code != 0 || !installed() || !strings.Contains(out, `"status": "applied"`) {
		t.Fatalf("install: %d %s", code, out)
	}
	if id, err := updateReadIdentity(filepath.Join(root, "current")); err != nil || id.Version != "1.0.1" {
		t.Fatalf("installed identity: %+v %v", id, err)
	}
	if left, _ := filepath.Glob(filepath.Join(base, "legion-install.*")); len(left) != 0 {
		t.Fatalf("the script leaves no work directory: %v", left)
	}

	label := map[string]string{"darwin/arm64": "macos-aarch64", "linux/amd64": "linux-x86_64", "linux/arm64": "linux-aarch64"}[runtime.GOOS+"/"+runtime.GOARCH]
	if _, err := exec.LookPath("curl"); err != nil || label == "" {
		t.Logf("the download journey is not run here: curl %v, platform label %q", err, label)
		return
	}
	releases := filepath.Join(base, "releases")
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
	}
	download := func(root string, args ...string) (int, string) {
		t.Helper()
		t.Setenv("LEGION_RELEASE_BASE", "file://"+releases)
		return run(append(args, "--root", root, "--no-hosts", "--non-interactive")...)
	}
	fresh := filepath.Join(base, "downloaded", "Legion")
	if code, out := download(fresh); code != 1 || !strings.Contains(out, "no Legion release could be read") {
		t.Fatalf("with no release published: %d %s", code, out)
	}
	publish("latest", "1.0.1", sum)
	publish("v0.9.0", "0.9.0", strings.Repeat("0", 64))
	if code, out := download(fresh, "--release", "v0.9.0"); code != 1 || !strings.Contains(out, "checksum mismatch") {
		t.Fatalf("a downloaded archive that does not match SHA256SUMS: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(fresh, "current")); err == nil {
		t.Fatal("a release that failed its checksum was installed")
	}
	if code, out := download(fresh); code != 0 || !strings.Contains(out, `"status": "applied"`) || !strings.Contains(out, "downloading file://") {
		t.Fatalf("download and install: %d %s", code, out)
	}
	if id, err := updateReadIdentity(filepath.Join(fresh, "current")); err != nil || id.Version != "1.0.1" {
		t.Fatalf("downloaded identity: %+v %v", id, err)
	}
	if left, _ := filepath.Glob(filepath.Join(base, "legion-install.*")); len(left) != 0 {
		t.Fatalf("the download leaves no work directory: %v", left)
	}
}
