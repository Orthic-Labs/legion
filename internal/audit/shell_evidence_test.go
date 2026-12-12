package audit

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCompareShellAnchor(t *testing.T) {
	const good = `{"file":"./a.sh","line":3,"code":2086,"message":"m","level":"info"}`
	sel := []string{"a.sh"}
	tests := []struct {
		name   string
		anchor ShellAnchor
		status string
		want   []string
	}{
		{"match", ShellAnchor{"a.sh", 3, "SC2086", 4, json.RawMessage(good)}, ShellEvidenceMatch, nil},
		{"path differs", ShellAnchor{"b.sh", 3, "SC2086", 0, json.RawMessage(good)}, ShellEvidenceMismatch, []string{ShellMismatchPath}},
		{"line and rule differ", ShellAnchor{"a.sh", 4, "SC1", 0, json.RawMessage(good)}, ShellEvidenceMismatch, []string{ShellMismatchLine, ShellMismatchRule}},
		{"negative ordinal", ShellAnchor{"a.sh", 3, "SC2086", -1, json.RawMessage(good)}, ShellEvidenceMismatch, []string{ShellMismatchOrdinal}},
		{"empty raw", ShellAnchor{"a.sh", 3, "SC2086", 0, nil}, ShellEvidenceMismatch, []string{ShellMismatchRaw}},
		{"invalid raw", ShellAnchor{"a.sh", 3, "SC2086", 0, json.RawMessage(`{`)}, ShellEvidenceMismatch, []string{ShellMismatchRaw}},
		{"unselected path stays unresolved", ShellAnchor{"c.sh", 3, "SC2086", 0, json.RawMessage(`{"file":"c.sh","line":3,"code":2086,"message":"m"}`)}, ShellEvidenceUnresolved, nil},
		{"unsafe path with persisted path", ShellAnchor{"x", 3, "SC2086", 0, json.RawMessage(`{"file":"../x","line":3,"code":2086,"message":"m"}`)}, ShellEvidenceMismatch, []string{ShellMismatchNoPath}},
		{"missing code is unknown rule", ShellAnchor{"a.sh", 3, "shellcheck.unknown", 0, json.RawMessage(`{"file":"a.sh","line":3,"message":"m"}`)}, ShellEvidenceUnresolved, nil},
		{"non-object raw stays unresolved", ShellAnchor{"", 0, "shellcheck.unknown", 0, json.RawMessage(`7`)}, ShellEvidenceUnresolved, nil},
		{"null path with raw path", ShellAnchor{"", 0, "shellcheck.unknown", 2, json.RawMessage(`{"file":"a.sh"}`)}, ShellEvidenceMismatch, []string{ShellMismatchPath}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CompareShellAnchor(tc.anchor, sel)
			if got.Status != tc.status || !reflect.DeepEqual(got.Mismatches, tc.want) {
				t.Fatalf("status %q mismatches %v, want %q %v", got.Status, got.Mismatches, tc.status, tc.want)
			}
			if len(tc.anchor.Raw) > 0 && got.Record.Ordinal != tc.anchor.Ordinal {
				t.Fatalf("record ordinal %d", got.Record.Ordinal)
			}
		})
	}
}
