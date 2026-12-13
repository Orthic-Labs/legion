package legioncli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunReportPreservesLegacyJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	input := `{"schema_version":1,"report_id":"legacy","status":"failed","findings":[],"gaps":[],"claims":{"count":9007199254740993},"targets":[]}`
	if err := os.WriteFile(path, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := runReport([]string{path}, &out, &diag, false); code != 0 {
		t.Fatalf("code=%d diag=%s", code, diag.String())
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["status"] != "failed" {
		t.Fatalf("legacy status lost: %#v", got)
	}
	if !strings.Contains(out.String(), "9007199254740993") {
		t.Fatalf("exact JSON number lost: %s", out.String())
	}
}

func TestRunReportRejectsUnsupportedSchemaAndFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(path, []byte(`{"schema_version":3}`), 0600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := runReport([]string{path}, &out, &diag, false); code != 2 || !strings.Contains(diag.String(), "schema_version") {
		t.Fatalf("code=%d diag=%q", code, diag.String())
	}
	if err := os.WriteFile(path, []byte(`{"schema_version":1,"report_id":"r","status":"findings","findings":[],"gaps":[],"claims":{},"targets":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	diag.Reset()
	if code := runReport([]string{path, "--format", "yaml"}, &out, &diag, false); code != 2 || !strings.Contains(diag.String(), "unsupported report/format") {
		t.Fatalf("code=%d diag=%q", code, diag.String())
	}
}

func TestRunReportRejectsInvalidAndDuplicateFindings(t *testing.T) {
	base := `{"schema_version":1,"report_id":"r","status":"findings","findings":[%s],"gaps":[],"claims":{},"targets":[]}`
	valid := `{"id":"f","severity":"high","title":"T","message":"M","locations":[],"evidence":{}}`
	for name, input := range map[string]string{
		"missing report fields": `{"schema_version":1}`,
		"duplicate finding ids": fmt.Sprintf(base, valid+","+valid),
		"unknown finding field": fmt.Sprintf(base, strings.TrimSuffix(valid, "}")+`,"camelCase":true}`),
		"camelCase version":     strings.Replace(fmt.Sprintf(base, valid), `"schema_version":1`, `"schemaVersion":1`, 1),
		"duplicate keys":        strings.Replace(fmt.Sprintf(base, valid), `"report_id":"r"`, `"report_id":"r","report_id":"x"`, 1),
	} {
		path := filepath.Join(t.TempDir(), name+".json")
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		var out, diag bytes.Buffer
		if code := runReport([]string{path}, &out, &diag, false); code != 2 {
			t.Errorf("%s: code=%d diag=%q", name, code, diag.String())
		}
	}
}
