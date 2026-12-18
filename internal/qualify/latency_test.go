package qualify

import (
	"fmt"
	"math/big"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPyRandomMatchesCPython(t *testing.T) {
	cases := []struct {
		seed *big.Int
		want uint32
	}{
		{big.NewInt(0), 3626764237},
		{new(big.Int).Lsh(big.NewInt(1), 32), 485306839},
		{big.NewInt(-(1 << 32)), 485306839},
	}
	for _, c := range cases {
		if got := newPyRandom(c.seed).bits32(); got != c.want {
			t.Errorf("seed %v: got %d want %d", c.seed, got, c.want)
		}
	}
}

func TestSampleShapes(t *testing.T) {
	cases := []struct {
		event string
		key   string
		want  any
	}{
		{"session_start", "source", "startup"},
		{"prompt", "prompt", "Summarize the open tasks."},
		{"stop", "final_message", "Listed the directory."},
		{"pre_compact", "trigger", "manual"},
		{"post_compact", "trigger", "manual"},
		{"model_switch", "extra", map[string]any{"to_model": "claude-haiku-5-5", "source": "user", "context_tokens": 1200}},
		{"post_tool", "tool", map[string]any{"name": "Bash", "kind": "shell", "input": map[string]any{"command": "ls"},
			"command": "ls", "output": "README.md", "output_obj": nil, "exit_code": 0}},
		{"post_tool_batch", "calls", []any{map[string]any{"name": "Bash", "kind": "shell",
			"input": map[string]any{"command": "ls"}, "output": "README.md"}}},
		{"subagent_start", "event", "subagent_start"},
	}
	for _, c := range cases {
		body := Sample(c.event, "/w", "lat00000000")
		if !reflect.DeepEqual(body[c.key], c.want) {
			t.Errorf("%s.%s: %v", c.event, c.key, body[c.key])
		}
		if body["event"] != c.event || body["harness"] != "claude" || body["session"] != "lat00000000" {
			t.Errorf("%s base: %v", c.event, body)
		}
	}
	pre := Sample("pre_tool", "/w", "s")
	if pre["tool"].(map[string]any)["command"] != "ls" {
		t.Errorf("pre_tool: %v", pre)
	}
	if len(LatencyEvents) != 10 || LatencyEvents[0] != "session_start" || LatencyEvents[9] != "model_switch" {
		t.Errorf("events %v", LatencyEvents)
	}
}

func TestLatencyStatusBudgets(t *testing.T) {
	cases := []struct {
		p95, stop float64
		want      string
	}{
		{150, 2000, Pass},
		{0, 0, Pass},
		{150.001, 10, Fail},
		{10, 2000.001, Fail},
	}
	for _, c := range cases {
		if got := LatencyStatus(c.p95, c.stop); got != c.want {
			t.Errorf("%v %v: %s", c.p95, c.stop, got)
		}
	}
}

func recordingExec(events *[]string, sessions *[]string) ExecFunc {
	return func(req ExecRequest) (ExecResult, error) {
		*events = append(*events, req.Args[len(req.Args)-1])
		*sessions = append(*sessions, string(req.Stdin))
		return ExecResult{Stdout: []byte("{}")}, nil
	}
}

func TestMeasureAndDocument(t *testing.T) {
	var events, bodies []string
	d := Dispatcher{Hook: fakeHookFile(t), Exec: recordingExec(&events, &bodies)}
	document, code := RunLatency(d, "/w", "mac", 3)
	if code != 0 || document["status"] != Pass {
		t.Fatalf("%v %d", document["status"], code)
	}
	want := []string{}
	for _, event := range LatencyEvents {
		want = append(want, event, event, event)
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events %v", events)
	}
	if !strings.Contains(bodies[2], `"session":"lat00000002"`) || !strings.Contains(bodies[3], `"session":"lat00000000"`) {
		t.Fatalf("sessions %s %s", bodies[2], bodies[3])
	}
	for _, key := range []string{"host", "status", "hook", "platform", "runs", "events", "highest_event_p95_ms",
		"p95_budget_ms", "stop_max_ms", "stop_budget_ms", "started_at", "measured_seconds"} {
		if _, ok := document[key]; !ok {
			t.Errorf("missing %s", key)
		}
	}
	stats := document["events"].(map[string]EventStat)
	if len(stats) != 10 || stats["stop"].N != 3 || stats["stop"].MaxMS < stats["stop"].P95MS {
		t.Fatalf("stats %v", stats)
	}
	text, err := encodeJSON(document)
	if err != nil || !strings.Contains(text, `"p95_budget_ms": 150.0`) || !strings.Contains(text, `"stop_budget_ms": 2000.0`) {
		t.Fatalf("%v\n%s", err, text)
	}
}

func TestLatencyUnavailableIsNotRun(t *testing.T) {
	d := Dispatcher{Hook: filepath.Join(t.TempDir(), "absent")}
	document, code := RunLatency(d, "/w", "dell", 2)
	if code != 0 || document["status"] != NotRun || !strings.Contains(fmt.Sprint(document["reason"]), "hook binary absent") {
		t.Fatalf("%v %d", document, code)
	}
	if _, ok := document["events"]; ok {
		t.Fatal("unavailable document carries measurements")
	}
}

func TestLatencyStopsAtFirstUnavailable(t *testing.T) {
	calls := 0
	exec := func(ExecRequest) (ExecResult, error) {
		calls++
		if calls == 5 {
			return ExecResult{Stdout: []byte("garbage")}, nil
		}
		return ExecResult{Stdout: []byte("{}")}, nil
	}
	document, _ := RunLatency(Dispatcher{Hook: fakeHookFile(t), Exec: exec}, "/w", "mac", 4)
	if document["status"] != NotRun || document["reason"] != "non-JSON hook output" || calls != 5 {
		t.Fatalf("%v calls %d", document, calls)
	}
}
