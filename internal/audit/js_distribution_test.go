package audit

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestNativeDistributionPinsMatchGoHosts(t *testing.T) {
	pins, e := loadJSDistributionPins()
	if e != nil {
		t.Fatal(e)
	}
	for _, system := range []string{"windows", "darwin"} {
		for _, linter := range []string{"oxlint", "biome"} {
			pin, ok := pins.Linters[linter].Assets[jsDistributionPlatform(system, "amd64")]
			if !ok || !jsIsSha256Digest(pin.Digest) {
				t.Fatalf("missing %s %s", system, linter)
			}
		}
	}
}
func TestNativeDistributionZipRequiresExactlyOneBinary(t *testing.T) {
	for count := 0; count < 3; count++ {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		for i := 0; i < count; i++ {
			entry, e := w.Create("tools/oxlint.exe")
			if e != nil {
				t.Fatal(e)
			}
			if _, e = entry.Write([]byte("payload")); e != nil {
				t.Fatal(e)
			}
		}
		if e := w.Close(); e != nil {
			t.Fatal(e)
		}
		got, e := extractJSDistributionArchive(b.Bytes(), "zip", "oxlint.exe")
		if (e == nil) != (count == 1) || e == nil && string(got) != "payload" {
			t.Fatalf("count=%d err=%v", count, e)
		}
	}
}
