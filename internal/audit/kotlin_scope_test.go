package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func kotlinScopeInventory(t *testing.T, entries []inventoryEntryDoc) ([]byte, string) {
	t.Helper()
	for i := range entries {
		if entries[i].Symbols == nil {
			entries[i].Symbols = []string{}
		}
		if entries[i].Dependencies == nil {
			entries[i].Dependencies = []string{}
		}
		if entries[i].PackageScripts == nil {
			entries[i].PackageScripts = []string{}
		}
	}
	doc := inventoryDoc{RepositoryID: "repo", Generation: "g1", Entries: entries}
	sum := sha256.Sum256(canonicalInventoryTuple(&doc))
	doc.Digest = "sha256:" + hex.EncodeToString(sum[:])
	raw, err := json.Marshal(map[string]any{
		"schemaVersion": 1, "repositoryId": doc.RepositoryID, "generation": doc.Generation,
		"entries": doc.Entries, "digest": doc.Digest,
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw, doc.Digest
}

func TestKotlinScopeMapsPathsAndDigestsWithoutSynthesis(t *testing.T) {
	good := "sha256:" + strings.Repeat("a", 64)
	sha1 := "sha1:" + strings.Repeat("b", 40)
	inv, digest := kotlinScopeInventory(t, []inventoryEntryDoc{
		{Path: "a/A.kt", Digest: &good},
		{Path: "b/B.kt", Digest: &sha1},
		{Path: "c/C.kt"},
		{Path: "d/D.kts", Digest: &good},
	})
	scope, err := KotlinScopeFor(inv, digest)
	if err != nil {
		t.Fatal(err)
	}
	if !scope.DigestVerified || scope.RepositoryID != "repo" || scope.Generation != "g1" || scope.InventoryDigest != digest {
		t.Fatalf("scope header: %+v", scope)
	}
	want := []KotlinEntry{{"a/A.kt", good}, {"b/B.kt", sha1}, {"c/C.kt", ""}, {"d/D.kts", good}}
	if len(scope.Entries) != len(want) {
		t.Fatalf("entries: %+v", scope.Entries)
	}
	for i, w := range want {
		if scope.Entries[i] != w {
			t.Fatalf("entry %d: got %+v want %+v", i, scope.Entries[i], w)
		}
	}

	pin := KotlinToolPin{DetektVersion: KotlinPinnedDetektVersion, DistributionDigest: good, JDKVersion: "17", KotlinLanguageVersion: "1.9", JVMTarget: "17"}
	_, res, err := PlanKotlinSourceFromInventory(inv, digest, pin, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Runnable || res.TypedPlanReady() {
		t.Fatalf("unsealed entries must block and never be typed: %+v", res)
	}
	joined := strings.Join(res.Gaps, "|")
	for _, g := range []string{"detekt-scanned-file-unsealed:b/B.kt", "detekt-scanned-file-unsealed:c/C.kt", "detekt-unsupported-syntax:d/D.kts"} {
		if !strings.Contains(joined, g) {
			t.Fatalf("missing gap %s in %v", g, res.Gaps)
		}
	}
}

func TestKotlinScopeRejectsDigestMismatch(t *testing.T) {
	inv, digest := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "A.kt"}})
	wrong := "sha256:" + strings.Repeat("0", 64)
	if wrong == digest {
		t.Fatal("fixture collision")
	}
	scope, err := KotlinScopeFor(inv, wrong)
	if !errors.Is(err, ErrInventoryDigest) || scope.DigestVerified || len(scope.Entries) != 0 {
		t.Fatalf("want digest error and zero scope, got %v %+v", err, scope)
	}
	if _, err := KotlinScopeFor([]byte(`{}`), digest); err == nil {
		t.Fatal("malformed inventory must fail")
	}
}
