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

func TestClassifyModelTracedReturnsTheShadowAnswer(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	ask := func(map[string]any, map[string]any, string) (map[string]any, error) {
		return map[string]any{"role": map[string]any{"choice": "sage", "p": 0.9}}, nil
	}
	prompt := "should we use postgres or sqlite for this"
	base, _ := Classify(prompt, Config{}, rules, Facts{})
	shadow := RouterSettings{Enabled: true, UseModel: true, Shadow: true, MinP: 0.70}
	got, answer, err := ClassifyModelTraced(prompt, Config{}, rules, Facts{}, shadow, ask, false)
	if err != nil || answer == nil || answer.Role != "sage" || got.Role != base.Role || got.TierUsed != base.TierUsed {
		t.Fatalf("shadow mode must keep the tier-0 route and return the answer: %+v %+v %v", got, answer, err)
	}
	live := shadow
	live.Shadow = false
	got, answer, err = ClassifyModelTraced(prompt, Config{}, rules, Facts{}, live, ask, false)
	if err != nil || answer == nil || got.Role != "sage" || got.TierUsed != 1 {
		t.Fatalf("live mode must take the model's pick: %+v %+v %v", got, answer, err)
	}
	if _, answer, _ = ClassifyModelTraced(prompt, Config{}, rules, Facts{}, DefaultRouterSettings(), ask, false); answer != nil {
		t.Fatalf("the model tier must not run with use_model off: %+v", answer)
	}
}

// Explicit qualification is deterministic even if a model route tier exists.
func TestQualificationBypassesOptionalModelTier(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	rs := RouterSettings{Enabled: true, UseModel: true, Shadow: false, MinP: 0.7}
	called := false
	ask := func(map[string]any, map[string]any, string) (map[string]any, error) {
		called = true
		return nil, nil
	}
	got, shadow, err := ClassifyModelTraced("No, you will test and close the 238.", Config{}, rules, Facts{Failure: true}, rs, ask, false)
	if err != nil || called || shadow != nil || got.TierUsed != 0 || MethodHint(got) != qaSkill {
		t.Fatalf("QA unexpectedly routed through model: route %+v, shadow %+v, called %v, err %v", got, shadow, called, err)
	}
}
