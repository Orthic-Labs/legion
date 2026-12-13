package decide

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

// numLoose is isinstance(x, (int, float)): a bool counts as 0 or 1, as in Python.
func numLoose(v any) (float64, bool) {
	if b, ok := v.(bool); ok {
		if b {
			return 1, true
		}
		return 0, true
	}
	return pyjson.Float(v)
}

// probOf is _finite_prob: a finite number within a rounding error of 0 to 1.
func probOf(v any) (float64, bool) {
	f, ok := numLoose(v)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	if f < -1e-6 || f > 1+1e-6 {
		return 0, false
	}
	return f, true
}

// firstTruthy is `a or b or c ...`: the first truthy value, else the last.
func firstTruthy(values ...any) any {
	var last any
	for _, v := range values {
		last = v
		if pyjson.Truthy(v) {
			return v
		}
	}
	return last
}

// errBadShape marks an answer whose parts have a type Python would trip over.
var errBadShape = errors.New("answer has an unexpected type")

// normalizeAnswer is _normalize_answer. A nil object with a nil error is
// Python's None: the answer is dropped. A non-nil error is a Python exception
// (a wrong-typed probabilities or legend field).
func normalizeAnswer(qtype string, a any, criteria any) (*pyjson.Object, error) {
	ao, ok := a.(*pyjson.Object)
	if !ok {
		return nil, nil
	}
	if qtype == "noul" {
		for _, k := range []string{"noul", "probability", "p", "yes", "value"} {
			if p, ok := probOf(ao.Value(k)); ok {
				out := pyjson.NewObject()
				out.Set("type", "noul")
				out.Set("p", p)
				return out, nil
			}
		}
		return nil, nil
	}
	probsVal := firstTruthy(ao.Value("probabilities"), ao.Value("probs"), pyjson.NewObject())
	probs, isObj := probsVal.(*pyjson.Object)
	if !isObj {
		if pyjson.Truthy(probsVal) {
			return nil, errBadShape
		}
		probs = pyjson.NewObject()
	}
	if probs.Len() > 0 {
		sum := 0.0
		for _, k := range probs.Keys() {
			p, ok := probOf(probs.Value(k))
			if !ok {
				return nil, nil
			}
			sum += p
		}
		if math.Abs(sum-1.0) > 0.05 {
			return nil, nil
		}
	}
	conf, confOK := probOf(ao.Value("confidence"))
	switch qtype {
	case "choice":
		return normalizeChoice(ao, probs, conf, confOK)
	case "score":
		return normalizeScore(ao, probs, conf, confOK, criteria)
	}
	return nil, nil
}

func normalizeChoice(ao, probs *pyjson.Object, conf float64, confOK bool) (*pyjson.Object, error) {
	pick := firstTruthy(ao.Value("choice"), ao.Value("selected"), ao.Value("answer"))
	if !pyjson.Truthy(pick) && probs.Len() > 0 {
		best := ""
		bestP := math.Inf(-1)
		for _, k := range probs.Keys() {
			p, _ := probOf(probs.Value(k))
			if p > bestP {
				best, bestP = k, p
			}
		}
		pick = best
	}
	choice, isStr := pick.(string)
	if !pyjson.Truthy(pick) || !isStr {
		return nil, nil
	}
	top := 0.0
	if confOK {
		top = conf
	}
	if v, present := probs.Get(choice); present {
		top, _ = probOf(v)
	}
	out := pyjson.NewObject()
	out.Set("type", "choice")
	out.Set("choice", choice)
	out.Set("p", top)
	out.Set("probs", probs.Copy())
	if confOK {
		out.Set("confidence", conf)
	} else {
		out.Set("confidence", top)
	}
	return out, nil
}

func normalizeScore(ao, probs *pyjson.Object, conf float64, confOK bool, criteria any) (*pyjson.Object, error) {
	score, ok := numLoose(ao.Value("score"))
	if !ok {
		return nil, nil
	}
	if math.IsNaN(score) || math.IsInf(score, 0) {
		return nil, errBadShape
	}
	legendVal := firstTruthy(ao.Value("legend"), pyjson.NewObject())
	legend, isObj := legendVal.(*pyjson.Object)
	if !isObj {
		if pyjson.Truthy(legendVal) {
			return nil, errBadShape
		}
		legend = pyjson.NewObject()
	}
	idx := int64(math.RoundToEven(score))
	var level any = legend.Value(strconv.FormatInt(idx, 10))
	if !pyjson.Truthy(level) {
		level = strconv.FormatInt(idx, 10)
		if list, isList := criteria.([]any); isList && idx >= 0 && idx < int64(len(list)) {
			level = list[idx]
		}
	}
	out := pyjson.NewObject()
	out.Set("type", "score")
	out.Set("score", score)
	out.Set("level", level)
	out.Set("index", idx)
	out.Set("probs", probs.Copy())
	if confOK {
		out.Set("confidence", conf)
	} else {
		out.Set("confidence", 0.0)
	}
	return out, nil
}

// renderStateText is _render_state_text: a state object as "### path" sections,
// for the backend that reads text.
func renderStateText(state any) string {
	if s, ok := state.(string); ok {
		return s
	}
	var out []string
	var walk func(obj any, path string)
	walk = func(obj any, path string) {
		switch x := obj.(type) {
		case *pyjson.Object:
			for _, k := range x.Keys() {
				next := k
				if path != "" {
					next = path + "." + k
				}
				walk(x.Value(k), next)
			}
		case []any:
			scalar := true
			for _, item := range x {
				switch item.(type) {
				case *pyjson.Object, []any:
					scalar = false
				}
			}
			if scalar {
				lines := make([]string, len(x))
				for i, item := range x {
					lines[i] = "- " + pyjson.Str(item)
				}
				out = append(out, "### "+path+"\n"+strings.Join(lines, "\n"))
				return
			}
			for i, item := range x {
				walk(item, path+"."+strconv.Itoa(i))
			}
		default:
			out = append(out, "### "+path+"\n"+pyjson.Str(obj))
		}
	}
	walk(pyjson.Deep(state), "")
	return strings.Join(out, "\n\n")
}

// foldCriteria is _fold_criteria: a noul question's true and false criteria
// become part of its instructions, for the backend that has no criteria field.
func foldCriteria(q *pyjson.Object) *pyjson.Object {
	crit, isObj := q.Value("criteria").(*pyjson.Object)
	if q.Value("type") != "noul" || !isObj {
		return q
	}
	out := pyjson.NewObject()
	for _, k := range q.Keys() {
		if k != "criteria" {
			out.Set(k, q.Value(k))
		}
	}
	yes, no := any("yes"), any("no")
	if crit.Has("true") {
		yes = crit.Value("true")
	}
	if crit.Has("false") {
		no = crit.Value("false")
	}
	var instr any = ""
	if q.Has("instructions") {
		instr = q.Value("instructions")
	}
	text := pyjson.Str(instr) + " Answer yes when: " + pyjson.Str(yes) + " Answer no when: " + pyjson.Str(no)
	out.Set("instructions", strings.TrimSpace(text))
	return out
}

// plain converts a decoded tree into plain Go values for callers: objects are
// map[string]any and every number is float64.
func plain(v any) any {
	switch x := v.(type) {
	case *pyjson.Object:
		out := make(map[string]any, x.Len())
		for _, k := range x.Keys() {
			out[k] = plain(x.Value(k))
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = plain(x[i])
		}
		return out
	case int64:
		return float64(x)
	}
	if f, ok := pyjson.Float(v); ok {
		return f
	}
	return v
}
