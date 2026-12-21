package audit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOrdinaryDocsCountAllInputsBeyondLegacyOutputLimit(t *testing.T) {
	root := t.TempDir()
	var entries []inventoryEntryDoc
	for i := range 3 {
		var text strings.Builder
		for n := range 100 {
			fmt.Fprintf(&text, "[link](missing-%d.txt)\n", n)
		}
		name := fmt.Sprintf("guide-%d.md", i)
		b := []byte(text.String())
		hash := jsDistributionDigest(b)
		if err := os.WriteFile(filepath.Join(root, name), b, 0600); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, inventoryEntryDoc{Path: name, Digest: &hash})
	}
	inv, digest := jsSelInventory(t, entries)
	got, err := RunOrdinaryDocsContract(root, inv, digest)
	if err == nil && contains(got["coverageGaps"].([]string), "docs-claim-authority-unverified") {
		t.Fatal("the ordinary scan kept a gap nothing can close")
	}
	if err != nil || got["expected"] != 3 || got["examined"] != 3 || len(anySlice(got["findings"])) != 300 || contains(got["coverageGaps"].([]string), "docs-findings-truncated") {
		t.Fatalf("ordinary docs: %v %v", got, err)
	}
	got, err = scanDocClaims(root, inv, digest, 200)
	if err != nil || got["expected"] != 3 || got["examined"] != 3 || len(anySlice(got["findings"])) != 200 || !contains(got["coverageGaps"].([]string), "docs-findings-truncated") {
		t.Fatalf("bounded docs: %v %v", got, err)
	}
}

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
