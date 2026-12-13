package apple

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreflightUsesCatalogOrderAndExplicitSelections(t *testing.T) {
	result, err := Invoke(context.Background(), "preflight", map[string]any{"list": true})
	if err != nil {
		t.Fatal(err)
	}
	ids := result["tools"].([]string)
	if len(ids) != 14 || ids[0] != "legion-apple" || ids[13] != "agent-scripts" {
		t.Fatal(ids)
	}
	dir := t.TempDir()
	tool := filepath.Join(dir, "swift.EXE")
	t.Setenv("PATHEXT", ".EXE;.CMD")
	if err := os.WriteFile(tool, []byte("candidate"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err = Invoke(context.Background(), "preflight", map[string]any{"tool": "swift", "tools": []any{"swift", "xcode"}, "selectedIDs": "codexmonitor", "path": dir, "environment": "Windows"})
	if err != nil {
		t.Fatal(err)
	}
	rows := result["tools"].([]map[string]any)
	if len(rows) != 3 || rows[0]["id"] != "swift" || rows[0]["state"] != "installed-candidate" || rows[1]["state"] != "unsupported-environment" || rows[2]["state"] != "manual-check" {
		t.Fatal(rows)
	}
	found := rows[0]["found"].([]map[string]string)
	if len(found) != 1 || found[0]["command"] != "swift" || found[0]["path"] != tool || rows[0]["versionVerified"] != false || rows[0]["mcpRegistrationVerified"] != false {
		t.Fatal(rows[0])
	}
}

func TestPreflightExplicitEmptySearchAndInvalidSelections(t *testing.T) {
	result, err := preflight(map[string]any{"selectedIDs": "axe", "PATH": t.TempDir(), "environment": "Darwin"})
	if err != nil {
		t.Fatal(err)
	}
	rows := result["tools"].([]map[string]any)
	if len(rows) != 1 || rows[0]["state"] != "not-on-path" {
		t.Fatal(rows)
	}
	for _, args := range []map[string]any{{}, {"list": "true"}, {"tools": []any{true}}, {"tool": "xcode", "path": 1}, {"tool": "swift", "environment": "other"}} {
		if _, err := preflight(args); err == nil {
			t.Fatalf("invalid request accepted %v", args)
		}
	}
	_, err = preflight(map[string]any{"tools": []any{"z", "a", "z"}})
	if err == nil || !strings.Contains(err.Error(), "Unknown tool ids: a, z") {
		t.Fatal(err)
	}
}
