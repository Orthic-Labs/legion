package audit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineDetectorsOnEveryPlantedFileAndControl(t *testing.T) {
	owners := map[string]string{"secrets": "security.credentials", "deps_cve": "legacy.security.node-dependencies", "dead_code": "legacy.quality.dead-code", "duplication": "legacy.quality.duplication", "types": "legacy.quality.types", "drift": "docs.contract"}
	entries := loadBench(t)
	if len(entries) != 13 {
		t.Fatalf("got %d entries", len(entries))
	}
	for _, e := range entries {
		t.Run(e.ID, func(t *testing.T) {
			// Exercise the entire case, without inheriting the enclosing gate
			// checkout's Git ownership, ignore rules or untracked files.
			root := t.TempDir()
			source := filepath.Join("..", "..", "bench", filepath.Dir(e.File))
			if err := os.CopyFS(root, os.DirFS(source)); err != nil {
				t.Fatal(err)
			}
			inv, err := ObserveFilesystemInventory(context.Background(), root)
			if err != nil {
				t.Fatal(err)
			}
			files, err := FreezeFiles(context.Background(), root, inv)
			if err != nil {
				t.Fatal(err)
			}
			id := owners[e.Detector]
			if id == "" {
				t.Fatal("unmapped detector")
			}
			rows := []CheckRow{{ID: id, Status: CheckGap, Gaps: []string{"missing external tool"}}}
			hits := AppendOfflineSignals(root, files, rows, nil)
			if rows[0].Status != CheckGap {
				t.Fatal("local signal certified external coverage")
			}
			if !e.Planted && len(hits) > 0 {
				t.Fatalf("negative control flagged: %+v", hits)
			}
			if !e.Planted {
				return
			}
			want := fmt.Sprintf("%s:%d", filepath.Base(e.File), e.Line)
			for _, f := range hits {
				if f.Check == id && f.Location == want {
					if strings.Contains(f.Message, "AKIA") {
						t.Fatal("value appeared in report")
					}
					return
				}
			}
			t.Fatalf("no %s signal at %s, got %+v", id, want, hits)
		})
	}
}
