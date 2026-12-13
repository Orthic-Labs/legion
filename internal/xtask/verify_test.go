package xtask

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestManifestRejectsEscape(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "x")
	os.WriteFile(p, []byte("x"), 0600)
	h := sha256.Sum256([]byte("x"))
	m := map[string]any{"schemaVersion": 1, "kind": "legion-release-manifest", "version": "1", "sourceRevision": "r", "artifacts": []any{map[string]any{"path": "../x", "digest": hex.EncodeToString(h[:])}}}
	b, _ := json.Marshal(m)
	mp := filepath.Join(d, "manifest.json")
	os.WriteFile(mp, b, 0600)
	r, _ := VerifyManifest(mp, d)
	if r.Valid {
		t.Fatal("escape accepted")
	}
}
func TestOfflineRejectsEscape(t *testing.T) {
	if VerifyOfflineDistribution(t.TempDir(), []string{"../x"}) == nil {
		t.Fatal("escape accepted")
	}
}

func TestManifestRejectsChannelArtifactDecisionDrift(t *testing.T) {
	d := t.TempDir()
	m := map[string]any{
		"schemaVersion":  1,
		"kind":           "legion-release-manifest",
		"version":        "1",
		"sourceRevision": "r",
		"artifacts":      []any{map[string]any{"path": "artifact", "digest": "bad"}},
		"channels":       []any{map[string]any{"id": "stable", "artifacts": []any{}}},
	}
	b, _ := json.Marshal(m)
	mp := filepath.Join(d, "manifest.json")
	if err := os.WriteFile(mp, b, 0600); err != nil {
		t.Fatal(err)
	}
	r, err := VerifyManifest(mp, d)
	if err != nil {
		t.Fatal(err)
	}
	for _, issue := range r.Issues {
		if issue.Artifact == "stable" && issue.Issue == "artifact-decision-missing" {
			return
		}
	}
	t.Fatal("channel artifact decision drift accepted")
}

func TestManifestResultIncludesManifestPath(t *testing.T) {
	d := t.TempDir()
	m := map[string]any{"schemaVersion": 1, "kind": "legion-release-manifest", "version": "1", "sourceRevision": "r"}
	b, _ := json.Marshal(m)
	mp := filepath.Join(d, "manifest.json")
	if err := os.WriteFile(mp, b, 0600); err != nil {
		t.Fatal(err)
	}
	r, err := VerifyManifest(mp, d)
	if err != nil {
		t.Fatal(err)
	}
	if r.Manifest != mp {
		t.Fatalf("manifest path = %q, want %q", r.Manifest, mp)
	}
}
