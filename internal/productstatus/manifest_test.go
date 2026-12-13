package productstatus

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadManifestRejectsUnknownFields(t *testing.T) {
	p := filepath.Join(t.TempDir(), "release.json")
	if err := os.WriteFile(p, []byte(`{"releaseVersion":"1.2.3","unexpected":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(p); err == nil {
		t.Fatal("unknown field accepted")
	}
}

func TestFileDigest(t *testing.T) {
	p := filepath.Join(t.TempDir(), "runtime")
	if err := os.WriteFile(p, []byte("runtime"), 0600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte("runtime"))
	got, err := fileDigest(p)
	if err != nil || got != hex.EncodeToString(h[:]) {
		t.Fatalf("digest=%q err=%v", got, err)
	}
}

func TestVerifyBindingRejectsWrongAssetsKind(t *testing.T) {
	m := validManifest(t)
	p := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(p, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	in := BindingInputs{Version: m.ReleaseVersion, Provenance: "release", AssetsKind: "socket", Executable: p, CatalogPath: p, SchemaPath: p, AssetsPath: p}
	if err := verifyBinding(m, in); err == nil || !strings.Contains(err.Error(), "assets kind") {
		t.Fatal("unknown assets kind accepted")
	}
}

func validManifest(t *testing.T) Manifest {
	t.Helper()
	d := stringsDigest("x")
	p, a := runtimeIdentity()
	return Manifest{ReleaseVersion: "1.2.3", Runtime: RuntimeIdentity{Platform: p, Architecture: a, SHA256: d, Provenance: "release"}, CapabilityCatalogSHA256: d, MCPToolSchemaSHA256: d, DeclarativeAssetsSHA256: d, StateSchemaVersion: 1, RightKitAX: RightKitAXIdentity{Version: rightKitAXVersion, SourceCommit: rightKitAXCommit}}
}

func stringsDigest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func TestLoadManifestRejectsUnpinnedAXBeforeBinding(t *testing.T) {
	m := validManifest(t)
	m.RightKitAX.SourceCommit = strings.Repeat("c", 40)
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "release.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(path); err == nil || !strings.Contains(err.Error(), "AX identity") {
		t.Fatalf("expected frozen identity error, got %v", err)
	}
}
