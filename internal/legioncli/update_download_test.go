package legioncli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func publishRelease(t *testing.T, site, tag, version, tree string) {
	t.Helper()
	folder := filepath.Join(site, filepath.FromSlash(tag))
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "legion-" + version + "-test.tar.gz"
	sum := updateArchive(t, tree, filepath.Join(folder, name))
	record := map[string]any{
		"schemaVersion": 1, "kind": "legion-release-archives", "releaseVersion": version, "sourceRevision": "rev-" + version,
		"archives": []map[string]any{{"file": name, "goos": runtime.GOOS, "goarch": runtime.GOARCH, "sha256": sum}},
	}
	raw, _ := json.Marshal(record)
	if err := os.WriteFile(filepath.Join(folder, updateRecordName), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateDownloadsThePublishedRelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release programs are stood in for by shell scripts")
	}
	base := t.TempDir()
	root := filepath.Join(base, "Orthic Labs", "Legion")
	site := filepath.Join(base, "site")
	t.Setenv("LEGION_UPDATE_TEST_LOG", filepath.Join(base, "calls.log"))
	t.Setenv("LEGION_HOME", "")
	t.Setenv("LEGION_RELEASE", "")
	server := httptest.NewServer(http.FileServer(http.Dir(site)))
	defer server.Close()
	t.Setenv("LEGION_RELEASE_BASE", server.URL)
	run := func(args ...string) (int, map[string]any, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := runUpdate(append(args, "--root", root), &out, &errOut)
		var got map[string]any
		_ = json.Unmarshal(out.Bytes(), &got)
		return code, got, errOut.String()
	}
	version := func(slot string) string {
		t.Helper()
		id, err := updateReadIdentity(filepath.Join(root, slot))
		if err != nil {
			return ""
		}
		return id.Version
	}

	if code, _, errText := run("--confirm"); code != 1 || !strings.Contains(errText, "no Legion release could be read") {
		t.Fatalf("no published release: exit %d, %s", code, errText)
	}
	if code, _, _ := run("--release", "v2.0.0", "--from", base); code != 2 {
		t.Fatalf("--release with --from: exit %d, want 2", code)
	}
	if code, _, _ := run("--release", "../v2.0.0"); code != 2 {
		t.Fatalf("a tag with a path in it: exit %d, want 2", code)
	}

	v1 := updateTree(t, filepath.Join(base, "v1"), "1.0.10", "1.0.10", false)
	if code, _, errText := run("--from", v1, "--confirm"); code != 0 {
		t.Fatalf("install 1.0.10: exit %d, %s", code, errText)
	}
	v2 := updateTree(t, filepath.Join(base, "v2"), "2.0.0", "2.0.0", false)
	publishRelease(t, site, "latest/download", "2.0.0", v2)
	publishRelease(t, site, "download/v1.0.10", "1.0.10", v1)

	code, got, errText := run()
	if code != 0 || got["status"] != "planned" || got["effects"] != "read-only" || got["target"].(map[string]any)["releaseVersion"] != "2.0.0" {
		t.Fatalf("the plan: exit %d, %v, %s", code, got, errText)
	}
	if _, err := os.Stat(filepath.Join(root, "download")); err == nil || version("current") != "1.0.10" {
		t.Fatal("a plan downloaded or changed something")
	}

	if got := updateAvailableRelease(root); got["status"] != "not-checked" {
		t.Fatalf("before a check: %v", got)
	}
	code, got, errText = run("--check")
	if code != 0 || got["status"] != "update-available" || got["effects"] != "check-recorded" || version("current") != "1.0.10" {
		t.Fatalf("the check: exit %d, %v, %s", code, got, errText)
	}
	if got := updateAvailableRelease(root); got["releaseVersion"] != "2.0.0" || got["updateAvailable"] != true || got["checkedAt"] == "" {
		t.Fatalf("after a check: %v", got)
	}
	if code, _, _ := run("--check", "--confirm"); code != 2 {
		t.Fatalf("--check with --confirm: exit %d, want 2", code)
	}
	if code, _, _ := run("--check", "--rollback"); code != 2 {
		t.Fatalf("--check with --rollback: exit %d, want 2", code)
	}

	code, got, errText = run("--confirm")
	if code != 0 || got["status"] != "applied" {
		t.Fatalf("the update: exit %d, %v, %s", code, got, errText)
	}
	if inst, prev := got["installed"].(map[string]any), got["previous"].(map[string]any); inst["releaseVersion"] != "2.0.0" || prev["releaseVersion"] != "1.0.10" {
		t.Fatalf("an applied report names the new release installed and the old one previous: installed %v, previous %v", got["installed"], got["previous"])
	}
	if got := updateAvailableRelease(root); got["updateAvailable"] != false {
		t.Fatalf("after the update the recorded release is the installed one: %v", got)
	}
	if got := updateRootOfProgram(filepath.Join(root, "current", "bin", "legion")); got != root {
		t.Fatalf("the install root of an installed program: %q", got)
	}
	if version("current") != "2.0.0" || version("previous") != "1.0.10" {
		t.Fatalf("after the update: current %q, previous %q", version("current"), version("previous"))
	}
	if _, err := os.Stat(filepath.Join(root, "download")); err == nil {
		t.Fatal("the downloaded files were left behind")
	}
	if info, err := os.Stat(filepath.Join(root, "current", "bin", "legion")); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Fatal("the downloaded hook program is not executable")
	}

	code, got, _ = run("--confirm")
	if code != 0 || got["status"] != "current" || version("previous") != "1.0.10" {
		t.Fatalf("a second update: exit %d, %v", code, got)
	}

	code, got, errText = run("--release", "v1.0.10", "--confirm")
	if code != 0 || got["status"] != "applied" || version("current") != "1.0.10" || version("previous") != "2.0.0" {
		t.Fatalf("an exact release: exit %d, %v, %s", code, got, errText)
	}

	v3 := updateTree(t, filepath.Join(base, "v3"), "3.0.0", "3.0.0", false)
	publishRelease(t, site, "download/v3.0.0", "3.0.0", v3)
	recordPath := filepath.Join(site, "download", "v3.0.0", updateRecordName)
	raw, _ := os.ReadFile(recordPath)
	good := string(raw)
	var record updateRecord
	_ = json.Unmarshal(raw, &record)
	if err := os.WriteFile(recordPath, []byte(strings.Replace(good, record.Archives[0].SHA256, strings.Repeat("0", 64), 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errText = run("--release", "v3.0.0", "--confirm")
	if code != 1 || !strings.Contains(errText, "does not have the SHA-256") || version("current") != "1.0.10" || version("previous") != "2.0.0" {
		t.Fatalf("a wrong checksum: exit %d, %s, current %q", code, errText, version("current"))
	}

	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	_ = tw.WriteHeader(&tar.Header{Name: "legion/../../escaped", Mode: 0o644, Size: 1})
	_, _ = tw.Write([]byte("x"))
	_ = tw.Close()
	_ = zw.Close()
	sum := sha256.Sum256(buf.Bytes())
	if err := os.WriteFile(filepath.Join(site, "download", "v3.0.0", record.Archives[0].File), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recordPath, []byte(strings.Replace(good, record.Archives[0].SHA256, hex.EncodeToString(sum[:]), 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errText = run("--release", "v3.0.0", "--confirm")
	if code != 1 || !strings.Contains(errText, "outside its folder") || version("current") != "1.0.10" {
		t.Fatalf("an entry outside the folder: exit %d, %s", code, errText)
	}
	if _, err := os.Stat(filepath.Join(root, "escaped")); err == nil {
		t.Fatal("an entry was written outside the unpack folder")
	}
	if _, err := os.Stat(filepath.Join(root, "download")); err == nil {
		t.Fatal("a refused download was left behind")
	}

	publishRelease(t, site, "download/v3.0.0", "3.0.0", v2)
	code, _, errText = run("--release", "v3.0.0", "--confirm")
	if code != 1 || !strings.Contains(errText, "does not hold release 3.0.0") || version("current") != "1.0.10" {
		t.Fatalf("an archive of another release: exit %d, %s", code, errText)
	}

	other := strings.Replace(good, `"goos":"`+runtime.GOOS+`"`, `"goos":"plan9"`, 1)
	if err := os.WriteFile(recordPath, []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errText = run("--release", "v3.0.0")
	if code != 1 || !strings.Contains(errText, "has no archive for") {
		t.Fatalf("no archive for this system: exit %d, %s", code, errText)
	}
}
