package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func TestParseArgsDocumentedPositionalForm(t *testing.T) {
	d, p, ok := parseArgs([]string{"run", "--provider", shellProvider}, &bytes.Buffer{}, &bytes.Buffer{})
	if !ok || d != "run" || p != shellProvider {
		t.Fatalf("got %q %q %v", d, p, ok)
	}
}

func TestHelpExitsZero(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"--help"}, &out, &bytes.Buffer{}); code != 0 || !strings.Contains(out.String(), "Usage:") {
		t.Fatalf("code=%d out=%q", code, out.String())
	}
}
func TestUnsupportedProviderRejected(t *testing.T) {
	var e bytes.Buffer
	if _, _, ok := parseArgs([]string{"run", "--provider", "other"}, &bytes.Buffer{}, &e); ok || !strings.Contains(e.String(), "unsupported") {
		t.Fatal("unsupported provider accepted")
	}
}
func TestRunHistoricalIncompleteIsNotMatch(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "inventory.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if e := os.WriteFile(filepath.Join(d, "plan.json"), []byte(`{"schemaVersion":1}`), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(d, "report.json"), []byte(`{"schemaVersion":4,"audit_status":"incomplete"}`), 0600); e != nil {
		t.Fatal(e)
	}
	var o, er bytes.Buffer
	if c := run([]string{d, "--provider", shellProvider}, &o, &er); c != 2 || strings.Contains(o.String(), `"MATCH"`) {
		t.Fatalf("code=%d out=%s", c, o.String())
	}
}
func TestRunRejectsSymlinkedHistoricalInput(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "inventory.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(d, "target.json")
	_ = os.WriteFile(target, []byte(`{}`), 0600)
	if e := os.Symlink(target, filepath.Join(d, "plan.json")); e != nil {
		t.Skip("symlinks unavailable")
	}
	_ = os.WriteFile(filepath.Join(d, "report.json"), []byte(`{}`), 0600)
	var o bytes.Buffer
	if c := run([]string{d, "--provider", shellProvider}, &o, &bytes.Buffer{}); c != 2 {
		t.Fatalf("code=%d", c)
	}
}

func TestRunRequiresIndependentInventory(t *testing.T) {
	d := t.TempDir()
	_ = os.WriteFile(filepath.Join(d, "plan.json"), []byte(`{"schemaVersion":1}`), 0600)
	_ = os.WriteFile(filepath.Join(d, "report.json"), []byte(`{"schemaVersion":4}`), 0600)
	var out bytes.Buffer
	if code := run([]string{d, "--provider", shellProvider}, &out, &bytes.Buffer{}); code != 2 || strings.Contains(out.String(), d) || strings.Contains(out.String(), `"MATCH"`) {
		t.Fatalf("code=%d out=%s", code, out.String())
	}
}

func TestUnknownDoesNotExposeDataOrInventCounts(t *testing.T) {
	d := t.TempDir()
	for _, name := range []string{"inventory.json", "plan.json", "report.json"} {
		if err := os.WriteFile(filepath.Join(d, name), []byte("private-input-marker"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if run([]string{d, "--provider", shellProvider}, &out, &bytes.Buffer{}) != 2 {
		t.Fatal("expected UNKNOWN")
	}
	var r comparison
	if json.Unmarshal(out.Bytes(), &r) != nil || r.Status != "UNKNOWN" || len(r.Input) != 3 || r.Observed.Examined != nil || r.Expected.Applicable != nil || strings.Contains(out.String(), "private-input-marker") || strings.Contains(out.String(), filepath.Base(d)+"/") {
		t.Fatal(out.String())
	}
}

func TestReportContradictionsDistinguishUnprovenCoverage(t *testing.T) {
	c := audit.ShellCandidateComparison{Unresolved: 1}
	b := audit.ShellBatchObservation{MissingPaths: []string{"a.sh"}}
	if reportDiffers(c, 0, 0, b, 1, 1) {
		t.Fatal("unproven coverage treated as contradiction")
	}
	b.DuplicatePaths = []string{"a.sh"}
	if !reportDiffers(c, 0, 0, b, 1, 1) {
		t.Fatal("duplicate batch path ignored")
	}
}

func TestFingerprintListSortsAndRedactsPaths(t *testing.T) {
	secrets := []string{"reports/customer-token.sh", "scripts/private-key.sh", "reports/customer-token.sh"}
	got := fingerprintList(secrets)
	if !sort.StringsAreSorted(got) {
		t.Fatalf("fingerprints not sorted: %v", got)
	}
	if len(got) != len(secrets) {
		t.Fatalf("got %d fingerprints, want %d", len(got), len(secrets))
	}
	for _, secret := range secrets {
		if strings.Contains(strings.Join(got, "\n"), secret) {
			t.Fatalf("raw path leaked in fingerprints: %q", secret)
		}
	}
}

func TestWriteJSONReportsOnlyRedactedPathDifferences(t *testing.T) {
	secret := "customer=alice&token=top-secret.sh"
	var out bytes.Buffer
	writeJSON(&out, comparison{
		PathDifferences: map[string][]string{"missingExamined": fingerprintList([]string{secret})},
		Unexamined:      fingerprintList([]string{secret}),
		Missing:         fingerprintList([]string{secret}),
		Status:          "DIFFERENCE",
	})
	if !json.Valid(out.Bytes()) {
		t.Fatalf("invalid JSON: %s", out.String())
	}
	if strings.Contains(out.String(), secret) || strings.Contains(out.String(), "top-secret") {
		t.Fatalf("raw path or secret leaked in JSON: %s", out.String())
	}
	var got comparison
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.PathDifferences["missingExamined"][0] != fingerprint(secret) {
		t.Fatalf("path difference was not fingerprinted: %v", got.PathDifferences)
	}
}
