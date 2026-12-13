package decide

import (
	"context"
	"strings"
	"testing"
)

// With the model off, a long state and a configured long-context provider key
// must not send anything anywhere.
func TestOffNeverSwitchesToLongBackend(t *testing.T) {
	env := map[string]string{"SUBQ_API_KEY": "k", "OPENROUTER_API_KEY": "k"}
	r := newRig(t, env, onSettings("off"), replier(200, `{"answers": {"q": {"noul": 0.5}}}`))
	long := strings.Repeat("x", int(DefaultSettings().LongContextChars)+10)
	_, err := r.client.Decide(context.Background(), Request{State: long, Questions: noulQuestions, Label: "test"})
	if err == nil || !strings.Contains(err.Error(), "decision model is off") {
		t.Fatalf("err = %v, want the model-off error", err)
	}
	if r.doer.calls != 0 || r.doer.last != nil {
		t.Fatalf("a request was sent while the model was off: calls=%d", r.doer.calls)
	}
}

// With a backend enabled, the long-context switch still applies.
func TestLongStateSwitchesWhenBackendOn(t *testing.T) {
	env := map[string]string{"SUBQ_API_KEY": "k", "OPENROUTER_API_KEY": "k"}
	r := newRig(t, env, onSettings("openrouter"), replier(200, `{"answers": {"q": {"noul": 0.5}}}`))
	long := strings.Repeat("x", int(DefaultSettings().LongContextChars)+10)
	res, err := r.client.Decide(context.Background(), Request{State: long, Questions: noulQuestions, Label: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Backend != "subq" {
		t.Fatalf("backend = %q, want the long-context backend subq", res.Backend)
	}
}
