package hooks

import "strings"

// HookResult mirrors the fields retained by harness.fill_decision.
type HookResult struct {
	Decision      string `json:"decision"`
	Reason        string `json:"reason"`
	Context       string `json:"context"`
	UserMessage   string `json:"user_message"`
	ReplaceOutput any    `json:"replace_output"`
	Code          any    `json:"code,omitempty"`
}

var decisionSeverity = map[string]int{
	"allow": 0,
	"ask":   1,
	"deny":  2,
	"halt":  3,
}

// FillDecision applies harness.fill_decision semantics to one partial result.
func FillDecision(partial HookResult) HookResult {
	out := HookResult{Decision: "allow"}
	out.Reason, out.Context, out.UserMessage = partial.Reason, partial.Context, partial.UserMessage
	out.ReplaceOutput, out.Code = partial.ReplaceOutput, partial.Code
	if _, ok := decisionSeverity[partial.Decision]; ok {
		out.Decision = partial.Decision
	}
	return out
}

// MergeResults ports core/lib/harness.py:merge. Highest severity supplies
// decision and reason, retaining prior code if omitted; equal severity keeps the first winner. Replacement is
// last-writer-wins, while context and user messages retain order,
// including duplicate entries.
func MergeResults(results []HookResult) HookResult {
	merged := HookResult{Decision: "allow"}
	var contexts, messages []string
	for _, result := range results {
		d := FillDecision(result)
		if d.Context != "" {
			contexts = append(contexts, d.Context)
		}
		if d.UserMessage != "" {
			messages = append(messages, d.UserMessage)
		}
		if d.ReplaceOutput != nil {
			merged.ReplaceOutput = d.ReplaceOutput
		}
		if decisionSeverity[d.Decision] > decisionSeverity[merged.Decision] {
			merged.Decision, merged.Reason = d.Decision, d.Reason
			if d.Code != nil {
				merged.Code = d.Code
			}
		}
	}
	merged.Context = strings.Join(contexts, "\n")
	merged.UserMessage = strings.Join(messages, "\n")
	return merged
}
