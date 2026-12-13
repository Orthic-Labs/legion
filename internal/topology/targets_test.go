package topology

import "testing"

func TestDiscoverTargetsDetectsAndOrders(t *testing.T) {
	got := discoverTargets(M{"files": []any{"routes/server.ts", "public/index.html"}, "entrypoints": []any{"routes/server.ts"}})
	if len(got) != 2 {
		t.Fatalf("targets = %d, want 2", len(got))
	}
	if str(obj(got[0])["id"]) > str(obj(got[1])["id"]) {
		t.Fatal("targets are not ordered by id")
	}
	for _, item := range got {
		m := obj(item)
		if str(m["digest"]) == "" {
			t.Fatal("target digest missing")
		}
		if _, ok := m["binding"]; !ok {
			t.Fatal("binding missing")
		}
	}
}

func TestDiscoverTargetsAddsUnmatchedBuildOutput(t *testing.T) {
	got := discoverTargets(M{"buildOutputs": []any{"dist/app.js"}})
	if len(got) != 1 || str(obj(got[0])["kind"]) != "unknown-deliverable" {
		t.Fatalf("got %#v", got)
	}
}

func TestBuildPortfolioDeduplicatesAndMergesConflicts(t *testing.T) {
	candidate := M{"id": "target:x", "kind": "cli", "conflicts": []any{"bad-map"}}
	got := buildPortfolio([]any{candidate, candidate})
	if got["coverage"].(M)["duplicateCandidates"] != 1 {
		t.Fatalf("coverage = %#v", got["coverage"])
	}
	if len(arr(got["conflicts"])) != 1 {
		t.Fatalf("conflicts = %#v", got["conflicts"])
	}
	if str(got["digest"]) == "" {
		t.Fatal("portfolio digest missing")
	}
}
