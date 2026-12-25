package telemetrydb

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const traceID = "01234567-89ab-4cde-8f01-23456789abcd"

// The word zebra stands for all that must not be kept.
var claudeLines = []string{
	`{"type":"user","uuid":"u1","parentUuid":null,"timestamp":"2026-01-02T00:00:00.000Z","cwd":"/work/here","version":"2.1.3","sessionId":"x","message":{"content":"zebra prompt"}}`,
	`{"type":"assistant","uuid":"a1","parentUuid":"u1","timestamp":"2026-01-02T00:00:01Z","cwd":"/work/here","version":"2.1.3","message":{"model":"claude-x","content":[{"type":"text","text":"zebra reply"},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"cd zebra && go test ./zebra -run Zebra"}}]}}`,
	`{"type":"user","uuid":"u2","parentUuid":"a1","timestamp":"2026-01-02T00:00:09Z","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"Exit code 1\nzebra.go:1: password=zebra"}]},"toolUseResult":"Error: zebra"}`,
	`{"type":"assistant","uuid":"a2","parentUuid":"u2","timestamp":"2026-01-02T00:00:10Z","message":{"model":"claude-x","content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"go test ./zebra"}},{"type":"tool_use","id":"t3","name":"Skill","input":{"skill":"legion:debug","args":"zebra"}},{"type":"tool_use","id":"t4","name":"Odd","input":{"command":{"zebra":1}}}]}}`,
	`{"type":"user","uuid":"u3","parentUuid":"a2","timestamp":"2026-01-02T00:00:12Z","message":{"content":[{"type":"tool_result","tool_use_id":"t2","is_error":false,"content":[{"type":"text","text":"ok zebra"}]},{"type":"tool_result","tool_use_id":"t3","content":"zebra"},{"type":"tool_result","tool_use_id":"t4","is_error":true,"content":"PreToolUse:Odd hook error: zebra"}]},"toolUseResult":{"durationMs":7}}`,
	`{"type":"system","subtype":"compact_boundary","uuid":"c1","parentUuid":null,"timestamp":"2026-01-02T00:01:00Z","content":"zebra"}`,
	`{"type":"assistant","uuid":"a3","parentUuid":"elsewhere","timestamp":"2026-01-02T00:02:00Z","message":{"model":"<synthetic>","content":[{"type":"tool_use","id":"t5","name":"Bash","input":{"command":"sleep 100"}}]}}`,
}

var codexLines = []string{
	`{"timestamp":"2026-01-02T00:00:00.000Z","type":"session_meta","payload":{"id":"x","cwd":"/work/here","cli_version":"0.9.0","base_instructions":{"text":"zebra"}}}`,
	`{"timestamp":"2026-01-02T00:00:01.000Z","type":"turn_context","payload":{"cwd":"/work/here","model":"gpt-x"}}`,
	`{"timestamp":"2026-01-02T00:00:02.000Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"c1","arguments":"{\"cmd\":\"cargo test zebra\"}"}}`,
	`{"timestamp":"2026-01-02T00:00:03.000Z","type":"response_item","payload":{"type":"function_call_output","call_id":"c1","output":"Chunk ID: 1\nProcess exited with code 101\nzebra"}}`,
	`{"timestamp":"2026-01-02T00:00:04.000Z","type":"response_item","payload":{"type":"function_call","name":"shell","call_id":"c2","arguments":"{\"command\":[\"bash\",\"-lc\",\"cargo test zebra\"]}"}}`,
	`{"timestamp":"2026-01-02T00:00:05.000Z","type":"event_msg","payload":{"type":"exec_command_end","call_id":"c2","exit_code":0,"duration":{"secs":2,"nanos":500000000}}}`,
	`{"timestamp":"2026-01-02T00:00:05.000Z","type":"response_item","payload":{"type":"function_call_output","call_id":"c2","output":"zebra"}}`,
	`{"timestamp":"2026-01-02T00:00:06.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c3","input":"zebra()"}}`,
	`{"timestamp":"2026-01-02T00:00:07.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"c3","output":[{"type":"input_text","text":"zebra"}]}}`,
	`{"timestamp":"2026-01-02T00:00:08.000Z","type":"compacted","payload":{"message":"zebra"}}`,
}

func transcript(t *testing.T, path string, lines []string, tail string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+tail), 0o600); err != nil {
		t.Fatal(err)
	}
}

func traceOf(t *testing.T, home string, args ...string) (Traced, string) {
	t.Helper()
	where := Harnesses{Claude: []string{filepath.Join(home, ".claude")}, Codex: []string{filepath.Join(home, ".codex")}}
	var out, text, diag bytes.Buffer
	if code := RunTrace(t.Context(), home, where, append(slices.Clone(args), "--json"), &out, &diag); code != 0 {
		t.Fatalf("exit %d: %s", code, diag.String())
	}
	var all struct{ Sessions []Traced }
	if err := json.Unmarshal(out.Bytes(), &all); err != nil || len(all.Sessions) != 1 {
		t.Fatal(err, out.String())
	}
	if code := RunTrace(t.Context(), home, where, append(slices.Clone(args), "--calls"), &text, &diag); code != 0 {
		t.Fatalf("exit %d: %s", code, diag.String())
	}
	return all.Sessions[0], text.String()
}

func inJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func noWords(t *testing.T, home string) {
	t.Helper()
	if err := filepath.WalkDir(filepath.Join(home, ".legion"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if bytes.Contains(bytes.ToLower(raw), []byte("zebra")) {
			t.Errorf("%s holds words of the session", path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAPastClaudeSession(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "projects", "here", traceID+".jsonl")
	transcript(t, path, claudeLines, "\n")
	got, text := traceOf(t, home, traceID)
	if got.Harness != "claude" || inJSON(t, got.Versions) != `["2.1.3"]` || inJSON(t, got.Models) != `["claude-x"]` || got.FirstAt != "2026-01-02T00:00:01.000Z" {
		t.Errorf("%+v", got)
	}
	if want := `[{"name":"pass","count":2},{"name":"fail","count":1},{"name":"refused","count":1},{"name":"without an end","count":1}]`; inJSON(t, got.Outcomes) != want {
		t.Errorf("%s", inJSON(t, got.Outcomes))
	}
	if want := `{"name":"go test","tool":"Bash","count":2,"failed":1}`; inJSON(t, got.Tools[0]) != want {
		t.Errorf("%s", inJSON(t, got.Tools))
	}
	if len(got.Skills) != 1 || got.Skills[0].Name != "legion:debug" {
		t.Errorf("%+v", got.Skills)
	}
	if len(got.Problems) != 1 || got.Problems[0].Example != "go test exit 1" || got.Problems[0].State != "recovered" {
		t.Errorf("%+v", got.Problems)
	}
	if len(got.Gaps) != 2 || !strings.HasSuffix(got.Gaps[0], compacted) || !strings.HasSuffix(got.Gaps[1], missing) {
		t.Errorf("%v", got.Gaps)
	}
	if strings.Contains(strings.ToLower(text), "zebra") || !strings.Contains(text, "passed later") || !strings.Contains(text, "Not in this history") {
		t.Error(text)
	}
	if again, _ := traceOf(t, home, path); inJSON(t, again) != inJSON(t, got) {
		t.Errorf("read again it is\n%s\nnot\n%s", inJSON(t, again), inJSON(t, got))
	}
	noWords(t, home)
	if _, err := os.Stat(Open(Homes{home}, nil).Path); !os.IsNotExist(err) {
		t.Errorf("the live database was touched: %v", err)
	}
}

func TestAPastCodexSession(t *testing.T) {
	home := t.TempDir()
	transcript(t, filepath.Join(home, ".codex", "sessions", "2026", "01", "02", "rollout-2026-01-02T00-00-00-"+traceID+".jsonl"), codexLines, "\n")
	got, text := traceOf(t, home, traceID)
	if got.Session != traceID || got.Harness != "codex" || inJSON(t, got.Versions) != `["0.9.0"]` || inJSON(t, got.Models) != `["gpt-x"]` {
		t.Errorf("%+v", got)
	}
	if want := `[{"name":"fail","count":1},{"name":"pass","count":1},{"name":"unknown","count":1}]`; inJSON(t, got.Outcomes) != want {
		t.Errorf("%s", inJSON(t, got.Outcomes))
	}
	if len(got.Problems) != 1 || got.Problems[0].Example != "cargo test exit 101" || got.Problems[0].State != "recovered" {
		t.Errorf("%+v", got.Problems)
	}
	if len(got.Gaps) != 1 || !strings.Contains(text, "2500") || strings.Contains(strings.ToLower(text), "zebra") {
		t.Errorf("%v\n%s", got.Gaps, text)
	}
	noWords(t, home)
}

// A session can be read while it goes on, with a line half written, and its
// file can be replaced by another.
func TestAPastSessionThatGrowsOrIsReplaced(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, traceID+".jsonl")
	transcript(t, path, claudeLines[:2], "\n"+claudeLines[2][:40])
	if got, _ := traceOf(t, home, path); inJSON(t, got.Outcomes) != `[{"name":"without an end","count":1}]` || len(got.Gaps) != 0 {
		t.Fatalf("%+v", got)
	}
	transcript(t, path, claudeLines[:3], "\nnot json\n")
	got, _ := traceOf(t, home, path)
	if inJSON(t, got.Outcomes) != `[{"name":"fail","count":1}]` || len(got.Gaps) != 1 || got.Gaps[0] != "1 lines cannot be read" {
		t.Fatalf("%+v", got)
	}
	transcript(t, path, append([]string{claudeLines[0], strings.Replace(claudeLines[1], "go test", "go vet_", 1)}, claudeLines[2]), "\n")
	got, _ = traceOf(t, home, path)
	if len(got.Tools) != 1 || got.Tools[0].Name != "go test" || !strings.Contains(strings.Join(got.Gaps, " "), "contradict") {
		t.Errorf("the last one won, or nothing says that it is another: %+v", got)
	}
}

func TestATraceNeedsANamedSession(t *testing.T) {
	home := t.TempDir()
	where := Harnesses{Claude: []string{filepath.Join(home, ".claude")}}
	for _, args := range [][]string{{}, {traceID}, {"../" + traceID}, {"*"}, {home}} {
		var out, diag bytes.Buffer
		if code := RunTrace(t.Context(), home, where, args, &out, &diag); code != 2 || diag.Len() == 0 {
			t.Errorf("%v: exit %d %s", args, code, diag.String())
		}
	}
	for _, project := range []string{"one", "two"} {
		transcript(t, filepath.Join(home, ".claude", "projects", project, traceID+".jsonl"), claudeLines, "\n")
	}
	var out, diag bytes.Buffer
	if code := RunTrace(t.Context(), home, where, []string{traceID}, &out, &diag); code != 2 || !strings.Contains(diag.String(), "several transcripts") {
		t.Errorf("exit %d %s", code, diag.String())
	}
}
