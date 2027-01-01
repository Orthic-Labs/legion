//go:build windows

package arcane

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsLandingReplaceReportsSharingViolationAndPreservesRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record.json")
	if err := atomicJSON(path, "original"); err != nil {
		t.Fatal(err)
	}
	name, err := landingWindowsPath(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	replaceErr := atomicJSON(path, "new")
	if err := windows.CloseHandle(handle); err != nil {
		t.Fatal(err)
	}
	if replaceErr == nil {
		t.Fatal("replacement with an incompatible open handle reported success")
	}
	var got string
	if err := readJSON(path, &got); err != nil || got != "original" {
		t.Fatalf("failed replacement changed original: %q, %v", got, err)
	}
	if err := atomicJSON(path, "new"); err != nil {
		t.Fatal(err)
	}
	if err := readJSON(path, &got); err != nil || got != "new" {
		t.Fatalf("replacement after release: %q, %v", got, err)
	}
}
