// Package lifecycle ports core/lib/lifecycle.py, supervision.py, signer.py and
// owned_worker.py: the task lifecycle state machine, the task store, owner
// authorization and single-use supervision of local workers.
package lifecycle

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/Orthic-Labs/legion/internal/state"
)

// States are the lifecycle states in doctrine order.
var States = []string{
	"active", "implemented", "verifying", "awaiting-run", "verified",
	"pending-acceptance", "complete", "failed", "blocked", "halted",
}

// Stoppable are the states in which a turn may end.
var Stoppable = []string{"blocked", "halted", "pending-acceptance", "awaiting-run", "verified", "complete"}

// SettleVia are the states Route may pass through.
var SettleVia = []string{"active", "implemented", "verifying", "awaiting-run", "verified"}

// SupervisedPrefix marks the creation reason of a supervised task.
const SupervisedPrefix = "supervised task created/"

// OwnerActions maps owner-only actions to the command that performs them.
var OwnerActions = map[string]string{
	"task.confirm":     "legion task confirm",
	"task.amend":       "legion task amend",
	"task.close_force": "legion task close --force",
	"task.off":         "legion task off",
	"task.replace":     "legion task new --replace",
}

// Refused is a refused operation: a bad transition, a missing blocker, a
// supervision problem or a database constraint.
type Refused struct{ Message string }

func (e *Refused) Error() string { return e.Message }

// StoreError is a store failure.
type StoreError struct{ Message string }

func (e *StoreError) Error() string { return e.Message }

func refuse(format string, args ...any) error {
	return &Refused{Message: fmt.Sprintf(format, args...)}
}

// IsRefused reports whether err is (or wraps) a Refused.
func IsRefused(err error) bool {
	var r *Refused
	return errors.As(err, &r)
}

type pair struct{ from, to string }

// transitions is TABLE from lifecycle.py; from "" stands for None.
var transitions = map[pair]bool{
	{"", "active"}:                     true,
	{"active", "implemented"}:          true,
	{"active", "verifying"}:            true,
	{"implemented", "verifying"}:       true,
	{"verifying", "verified"}:          true,
	{"verifying", "awaiting-run"}:      true,
	{"verifying", "failed"}:            true,
	{"verifying", "active"}:            true,
	{"active", "blocked"}:              true,
	{"implemented", "blocked"}:         true,
	{"verifying", "blocked"}:           true,
	{"awaiting-run", "blocked"}:        true,
	{"failed", "blocked"}:              true,
	{"awaiting-run", "verified"}:       true,
	{"awaiting-run", "failed"}:         true,
	{"implemented", "active"}:          true,
	{"awaiting-run", "active"}:         true,
	{"verified", "active"}:             true,
	{"pending-acceptance", "active"}:   true,
	{"halted", "active"}:               true,
	{"blocked", "active"}:              true,
	{"failed", "active"}:               true,
	{"active", "halted"}:               true,
	{"implemented", "halted"}:          true,
	{"verifying", "halted"}:            true,
	{"awaiting-run", "halted"}:         true,
	{"failed", "halted"}:               true,
	{"verified", "pending-acceptance"}: true,
	{"verified", "complete"}:           true,
	{"pending-acceptance", "complete"}: true,
}

var sortedTransitions = func() []pair {
	out := make([]pair, 0, len(transitions))
	for p := range transitions {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].from != out[j].from {
			return out[i].from < out[j].from
		}
		return out[i].to < out[j].to
	})
	return out
}()

// Allowed reports whether the lifecycle may move from -> to. from "" is the
// state of a task that has no lifecycle row yet.
func Allowed(from, to string) bool { return transitions[pair{from, to}] }

