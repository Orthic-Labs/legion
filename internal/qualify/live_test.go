package qualify

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
)

func liveRows() []map[string]any {
	return []map[string]any{
		{"id": "Q01", "live": map[string]any{"prompt": "do it", "max_turns": json.Number("5")}},
		{"id": "Q02", "live": map[string]any{"prompt": "default turns"}},
		{"id": "Q03"},
	}
}

func TestLiveIDs(t *testing.T) {
	ids := LiveIDs()
	if len(ids) != 22 || ids[0] != "Q01" || ids[19] != "Q20" || ids[20] != "Q31" || ids[21] != "Q32" {
		t.Fatalf("%v", ids)
	}
}

func TestLiveDefinitions(t *testing.T) {
	got := LiveDefinitions(liveRows())
	if len(got) != 2 || got["Q01"]["prompt"] != "do it" || got["Q03"] != nil {
		t.Fatalf("%v", got)
	}
}

func TestRunLiveNotExecuted(t *testing.T) {
	document, err := RunLive(liveRows(), LiveOptions{IDs: []string{"Q01", "Q09"}, Runs: 10})
	if err != nil {
		t.Fatal(err)
	}
	reason := "runner not executed: pass --execute in a live Claude Code session"
	want := map[string]any{"runner": "qualify-live-claude", "executed": false, "runs_per_scenario": 10,
		"results": []any{
			map[string]any{"id": "Q01", "status": NotRun, "reason": reason, "runs": []any{}},
			map[string]any{"id": "Q09", "status": NotRun, "reason": reason, "runs": []any{}}},
		"note": "live results are recorded, not judged, and are not verified here"}
	if !reflect.DeepEqual(document, want) {
		t.Fatalf("%v", document)
	}
}

func TestRunLiveMissingBinaryAndDefinition(t *testing.T) {
	missing := func(string) (string, error) { return "", errors.New("not found") }
	document, err := RunLive(liveRows(), LiveOptions{Execute: true, IDs: []string{"Q01"}, Runs: 1, LookPath: missing})
	if err != nil {
		t.Fatal(err)
	}
	first := document["results"].([]any)[0].(map[string]any)
	if first["reason"] != "claude binary not found on PATH" || document["executed"] != true {
		t.Fatalf("%v", first)
	}
	found := func(string) (string, error) { return "/bin/claude", nil }
	document, err = RunLive(liveRows(), LiveOptions{Execute: true, IDs: []string{"Q03", "Q99"}, Runs: 1, LookPath: found})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range document["results"].([]any) {
		if item.(map[string]any)["reason"] != "no live prompt defined in scenarios.jsonl" {
			t.Fatalf("%v", item)
		}
	}
}

func TestRunLiveExecutes(t *testing.T) {
	scratch := t.TempDir()
	var requests []ExecRequest
	exec := func(req ExecRequest) (ExecResult, error) {
		requests = append(requests, req)
		if len(requests)%2 == 0 {
			return ExecResult{TimedOut: true}, nil
		}
		return ExecResult{Stdout: []byte("héllo\xff"), Exit: 0}, nil
	}
	found := func(string) (string, error) { return "/bin/claude", nil }
	document, err := RunLive(liveRows(), LiveOptions{Execute: true, IDs: []string{"Q01", "Q02"}, Runs: 2,
		ClaudeBin: "claude", Scratch: scratch, Exec: exec, LookPath: found})
	if err != nil {
		t.Fatal(err)
	}
	wantArgs := [][]string{
		{"-p", "do it", "--output-format", "json", "--max-turns", "5"},
		{"-p", "do it", "--output-format", "json", "--max-turns", "5"},
		{"-p", "default turns", "--output-format", "json", "--max-turns", "30"},
		{"-p", "default turns", "--output-format", "json", "--max-turns", "30"},
	}
	for i, req := range requests {
		if !reflect.DeepEqual(req.Args, wantArgs[i]) || req.Path != "/bin/claude" || req.Timeout != LiveRunTimeout {
			t.Errorf("request %d: %+v", i, req)
		}
	}
	item := document["results"].([]any)[0].(map[string]any)
	if item["status"] != Recorded || item["judged"] != false {
		t.Fatalf("%v", item)
	}
	runs := item["runs"].([]any)
	first, second := runs[0].(map[string]any), runs[1].(map[string]any)
	if first["exit"] != 0 || first["stdout_bytes"] != 6 || first["index"] != 0 {
		t.Errorf("first %v", first)
	}
	if second["exit"] != nil || second["stdout_bytes"] != 0 || second["index"] != 1 {
		t.Errorf("second %v", second)
	}
	if _, leaked := first["stdout"]; leaked {
		t.Error("transcript leaked into run record")
	}
	if !reflect.DeepEqual(item["transcripts"], []any{"héllo\ufffd", ""}) {
		t.Errorf("transcripts %q", item["transcripts"])
	}
	left, err := os.ReadDir(scratch)
	if err != nil || len(left) != 0 {
		t.Errorf("sandbox not removed: %v %v", left, err)
	}
	for _, req := range requests {
		if req.Dir == "" || req.Dir == scratch {
			t.Errorf("run directory %q", req.Dir)
		}
	}
}

func TestRunLiveExecFailure(t *testing.T) {
	boom := func(ExecRequest) (ExecResult, error) { return ExecResult{}, errors.New("boom") }
	found := func(string) (string, error) { return "/bin/claude", nil }
	_, err := RunLive(liveRows(), LiveOptions{Execute: true, IDs: []string{"Q01"}, Runs: 1,
		Scratch: t.TempDir(), Exec: boom, LookPath: found})
	if err == nil {
		t.Fatal("expected the exec error")
	}
}
