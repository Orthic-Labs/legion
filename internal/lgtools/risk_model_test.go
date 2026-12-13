package lgtools

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

func TestSafeKey(t *testing.T) {
	cases := map[string]string{"a-b.c/d": "a_b_c_d", "plain_1": "plain_1", "h1:x y": "h1_x_y"}
	for in, want := range cases {
		if got := safeKey(in); got != want {
			t.Errorf("safeKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestModelItemsSkipsDocsAndKeepsLastByID(t *testing.T) {
	hunks := []repoctx.Hunk{
		{ID: "h1", File: "a.go", Text: "x"},
		{ID: "h2", File: "README.md", Text: "docs"},
		{ID: "h1", File: "b.go", Text: "y"},
	}
	got := modelItems(hunks)
	if len(got) != 1 || got[0].ID != "h1" || got[0].Text != "b.go\ny" {
		t.Fatalf("modelItems = %+v", got)
	}
}

func TestModelScoresChunksOf32(t *testing.T) {
	var items []modelItem
	for i := 0; i < 40; i++ {
		items = append(items, modelItem{ID: fmt.Sprintf("h%d", i), Text: "t"})
	}
	calls := 0
	ask := func(state map[string]any, questions map[string]any, label string) (map[string]any, error) {
		calls++
		if label != "risk" {
			t.Errorf("label = %q, want risk", label)
		}
		answers := map[string]any{}
		for k := range questions {
			answers[k] = map[string]any{"index": 2.0, "confidence": 0.9}
		}
		return answers, nil
	}
	got, err := ModelScores(items, ask)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(got) != 40 {
		t.Errorf("calls = %d, scored = %d; want 2 and 40", calls, len(got))
	}
	if got["h39"]["index"] != 2.0 {
		t.Errorf("h39 answer = %v", got["h39"])
	}
}

func TestModelScoresNegativePaths(t *testing.T) {
	noIndex := func(state map[string]any, questions map[string]any, label string) (map[string]any, error) {
		return map[string]any{"h_x": map[string]any{"confidence": 0.9}}, nil
	}
	got, err := ModelScores([]modelItem{{ID: "h-x", Text: "t"}}, noIndex)
	if err != nil || len(got) != 0 {
		t.Errorf("answer without index kept: %v, err %v", got, err)
	}
	failing := func(state map[string]any, questions map[string]any, label string) (map[string]any, error) {
		return nil, fmt.Errorf("model down")
	}
	if _, err := ModelScores([]modelItem{{ID: "h1", Text: "t"}}, failing); err == nil {
		t.Errorf("decider error not returned")
	}
}

func TestCombineModel(t *testing.T) {
	cases := []struct {
		name    string
		lvl     int
		a       map[string]any
		ok      bool
		wantLvl int
		wantWhy string
	}{
		{name: "no answer", lvl: 1, wantLvl: 1},
		{name: "raises at confidence", lvl: 1, a: map[string]any{"index": 3.0, "confidence": 0.5}, ok: true, wantLvl: 3, wantWhy: "model:3"},
		{name: "low confidence keeps level", lvl: 1, a: map[string]any{"index": 3.0, "confidence": 0.4}, ok: true, wantLvl: 1, wantWhy: "model:3"},
		{name: "lower index keeps level", lvl: 2, a: map[string]any{"index": 1.0, "confidence": 0.9}, ok: true, wantLvl: 2, wantWhy: "model:1"},
		{name: "index out of range ignored", lvl: 1, a: map[string]any{"index": 7.0}, ok: true, wantLvl: 1},
		{name: "non-number index ignored", lvl: 1, a: map[string]any{"index": "3"}, ok: true, wantLvl: 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lvl, why := combineModel(c.lvl, nil, c.a, c.ok)
			if lvl != c.wantLvl || strings.Join(why, ",") != c.wantWhy {
				t.Errorf("combineModel = %d %v, want %d %q", lvl, why, c.wantLvl, c.wantWhy)
			}
		})
	}
}