func inList(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Route finds the hops from -> to through SettleVia. It returns an empty
// route when from == to and ok false when no route exists.
func Route(from, to string) (hops []string, ok bool) {
	if from == to {
		return []string{}, true
	}
	type item struct {
		state string
		path  []string
	}
	queue := []item{{from, nil}}
	seen := map[string]bool{from: true}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, p := range sortedTransitions {
			if p.from != cur.state || seen[p.to] {
				continue
			}
			next := append(append([]string(nil), cur.path...), p.to)
			if p.to == to {
				return next, true
			}
			if inList(SettleVia, p.to) {
				seen[p.to] = true
				queue = append(queue, item{p.to, next})
			}
		}
	}
	return nil, false
}

// Criterion is one acceptance criterion: id, text, optional cmd and, once the
// owner confirmed a manual one, confirmed.
type Criterion = map[string]any

// CritString reads a string field; nil and non-strings are "".
func CritString(c Criterion, key string) string {
	if s, ok := c[key].(string); ok {
		return s
	}
	return ""
}

// CritConfirmed reports whether the owner confirmed the criterion.
func CritConfirmed(c Criterion) bool {
	b, _ := c["confirmed"].(bool)
	return b
}

// CriteriaDigest is the digest of the id, text and cmd of every criterion.
func CriteriaDigest(criteria []Criterion) string {
	sorted := append([]Criterion(nil), criteria...)
	sort.SliceStable(sorted, func(i, j int) bool { return CritString(sorted[i], "id") < CritString(sorted[j], "id") })
	items := make([]any, 0, len(sorted))
	for _, c := range sorted {
		text, ok := c["text"]
		if !ok {
			text = ""
		}
		items = append(items, map[string]any{"id": c["id"], "text": text, "cmd": c["cmd"]})
	}
	return state.SHA256Hex(state.Canon(items))
}

// ParseCriterion parses "text :: command" into criterion acN.
func ParseCriterion(spec string, index int) Criterion {
	text, cmd, _ := strings.Cut(spec, " :: ")
	c := Criterion{"id": "ac" + strconv.Itoa(index), "text": strings.TrimSpace(text), "cmd": nil}
	if cmd = strings.TrimSpace(cmd); cmd != "" {
		c["cmd"] = cmd
	}
	return c
}

// ManualOpen lists the unconfirmed manual criteria of the task.
func ManualOpen(t *Task) []Criterion {
	if t == nil {
		return nil
	}
	var out []Criterion
	for _, c := range t.Criteria {
		if CritString(c, "cmd") == "" && !CritConfirmed(c) {
			out = append(out, c)
		}
	}
	return out
}

var (
	dispatchHead = regexp.MustCompile(`(?is)^\s*/(?:legion:)?`)
	parallelWord = regexp.MustCompile(`(?is)\b(?:parallel|supervised)\b`)
)

func startsWithSpaceOrEnd(s string) bool {
	if s == "" {
		return true
	}
	r := []rune(s)[0]
	return unicode.IsSpace(r)
}

// DispatchRequested reports whether a prompt starts /dispatch (not
// "/dispatch guide") or /build ... parallel|supervised. It mirrors the
// look-ahead pattern of lifecycle.dispatch_requested without look-ahead.
func DispatchRequested(prompt string) bool {
	loc := dispatchHead.FindStringIndex(prompt)
	if loc == nil {
		return false
	}
	rest := prompt[loc[1]:]
	low := strings.ToLower(rest)
	if strings.HasPrefix(low, "dispatch") {
		after := rest[len("dispatch"):]
		blocked := false
		if after != "" && startsWithSpaceOrEnd(after) {
			trimmed := strings.TrimLeftFunc(after, unicode.IsSpace)
			if strings.HasPrefix(strings.ToLower(trimmed), "guide") {
				tail := trimmed[len("guide"):]
				blocked = tail == "" || !isWordStart(tail)
			}
		}
		if !blocked && startsWithSpaceOrEnd(after) {
			return true
		}
	}
	if strings.HasPrefix(low, "build") {
		after := rest[len("build"):]
		if parallelWord.MatchString(after) && startsWithSpaceOrEnd(after) {
			return true
		}
	}
	return false
}

func isWordStart(s string) bool {
	for _, r := range s {
		return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	return false
}
