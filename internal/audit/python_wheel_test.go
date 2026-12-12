package audit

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
	"testing"
)

func TestParsePythonWheelCompletion(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "demo.whl")
	data := testWheel(t)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	digest := blobContentDigest(data)
	source := blobContentDigest([]byte("source"))
	files := map[string]string{"demo-1.dist-info/METADATA": wheelDigest([]byte("Metadata-Version: 2.1\nName: demo\nVersion: 1\n\n")), "demo-1.dist-info/WHEEL": wheelDigest([]byte("Wheel-Version: 1.0\nTag: py3-none-any\n\n")), "demo.py": wheelDigest([]byte("print('ok')\n"))}
	for _, zf := range mustZipReader(t, data).File {
		if zf.Name == "demo-1.dist-info/RECORD" {
			b, err := zf.Open()
			if err != nil {
				t.Fatal(err)
			}
			record, err := io.ReadAll(b)
			b.Close()
			if err != nil {
				t.Fatal(err)
			}
			files[zf.Name] = wheelDigest(record)
		}
	}
	raw := map[string]any{"schema": "legion-python-wheel/1", "path": path, "digest": digest, "bytes": len(data), "name": "demo", "version": "1", "sourceDigest": source, "files": files}
	report, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParsePythonWheelCompletion(report, source, "1", dir)
	if err != nil || got.ArtifactDigest != digest || got.ArtifactBytes != uint64(len(data)) {
		t.Fatalf("wheel: %+v %v", got, err)
	}
	reject := func(input []byte) {
		t.Helper()
		if _, err := ParsePythonWheelCompletion(input, source, "1", dir); err == nil {
			t.Fatal("accepted malformed completion")
		}
	}
	reject([]byte("{}"))
	reject(append([]byte("{\"name\":\"demo\","), report[1:]...))
	for key, bad := range map[string]any{"sourceDigest": digest, "version": "2", "files": map[string]string{"../escape": source}, "path": filepath.Join(filepath.Dir(dir), "other.whl"), "bytes": 0, "digest": source} {
		prev := raw[key]
		raw[key] = bad
		changed, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		reject(changed)
		raw[key] = prev
	}
	if err := os.WriteFile(path, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	reject(report)
}

func wheelDigest(b []byte) string { h := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(h[:]) }

func mustZipReader(t *testing.T, data []byte) *zip.Reader {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func testWheel(t *testing.T) []byte {
	t.Helper()
	files := map[string][]byte{
		"demo.py":                   []byte("print('ok')\n"),
		"demo-1.dist-info/METADATA": []byte("Metadata-Version: 2.1\nName: demo\nVersion: 1\n\n"),
		"demo-1.dist-info/WHEEL":    []byte("Wheel-Version: 1.0\nTag: py3-none-any\n\n"),
	}
	var record bytes.Buffer
	for name, b := range files {
		h := sha256.Sum256(b)
		record.WriteString(name + ",sha256=" + base64.RawURLEncoding.EncodeToString(h[:]) + "," + strconv.Itoa(len(b)) + "\n")
	}
	record.WriteString("demo-1.dist-info/RECORD,,\n")
	files["demo-1.dist-info/RECORD"] = record.Bytes()
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for name, b := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
