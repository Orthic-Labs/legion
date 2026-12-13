package legioncli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDebtSafeSnapshotPathRejectsEscapes(t *testing.T) {
	for _, path := range []string{"../x", "a/../../x", "/x", `a\x`, "a//x", "a/./x", "a/\x00x"} {
		if debtSafeSnapshotPath(path) {
			t.Fatalf("accepted unsafe snapshot path %q", path)
		}
	}
	if !debtSafeSnapshotPath("src/main.go") {
		t.Fatal("rejected safe snapshot path")
	}
}

func TestDebtSnapshotReadRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := t.TempDir()
	outside := filepath.Join(target, "outside.go")
	if err := os.WriteFile(outside, []byte("TODO"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		if err := exec.Command("cmd", "/c", "mklink", "/J", link, target).Run(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := debtSnapshotRead(root, "link/outside.go", debtSnapshotFile{Digest: "sha256:337e547a950fc8a98592f10d964c1e79a304961790a8da0ce449a1f000cefabb", Bytes: 4}); err == nil {
		t.Fatal("followed snapshot symlink")
	}
}

func TestDebtSnapshotVerifyTreeRejectsExtraFilesAndSymlinks(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "kept.go"), []byte("TODO"), 0644); err != nil {
		t.Fatal(err)
	}
	entry := debtSnapshotFile{Digest: "sha256:337e547a950fc8a98592f10d964c1e79a304961790a8da0ce449a1f000cefabb", Bytes: 4, Mode: "100644"}
	if err := os.WriteFile(filepath.Join(root, "extra.go"), []byte("TODO"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := debtSnapshotVerifyTree(root, map[string]debtSnapshotFile{"kept.go": entry}); err == nil {
		t.Fatal("accepted extra snapshot file")
	}
	if err := os.Remove(filepath.Join(root, "extra.go")); err != nil {
		t.Fatal(err)
	}
	entry.Mode = "100755"
	if err := debtSnapshotVerifyTree(root, map[string]debtSnapshotFile{"kept.go": entry}); err != nil {
		t.Fatalf("valid read-only snapshot of executable: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "unexpected"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := debtSnapshotVerifyTree(root, map[string]debtSnapshotFile{"kept.go": entry}); err == nil {
		t.Fatal("accepted extra directory")
	}
	if err := os.Remove(filepath.Join(root, "unexpected")); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "outside.go")
	if err := os.WriteFile(target, []byte("TODO"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "link.go")); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		if err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "link.go"), filepath.Dir(target)).Run(); err != nil {
			t.Fatal(err)
		}
	}
	if err := debtSnapshotVerifyTree(root, map[string]debtSnapshotFile{"kept.go": entry}); err == nil {
		t.Fatal("accepted snapshot symlink")
	}
}
