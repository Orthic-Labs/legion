package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestRunWheelIntegrationValidatesRealArtifactAndFlags(t *testing.T) {
	outDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	source := []byte("from demo import answer\n")
	sourceSum := sha256.Sum256(source)
	sourceDigest := "sha256:" + hex.EncodeToString(sourceSum[:])
	wheel := integrationWheel(t)
	wheelPath := filepath.Join(outDir, "demo_package-1.2-py3-none-any.whl")
	if err := os.WriteFile(wheelPath, wheel, 0600); err != nil {
		t.Fatal(err)
	}
	artifactSum := sha256.Sum256(wheel)
	artifactDigest := "sha256:" + hex.EncodeToString(artifactSum[:])
	reportPath := filepath.Join(t.TempDir(), "report.json")
	report := map[string]any{
		"schema": "legion-python-wheel/1", "path": wheelPath, "digest": artifactDigest,
		"bytes": len(wheel), "name": "Demo_Package", "version": "1.2", "sourceDigest": sourceDigest,
		"files": map[string]string{
			"demo_package.py":                     integrationWheelDigest([]byte("answer = 42\n")),
			"demo_package-1.2.dist-info/METADATA": integrationWheelDigest([]byte("Metadata-Version: 2.1\nName: demo-package\nVersion: 1.2\n\n")),
			"demo_package-1.2.dist-info/WHEEL":    integrationWheelDigest([]byte("Wheel-Version: 1.0\nTag: py3-none-any\n\n")),
			"demo_package-1.2.dist-info/RECORD":   integrationWheelDigest(integrationRecord(t, wheel)),
		},
	}
	reportBytes, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reportPath, reportBytes, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--expected-source-digest", sourceDigest, "--package-name", "demo.package", "--package-version", "1.2", "--output-dir", outDir, "--report-file", reportPath}
	var stdout, stderr bytes.Buffer
	if got := run(append([]string{"wheel"}, args...), &stdout, &stderr); got != exitOK {
		t.Fatalf("valid wheel exit=%d stderr=%q", got, stderr.String())
	}
	var result wheelResultJSON
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SchemaVersion != 1 || result.Kind != kindName+"/wheel" || result.Claim != wheelClaimText || result.Status != "ok" || result.PackageName != "demo.package" || result.PackageVersion != "1.2" || result.ArtifactDigest != artifactDigest || result.ArtifactBytes != uint64(len(wheel)) || result.ExecutionProven || result.CoverageProven {
		t.Fatalf("unexpected wheel output: %+v", result)
	}

	badPackage := append([]string(nil), args...)
	badPackage[3] = "other"
	if got := run(append([]string{"wheel"}, badPackage...), &bytes.Buffer{}, &bytes.Buffer{}); got != exitInvalid {
		t.Fatalf("mismatched package exit=%d", got)
	}
	badReportBytes := bytes.Replace(reportBytes, []byte(sourceDigest), []byte("sha256:"+strings.Repeat("0", 64)), 1)
	if err := os.WriteFile(reportPath, badReportBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if got := run(append([]string{"wheel"}, args...), &bytes.Buffer{}, &bytes.Buffer{}); got != exitInvalid {
		t.Fatalf("mismatched report exit=%d", got)
	}
	if err := os.WriteFile(reportPath, reportBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wheelPath, append(wheel, 'x'), 0600); err != nil {
		t.Fatal(err)
	}
	if got := run(append([]string{"wheel"}, args...), &bytes.Buffer{}, &bytes.Buffer{}); got != exitInvalid {
		t.Fatalf("mismatched artifact exit=%d", got)
	}
}

func integrationWheel(t *testing.T) []byte {
	t.Helper()
	files := map[string][]byte{
		"demo_package.py":                     []byte("answer = 42\n"),
		"demo_package-1.2.dist-info/METADATA": []byte("Metadata-Version: 2.1\nName: demo-package\nVersion: 1.2\n\n"),
		"demo_package-1.2.dist-info/WHEEL":    []byte("Wheel-Version: 1.0\nTag: py3-none-any\n\n"),
	}
	var record strings.Builder
	for name, data := range files {
		sum := sha256.Sum256(data)
		record.WriteString(name + ",sha256=" + base64.RawURLEncoding.EncodeToString(sum[:]) + "," + strconv.Itoa(len(data)) + "\n")
	}
	record.WriteString("demo_package-1.2.dist-info/RECORD,,\n")
	files["demo_package-1.2.dist-info/RECORD"] = []byte(record.String())
	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	for name, data := range files {
		entry, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func integrationRecord(t *testing.T, data []byte) []byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range reader.File {
		if strings.HasSuffix(file.Name, "/RECORD") {
			body, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			result, err := io.ReadAll(body)
			body.Close()
			if err != nil {
				t.Fatal(err)
			}
			return result
		}
	}
	t.Fatal("wheel RECORD missing")
	return nil
}

func integrationWheelDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}
