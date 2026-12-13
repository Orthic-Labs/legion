package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFrameworkSuiteAttributesManifestDependencies(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"dependencies":{"next":"1"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "app.tsx"), []byte("export const x = <div dangerouslySetInnerHTML = {value} />"), 0600); err != nil {
		t.Fatal(err)
	}
	source := []byte("export const x = <div dangerouslySetInnerHTML = {value} />")
	entry := snapshotEntry("app.tsx", source, blobContentDigest(source))
	manifest := []byte(`{"dependencies":{"next":"1"}}`)
	packageEntry := snapshotEntry("package.json", manifest, blobContentDigest(manifest))
	packageEntry.Dependencies = []string{"next"}
	doc := inventoryDoc{RepositoryID: "repo", Generation: "g", Entries: []inventoryEntryDoc{
		entry, packageEntry,
	}}
	doc.Digest = blobContentDigest(canonicalInventoryTuple(&doc))
	raw := marshalRuntimeJSON(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &doc})
	result, err := RunFrameworkSuite(root, raw, doc.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if result["status"] != "candidates" || len(anySlice(result["candidates"])) != 1 {
		t.Fatalf("unexpected result: %#v", result)
	}
	coverage, _ := result["coverage"].(map[string]any)
	if coverage["examined"] != 2 || coverage["pathCount"] != 2 {
		t.Fatalf("unexpected coverage: %#v", coverage)
	}
}

func TestFrameworkSuiteReportsNoFamily(t *testing.T) {
	root := t.TempDir()
	input := []byte("package main\n")
	if err := os.WriteFile(filepath.Join(root, "main.go"), input, 0600); err != nil {
		t.Fatal(err)
	}
	doc := inventoryDoc{RepositoryID: "repo", Generation: "g", Entries: []inventoryEntryDoc{snapshotEntry("main.go", input, blobContentDigest(input))}}
	doc.Digest = blobContentDigest(canonicalInventoryTuple(&doc))
	raw := marshalRuntimeJSON(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &doc})
	result, err := RunFrameworkSuite(root, raw, doc.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if result["complete"] != false || result["status"] != "unproven" {
		t.Fatalf("unexpected result: %#v", result)
	}
}

func TestFrameworkSuiteParityWindowsAndDirectDependencies(t *testing.T) {
	tests := []struct {
		name, dependency, file, source, rule string
	}{
		{"nest transform suppression", "@nestjs/core", "main.ts", "app.useGlobalPipes(new ValidationPipe({ transform: true }))", "nest-validation-missing-transform"},
		{"go timeout suppression", "github.com/gin-gonic/gin", "main.go", "http.Server{\n\tReadTimeout: time.Second\n}", "go-http-no-timeouts"},
		{"direct dependency ignores extension", "next", "main.py", "dangerouslySetInnerHTML = value", "next-unsafe-html"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, tc.file), []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			source := []byte(tc.source)
			entry := snapshotEntry(tc.file, source, blobContentDigest(source))
			entry.Dependencies = []string{tc.dependency}
			doc := inventoryDoc{RepositoryID: "repo", Generation: "g", Entries: []inventoryEntryDoc{entry}}
			doc.Digest = blobContentDigest(canonicalInventoryTuple(&doc))
			raw := marshalRuntimeJSON(struct {
				SchemaVersion int `json:"schemaVersion"`
				*inventoryDoc
			}{1, &doc})
			result, err := RunFrameworkSuite(root, raw, doc.Digest)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, candidate := range anySlice(result["candidates"]) {
				if candidate.(map[string]any)["ruleId"] == tc.rule {
					found = true
				}
			}
			if found != (tc.name == "direct dependency ignores extension") {
				t.Fatalf("rule %s presence=%v", tc.rule, found)
			}
			if tc.name == "direct dependency ignores extension" && result["status"] != "candidates" {
				t.Fatalf("direct dependency did not scan source: %#v", result)
			}
		})
	}
}

func TestFrameworkSuiteRequiresApplicableSourceForKnownFamily(t *testing.T) {
	root := t.TempDir()
	source := []byte(`{"dependencies":{"org.springframework.boot":"3"}}`)
	if err := os.WriteFile(filepath.Join(root, "pom.json"), source, 0600); err != nil {
		t.Fatal(err)
	}
	entry := snapshotEntry("pom.json", source, blobContentDigest(source))
	entry.Dependencies = []string{"org.springframework.boot"}
	doc := inventoryDoc{RepositoryID: "repo", Generation: "g", Entries: []inventoryEntryDoc{entry}}
	doc.Digest = blobContentDigest(canonicalInventoryTuple(&doc))
	raw := marshalRuntimeJSON(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &doc})
	result, err := RunFrameworkSuite(root, raw, doc.Digest)
	if err != nil {
		t.Fatal(err)
	}
	gaps, _ := result["coverageGaps"].([]string)
	if result["status"] != "unproven" || !strings.Contains(strings.Join(gaps, "\n"), "no-applicable-source-for-family:spring") {
		t.Fatalf("known family without applicable source was not unproven: %#v", result)
	}
}
