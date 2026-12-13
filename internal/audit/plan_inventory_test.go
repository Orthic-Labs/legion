package audit

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestObservedScopeBindsTriggersAndExclusions(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.ts"), []byte("export const os = usePlatform()"), 0600); err != nil {
		t.Fatal(err)
	}
	_, scope, err := ObserveProviderScope(context.Background(), root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	rows := scope["providers"].([]map[string]any)
	excluded := scope["excludedConditionalProviders"].([]map[string]any)
	if len(rows)+len(excluded) != 100 || len(excluded) != 4 {
		t.Fatalf("retained=%d excluded=%d", len(rows), len(excluded))
	}
	ev, ok := scope["triggerEvidence"].(map[string]any)["reasoning.platform-parity"].(map[string]any)
	if !ok || ev["fired"] != true || ev["inventoryDigest"] != scope["inventoryDigest"] {
		t.Fatalf("trigger evidence %v", ev)
	}
}
