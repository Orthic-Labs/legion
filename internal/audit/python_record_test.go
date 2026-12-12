package audit

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"testing"
)

func TestWheelMemberPathRejectsTraversal(t *testing.T) {
	for _, name := range []string{"../x", "a/../../x", "/x", `a\\x`, "a\x00b"} {
		if wheelMemberPath(name) {
			t.Fatalf("accepted unsafe wheel member %q", name)
		}
	}
	for _, name := range []string{"demo.py", "demo-1.dist-info/RECORD", "demo-1.dist-info/"} {
		if !wheelMemberPath(name) {
			t.Fatalf("rejected safe wheel member %q", name)
		}
	}
}

func TestWheelIdentityAndSymlink(t *testing.T) {
	if normalizeWheelName("One_.Two") != "one-two" || normalizeWheelName("one-two") == normalizeWheelName("onetwo") {
		t.Fatal("package identity collapsed")
	}
	f := &zip.File{}
	f.SetMode(fs.ModeSymlink | 0777)
	if !wheelSymlink(f) {
		t.Fatal("accepted symlink")
	}
}

func TestWheelExpandedLimitIncludesDirectoryHeaders(t *testing.T) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	if _, err := writer.CreateRaw(&zip.FileHeader{Name: "demo/", UncompressedSize64: PythonWheelMaxBytes + 1}); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	err := inspectPythonWheel(buf.Bytes(), "demo", "1", nil)
	if err == nil || err.Error() != "wheel expanded size" {
		t.Fatalf("directory size: %v", err)
	}
}
