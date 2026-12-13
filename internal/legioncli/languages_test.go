package legioncli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLanguagesManifestDetectionAndProviderCoverage(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"dependencies":{"typescript":"1","react":"1","next":"1","@tauri-apps/api":"1"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Cargo.toml"), []byte(`[dependencies.tauri]`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := languages(root)
	if err != nil {
		t.Fatal(err)
	}
	rows := got["languages"].([]any)
	want := []string{"language.rust", "language.javascript", "language.typescript", "framework.react", "framework.next", "framework.tauri"}
	if len(rows) != len(want) {
		t.Fatalf("detected %d rows, want %d", len(rows), len(want))
	}
	for i, row := range rows {
		actual := row.(map[string]any)
		if actual["id"] != want[i] || actual["qualification"] != "unproven" {
			t.Fatalf("unexpected row %d: %v", i, actual)
		}
	}
	if got["scan"].(map[string]any)["entriesSeen"] != 2 {
		t.Fatalf("unexpected scan: %#v", got["scan"])
	}
}

func TestLanguagesSkipsFixturesAndReportsLimits(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "fixtures"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "fixtures", "package.json"), []byte(`{"dependencies":{"react":"1"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := languages(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got["languages"].([]any)) != 0 {
		t.Fatalf("fixture was detected: %#v", got["languages"])
	}
}
