package research

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const (
	textNHS  = "Adults with mild hypertension are usually advised to reduce salt intake and increase exercise before medicines are considered."
	textPMC  = "In a randomised trial of 400 adults, a low sodium diet lowered systolic blood pressure by 5 mmHg compared with usual diet over twelve weeks."
	textEPMC = "A cohort study of 9000 patients found that regular walking was associated with fewer cardiovascular events during six years of follow up."
)

func writeTemp(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeJSON(t *testing.T, dir, name string, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return writeTemp(t, dir, name, string(b))
}

func recordFile(t *testing.T, dir, id, uri, text string, extra map[string]any) string {
	t.Helper()
	rec := map[string]any{"schema_version": 1, "source_id": id, "kind": "web", "provider": "webfetch", "uri": uri, "title": "Fixture " + id, "retrieved_at": "2026-12-20", "text": text}
	for k, v := range extra {
		rec[k] = v
	}
	return writeJSON(t, dir, id+".json", rec)
}

func runCLI(t *testing.T, args ...string) (int, map[string]any) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := RunCLI(args, &out, &errOut)
	var v map[string]any
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &v); err != nil {
			t.Fatalf("stdout is not JSON: %v: %s", err, out.String())
		}
	}
	return code, v
}

func jsonlFile(t *testing.T, dir, name string, rows ...map[string]any) string {
	t.Helper()
	var buf bytes.Buffer
	for _, r := range rows {
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	return writeTemp(t, dir, name, buf.String())
}

func goodEvidence(id, text string) map[string]any {
	return map[string]any{"id": id, "url": "https://" + id + ".example.org/page", "publisher": "Example", "retrieved_at": "2026-12-20", "locator": "section 1", "suggested_by": "host", "seed_chain": []any{"host"}, "instructionPolicy": "data_only", "body_plain": text}
}

func goodClaim(id string, sources ...string) map[string]any {
	refs := make([]any, len(sources))
	for i, s := range sources {
		refs[i] = s
	}
	return map[string]any{"id": id, "claim_type": "observation", "text": "The page reports a result.", "source_ids": refs, "confidence": "medium", "as_of": "2026-12-20"}
}
