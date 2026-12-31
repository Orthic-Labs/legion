package skillprofile

import (
	"slices"
	"strings"
	"testing"
)

func source() []SourceSkill {
	out := make([]SourceSkill, 0, len(CoreFamilies))
	for _, id := range CoreFamilies {
		out = append(out, SourceSkill{ID: id, Version: "1.0.1", Digest: strings.Repeat("a", 64)})
	}
	return out
}

func TestBuildExposesNineFamiliesAndCompactInputs(t *testing.T) {
	p, r, err := Build(Request{Name: "default", Revision: 1}, source(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Schema != Schema || len(p.Skills) != 9 || len(p.Guides) != 0 || len(p.Inputs) != 3 {
		t.Fatalf("projection = %+v", p)
	}
	expected := append([]string(nil), CoreFamilies...)
	slices.Sort(expected)
	if !slices.Equal(r.Visible, expected) {
		t.Fatalf("visible = %v", r.Visible)
	}
	if len(r.OmittedGuides) != len(GuideDefs) || r.Projection != "default" || p.ReceiptHash == "" {
		t.Fatalf("receipt = %+v", r)
	}
}

func TestBuildConditionedGuidesAndCanonicalOrdering(t *testing.T) {
	p, r, err := Build(Request{Name: "code", Revision: 4, Conditions: []string{"code-change", "context"}, Guides: []string{"pull", "blueprint"}}, source(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Guides) != 2 || p.Guides[0].ID != "blueprint" || p.Guides[1].ID != "pull" {
		t.Fatalf("guides = %+v", p.Guides)
	}
	if !slices.Equal(p.Conditions, []string{"code-change", "context"}) || !slices.Equal(r.Guides, []string{"blueprint", "pull"}) {
		t.Fatalf("ordering = %v %+v", p.Conditions, r.Guides)
	}
}

func TestBuildRejectsRolesDuplicatesAndUnconditionedGuides(t *testing.T) {
	for _, req := range []Request{
		{Name: "role", Revision: 1, Families: []string{"oracle"}},
		{Name: "dup", Revision: 1, Conditions: []string{"context", "context"}},
		{Name: "guide", Revision: 1, Guides: []string{"blueprint"}},
	} {
		if _, _, err := Build(req, source(), nil); err == nil {
			t.Fatalf("accepted invalid request %+v", req)
		}
	}
}

func TestBuildRejectsMissingAndDuplicateSourceFamilies(t *testing.T) {
	missing := source()[1:]
	if _, _, err := Build(Request{Name: "missing", Revision: 1}, missing, nil); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing = %v", err)
	}
	dup := append(source(), SourceSkill{ID: CoreFamilies[0], Version: "9.9.9"})
	if _, _, err := Build(Request{Name: "duplicate", Revision: 1}, dup, nil); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate = %v", err)
	}
}

func TestRollbackRequiresExactPriorProjection(t *testing.T) {
	prior, _, err := Build(Request{Name: "old", Revision: 1}, source(), nil)
	if err != nil {
		t.Fatal(err)
	}
	current, _, err := Build(Request{Name: "new", Revision: 2, Conditions: []string{"code-change"}, Guides: []string{"blueprint"}}, source(), &prior)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Rollback(current, &prior); err != nil {
		t.Fatal(err)
	}
	wrong := prior
	wrong.Revision = 99
	if _, err := Rollback(current, &wrong); err == nil {
		t.Fatal("accepted an unrelated rollback target")
	}
}
