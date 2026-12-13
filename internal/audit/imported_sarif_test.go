package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunImportedSARIFRequiresBoundInventory(t *testing.T) {
	if _, err := RunImportedSARIF(".", []byte(`{}`), "sha256:bad"); err == nil {
		t.Fatal("accepted unbound inventory")
	}
}

func TestImportedSARIFRemainsSelfAttested(t *testing.T) {
	root := t.TempDir()
	body := []byte(`{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"example","version":"1"}},"results":[{"ruleId":"R1","level":"warning"}]}]}`)
	hash := jsDistributionDigest(body)
	if err := os.WriteFile(filepath.Join(root, "report.sarif"), body, 0600); err != nil {
		t.Fatal(err)
	}
	inv, digest := jsSelInventory(t, []inventoryEntryDoc{{Path: "report.sarif", Digest: &hash}})
	got, err := RunImportedSARIF(root, inv, digest)
	if err != nil || got["complete"] != false || got["executionProvenance"] != false || len(anySlice(got["findings"])) != 1 {
		t.Fatal(got, err)
	}
}
