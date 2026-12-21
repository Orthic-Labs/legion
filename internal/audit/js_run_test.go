package audit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunJSNativeRejectsUnboundedOrUnknownInvocation(t *testing.T) {
	for _, cfg := range []JSRunConfig{
		{Linter: "unknown", Distribution: JSDistribution{executable: "biome"}},
		{Linter: JSLinterBiome, Distribution: JSDistribution{linter: JSLinterBiome, executable: "biome\n--config"}},
	} {
		if _, err := RunJSNative(context.Background(), cfg); !errors.Is(err, ErrJSRun) {
			t.Fatalf("RunJSNative(%#v) error = %v", cfg, err)
		}
	}
}

func TestJSOwnedConfigIsFixedAndDigestBound(t *testing.T) {
	for _, linter := range []JSLinter{JSLinterOxlint, JSLinterBiome} {
		name, config := JSOwnedConfig(linter)
		if len(config) == 0 || !strings.Contains(string(config), "recommended") && linter == JSLinterBiome {
			t.Fatalf("%s config missing fixed rules", linter)
		}
		if !strings.HasPrefix(JSOwnedConfigDigest(linter), "sha256:") {
			t.Fatalf("%s config digest is not sha256", linter)
		}
		if linter == JSLinterOxlint && name != "legion-owned-oxlint.json" || linter == JSLinterBiome && name != "biome.json" {
			t.Fatalf("%s config name = %q", linter, name)
		}
	}
}

func TestJSRunEnvironmentIsFixed(t *testing.T) {
	for _, entry := range jsRunEnvironment() {
		if strings.HasPrefix(entry, "PATH=") && entry != "PATH=" || strings.HasPrefix(entry, "HOME=") {
			t.Fatalf("unrestricted environment entry %q", entry)
		}
	}
}

func TestJSRunBufferMarksOverflowWithoutGrowing(t *testing.T) {
	var b jsRunBuffer
	if _, err := b.Write(make([]byte, jsRunMaxBytes+1)); err != nil || !b.overflow || b.buf.Len() != 0 {
		t.Fatalf("overflow buffer = len %d overflow %v err %v", b.buf.Len(), b.overflow, err)
	}
}

func TestJSOwnedConfigMatchesRustRuleOrder(t *testing.T) {
	if JSOwnedConfigDigest(JSLinterOxlint) != "sha256:cf9d68bebb4bfd64a7562dc25db7cadbcabfd65a58f8f246982ba010e422a1fa" {
		t.Fatal("Oxlint config order drift")
	}
	if JSOwnedConfigDigest(JSLinterBiome) != "sha256:e33b338796dc2bf691076eab846751a1b45a84bb74794c57673e31c1554bcda8" {
		t.Fatal("Biome config order drift")
	}
}

func TestJSBoundedSourceRejectsEscapeAndOversize(t *testing.T) {
	root := t.TempDir()
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("ok.js", []byte("source"))
	write("bundle.js", make([]byte, MaxJudgedFileBytes))
	if data, err := readJSBounded(root, "bundle.js"); err != nil || len(data) != MaxJudgedFileBytes {
		t.Fatalf("judged bundle missing: %d, %v", len(data), err)
	}
	write("large.js", make([]byte, jsRunMaxSource+1))
	if b, e := readJSBounded(root, "ok.js"); e != nil || string(b) != "source" {
		t.Fatal(e)
	}
	for _, bad := range []string{"../escape.js", "large.js", "-option.js", "."} {
		if _, e := readJSBounded(root, bad); e == nil {
			t.Fatal(bad)
		}
	}
	if jsRunMaxSourceBytes != 2000*512*1024 {
		t.Fatal("unexpected source budget")
	}
}
