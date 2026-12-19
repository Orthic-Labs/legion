package qualify

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func sp(s string) *string { return &s }

func TestNormP95(t *testing.T) {
	if got := Norm(`C:\a\b`); got != "C:/a/b" {
		t.Fatalf("norm %q", got)
	}
	hundred := make([]float64, 100)
	for i := range hundred {
		hundred[i] = float64(i + 1)
	}
	cases := []struct {
		name   string
		in     []float64
		want   float64
		wantOK bool
	}{
		{"1..100", hundred, 95, true},
		{"single", []float64{7}, 7, true},
		{"unsorted", []float64{9, 1, 5}, 9, true},
		{"empty", nil, 0, false},
	}
	for _, c := range cases {
		got, ok := P95(c.in)
		if got != c.want || ok != c.wantOK {
			t.Errorf("%s: got %v %v", c.name, got, ok)
		}
	}
}

func TestDecide(t *testing.T) {
	cases := []struct {
		name     string
		in       any
		decision *string
		code     *string
	}{
		{"deny", map[string]any{"hookSpecificOutput": map[string]any{"permissionDecision": "deny"}, "code": "x"}, sp("deny"), sp("x")},
		{"block", map[string]any{"decision": "block", "reason": "r"}, sp("deny"), nil},
		{"halt", map[string]any{"continue": false, "stopReason": "s"}, sp("halt"), nil},
		{"empty", map[string]any{}, sp("allow"), nil},
		{"nested code", map[string]any{"hookSpecificOutput": map[string]any{"permissionDecision": "ask", "code": "c"}}, sp("ask"), sp("c")},
		{"null decision", map[string]any{"hookSpecificOutput": map[string]any{"permissionDecision": nil}}, nil, nil},
		{"not object", []any{1}, nil, nil},
	}
	for _, c := range cases {
		decision, code := Decide(c.in)
		if !reflect.DeepEqual(decision, c.decision) || !reflect.DeepEqual(code, c.code) {
			t.Errorf("%s: got %v %v", c.name, pyStrPtr(decision), pyStrPtr(code))
		}
	}
}

func TestCheck(t *testing.T) {
	cases := []struct {
		name     string
		expect   map[string]any
		decision *string
		code     *string
		status   string
		detail   string
	}{
		{"pass", map[string]any{"decision": "deny"}, sp("deny"), nil, Pass, ""},
		{"fail", map[string]any{"decision": "allow"}, sp("deny"), nil, Fail, "decision deny, expected allow"},
		{"fail none", map[string]any{"decision": "allow"}, nil, nil, Fail, "decision None, expected allow"},
		{"code unseen", map[string]any{"decision": "deny", "code": "c"}, sp("deny"), nil, NotRun, "code not carried by hook output"},
		{"code wrong", map[string]any{"decision": "deny", "code": "c"}, sp("deny"), sp("d"), Fail, "code d, expected c"},
		{"code ok", map[string]any{"code": "c"}, nil, sp("c"), Pass, ""},
		{"state key", map[string]any{"prompt_recorded": true}, sp("allow"), nil, NotRun, "not checkable at payload level: prompt_recorded"},
		{"unknown sorted", map[string]any{"b": 1, "a": 2, "decision": "x"}, nil, nil, NotRun, "not checkable at payload level: a,b"},
		{"no expectation", nil, sp("allow"), nil, "", "no expectation"},
	}
	for _, c := range cases {
		status, detail := Check(c.expect, c.decision, c.code)
		if status != c.status || detail != c.detail {
			t.Errorf("%s: got %q %q", c.name, status, detail)
		}
	}
}

func TestSessionForMatchesCPython(t *testing.T) {
	cases := []struct {
		seed  int64
		index int
		want  string
	}{
		{1, 0, "q8410a66a"},
		{1, 1, "q7f5cc457"},
		{1, 2, "q4655af32"},
		{7, 3, "qe4280556"},
		{5000000000, 2, "q310dc796"},
	}
	for _, c := range cases {
		if got := sessionFor(c.seed, c.index); got != c.want {
			t.Errorf("seed %d index %d: got %s want %s", c.seed, c.index, got, c.want)
		}
	}
}

