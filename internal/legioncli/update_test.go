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
