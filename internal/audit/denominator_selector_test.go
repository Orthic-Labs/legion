package audit

import (
	"encoding/json"
	"testing"
)

func TestFrozenPathsValidateCountDigestAndScope(t *testing.T) {
	doc := inventoryDoc{RepositoryID: "r", Generation: "g", Entries: []inventoryEntryDoc{{Path: "a.go", SourceFile: true}, {Path: "b.md"}}}
	for i := range doc.Entries {
		doc.Entries[i].Symbols = []string{}
		doc.Entries[i].Dependencies = []string{}
		doc.Entries[i].PackageScripts = []string{}
	}
	doc.Digest = digestOf(string(canonicalInventoryTuple(&doc)))
	raw := marshalRuntimeJSON(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &doc})
	config := map[string]any{"selector": "always", "denominatorDigest": doc.Digest, "denominatorCount": json.Number("2")}
	paths, err := frozenProviderPaths(raw, doc.Digest, config)
	if err != nil || !paths["a.go"] || !paths["b.md"] {
		t.Fatal(paths, err)
	}
	config["denominatorCount"] = 1
	if _, err := frozenProviderPaths(raw, doc.Digest, config); err == nil {
		t.Fatal("wrong count accepted")
	}
	config["selector"] = map[string]any{"ext": []any{"go"}}
	if _, err := frozenProviderPaths(raw, doc.Digest, config); err == nil {
		t.Fatal("substituted selector accepted")
	}
	config["denominatorDigest"] = digestOf(`["` + doc.Digest + `",{"extensions":["go"],"op":"anyExtension"},[{"dependencies":[],"digest":null,"packageScripts":[],"path":"a.go","sourceFile":true,"symbols":[]}]]`)
	paths, err = frozenProviderPaths(raw, doc.Digest, config)
	if err != nil || !paths["a.go"] || paths["b.md"] {
		t.Fatal(paths, err)
	}
}
func TestInventoryGlobUsesLiteralBracketsAndByteWildcards(t *testing.T) {
	for _, tc := range []struct {
		pattern, path string
		match         bool
	}{{"**/*.go", "file.go", true}, {"a/**/b", "a/x/y/b", true}, {"[a]", "a", false}, {"?.go", "\u00e9.go", false}, {"??.go", "\u00e9.go", true}, {"*", "x/y", false}} {
		if denominatorGlob(tc.pattern, tc.path) != tc.match {
			t.Fatal(tc)
		}
	}
}

func TestConfirmedFindingUsesOnlyFrozenPaths(t *testing.T) {
	es := []inventoryEntryDoc{{Path: "a"}, {Path: "b"}}
	for _, paths := range [][]any{{}, {"./a"}} {
		selected, err := denominatorEval(es, map[string]any{"op": "confirmedSecurityFinding", "paths": paths})
		if err != nil || len(selected) != len(paths) || len(selected) > 0 && selected[0].Path != "a" {
			t.Fatal(selected, err)
		}
	}
}
