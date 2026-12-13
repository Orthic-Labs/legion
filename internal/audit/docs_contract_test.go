package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDocsClaimEvidence(t *testing.T) {
	root := t.TempDir()
	text := []byte("[real](README.md) [missing](missing.txt) [external](https://example.org)\n~~~\n[ignored](bad.md)\n~~~\n")
	hash := jsDistributionDigest(text)
	file := filepath.Join(root, "README.md")
	if err := os.WriteFile(file, text, 0600); err != nil {
		t.Fatal(err)
	}
	inv, digest := jsSelInventory(t, []inventoryEntryDoc{{Path: "README.md", Digest: &hash}})
	got, err := RunDocsContract(root, inv, digest)
	if err != nil || got["expected"] != 1 || got["examined"] != 1 || len(anySlice(got["findings"])) != 1 || got["complete"] != false {
		t.Fatal(got, err)
	}
	if err := os.WriteFile(file, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = RunDocsContract(root, inv, digest)
	if err != nil || got["examined"] != 0 || len(got["coverageGaps"].([]string)) < 2 {
		t.Fatal(got, err)
	}
}

func TestSealedReadRefusesEscapeAndOversize(t *testing.T) {
	root := t.TempDir()
	body := []byte("sealed")
	hash := jsDistributionDigest(body)
	if err := os.WriteFile(filepath.Join(root, "a.md"), body, 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.md", "../a.md", "/a.md", "x/../a.md"} {
		if _, err := readSealedInput(root, inventoryEntryDoc{Path: name, Digest: &hash}, 2); err == nil {
			t.Fatal(name)
		}
	}
}
