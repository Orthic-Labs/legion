package route

import (
	"errors"
	"strings"
	"testing"
)

var errTier1Test = errors.New("decide down")

func TestTier1PickFromAnswers(t *testing.T) {
	cases := []struct {
		name      string
		answers   map[string]any
		err       error
		scaledown bool
		nilAsk    bool
		wantNil   bool
		role      string
		p         float64
	}{
		{name: "role pick", answers: map[string]any{"role": map[string]any{"choice": "scout", "p": 0.9}}, role: "scout", p: 0.9},
		{name: "none pick", answers: map[string]any{"role": map[string]any{"choice": "none", "p": 0.2}}, role: "", p: 0.2},
		{name: "unknown role", answers: map[string]any{"role": map[string]any{"choice": "sentry", "p": 0.9}}, wantNil: true},
		{name: "missing p", answers: map[string]any{"role": map[string]any{"choice": "scout"}}, wantNil: true},
		{name: "p not a number", answers: map[string]any{"role": map[string]any{"choice": "scout", "p": "0.9"}}, wantNil: true},
		{name: "no role answer", answers: map[string]any{}, wantNil: true},
		{name: "decider error", err: errTier1Test, wantNil: true},
		{name: "scaledown backend is never asked", answers: map[string]any{"role": map[string]any{"choice": "scout", "p": 0.9}}, scaledown: true, wantNil: true},
		{name: "no decider", nilAsk: true, wantNil: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var ask Decider
			if !c.nilAsk {
				ask = func(state map[string]any, questions map[string]any, label string) (map[string]any, error) {
					return c.answers, c.err
				}
			}
			got := tier1("hi", c.scaledown, ask)
			if c.wantNil {
				if got != nil {
					t.Fatalf("tier1 = %+v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatal("tier1 = nil, want an answer")
			}
			if got.Role != c.role || got.P != c.p {
				t.Errorf("tier1 = %+v, want role %q p %v", *got, c.role, c.p)
			}
		})
	}
}

func TestTier1QuestionShape(t *testing.T) {
	state, questions := Tier1Question(strings.Repeat("a", 7000))
	request, _ := state["request"].(string)
	if len([]rune(request)) != tier1PromptCap {
		t.Errorf("request length = %d, want %d", len([]rune(request)), tier1PromptCap)
	}
	role, ok := questions["role"].(map[string]any)
	if !ok || role["type"] != "choice" {
		t.Fatalf("role question = %v", questions["role"])
	}
	criteria, _ := role["criteria"].(map[string]any)
	if len(criteria) != 6 {
		t.Errorf("criteria count = %d, want 6", len(criteria))
	}
}

func TestDefaultRouterSettings(t *testing.T) {
	got := DefaultRouterSettings()
	if !got.Enabled || got.UseModel || !got.Shadow || got.MinP != 0.70 {
		t.Errorf("defaults = %+v", got)
	}
}
