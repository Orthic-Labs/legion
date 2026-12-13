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
