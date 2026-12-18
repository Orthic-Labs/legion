package qualify

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func num(s string) json.Number { return json.Number(s) }

func scenarioDoc(id, status string, counts map[string]any, extra map[string]any) map[string]any {
	item := map[string]any{"id": id, "q": id, "status": status, "counts": counts}
	for key, value := range extra {
		item[key] = value
	}
	return item
}

func counts(runs, negative, fail, notRun string) map[string]any {
	return map[string]any{"runs": num(runs), "negative_runs": num(negative), "fail": num(fail), "not_run": num(notRun)}
}

func TestRenderMixedRun(t *testing.T) {
	doc := map[string]any{
		"summary": map[string]any{"scenarios": num("2"), "pass": num("1"), "fail": num("0"), "not_run": num("1"), "negative_share": num("0.5")},
		"scenarios": []any{
			scenarioDoc("Q34", Pass, counts("2", "0", "0", "0"), nil),
			scenarioDoc("Q33", NotRun, counts("2", "0", "0", "2"), map[string]any{"notes": []any{"hook binary absent"}}),
		}}
	latency := []map[string]any{{"host": "mac", "status": Pass, "highest_event_p95_ms": num("12.5"), "stop_max_ms": num("80.0"), "hook": "/bin/lg-hook"}}
	text, verdict := Render([]System{{Label: "1.0.1", Document: doc}}, latency)
	if verdict != NotRun {
		t.Fatalf("mixed run must not read as pass: %s", verdict)
	}
	for _, want := range []string{
		"# Legion 1.0.1 qualification report\n\nVerdict: **not-run**\n\nA scenario or host that is not-run is not verified. Only a pass seen in this run counts.\n\n## Scenarios\n\n",
		"| System | Scenario | Q | Status | Runs | Negative runs | Fail | Not run | Outcome |\n| --- | --- | --- | --- | ---: | ---: | ---: | ---: | --- |\n",
		"| 1.0.1 | Q34 | Q34 | pass | 2 | 0 | 0 | 0 |  |\n",
		"| 1.0.1 | Q33 | Q33 | not-run | 2 | 0 | 0 | 2 |  |\n",
		"## Summary by system\n\n| System | Scenarios | Pass | Fail | Not run | Negative share |\n| --- | ---: | ---: | ---: | ---: | ---: |\n| 1.0.1 | 2 | 1 | 0 | 1 | 0.5 |\n",
		"## Hook latency (C12)\n\n| Host | Status | Highest event p95 (ms, limit 150) | Stop max (ms, limit 2000) | Hook | Reason |\n| --- | --- | ---: | ---: | --- | --- |\n",
		"| mac | pass | 12.5 | 80.0 | /bin/lg-hook | - |\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "## Failures") || !strings.HasSuffix(text, "|\n\n") {
		t.Errorf("tail wrong:\n%s", text)
	}
}

func TestOverallVerdicts(t *testing.T) {
	pass := scenarioDoc("A", Pass, counts("1", "0", "0", "0"), nil)
	fail := map[string]any{"id": "X", "status": Fail, "counts": map[string]any{"fail": num("1")}}
	cases := []struct {
		name      string
		scenarios []any
		latency   []map[string]any
		want      string
	}{
		{"nothing", nil, nil, NotRun},
		{"all pass", []any{pass}, nil, Pass},
		{"pass with latency pass", []any{pass}, []map[string]any{{"status": Pass}}, Pass},
		{"pass with latency not-run", []any{pass}, []map[string]any{{"status": NotRun}}, NotRun},
		{"latency fail", []any{pass}, []map[string]any{{"status": Fail}}, Fail},
		{"scenario fail beats not-run", []any{fail, scenarioDoc("B", NotRun, nil, nil)}, nil, Fail},
		{"missing status", []any{map[string]any{"id": "Z"}}, nil, NotRun},
	}
	for _, c := range cases {
		doc := map[string]any{"scenarios": c.scenarios}
		_, verdict := Render([]System{{Label: "s", Document: doc}}, c.latency)
		if verdict != c.want {
			t.Errorf("%s: %s", c.name, verdict)
		}
	}
	if _, verdict := Render(nil, nil); verdict != NotRun {
		t.Errorf("empty report: %s", verdict)
	}
}

