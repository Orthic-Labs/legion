package legioncli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplayComparisonIgnoresVolatileAndUnorderedFields(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	left := `{"timestamp":"one","findings":[{"id":"b"},{"id":"a"}],"value":1}`
	right := `{"timestamp":"two","findings":[{"id":"a"},{"id":"b"}],"value":1}`
	for _, dir := range []string{root, other} {
		if err := os.WriteFile(filepath.Join(dir, "report.json"), []byte(left), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(other, "report.json"), []byte(right), 0600); err != nil {
		t.Fatal(err)
	}
	got := replayComparison(root, other)
	if got["status"] != "equivalent" {
		t.Fatalf("status = %v, want equivalent", got["status"])
	}
}

func TestReplayComparisonReportsPreciseDifference(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	for _, item := range []struct{ dir, value string }{{root, `{"verdict":"pass"}`}, {other, `{"verdict":"fail"}`}} {
		if err := os.WriteFile(filepath.Join(item.dir, "report.json"), []byte(item.value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got := replayComparison(root, other)
	if got["status"] != "differs" {
		t.Fatalf("status = %v, want differs", got["status"])
	}
	if !strings.Contains(strings.Join(got["differences"].([]string), ","), "/verdict") {
		t.Fatalf("differences = %v", got["differences"])
	}
}

func TestReplayComparisonRefusesInvalidArtifact(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "report.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	got := replayComparison(root, other)
	if got["status"] != "unverifiable" {
		t.Fatalf("status = %v, want unverifiable", got["status"])
	}
}
