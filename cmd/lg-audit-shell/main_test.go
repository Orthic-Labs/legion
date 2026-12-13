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

const entryFmt = `{"dependencies":[],"digest":null,"packageScripts":[],"path":%q,"sourceFile":true,"symbols":[]}`

func inventoryFor(paths ...string) ([]byte, string) {
	var entries []string
	for _, p := range paths {
		entries = append(entries, strings.Replace(entryFmt, "%q", `"`+p+`"`, 1))
	}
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

func TestCandidatesAndReportRemainIndependent(t *testing.T) {
	dir := t.TempDir()
	inv, digest := inventoryFor("a.sh")
	items := "[" + candidate(`"a.sh"`, "3", `"SC2086"`, "0", goodRaw) + "]"
	code, stdout, stderr := exec("--inventory", write(t, dir, "inv", inv), "--digest", digest,
		"--report", write(t, dir, "report", []byte("[]")), "--candidates", write(t, dir, "items", []byte(items)))
	var got output
	if code != 0 || stderr != "" || json.Unmarshal([]byte(stdout), &got) != nil ||
		got.Coverage != "unknown" || !got.Report.Supplied || got.Report.Records != 0 ||
		got.RawPairs["extra"] != 1 || got.Candidates == nil || got.Candidates.Matched != 1 || strings.Contains(stdout, "a.sh") {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
}

func TestValidInventoryNoReport(t *testing.T) {
	dir := t.TempDir()
	inv, digest := inventoryFor("a.sh", "b.go", "c.bash")
	code, stdout, stderr := exec("--inventory", write(t, dir, "inv.json", inv), "--digest", digest)
	if code != 0 || stderr != "" {
		t.Fatalf("code %d stderr %q", code, stderr)
	}
	var got output
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	if got.Coverage != "unknown" || !got.DigestVerified || got.SelectedPaths != 2 || got.Report.Supplied {
		t.Fatalf("unexpected output %+v", got)
	}
	if strings.Contains(stdout, "a.sh") || strings.Contains(stdout, `"repo"`) {
		t.Fatalf("output leaks inventory data: %s", stdout)
	}
}

func TestReportCountsOnly(t *testing.T) {
	dir := t.TempDir()
	inv, digest := inventoryFor("a.sh", "b.go")
	report := `[{"file":"a.sh","line":3,"code":2086,"level":"info","message":"SECRET-MESSAGE"},` +
		`{"file":"b.go","line":1,"code":1,"message":"x"},"junk"]`
	code, stdout, stderr := exec(
		"--inventory", write(t, dir, "inv.json", inv), "--digest", digest,
		"--report", write(t, dir, "report.json", []byte(report)),
	)
	if code != 0 || stderr != "" {
		t.Fatalf("code %d stderr %q", code, stderr)
	}
	var got output
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	want := reportCounts{Supplied: true, Records: 3, Resolved: 1, Unresolved: 2}
	if got.Report != want || got.Coverage != "unknown" {
		t.Fatalf("unexpected output %+v", got)
	}
	if strings.Contains(stdout, "SECRET-MESSAGE") || strings.Contains(stdout, "a.sh") {
		t.Fatalf("output leaks report data: %s", stdout)
	}
}

func TestEmptyReportIsNotCoverage(t *testing.T) {
	dir := t.TempDir()
	inv, digest := inventoryFor("a.sh")
	code, stdout, _ := exec(
		"--inventory", write(t, dir, "inv.json", inv), "--digest", digest,
		"--report", write(t, dir, "report.json", []byte("[]")),
	)
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	var got output
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	if got.Coverage != "unknown" || got.Report.Records != 0 || !strings.Contains(got.Claim, "no PASS verdict") {
		t.Fatalf("empty report must not read as coverage: %+v", got)
	}
}

func TestDigestMismatch(t *testing.T) {
	dir := t.TempDir()
	inv, _ := inventoryFor("a.sh")
	bad := "sha256:" + strings.Repeat("0", 64)
	code, stdout, stderr := exec("--inventory", write(t, dir, "inv.json", inv), "--digest", bad)
	if code != 2 || stdout != "" || !strings.Contains(stderr, "inventory digest mismatch") {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
	if strings.Contains(stderr, bad) || strings.Contains(stderr, dir) {
		t.Fatalf("stderr leaks input: %q", stderr)
	}
}

func TestMalformedInventory(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{
		"truncated": `{"schemaVersion":1`,
		"array":     `[]`,
		"empty":     ``,
	} {
		code, stdout, stderr := exec("--inventory", write(t, dir, name+".json", []byte(data)), "--digest", "sha256:"+strings.Repeat("0", 64))
		if code != 2 || stdout != "" || !strings.Contains(stderr, "shell scope inventory invalid") {
			t.Fatalf("%s: code %d stdout %q stderr %q", name, code, stdout, stderr)
		}
	}
}

func TestMalformedReport(t *testing.T) {
	dir := t.TempDir()
	inv, digest := inventoryFor("a.sh")
	invPath := write(t, dir, "inv.json", inv)
	for name, data := range map[string]string{
		"object":   `{"file":"a.sh"}`,
		"empty":    ``,
		"trailing": `[] []`,
		"partial":  `[{"file":`,
	} {
		code, stdout, stderr := exec("--inventory", invPath, "--digest", digest, "--report", write(t, dir, name+".json", []byte(data)))
		if code != 2 || stdout != "" || !strings.Contains(stderr, "shell report invalid") {
			t.Fatalf("%s: code %d stdout %q stderr %q", name, code, stdout, stderr)
		}
		if strings.Contains(stderr, "a.sh") {
			t.Fatalf("%s: stderr leaks report data: %q", name, stderr)
		}
	}
}

func TestArgumentAndFileErrors(t *testing.T) {
	dir := t.TempDir()
	inv, digest := inventoryFor("a.sh")
	invPath := write(t, dir, "inv.json", inv)
	for _, args := range [][]string{
		nil,
		{"--inventory", invPath},
		{"--digest", digest},
		{"--inventory", invPath, "--digest", digest, "extra"},
		{"--inventory", invPath, "--digest", digest, "--unknown"},
	} {
		if code, stdout, _ := exec(args...); code != 2 || stdout != "" {
			t.Fatalf("args %q: code %d stdout %q", args, code, stdout)
		}
	}
	missing := filepath.Join(dir, "nope-secret.json")
	code, stdout, stderr := exec("--inventory", missing, "--digest", digest)
	if code != 2 || stdout != "" || strings.Contains(stderr, "nope-secret") {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = exec("--inventory", invPath, "--digest", digest, "--report", missing)
	if code != 2 || stdout != "" || strings.Contains(stderr, "nope-secret") {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
}

func TestHelp(t *testing.T) {
	if code, stdout, _ := exec("--help"); code != 0 || !strings.Contains(stdout, "Coverage is always unknown") {
		t.Fatalf("code %d stdout %q", code, stdout)
	}
}

func TestRawPairComparisonWithholdsRecords(t *testing.T) {
	dir := t.TempDir()
	inv, digest := inventoryFor("a.sh")
	items := "[" + candidate(`"a.sh"`, "3", `"SC2086"`, "0", goodRaw) + "]"
	for _, tc := range []struct{ raw, status string }{{goodRaw, "match"}, {strings.Replace(goodRaw, `"m"`, `"PRIVATE"`, 1), "different"}} {
		code, out, errout := exec("--inventory", write(t, dir, "inv", inv), "--digest", digest, "--report", write(t, dir, "report", []byte("["+tc.raw+"]")), "--candidates", write(t, dir, "items", []byte(items)))
		var got output
		if code != 0 || errout != "" || json.Unmarshal([]byte(out), &got) != nil || got.RawPairs[tc.status] != 1 || got.Coverage != "unknown" || strings.Contains(out, "PRIVATE") {
			t.Fatalf("%s code=%d stdout=%s stderr=%s", tc.status, code, out, errout)
		}
	}
}
