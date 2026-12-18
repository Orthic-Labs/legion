package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
