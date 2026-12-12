package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var sealed = "sha256:" + strings.Repeat("a", 64)

func entry(path, digest string) string {
	d := "null"
	if digest != "" {
		d = `"` + digest + `"`
	}
	return `{"dependencies":[],"digest":` + d + `,"packageScripts":[],"path":"` + path + `","sourceFile":true,"symbols":[]}`
}

func inventoryFor(entries ...string) ([]byte, string) {
	list := strings.Join(entries, ",")
	sum := sha256.Sum256([]byte(`[1,"repo","gen",[` + list + `]]`))
	digest := "sha256:" + hex.EncodeToString(sum[:])
	doc := `{"schemaVersion":1,"repositoryId":"repo","generation":"gen","entries":[` + list + `],"digest":"` + digest + `"}`
	return []byte(doc), digest
}

func write(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func exec(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestCountsOnlyAndUnknown(t *testing.T) {
	dir := t.TempDir()
	inv, digest := inventoryFor(
		entry("SecretA.kt", sealed),
		entry("b.kts", "sha1:"+strings.Repeat("a", 40)),
		entry("c.go", ""),
		entry("d.kt", "sha256:"+strings.Repeat("A", 64)),
	)
	code, stdout, stderr := exec("--inventory", write(t, dir, "inv.json", inv), "--digest", digest)
	var got output
	if code != 0 || stderr != "" || json.Unmarshal([]byte(stdout), &got) != nil {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
	if got.Coverage != "unknown" || !got.DigestVerified || got.Entries != 4 || got.SealedDigests != 1 || got.UnsealedPaths != 3 {
		t.Fatalf("unexpected output %+v", got)
	}
	if strings.Contains(stdout, "SecretA") || strings.Contains(stdout, "repo") || strings.Contains(stdout, "PASS\"") ||
		!strings.Contains(got.Claim, "no PASS verdict") {
		t.Fatalf("bad output: %s", stdout)
	}
}

func TestDigestMismatch(t *testing.T) {
	dir := t.TempDir()
	inv, _ := inventoryFor(entry("a.kt", sealed))
	bad := "sha256:" + strings.Repeat("0", 64)
	code, stdout, stderr := exec("--inventory", write(t, dir, "inv.json", inv), "--digest", bad)
	if code != 2 || stdout != "" || !strings.Contains(stderr, "inventory digest mismatch") ||
		strings.Contains(stderr, bad) || strings.Contains(stderr, dir) {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
}

func TestMalformedInventory(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{"truncated": `{"schemaVersion":1`, "array": `[]`, "empty": ``} {
		code, stdout, stderr := exec("--inventory", write(t, dir, name, []byte(data)), "--digest", "sha256:"+strings.Repeat("0", 64))
		if code != 2 || stdout != "" || !strings.Contains(stderr, "shell scope inventory invalid") {
			t.Fatalf("%s: code %d stdout %q stderr %q", name, code, stdout, stderr)
		}
	}
}

func TestArgumentAndFileErrors(t *testing.T) {
	dir := t.TempDir()
	inv, digest := inventoryFor(entry("a.kt", sealed))
	invPath := write(t, dir, "inv.json", inv)
	for _, args := range [][]string{
		nil,
		{"--inventory", invPath},
		{"--digest", digest},
		{"--inventory", invPath, "--digest", digest, "extra"},
		{"--inventory", invPath, "--digest", digest, "--report", "x"},
	} {
		if code, stdout, _ := exec(args...); code != 2 || stdout != "" {
			t.Fatalf("args %q: code %d stdout %q", args, code, stdout)
		}
	}
	code, stdout, stderr := exec("--inventory", filepath.Join(dir, "nope-secret.json"), "--digest", digest)
	if code != 2 || stdout != "" || strings.Contains(stderr, "nope-secret") {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
}

func TestHelp(t *testing.T) {
	if code, stdout, _ := exec("--help"); code != 0 || !strings.Contains(stdout, "Coverage is always unknown") {
		t.Fatalf("code %d stdout %q", code, stdout)
	}
}
