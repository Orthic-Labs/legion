package audit

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// No journey reaches every row of the routing table, so this reads each file it names.
func TestGuideRoutingNamesRealFilesOfTheCurrentSkill(t *testing.T) {
	dir := filepath.Join("..", "..", "skill-library", "library", "engineering", "audit")
	lib, src, err := openGuideLibrary(dir)
	if err != nil || lib == nil || src.Version == "" {
		t.Fatalf("the audit skill in the repository is not usable: %v %+v", err, src)
	}
	ids := map[string]bool{}
	for _, g := range guideSpecs {
		if ids[g.id] {
			t.Fatalf("guide %s is listed twice", g.id)
		}
		ids[g.id] = true
		f, err := lib.load(g.file)
		if err != nil || len(f.data) == 0 {
			t.Fatalf("guide %s names %s, which cannot be read: %v", g.id, g.file, err)
		}
		for _, lens := range g.lenses {
			if _, ok := lensPlans[lens]; !ok {
				t.Fatalf("guide %s names the unknown lens %s", g.id, lens)
			}
		}
	}
	cards, err := lib.load("references/pattern-cards.md")
	if err != nil || !strings.Contains(cardExcerpt(cards.data, "correctness"), "return-key-consumer-migration") {
		t.Fatalf("the pattern card table no longer parses: %v", err)
	}
	for _, line := range strings.Split(string(cards.data), "\n") {
		if m := cardRow.FindStringSubmatch(line); m != nil && lensPlans[m[2]].Lens != "" && !slices.Contains(guideSpecByID("pattern-cards").lenses, m[2]) {
			t.Fatalf("card %s belongs to %s, which receives no cards", m[1], m[2])
		}
	}
	if cardExcerpt(cards.data, "naming") != noCardExcerpt {
		t.Fatal("a lens without cards must say so")
	}
}

func TestGuideSelectionIsPathBasedAndBounded(t *testing.T) {
	plain := guideSignals{}
	ids := func(lens string, paths []string, s guideSignals) []string {
		chosen, _ := selectGuides(lens, paths, s)
		var out []string
		for _, g := range chosen {
			out = append(out, g.id)
		}
		return out
	}
	if got := ids("correctness", []string{"main.go"}, plain); !slices.Equal(got, []string{"pattern-cards"}) {
		t.Fatalf("a Go file gets only the lens cards: %v", got)
	}
	if got := ids("correctness", []string{"src/a.rs"}, plain); !slices.Contains(got, "rubric-rust") || slices.Contains(got, "desktop-tauri") {
		t.Fatalf("a Rust file outside a Tauri repository: %v", got)
	}
	all := guideSignals{tauri: true, sqlite: true, react: true, qwik: true}
	chosen, omitted := selectGuides("performance", []string{"a.rs", "b.tsx"}, all)
	if len(chosen) != maxInvocationGuides || len(omitted) == 0 {
		t.Fatalf("the guide set is not bounded: %d chosen, omitted %v", len(chosen), omitted)
	}
	if versionAtLeast("1.0.9", guideSkillMinVersion) || !versionAtLeast("1.10.0", guideSkillMinVersion) {
		t.Fatal("version comparison is not numeric")
	}
}
