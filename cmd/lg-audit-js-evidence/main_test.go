package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func digestBytes(b []byte) string { s := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(s[:]) }
func b64(b []byte) string         { return base64.StdEncoding.EncodeToString(b) }

func jsFixture(t *testing.T) (input, string) {
	t.Helper()
	source := []byte("const answer: string = 'ok'\n")
	entry := `{"dependencies":[],"digest":` + `"` + digestBytes(source) + `"` + `,"packageScripts":[],"path":"pkg/a.tsx","sourceFile":true,"symbols":[]}`
	pkg := `{"dependencies":[],"digest":null,"packageScripts":[],"path":"pkg/package.json","sourceFile":false,"symbols":[]}`
	entries := entry + "," + pkg
	canonical := []byte(`[1,"repo","gen",[` + entries + `]]`)
	invDigest := digestBytes(canonical)
	inventory := []byte(`{"schemaVersion":1,"repositoryId":"repo","generation":"gen","entries":[` + entries + `],"digest":"` + invDigest + `"}`)
	pin := "sha256:" + strings.Repeat("a", 64)
	exit := 0
	w := input{Inventory: b64(inventory), PackageDir: "pkg", SourceBytes: map[string]string{"pkg/a.tsx": b64(source)}, Linter: "oxlint", PinVersion: "1.2.3", PinDigest: pin, ToolDigest: pin, ConfigDigest: pin, Probe: probeInput{Available: true, HasExit: true, ExitCode: 0, Output: b64([]byte("oxlint 1.2.3\n"))}, ExitCode: &exit, Stdout: b64([]byte(`{"diagnostics":[],"number_of_files":1}`)), MaxFindings: 20}
	return w, invDigest
}

func inputJSON(t *testing.T, in input) []byte {
	t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestValidTSXEvidence(t *testing.T) {
	in, digest := jsFixture(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{"--digest", digest}, bytes.NewReader(inputJSON(t, in)), &stdout, &stderr)
	if code != exitOK || stderr.Len() != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	var got output
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Status == "" || got.CoverageProven || got.ExecutionProven || got.ProvenanceProven || len(got.Gaps) != 0 {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestMissingProbeEvidenceIsNonzeroWithoutInputEcho(t *testing.T) {
	in, digest := jsFixture(t)
	in.Probe = probeInput{}
	var stdout, stderr bytes.Buffer
	code := run([]string{"--digest", digest}, bytes.NewReader(inputJSON(t, in)), &stdout, &stderr)
	if code != exitGaps || stderr.Len() != 0 {
		t.Fatalf("code=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("probe")) || bytes.Contains(stdout.Bytes(), []byte("pkg/a.tsx")) {
		t.Fatalf("unexpected output redaction: %s", stdout.String())
	}
}

func TestUnknownJSONFieldRejected(t *testing.T) {
	in, digest := jsFixture(t)
	raw := append(inputJSON(t, in)[:len(inputJSON(t, in))-1], []byte(`,"secret":"do-not-print"}`)...)
	var stdout, stderr bytes.Buffer
	code := run([]string{"--digest", digest}, bytes.NewReader(raw), &stdout, &stderr)
	if code != exitInvalid || stdout.Len() != 0 || bytes.Contains(stderr.Bytes(), []byte("do-not-print")) {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestRejectAmbiguousInputAndFailedConfiguration(t *testing.T) {
	in, digest := jsFixture(t)
	raw := inputJSON(t, in)
	for _, key := range []string{"exitCode", "ExitCode"} {
		bad := append([]byte("{\""+key+"\":2,"), raw[1:]...)
		if code := run([]string{"--digest", digest}, bytes.NewReader(bad), &bytes.Buffer{}, &bytes.Buffer{}); code != exitInvalid {
			t.Fatalf("%s: %d", key, code)
		}
	}
	in.Stderr = b64([]byte("invalid configuration"))
	if code := run([]string{"--digest", digest}, bytes.NewReader(inputJSON(t, in)), &bytes.Buffer{}, &bytes.Buffer{}); code != exitGaps {
		t.Fatalf("configuration error: %d", code)
	}
}
