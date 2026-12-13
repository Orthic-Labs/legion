package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestContinuationRejectsOrphanedAccounting(t *testing.T) {
	for name, content := range map[string]string{"next-state.json": `{"continuationDigest":"lost"}`, "lens-dispatch.json": `{"continuationRecipe":{}}`} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ValidateContinuationLineage(root); err == nil {
			t.Fatalf("orphaned %s treated as a fresh run", name)
		}
	}
}

func TestContinuationPreservesExactAccounting(t *testing.T) {
	before := map[string]any{"issuances": json.Number("9007199254740993"), "adjudicationRound": json.Number("1"),
		"spent": map[string]any{"high": json.Number("200")}, "reservations": map[string]any{"r": "charged"}, "leases": map[string]any{"l": "issued"}}
	if err := checkInheritedAccounting(before, cloneMap(before)); err != nil {
		t.Fatal(err)
	}
	for key, changed := range map[string]any{"issuances": json.Number("9007199254740992"), "adjudicationRound": json.Number("0"),
		"spent": map[string]any{"high": json.Number("199")}, "reservations": map[string]any{"r": "cleared"}, "leases": map[string]any{}} {
		after := cloneMap(before)
		after[key] = changed
		if err := checkInheritedAccounting(before, after); err == nil {
			t.Fatalf("allowed continuation to reset %s", key)
		}
	}
}
