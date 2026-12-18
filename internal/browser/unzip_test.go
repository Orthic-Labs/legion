package browser

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeZip(t *testing.T, path string, build func(*zip.Writer)) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	build(writer)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func addFile(t *testing.T, w *zip.Writer, name string, mode os.FileMode, body string) {
	t.Helper()
	header := &zip.FileHeader{Name: name, Method: zip.Store}
	header.SetMode(mode)
	part, err := w.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
}

func TestUnzipRefusesEscapingNames(t *testing.T) {
	for _, name := range []string{"../x", "a/../../x", "/etc/passwd", "a//b", `a\b`, "a/./../../x"} {
		dir := t.TempDir()
		archive := filepath.Join(dir, "a.zip")
		writeZip(t, archive, func(w *zip.Writer) { addFile(t, w, name, 0o644, "x") })
		if err := unzipInto(archive, filepath.Join(dir, "out")); err == nil {
			t.Errorf("%q was unpacked", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "x")); err == nil {
			t.Errorf("%q wrote outside the folder", name)
		}
	}
}

func TestUnzipRefusesLinksThatLeaveTheFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Windows archive carries no links")
	}
	builds := []func(*zip.Writer){
		func(w *zip.Writer) { addFile(t, w, "link", os.ModeSymlink|0o777, "/etc") },
		func(w *zip.Writer) { addFile(t, w, "link", os.ModeSymlink|0o777, "../..") },
		func(w *zip.Writer) {
			addFile(t, w, "in", os.ModeSymlink|0o777, "..")
			addFile(t, w, "in/x", 0o644, "x")
		},
	}
	for i, build := range builds {
		dir := t.TempDir()
		archive := filepath.Join(dir, "a.zip")
		writeZip(t, archive, build)
		if err := unzipInto(archive, filepath.Join(dir, "out")); err == nil {
			t.Errorf("case %d: unpacked", i)
		}
		if _, err := os.Stat(filepath.Join(dir, "x")); err == nil {
			t.Errorf("case %d: wrote outside the folder", i)
		}
	}
}

func TestUnzipKeepsInnerLinksAndModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Windows archive carries no links or modes")
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.zip")
	writeZip(t, archive, func(w *zip.Writer) {
		addFile(t, w, "app/bin/tool", 0o755, "tool")
		addFile(t, w, "app/Versions/A/lib", 0o644, "lib")
		addFile(t, w, "app/Versions/Current", os.ModeSymlink|0o777, "A")
	})
	out := filepath.Join(dir, "out")
	if err := unzipInto(archive, out); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(out, "app", "bin", "tool")); err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("the executable bit was lost: %v %v", info, err)
	}
	if target, err := os.Readlink(filepath.Join(out, "app", "Versions", "Current")); err != nil || target != "A" {
		t.Fatalf("link: %q %v", target, err)
	}
	if body, err := os.ReadFile(filepath.Join(out, "app", "Versions", "Current", "lib")); err != nil || string(body) != "lib" {
		t.Fatalf("read through the link: %q %v", body, err)
	}
}
