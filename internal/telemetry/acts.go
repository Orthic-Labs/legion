package telemetry

import (
	"cmp"
	"context"
	"encoding/json"
	"regexp"

	"github.com/bogusyogi/rightkit/rundb"
)

// Kinds of actions about skills (C3). None of them implies the next.
const (
	SkillRequested  = "skill.requested"
	SkillSuggested  = "skill.suggested"
	SkillSuppressed = "skill.suppressed"
	SkillCalled     = "skill.called"
	SkillFileRead   = "skill.file_read"
	SkillLoaded     = "skill.loaded"
)

// StopQuiet is a stop that the nudge let through, with its reason. It is
// something Legion did not do, so the overview leaves it out.
const StopQuiet = "stop_quiet"

// Action is one thing that Legion did or held back.
type Action struct {
	Kind   string         `json:"kind"`
	Code   string         `json:"code,omitempty"`
	Reason string         `json:"reason,omitempty"`
	Data   map[string]any `json:"data,omitempty"`
}

// Output is a tool output that Legion shortened. Excerpt is kept only of a
// failure that a known build or test printed; else Without says why there is none.
type Output struct {
	Program string `json:"program"`
	Exit    *int   `json:"exit_code,omitempty"`
	Bytes   int    `json:"bytes"`
	SHA256  string `json:"sha256"`
	Ref     string `json:"source_ref"`
	Excerpt string `json:"excerpt,omitempty"`
	Without string `json:"no_excerpt,omitempty"`
}

// Call is one question to a decision model.
type Call struct {
	Model   string   `json:"model"`
	MS      float64  `json:"ms"`
	Cost    *float64 `json:"cost,omitempty"`
	Cached  bool     `json:"cache_hit,omitempty"`
	Outcome string   `json:"outcome"`
}

// acts are what a run did. Checks run beside the run's own goroutine, and one
// that was given up may still be at work when the run ends.
type acts struct {
	Actions []Action `json:"actions,omitempty"`
	Outputs []Output `json:"outputs,omitempty"`
	Calls   []Call   `json:"model_calls,omitempty"`
}

// actWords are the fields of an event that telemetry may keep. Every other one
// can hold a command, a path or words of a person.
var actWords = map[string]bool{
	"abstained": true, "code": true, "count": true, "decision": true, "halt": true, "handler": true, "hook": true, "intent": true,
	"method": true, "nudge": true, "peer": true, "reason": true, "risk": true, "role": true, "saved": true, "sessions": true,
	"signature": true, "skill": true, "source": true, "tier0_role": true, "tier_used": true, "trigger": true, "turn": true, "type": true, "why": true,
}

// actWord is a value that is a name and no text.
var actWord = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,63}$`)

// Act keeps an event as an action. Of its data only names, numbers and yes or no
// are taken, from the fields that may be kept.
func (r *Run) Act(kind string, data any) {
	if r == nil {
		return
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	var all map[string]any
	_ = json.Unmarshal(raw, &all) // no object: the kind alone
	word := func(field string) string {
		text, _ := all[field].(string)
		if !actWord.MatchString(text) {
			return ""
		}
		return text
	}
	a := Action{Kind: kind, Code: cmp.Or(word("code"), word("why"), word("trigger"), word("skill"), word("role")), Reason: word("reason")}
	for field, value := range all {
		text, isText := value.(string)
		_, isNumber := value.(float64)
		_, isBool := value.(bool)
		if !actWords[field] || !isNumber && !isBool && (!isText || !actWord.MatchString(text)) || isText && (text == a.Code || field == "reason") {
			continue
		}
		if a.Data == nil {
			a.Data = map[string]any{}
		}
		a.Data[field] = value
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did.Actions = append(r.did.Actions, a)
}

// Shortened keeps an output that was shortened.
func (r *Run) Shortened(o Output) {
	if r == nil {
		return
	}
	o.Ref, o.Excerpt = rundb.Cut(o.Ref, 500), rundb.Excerpt(o.Excerpt)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did.Outputs = append(r.did.Outputs, o)
}

// Asked keeps a question to a decision model.
func (r *Run) Asked(c Call) {
	if r == nil {
		return
	}
	c.Model = rundb.Cut(c.Model, 100)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did.Calls = append(r.did.Calls, c)
}

// done is what the run did until now.
func (r *Run) done() acts {
	r.mu.Lock()
	defer r.mu.Unlock()
	return acts{append([]Action(nil), r.did.Actions...), append([]Output(nil), r.did.Outputs...), append([]Call(nil), r.did.Calls...)}
}

// drop makes the acts smaller, the excerpts first, and gives how many it left
// out. more is false when there is nothing left to drop.
func (a *acts) drop() (left int, more bool) {
	for i := range a.Outputs {
		if a.Outputs[i].Excerpt != "" {
			a.Outputs[i].Excerpt, a.Outputs[i].Without = "", "the record was full"
			more = true
		}
	}
	if more {
		return 0, true
	}
	left = len(a.Actions) - len(a.Actions)/2 + len(a.Outputs) - len(a.Outputs)/2 + len(a.Calls) - len(a.Calls)/2
	a.Actions, a.Outputs, a.Calls = a.Actions[:len(a.Actions)/2], a.Outputs[:len(a.Outputs)/2], a.Calls[:len(a.Calls)/2]
	return left, left > 0
}

// command is the run of a program that is one command and has no context to
// carry it.
var command *Run

// OfCommand makes a run the one that From gives where no other is meant.
func OfCommand(r *Run) { command = r }

// From is the run whose work this is, nil when none is recorded.
func From(ctx context.Context) *Run {
	if ctx != nil {
		if r, ok := ctx.Value(key{}).(*Run); ok {
			return r
		}
	}
	return command
}