func TestRenderFailuresAndEscaping(t *testing.T) {
	doc := map[string]any{"scenarios": []any{
		scenarioDoc("Q|1", Fail, counts("3", "0", "2", "0"), map[string]any{"outcome": "a|b\nc"}),
		map[string]any{"status": nil},
	}}
	latency := []map[string]any{{"status": NotRun, "reason": "hook binary absent: x"}}
	text, verdict := Render([]System{{Label: "L", Document: doc}}, latency)
	if verdict != Fail {
		t.Fatalf("verdict %s", verdict)
	}
	for _, want := range []string{
		"| L | Q\\|1 | Q\\|1 | fail | 3 | 0 | 2 | 0 | a\\|b c |\n",
		"| L | None | None | None | 0 | 0 | 0 | 0 |  |\n",
		"| L | 0 | 0 | 0 | 0 | 0 |\n",
		"| None | not-run | - | - | - | hook binary absent: x |\n",
		"## Failures\n\n- L Q|1: 2 failing run(s)\n\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if !strings.HasSuffix(text, "failing run(s)\n\n") {
		t.Errorf("tail wrong:\n%s", text)
	}
}

func TestRenderLegacyPythonLatencyColumn(t *testing.T) {
	latency := []map[string]any{{"host": "old", "status": Pass, "python": "3.14"}}
	text, _ := Render(nil, latency)
	if !strings.Contains(text, "| old | pass | - | - | 3.14 | - |\n") {
		t.Errorf("legacy row:\n%s", text)
	}
}

func TestLoadDocumentKeepsNumberText(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "lat.json")
	if err := os.WriteFile(file, []byte(`{"host":"mac","status":"pass","stop_max_ms":80.0,"highest_event_p95_ms":12.5}`), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadDocument(file)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := Render(nil, []map[string]any{doc})
	if !strings.Contains(text, "| mac | pass | 12.5 | 80.0 | - | - |\n") {
		t.Errorf("%s", text)
	}
	bad := filepath.Join(dir, "list.json")
	if err := os.WriteFile(bad, []byte(`[1]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDocument(bad); err == nil {
		t.Error("a JSON list is not a report input")
	}
	if _, err := LoadDocument(filepath.Join(dir, "none.json")); err == nil {
		t.Error("a missing file is an error")
	}
}

func TestRunReportExitCodes(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return file
	}
	passing := write("pass.json", `{"summary":{},"scenarios":[{"id":"Q34","q":"Q34","status":"pass","counts":{"runs":1,"negative_runs":0,"fail":0,"not_run":0}}]}`)
	failing := write("fail.json", `{"scenarios":[{"id":"X","status":"fail","counts":{"fail":1}}]}`)
	out := filepath.Join(dir, "report.md")
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"pass", []string{"--results", "1.0.1=" + passing, "--out", out}, 0},
		{"fail", []string{"--results", "1.0.1=" + failing}, 1},
		{"no label", []string{"--results", passing}, 2},
		{"missing file", []string{"--latency", filepath.Join(dir, "none.json")}, 1},
		{"bad flag", []string{"--nope"}, 2},
	}
	for _, c := range cases {
		var stdout, stderr strings.Builder
		if got := RunReport(c.args, &stdout, &stderr); got != c.want {
			t.Errorf("%s: exit %d stderr %s", c.name, got, stderr.String())
		}
	}
	written, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(written), "Verdict: **pass**") {
		t.Errorf("report file: %v %s", err, written)
	}
}

func TestCommandsRequireHookFlag(t *testing.T) {
	var stdout, stderr strings.Builder
	if code := RunHookLatency([]string{"--host", "mac"}, &stdout, &stderr); code != 2 {
		t.Errorf("hook-latency without --hook: %d", code)
	}
	if code := RunHookLatency([]string{"--hook", "x"}, &stdout, &stderr); code != 2 {
		t.Errorf("hook-latency without --host: %d", code)
	}
	if code := RunScenarios([]string{"--runs", "1"}, &stdout, &stderr); code != 2 {
		t.Errorf("qualify-scenarios without --hook: %d", code)
	}
	if code := RunHookLatency([]string{"--hook", "x", "--host", "h", "--runs", "0"}, &stdout, &stderr); code != 2 {
		t.Errorf("zero runs: %d", code)
	}
}

func TestRunLiveClaudeCommandDefaultsToNotExecuted(t *testing.T) {
	var stdout, stderr strings.Builder
	if code := RunLiveClaude([]string{"--ids", "Q01,Q02"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d %s", code, stderr.String())
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(stdout.String()), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["executed"] != false || len(doc["results"].([]any)) != 2 {
		t.Errorf("%v", doc)
	}
}

func TestRunHookLatencyCommandWithAbsentHook(t *testing.T) {
	var stdout, stderr strings.Builder
	code := RunHookLatency([]string{"--hook", filepath.Join(t.TempDir(), "none"), "--host", "mac", "--runs", "1"}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), `"status": "not-run"`) || !strings.Contains(stdout.String(), "hook binary absent") {
		t.Errorf("exit %d\n%s", code, stdout.String())
	}
}