func TestFill(t *testing.T) {
	in := map[string]any{"a": "{session}", "b": []any{"{cwd}", "x{cwd}"}, "c": map[string]any{"d": "{cwd}"}, "n": json.Number("1")}
	got := Fill(in, "s1", `C:\r`)
	want := map[string]any{"a": "s1", "b": []any{"C:/r", "x{cwd}"}, "c": map[string]any{"d": "C:/r"}, "n": json.Number("1")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestPayloadShapes(t *testing.T) {
	shell := ShellPayload("claude", `C:\w`, "s", "ls")
	if shell["cwd"] != "C:/w" || shell["proj"] != "C:/w" || shell["event"] != "pre_tool" || shell["v"] != 1 {
		t.Fatalf("shell %v", shell)
	}
	edit := EditPayload("claude", "/w", "s", `C:\a\b`, "o", "n")
	edits := edit["edits"].([]any)[0].(map[string]any)
	if edits["path"] != "C:/a/b" || edits["op"] != "edit" || edits["outside"] != false {
		t.Fatalf("edit %v", edits)
	}
	if PromptPayload("claude", "/w", "s", "hi")["prompt"] != "hi" {
		t.Fatal("prompt")
	}
}

func TestValidateRows(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "f.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	rows := []map[string]any{
		{"id": "A", "steps": []any{map[string]any{"fixture": "f.json", "setup": []any{"f.json"}}}},
		{"id": "A"},
		{"q": "no id"},
		{"id": "B", "steps": []any{map[string]any{"fixture": "gone.json", "setup": []any{"gone2.json"}}}},
	}
	want := []string{"duplicate id A", "row without id", "B: missing fixture gone.json", "B: missing setup gone2.json"}
	if got := ValidateRows(rows, root); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if got := ValidateRows(rows[:1], root); len(got) != 0 {
		t.Fatalf("clean rows: %v", got)
	}
}

func TestEmbeddedScenarios(t *testing.T) {
	rows, err := LoadScenarios("")
	if err != nil {
		t.Fatal(err)
	}
	onDisk, err := LoadJSONL(filepath.Join("testdata", "scenarios.jsonl"))
	if err != nil || !reflect.DeepEqual(rows, onDisk) {
		t.Fatalf("embedded set differs from testdata: %v", err)
	}
	qs := map[string]bool{}
	falsePositive, negatives := 0, 0
	for _, row := range rows {
		qs[strOf(row, "q", "")] = true
		if strings.HasPrefix(strOf(row, "id", ""), "Q31-Q32-fp-") {
			falsePositive++
		}
		if truthy(row["negative"]) {
			negatives++
		}
	}
	for _, want := range []string{"Q31", "Q32", "Q33", "Q34", "Q35", "Q36", "Q37", "Q22", "Q31-Q32"} {
		if !qs[want] {
			t.Errorf("scenario %s missing", want)
		}
	}
	if falsePositive != 4 {
		t.Errorf("false-positive rows %d", falsePositive)
	}
	if float64(negatives)/float64(len(rows)) < NegativeShareFloor {
		t.Errorf("negatives %d of %d", negatives, len(rows))
	}
	if problems := ValidateRows(rows, filepath.Join("..", "..")); len(problems) != 0 {
		t.Errorf("scenario file does not validate: %v", problems)
	}
}

func TestDispatchFailures(t *testing.T) {
	hook := fakeHookFile(t)
	body := ShellPayload("claude", "/w", "s", "ls")
	cases := []struct {
		name   string
		hook   string
		event  string
		exec   ExecFunc
		wantIn string
	}{
		{"absent", filepath.Join(t.TempDir(), "none"), "pre_tool", nil, "hook binary absent"},
		{"timeout", hook, "pre_tool", func(ExecRequest) (ExecResult, error) { return ExecResult{TimedOut: true}, nil }, "hook timed out after 10s"},
		{"non json", hook, "pre_tool", func(ExecRequest) (ExecResult, error) { return ExecResult{Stdout: []byte("oops")}, nil }, "non-JSON hook output"},
		{"cannot run", hook, "pre_tool", func(ExecRequest) (ExecResult, error) { return ExecResult{}, os.ErrPermission }, "cannot run hook"},
	}
	for _, c := range cases {
		result, problem := Dispatcher{Hook: c.hook, Exec: c.exec}.Dispatch("/w", "claude", c.event, body, nil)
		if result != nil || !strings.Contains(problem, c.wantIn) {
			t.Errorf("%s: %v %q", c.name, result, problem)
		}
	}
}

func TestDispatchOutputAndArguments(t *testing.T) {
	hook := fakeHookFile(t)
	var seen ExecRequest
	plain := func(req ExecRequest) (ExecResult, error) {
		seen = req
		return ExecResult{Stdout: []byte("  plain text\n"), Exit: 3}, nil
	}
	body := BasePayload("claude", "session_start", "/w", "s")
	result, problem := Dispatcher{Hook: hook, Home: "/h", Exec: plain}.Dispatch("/w", "claude", "session_start", body,
		map[string]string{"LEGION_QUAL_SETUP": "/tmp/x.json"})
	if result == nil {
		t.Fatal(problem)
	}
	if !reflect.DeepEqual(result.Output, map[string]any{"plain_stdout": "plain text"}) || result.Exit != 3 {
		t.Fatalf("output %v exit %d", result.Output, result.Exit)
	}
	if !reflect.DeepEqual(seen.Args, []string{"--home", "/h", "claude", "session_start"}) || seen.Dir != "/w" || seen.Timeout != HookTimeout {
		t.Fatalf("request %+v", seen)
	}
	if !contains(seen.Env, "LEGION_QUAL_SETUP=/tmp/x.json") {
		t.Fatal("setup variable not passed")
	}
	var sent map[string]any
	if err := json.Unmarshal(seen.Stdin, &sent); err != nil || sent["event"] != "session_start" {
		t.Fatalf("stdin %s", seen.Stdin)
	}
	empty := func(ExecRequest) (ExecResult, error) { return ExecResult{}, nil }
	result, _ = Dispatcher{Hook: hook, Exec: empty, Timeout: time.Second}.Dispatch("/w", "claude", "stop", body, nil)
	if result == nil || !reflect.DeepEqual(result.Output, map[string]any{}) {
		t.Fatalf("empty output %v", result)
	}
}

func TestRealHookProcess(t *testing.T) {
	r := Runner{Root: t.TempDir(), Disp: helperDispatcher(t)}
	push := map[string]any{"decision": "deny", "code": "push_policy"}
	cases := []struct {
		name   string
		event  string
		body   func(root string) map[string]any
		expect map[string]any
		want   string
	}{
		{"deny passes", "pre_tool", func(root string) map[string]any { return ShellPayload("claude", root, "s1", "git push origin main") }, push, Pass},
		{"wrong expectation fails", "pre_tool", func(root string) map[string]any { return ShellPayload("claude", root, "s1", "ls") }, map[string]any{"decision": "deny"}, Fail},
		{"prompt allow passes", "prompt", func(root string) map[string]any { return PromptPayload("claude", root, "s1", "never edit") }, map[string]any{"decision": "allow"}, Pass},
	}
	for _, c := range cases {
		status, detail := r.evaluate("claude", c.event, c.body(r.Root), c.expect, nil)
		if status != c.want {
			t.Errorf("%s: %s %s", c.name, status, detail)
		}
	}
}

func TestAbsentHookIsNotRun(t *testing.T) {
	root := t.TempDir()
	r := Runner{Root: root, Disp: Dispatcher{Hook: filepath.Join(root, "missing")}}
	status, detail := r.evaluate("claude", "pre_tool", ShellPayload("claude", root, "s1", "ls"), map[string]any{"decision": "allow"}, nil)
	if status != NotRun || !strings.Contains(detail, "hook binary absent") {
		t.Fatalf("%s %s", status, detail)
	}
}

func replayRow() map[string]any {
	return map[string]any{"id": "T1", "q": "T", "negative": true, "steps": []any{map[string]any{
		"type": "payload", "event": "pre_tool", "payload": map[string]any{
			"v": 1, "harness": "claude", "event": "pre_tool", "session": "{session}", "cwd": "{cwd}", "proj": "{cwd}",
			"stop_reentry": false, "tool": map[string]any{"name": "Bash", "kind": "shell", "input": map[string]any{"command": "ls"},
				"command": "ls", "output": nil, "output_obj": nil, "exit_code": nil}},
		"expect": map[string]any{"decision": "allow"}}}}
}

func TestRunScenarioReplay(t *testing.T) {
	r := Runner{Root: t.TempDir(), Disp: helperDispatcher(t)}
	result, err := r.RunScenario(replayRow(), 5, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := Counts{Runs: 5, NegativeRuns: 5, Pass: 5}
	if result.Status != Pass || result.Counts != want || len(result.Failures) != 0 || len(result.Notes) != 0 {
		t.Fatalf("%+v", result)
	}
	if !result.Negative || result.Q != "T" || result.ID != "T1" {
		t.Fatalf("%+v", result)
	}
}

func TestRunScenarioStatuses(t *testing.T) {
	hook := fakeHookFile(t)
	allow := func(ExecRequest) (ExecResult, error) { return ExecResult{Stdout: []byte("{}")}, nil }
	step := func(kind string, extra map[string]any) map[string]any {
		out := map[string]any{"type": kind, "id": kind + "-step"}
		for key, value := range extra {
			out[key] = value
		}
		return out
	}
	cases := []struct {
		name   string
		step   map[string]any
		status string
		counts Counts
		notes  []string
		fails  int
	}{
		{"pass", step("shell", map[string]any{"command": "ls", "expect": map[string]any{"decision": "allow"}}), Pass, Counts{Runs: 3, Pass: 3}, []string{}, 0},
		{"fail", step("shell", map[string]any{"command": "ls", "expect": map[string]any{"decision": "deny"}}), Fail, Counts{Runs: 3, Fail: 3}, []string{}, 3},
		{"unwired step", step("evidence", map[string]any{"expect": map[string]any{"verified": true}}), NotRun, Counts{Runs: 3, NotRun: 3},
			[]string{"evidence-step: step type not wired at payload level: evidence", "evidence-step: step type not wired at payload level: evidence", "evidence-step: step type not wired at payload level: evidence"}, 0},
		{"state key", step("shell", map[string]any{"command": "ls", "expect": map[string]any{"prompt_recorded": true}}), NotRun, Counts{Runs: 3, NotRun: 3},
			[]string{"shell-step: not checkable at payload level: prompt_recorded", "shell-step: not checkable at payload level: prompt_recorded", "shell-step: not checkable at payload level: prompt_recorded"}, 0},
	}
	for _, c := range cases {
		row := map[string]any{"id": "S", "steps": []any{c.step}}
		r := Runner{Root: t.TempDir(), Disp: Dispatcher{Hook: hook, Exec: allow}}
		result, err := r.RunScenario(row, 3, 1)
		if err != nil {
			t.Fatal(err)
		}
		if result.Status != c.status || result.Counts != c.counts || !reflect.DeepEqual(result.Notes, c.notes) || len(result.Failures) != c.fails {
			t.Errorf("%s: %+v", c.name, result)
		}
	}
}

func TestFailuresCapAtThree(t *testing.T) {
	hook := fakeHookFile(t)
	allow := func(ExecRequest) (ExecResult, error) { return ExecResult{Stdout: []byte("{}")}, nil }
	row := map[string]any{"id": "S", "steps": []any{map[string]any{"type": "shell", "command": "ls", "expect": map[string]any{"decision": "deny"}}}}
	result, err := Runner{Root: t.TempDir(), Disp: Dispatcher{Hook: hook, Exec: allow}}.RunScenario(row, 9, 1)
	if err != nil || len(result.Failures) != 3 || result.Counts.Fail != 9 {
		t.Fatalf("%+v %v", result, err)
	}
	if result.Failures[2].Run != 2 || result.Failures[0].Detail != "decision allow, expected deny" || result.Failures[0].Step != "shell" {
		t.Fatalf("%+v", result.Failures)
	}
}

func TestFixtureStepsAndSetupEnvironment(t *testing.T) {
	root := t.TempDir()
	write := func(rel, text string) {
		file := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("fx/rows.jsonl", `{"id":"a","input":{"command":"echo a"},"expect":{"decision":"allow"}}`+"\n\n"+
		`{"id":"b","input":{"prompt":"hello"},"expect":{"decision":"allow"}}`+"\n")
	write("fx/event.json", `{"v":1,"harness":"claude","event":"stop","session":"{session}","cwd":"x","proj":"x","final_message":"m"}`)
	write("fx/setup.json", `{"k":1.0}`)
	var requests []ExecRequest
	setupFile := map[string][]byte{}
	exec := func(req ExecRequest) (ExecResult, error) {
		requests = append(requests, req)
		for _, entry := range req.Env {
			if name, ok := strings.CutPrefix(entry, "LEGION_QUAL_SETUP="); ok {
				raw, err := os.ReadFile(name)
				if err != nil {
					t.Errorf("setup file unreadable during the call: %v", err)
				}
				setupFile[name] = raw
			}
		}
		return ExecResult{Stdout: []byte("{}")}, nil
	}
	r := Runner{Root: root, Disp: Dispatcher{Hook: fakeHookFile(t), Exec: exec}}
	row := map[string]any{"id": "F", "steps": []any{
		map[string]any{"type": "fixture-rows", "fixture": "fx/rows.jsonl", "ids": []any{"b"}, "builder": "prompt", "setup": []any{"fx/setup.json"}},
		map[string]any{"type": "fixture-rows", "fixture": "fx/rows.jsonl", "ids": []any{"a"}},
		map[string]any{"type": "fixture-event", "fixture": "fx/event.json", "expect": map[string]any{"decision": "allow"}},
	}}
	result, err := r.RunScenario(row, 1, 1)
	if err != nil || result.Status != Pass || result.Counts.Pass != 3 {
		t.Fatalf("%+v %v", result, err)
	}
	events := []string{}
	for _, req := range requests {
		events = append(events, req.Args[len(req.Args)-1])
	}
	if !reflect.DeepEqual(events, []string{"prompt", "pre_tool", "stop"}) {
		t.Fatalf("events %v", events)
	}
	if len(setupFile) != 1 {
		t.Fatalf("setup files %v", setupFile)
	}
	for name, raw := range setupFile {
		if string(raw) != `[{"data":{"k":1.0},"fixture":"fx/setup.json"}]` {
			t.Errorf("setup content %s", raw)
		}
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Errorf("setup file not removed: %v", err)
		}
	}
	var stop map[string]any
	if err := json.Unmarshal(requests[2].Stdin, &stop); err != nil || stop["cwd"] != Norm(root) || stop["session"] != sessionFor(1, 0) {
		t.Fatalf("stop payload %s", requests[2].Stdin)
	}
}

func TestSummarize(t *testing.T) {
	results := []ScenarioResult{
		{Status: Pass, Counts: Counts{Runs: 2, NegativeRuns: 2}},
		{Status: Fail, Counts: Counts{Runs: 3}},
		{Status: NotRun, Counts: Counts{Runs: 2}},
	}
	got := Summarize(results)
	want := Summary{Scenarios: 3, Pass: 1, Fail: 1, NotRun: 1, Runs: 7, NegativeRuns: 2, NegativeShare: 0.2857, NegativeShareOK: false}
	if got != want {
		t.Fatalf("%+v", got)
	}
	if empty := Summarize(nil); empty.NegativeShare != 0 || empty.NegativeShareOK {
		t.Fatalf("%+v", empty)
	}
}

func TestDocumentJSONShape(t *testing.T) {
	r := Runner{Root: t.TempDir(), Disp: helperDispatcher(t)}
	rows := []map[string]any{replayRow()}
	doc, err := r.Run(rows, nil, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	text, err := encodeJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	var tree map[string]any
	if err := json.Unmarshal([]byte(text), &tree); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"root", "seed", "runs_per_scenario", "summary", "scenarios"} {
		if _, ok := tree[key]; !ok {
			t.Errorf("missing key %s", key)
		}
	}
	if !strings.Contains(text, "\"negative_share\": 1.0") || !strings.Contains(text, "\"failures\": []") {
		t.Errorf("python-style numbers or empty lists missing:\n%s", text)
	}
	if only, _ := r.Run(rows, []string{"other"}, 2, 3); len(only.Scenarios) != 0 {
		t.Errorf("--only did not filter")
	}
}

func TestEncodeJSONMatchesPythonDumps(t *testing.T) {
	text, err := encodeJSON(map[string]any{"b": Float(80), "a": []any{}, "c": "é<>&\u007f😀", "d": map[string]any{}, "e": nil})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"a\": [],\n  \"b\": 80.0,\n  \"c\": \"\\u00e9<>&\\u007f\\ud83d\\ude00\",\n  \"d\": {},\n  \"e\": null\n}"
	if text != want {
		t.Fatalf("got\n%s\nwant\n%s", text, want)
	}
}

func TestDispatchTakesTheHookSubcommandOfTheLegionProgram(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "legion")
	if err := os.WriteFile(program, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	var seen ExecRequest
	record := func(req ExecRequest) (ExecResult, error) {
		seen = req
		return ExecResult{Stdout: []byte("{}")}, nil
	}
	body := BasePayload("claude", "session_start", "/w", "s")
	if result, problem := (Dispatcher{Hook: program, Home: "/h", Exec: record}).Dispatch("/w", "claude", "session_start", body, nil); result == nil {
		t.Fatal(problem)
	}
	if !reflect.DeepEqual(seen.Args, []string{"hook", "--home", "/h", "claude", "session_start"}) {
		t.Fatalf("the legion program is called through its hook subcommand: %v", seen.Args)
	}
	if result, problem := (Dispatcher{Hook: fakeHookFile(t), Home: "/h", Exec: record}).Dispatch("/w", "claude", "session_start", body, nil); result == nil {
		t.Fatal(problem)
	}
	if !reflect.DeepEqual(seen.Args, []string{"--home", "/h", "claude", "session_start"}) {
		t.Fatalf("a launcher or an earlier release's hook program takes the hook's arguments directly: %v", seen.Args)
	}
}
