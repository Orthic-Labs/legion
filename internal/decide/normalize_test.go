package decide

import (
	"testing"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

func mustParse(t *testing.T, text string) any {
	t.Helper()
	v, err := pyjson.Parse([]byte(text))
	if err != nil {
		t.Fatalf("parse %s: %v", text, err)
	}
	return v
}

// The expected strings are the output of lg._normalize_answer, lg._render_state_text
// and lg._fold_criteria from core/lib/lg.py, serialized with json.dumps.
func TestNormalizeAnswerMatchesPython(t *testing.T) {
	cases := []struct {
		name     string
		qtype    string
		answer   string
		criteria string
		want     string
	}{
		{"noul probability", "noul", `{"probability": 0.7}`, `null`, `{"type": "noul", "p": 0.7}`},
		{"noul skips out of range key", "noul", `{"noul": 1.5, "p": 0.2}`, `null`, `{"type": "noul", "p": 0.2}`},
		{"noul bool counts as one", "noul", `{"yes": true}`, `null`, `{"type": "noul", "p": 1.0}`},
		{"noul none usable", "noul", `{"noul": 9}`, `null`, `null`},
		{"choice with probs", "choice", `{"choice": "a", "probs": {"a": 0.7, "b": 0.3}}`, `{"a": "A"}`,
			`{"type": "choice", "choice": "a", "p": 0.7, "probs": {"a": 0.7, "b": 0.3}, "confidence": 0.7}`},
		{"choice tie keeps first", "choice", `{"probs": {"a": 0.5, "b": 0.5}}`, `{"a": "A"}`,
			`{"type": "choice", "choice": "a", "p": 0.5, "probs": {"a": 0.5, "b": 0.5}, "confidence": 0.5}`},
		{"choice from selected and confidence", "choice", `{"selected": "z", "confidence": 0.6}`, `null`,
			`{"type": "choice", "choice": "z", "p": 0.6, "probs": {}, "confidence": 0.6}`},
		{"choice probs not summing to one", "choice", `{"choice": "a", "probs": {"a": 0.9, "b": 0.3}}`, `null`, `null`},
		{"choice without a pick", "choice", `{"confidence": 0.6}`, `null`, `null`},
		{"score rounds half to even up", "score", `{"score": 1.5, "confidence": 0.9}`, `["t", "l", "m", "h"]`,
			`{"type": "score", "score": 1.5, "level": "m", "index": 2, "probs": {}, "confidence": 0.9}`},
		{"score rounds half to even down", "score", `{"score": 2.5}`, `["t", "l", "m", "h"]`,
			`{"type": "score", "score": 2.5, "level": "m", "index": 2, "probs": {}, "confidence": 0.0}`},
		{"score legend wins", "score", `{"score": 9, "legend": {"9": "nine"}}`, `["t"]`,
			`{"type": "score", "score": 9.0, "level": "nine", "index": 9, "probs": {}, "confidence": 0.0}`},
		{"score with object criteria", "score", `{"score": 5}`, `{"a": 1}`,
			`{"type": "score", "score": 5.0, "level": "5", "index": 5, "probs": {}, "confidence": 0.0}`},
		{"score not a number", "score", `{"score": "x"}`, `null`, `null`},
		{"unknown type", "other", `{"score": 1}`, `null`, `null`},
		{"answer not an object", "noul", `[1]`, `null`, `null`},
	}
	for _, c := range cases {
		got, err := normalizeAnswer(c.qtype, mustParse(t, c.answer), mustParse(t, c.criteria))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		text := "null"
		if got != nil {
			text = pyjson.Dumps(got, pyjson.Default)
		}
		if text != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, text, c.want)
		}
	}
}

func TestNormalizeAnswerErrors(t *testing.T) {
	cases := []struct {
		name   string
		qtype  string
		answer string
	}{
		{"probs is a list", "choice", `{"choice": "a", "probs": [1]}`},
		{"probs is a string", "score", `{"score": 1, "probs": "x"}`},
		{"legend is a list", "score", `{"score": 1, "legend": [1]}`},
		{"score is NaN", "score", `{"score": NaN}`},
		{"score is infinite", "score", `{"score": Infinity}`},
	}
	for _, c := range cases {
		if got, err := normalizeAnswer(c.qtype, mustParse(t, c.answer), nil); err == nil {
			t.Errorf("%s: got %v, want an error", c.name, got)
		}
	}
}

func TestRenderStateTextMatchesPython(t *testing.T) {
	state := mustParse(t, `{"items": {"b": "two", "a": ["x", "y"], "n": [], "m": [{"k": 1}, 2.0], "z": null, "t": true}, "top": 3}`)
	want := "### items.b\ntwo\n\n### items.a\n- x\n- y\n\n### items.n\n\n\n### items.m.0.k\n1\n\n### items.m.1\n2.0\n\n### items.z\nNone\n\n### items.t\nTrue\n\n### top\n3"
	if got := renderStateText(state); got != want {
		t.Errorf("renderStateText =\n%q\nwant\n%q", got, want)
	}
	if got := renderStateText("plain text"); got != "plain text" {
		t.Errorf("a string state passes through, got %q", got)
	}
}

func TestFoldCriteriaMatchesPython(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`{"type": "noul", "instructions": "Flaky?", "criteria": {"true": "T.", "false": "F."}}`,
			`{"type": "noul", "instructions": "Flaky? Answer yes when: T. Answer no when: F."}`},
		{`{"type": "noul", "criteria": {"true": "T."}}`,
			`{"type": "noul", "instructions": "Answer yes when: T. Answer no when: no"}`},
		{`{"type": "choice", "instructions": "Pick", "criteria": {"a": "A"}}`,
			`{"type": "choice", "instructions": "Pick", "criteria": {"a": "A"}}`},
		{`{"type": "noul", "instructions": "No criteria"}`,
			`{"type": "noul", "instructions": "No criteria"}`},
	}
	for _, c := range cases {
		got := pyjson.Dumps(foldCriteria(mustParse(t, c.in).(*pyjson.Object)), pyjson.Default)
		if got != c.want {
			t.Errorf("foldCriteria(%s) =\n%s\nwant\n%s", c.in, got, c.want)
		}
	}
}
