package decide

import (
	"context"
)

// AskFunc has the signature of route.Decider, lgtools.CIDeps.Ask and
// lgtools.RiskModel.Ask. A value of this type is assignable to each of them.
type AskFunc = func(state map[string]any, questions map[string]any, label string) (map[string]any, error)

// Ask adapts the client to the caller-side decider type. The returned function
// asks the model and returns the answers keyed by question id, each answer a
// map[string]any. In hook mode a failure or a shadow-mode withhold returns an
// empty map and no error, which is the `answers or {}` of the Python callers.
// Outside hook mode a failure is returned as the error, and the callers fall
// back to their heuristics.
func (c *Client) Ask(ctx context.Context, hook bool) AskFunc {
	return func(state map[string]any, questions map[string]any, label string) (map[string]any, error) {
		res, err := c.Decide(ctx, Request{State: state, Questions: questions, Hook: hook, Label: label})
		if err != nil {
			return nil, err
		}
		out := make(map[string]any, len(res.Answers))
		for qid, answer := range res.Answers {
			out[qid] = answer
		}
		return out, nil
	}
}

// RouteDecider is the decider of the router's model tier: lg.decide in hook
// mode, so a failure or shadow mode gives no pick. Pass it to route.ClassifyModel
// together with ScaledownBackend.
func (c *Client) RouteDecider(ctx context.Context) AskFunc {
	return c.Ask(ctx, true)
}

// ToolDecider is the decider of lg-risk and lg-ci: lg.decide outside hook mode.
// Wire it only when Backend reports a backend, as those tools do.
func (c *Client) ToolDecider(ctx context.Context) AskFunc {
	return c.Ask(ctx, false)
}
