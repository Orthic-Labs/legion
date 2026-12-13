package audit

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestParseShellPathEvidence(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	raw := json.RawMessage(`{"analysis":{"kind":"scanner","applicablePaths":["a.sh"],"examinedPaths":["a.sh","b.sh"],"sourceDigests":{"a.sh":"` + digest + `"}}}`)
	got, present, err := ParseShellPathEvidence(raw)
	want := ShellPathEvidence{Applicable: []string{"a.sh"}, Examined: []string{"a.sh", "b.sh"}, SourceDigests: map[string]string{"a.sh": digest}}
	if err != nil || !present || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v, %v", got, present, err)
	}
}

func TestParseShellPathEvidenceLegacyAndEmpty(t *testing.T) {
	for _, raw := range []string{`{}`, `{"analysis":{}}`, `{"analysis":{"applicablePaths":[],"examinedPaths":[],"sourceDigests":{}}}`} {
		got, present, err := ParseShellPathEvidence(json.RawMessage(raw))
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if raw == `{}` || raw == `{"analysis":{}}` {
			if present || !reflect.DeepEqual(got, ShellPathEvidence{}) {
				t.Fatalf("legacy %s: %+v, %v", raw, got, present)
			}
		} else if !present || got.SourceDigests == nil {
			t.Fatalf("empty valid %s: %+v, %v", raw, got, present)
		}
	}
}

func TestParseShellPathEvidenceRejectsMalformed(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	cases := []string{
		`{"analysis":{"applicablePaths":[],"examinedPaths":[],"sourceDigests":null}}`,
		`{"analysis":{"applicablePaths":["a.sh","a.sh"],"examinedPaths":[],"sourceDigests":{}}}`,
		`{"analysis":{"applicablePaths":["../a.sh"],"examinedPaths":[],"sourceDigests":{}}}`,
		`{"analysis":{"applicablePaths":[],"examinedPaths":[],"sourceDigests":{"a.sh":"bad"}}}`,
		`{"analysis":{"ApplicablePaths":[],"examinedPaths":[],"sourceDigests":{}}}`,
		`{"analysis":{"applicablePaths":[],"examinedPaths":[],"sourceDigests":{"a.sh":"` + digest + `"},"sourceDigests":{}}}`,
		`{"analysis":{"applicablePaths":[]}}`,
	}
	for _, raw := range cases {
		if _, _, err := ParseShellPathEvidence(json.RawMessage(raw)); err == nil {
			t.Errorf("accepted malformed input %s", raw)
		}
	}
}
