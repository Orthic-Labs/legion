package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type capsuleSite struct {
	Path      string
	LineRange []int
}

type capsuleCase struct {
	ID, Kind                   string
	Files                      map[string]string
	RequiredEvidence, Expected []capsuleSite
}

// Exercise the same selector and serialized packets as the host. This test
// checks that a review is possible. Only real blind reviews measure recall.
func TestOrdinaryCapsulesRetainRequiredEvidence(t *testing.T) {
	dir := filepath.Join("..", "..", "evals", "audit-bench", "capsules")
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]map[string]bool{}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var corpus struct {
			Schema      string
			Constructed bool
			Capsules    []struct {
				ProviderID, Lens string
				Cases            []capsuleCase
			}
		}
		if err := json.Unmarshal(raw, &corpus); err != nil || corpus.Schema != "legion-audit-capsules/1" || !corpus.Constructed || len(corpus.Capsules) == 0 {
			t.Fatalf("invalid capsule file %s: %v", p, err)
		}
		for _, lens := range corpus.Capsules {
			id := lens.ProviderID
			if id != "reasoning."+lens.Lens {
				t.Fatalf("invalid capsule lens %q", id)
			}
			if covered[id] == nil {
				covered[id] = map[string]bool{}
			}
			for _, c := range lens.Cases {
				covered[id][c.Kind] = true
				t.Run(c.ID, func(t *testing.T) { checkLensCapsule(t, id, c) })
			}
		}
	}
	for _, c := range ReasoningProviderContracts() {
		if strings.HasPrefix(c.ProviderID, "reasoning.") {
			kinds := covered[c.ProviderID]
			if !kinds["clean"] || !kinds["planted"] {
				t.Errorf("%s needs planted and clean cases", c.ProviderID)
			}
		}
	}
}

func checkLensCapsule(t *testing.T, id string, c capsuleCase) {
	t.Helper()
	if len(c.RequiredEvidence) == 0 || (c.Kind != "clean" && c.Kind != "planted") || (c.Kind == "planted") != (len(c.Expected) > 0) {
		t.Fatal("invalid capsule obligations")
	}
	root := t.TempDir()
	var docs []string
	for name := range c.Files {
		if !safeReasoningPath(name) {
			t.Fatalf("invalid capsule path %q", name)
		}
		if strings.HasSuffix(name, ".md") {
			docs = append(docs, name)
		}
	}
	writeTree(t, root, c.Files)
	scope, err := CompileOrdinaryScope(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	files, err := FreezeFiles(t.Context(), root, scope.Inventory)
	if err != nil || len(files.Judged()) != len(c.Files) {
		t.Fatalf("incomplete frozen input: %v", err)
	}
	run := filepath.Join(root, ".audit", "case")
	if err := os.MkdirAll(run, 0700); err != nil {
		t.Fatal(err)
	}
	if err := WriteFrozenFiles(run, files); err != nil {
		t.Fatal(err)
	}
	if err := WriteLensScopes(run, BuildLensScopes(scope, files)); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanReview(run, ReviewOptions{Context: docs})
	if err != nil {
		t.Fatal(err)
	}
	pos := slices.IndexFunc(plan.Lenses, func(l ReviewLens) bool { return l.ID == id })
	if pos < 0 || len(plan.Lenses[pos].Units) != 1 {
		t.Fatal("expected a single assignment for the lens")
	}
	packet, err := os.ReadFile(filepath.Join(run, "units", plan.Lenses[pos].Units[0]+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var u unitFile
	if err := json.Unmarshal(packet, &u); err != nil {
		t.Fatal(err)
	}
	assigned, available := map[string]bool{}, map[string]bool{}
	for _, f := range u.Files {
		assigned[f.Path] = true
	}
	for _, f := range append(u.Files, u.Context...) {
		if f.Digest != bytesDigest([]byte(c.Files[f.Path])) {
			t.Fatalf("digest mismatch for %s", f.Path)
		}
		available[f.Path] = true
	}
	for _, e := range append(c.RequiredEvidence, c.Expected...) {
		lines := strings.Split(strings.TrimSuffix(c.Files[e.Path], "\n"), "\n")
		if !available[e.Path] || len(e.LineRange) != 2 || e.LineRange[0] < 1 || e.LineRange[0] > e.LineRange[1] || e.LineRange[1] > len(lines) {
			t.Fatalf("missing evidence at %s %v", e.Path, e.LineRange)
		}
	}
	for _, e := range c.Expected {
		if !assigned[e.Path] {
			t.Fatalf("required finding site %s is context only", e.Path)
		}
	}
}
