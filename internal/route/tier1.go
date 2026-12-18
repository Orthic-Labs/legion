package route

import (
	"fmt"
	"strings"
)

// This file ports the model tier of core/router/classify.py: tier1_question,
// _tier1 and classify with ask and use_model. The caller passes the decision
// model (internal/decide's RouteDecider) in as a Decider, and a nil Decider
// keeps the tier-0 route, exactly as Python does when decide is unavailable.

const tier1PromptCap = 6000

// tier1Roles is TIER1_ROLES: the roles the model tier may pick.
var tier1Roles = []string{"legion", "scout", "sage", "alchemist", "oracle"}

// Decider asks the decision model a set of questions and returns the answers
// keyed by question name (lg.decide). The hook and config arguments of Python's
// decide are the caller's concern. A nil Decider means no model is configured.
type Decider func(state map[string]any, questions map[string]any, label string) (map[string]any, error)

// RouterSettings are the router keys of the configuration. DefaultRouterSettings
// holds the Python defaults: enabled true, use_model false, shadow true, min_p 0.70.
type RouterSettings struct {
	Enabled  bool
	UseModel bool
	Shadow   bool
	MinP     float64
}

// DefaultRouterSettings returns the router defaults of classify.classify.
func DefaultRouterSettings() RouterSettings {
	return RouterSettings{Enabled: true, Shadow: true, MinP: 0.70}
}

// Tier1Answer is the model tier's pick: the role, empty when the model chose
// none, and the model's probability for it.
type Tier1Answer struct {
	Role string
	P    float64
}

// Tier1Question is tier1_question: the state and the questions the model tier
// asks about a prompt.
func Tier1Question(prompt string) (map[string]any, map[string]any) {
	state := map[string]any{"request": RunePrefixOf(prompt, tier1PromptCap)}
	questions := map[string]any{
		"role": map[string]any{
			"type": "choice",
			"instructions": "Which helper should the lead attach for the `request`? Pick none unless the request clearly " +
				"matches one. legion: diagnose a failure or deliver work. scout: read-only investigation. " +
				"sage: decide a design or strategy. alchemist: carry out a bounded change. " +
				"oracle: independently review finished work.",
			"criteria": map[string]any{
				"none":      "Small direct requests, questions, chit-chat, or anything not listed.",
				"legion":    "Something is failing and needs diagnosis, or work must be committed, merged or delivered.",
				"scout":     "Find or explain where or how something works, without changing it.",
				"sage":      "A material design, strategy or architecture decision is the work itself.",
				"alchemist": "A clearly specified change or deliverable to carry out.",
				"oracle":    "Independent review or verification of finished work.",
			},
		},
	}
	return state, questions
}

// tier1 is _tier1: the model's pick, or nil when the model gave no usable
// answer or no decider is set. A scaledown backend is never asked here, since
// it serves the commit classifier only.
func tier1(prompt string, scaledownBackend bool, ask Decider) *Tier1Answer {
	if scaledownBackend || ask == nil {
		return nil
	}
	state, questions := Tier1Question(prompt)
	answers, err := ask(state, questions, "route")
	if err != nil {
		return nil
	}
	answer, ok := answers["role"].(map[string]any)
	if !ok {
		return nil
	}
	p, ok := answer["p"].(float64)
	if !ok {
		return nil
	}
	pick, _ := answer["choice"].(string)
	if pick == "none" {
		return &Tier1Answer{P: p}
	}
	if indexOf(tier1Roles, pick) >= 0 {
		return &Tier1Answer{Role: pick, P: p}
	}
	return nil
}

// ClassifyModel is classify.classify with the model tier. The tier-0 route
// stands unless the prompt is ambiguous and the router uses the model. The
// model's pick then replaces the route only when shadow mode is off and its
// probability reaches min_p. A pick of none keeps the tier-0 role and marks the
// route as tier 1. Facts outside 0 to 3 for the task depth are reset to 0.
func ClassifyModel(prompt string, cfg Config, rules Rules, facts Facts, rs RouterSettings, ask Decider, scaledownBackend bool) (Route, error) {
	r, _, err := ClassifyModelTraced(prompt, cfg, rules, facts, rs, ask, scaledownBackend)
	return r, err
}

// ClassifyModelTraced is ClassifyModel that also returns the model tier's
// answer (classify's trace["tier1"]), nil when the model tier did not answer.
func ClassifyModelTraced(prompt string, cfg Config, rules Rules, facts Facts, rs RouterSettings, ask Decider, scaledownBackend bool) (Route, *Tier1Answer, error) {
	if facts.TaskDepth < 0 || facts.TaskDepth > 3 {
		facts.TaskDepth = 0
	}
	base, ambiguous, err := tier0(prompt, cfg, rules, facts)
	if err != nil {
		return base, nil, err
	}
	if !(ambiguous && rs.Enabled && rs.UseModel) {
		return base, nil, nil
	}
	got := tier1(strings.TrimSpace(prompt), scaledownBackend, ask)
	if got == nil {
		return base, nil, nil
	}
	if rs.Shadow || got.P < rs.MinP {
		return base, got, nil
	}
	if got.Role == "" {
		out := base
		out.TierUsed = 1
		out.Why = trimWhy(fmt.Sprintf("tier 1 model chose no role; p=%.2f", got.P))
		return out, got, nil
	}
	intent := base.Intent
	floor := "L0"
	switch got.Role {
	case "sage":
		intent = "design"
		floor = "L2"
	case "alchemist", "oracle", "legion":
		floor = "L1"
	}
	risk := liftRisk(base.Risk, floor)
	c := base.Conditions
	why := fmt.Sprintf("tier 1 model chose %s; p=%.2f", got.Role, got.P)
	return makeRoute(got.Role, intent, risk, c.Domain, c.CriticalPath, c.Failure, why, 1), got, nil
}
