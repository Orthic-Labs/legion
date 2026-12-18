package qualify

import (
	_ "embed"
	"fmt"
	"math"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	Pass   = "pass"
	Fail   = "fail"
	NotRun = "not-run"

	DefaultRuns        = 200
	NegativeShareFloor = 0.30
)

var payloadKeys = []string{"decision", "code"}

//go:embed testdata/scenarios.jsonl
var embeddedScenarios string

func Norm(p string) string {
	return strings.ReplaceAll(p, "\\", "/")
}

func parseJSONL(text string) ([]map[string]any, error) {
	var rows []map[string]any
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var row map[string]any
		if err := decodeStrict([]byte(line), &row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func LoadJSONL(file string) ([]map[string]any, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return parseJSONL(string(raw))
}

func LoadScenarios(file string) ([]map[string]any, error) {
	if file == "" {
		return parseJSONL(embeddedScenarios)
	}
	return LoadJSONL(file)
}

func LoadJSON(file string) (any, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var v any
	if err := decodeStrict(raw, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return v, nil
}

func P95(values []float64) (float64, bool) {
	if len(values) == 0 {
		return 0, false
	}
	ordered := append([]float64(nil), values...)
	sort.Float64s(ordered)
	rank := int(math.Ceil(0.95 * float64(len(ordered))))
	if rank < 1 {
		rank = 1
	}
	return ordered[rank-1], true
}

func BasePayload(harness, event, cwd, session string) map[string]any {
	return map[string]any{"v": 1, "harness": harness, "event": event, "session": session,
		"cwd": Norm(cwd), "proj": Norm(cwd), "stop_reentry": false}
}

func ShellPayload(harness, cwd, session, command string) map[string]any {
	body := BasePayload(harness, "pre_tool", cwd, session)
	body["tool"] = map[string]any{"name": "Bash", "kind": "shell", "input": map[string]any{"command": command},
		"command": command, "output": nil, "output_obj": nil, "exit_code": nil}
	return body
}

func EditPayload(harness, cwd, session, filePath, old, replacement string) map[string]any {
	body := BasePayload(harness, "pre_tool", cwd, session)
	body["tool"] = map[string]any{"name": "Edit", "kind": "edit",
		"input":   map[string]any{"file_path": filePath, "old_string": old, "new_string": replacement},
		"command": nil, "output": nil, "output_obj": nil, "exit_code": nil}
	body["edits"] = []any{map[string]any{"path": Norm(filePath), "abs": Norm(filePath), "outside": false,
		"old": old, "new": replacement, "op": "edit"}}
	return body
}

func PromptPayload(harness, cwd, session, prompt string) map[string]any {
	body := BasePayload(harness, "prompt", cwd, session)
	body["prompt"] = prompt
	return body
}

func strPtr(v any) *string {
	switch t := v.(type) {
	case nil:
		return nil
	case string:
		return &t
	}
	s := pyStr(v)
	return &s
}

func Decide(output any) (*string, *string) {
	m, ok := output.(map[string]any)
	if !ok {
		return nil, nil
	}
	code := strPtr(m["code"])
	if cont, ok := m["continue"].(bool); ok && !cont {
		halt := "halt"
		return &halt, code
	}
	if specific, ok := m["hookSpecificOutput"].(map[string]any); ok {
		if code == nil {
			code = strPtr(specific["code"])
		}
		if value, present := specific["permissionDecision"]; present {
			return strPtr(value), code
		}
	}
	if m["decision"] == "block" {
		deny := "deny"
		return &deny, code
	}
	allow := "allow"
	return &allow, code
}

func Check(expect map[string]any, decision, code *string) (string, string) {
	if len(expect) == 0 {
		return "", "no expectation"
	}
	var unknown []string
	for key := range expect {
		if !contains(payloadKeys, key) {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return NotRun, "not checkable at payload level: " + strings.Join(unknown, ",")
	}
	if want, ok := expect["decision"]; ok {
		wantText, isText := want.(string)
		if !isText || decision == nil || *decision != wantText {
			return Fail, fmt.Sprintf("decision %s, expected %s", pyStrPtr(decision), pyStr(want))
		}
	}
	if want, ok := expect["code"]; ok {
		if code == nil {
			return NotRun, "code not carried by hook output"
		}
		if wantText, isText := want.(string); !isText || wantText != *code {
			return Fail, fmt.Sprintf("code %s, expected %s", *code, pyStr(want))
		}
	}
	return Pass, ""
}

func Fill(template any, session, cwd string) any {
	switch t := template.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for key, value := range t {
			out[key] = Fill(value, session, cwd)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, value := range t {
			out[i] = Fill(value, session, cwd)
		}
		return out
	case string:
		if t == "{session}" {
			return session
		}
		if t == "{cwd}" {
			return Norm(cwd)
		}
	}
	return template
}

type Step struct {
	Type    string
	ID      string
	Harness string
	Builder string
	Fixture string
	Row     map[string]any
	Expect  map[string]any
	Setup   []string
	Raw     map[string]any
}

type Counts struct {
	Runs         int `json:"runs"`
	NegativeRuns int `json:"negative_runs"`
	Pass         int `json:"pass"`
	Fail         int `json:"fail"`
	NotRun       int `json:"not_run"`
}

type Failure struct {
	Run    int    `json:"run"`
	Step   string `json:"step"`
	Detail string `json:"detail"`
}

type ScenarioResult struct {
	ID       string    `json:"id"`
	Q        any       `json:"q"`
	Title    string    `json:"title"`
	Outcome  string    `json:"outcome"`
	Negative bool      `json:"negative"`
	Status   string    `json:"status"`
	Counts   Counts    `json:"counts"`
	Failures []Failure `json:"failures"`
	Notes    []string  `json:"notes"`
}

type Summary struct {
	Scenarios       int   `json:"scenarios"`
	Pass            int   `json:"pass"`
	Fail            int   `json:"fail"`
	NotRun          int   `json:"not_run"`
	Runs            int   `json:"runs"`
	NegativeRuns    int   `json:"negative_runs"`
	NegativeShare   Float `json:"negative_share"`
	NegativeShareOK bool  `json:"negative_share_ok"`
}

type Document struct {
	Root            string           `json:"root"`
	Seed            int64            `json:"seed"`
	RunsPerScenario int              `json:"runs_per_scenario"`
	Summary         Summary          `json:"summary"`
	Scenarios       []ScenarioResult `json:"scenarios"`
}

type Runner struct {
	Root string
	Disp Dispatcher
}

func (r Runner) path(rel string) string {
	return filepath.Join(r.Root, filepath.FromSlash(rel))
}

func (r Runner) stepsFor(row map[string]any) ([]Step, error) {
	var out []Step
	for _, entry := range listOf(row, "steps") {
		step, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		kind := strOf(step, "type", "")
		harness := strOf(step, "harness", "claude")
		setup := strsOf(step, "setup")
		switch kind {
		case "fixture-rows":
			rows, err := LoadJSONL(r.path(strOf(step, "fixture", "")))
			if err != nil {
				return nil, err
			}
			wanted := strsOf(step, "ids")
			for _, item := range rows {
				id := strOf(item, "id", "")
				if len(wanted) > 0 && !contains(wanted, id) {
					continue
				}
				out = append(out, Step{Type: "fixture-row", Harness: harness, Builder: strOf(step, "builder", "shell"),
					Row: item, ID: id, Setup: setup})
			}
		case "fixture-event":
			fixture := strOf(step, "fixture", "")
			out = append(out, Step{Type: kind, Harness: harness, Fixture: fixture, Expect: mapOf(step, "expect"),
				ID: strOf(step, "id", path.Base(Norm(fixture))), Setup: setup})
		default:
			out = append(out, Step{Type: kind, ID: strOf(step, "id", kind), Harness: harness,
				Expect: mapOf(step, "expect"), Setup: setup, Raw: step})
		}
	}
	return out, nil
}

func (r Runner) evaluate(harness, event string, body map[string]any, expect map[string]any, env map[string]string) (string, string) {
	result, problem := r.Disp.Dispatch(r.Root, harness, event, body, env)
	if result == nil {
		return NotRun, problem
	}
	decision, code := Decide(result.Output)
	return Check(expect, decision, code)
}

func (r Runner) runStep(step Step, cwd, session string, env map[string]string) (string, string) {
	switch step.Type {
	case "fixture-row":
		input := mapOf(step.Row, "input")
		expect := mapOf(step.Row, "expect")
		if step.Builder == "prompt" {
			body := PromptPayload(step.Harness, cwd, session, strOf(input, "prompt", ""))
			return r.evaluate(step.Harness, "prompt", body, expect, env)
		}
		body := ShellPayload(step.Harness, cwd, session, strOf(input, "command", ""))
		return r.evaluate(step.Harness, "pre_tool", body, expect, env)
	case "fixture-event":
		loaded, err := LoadJSON(r.path(step.Fixture))
		if err != nil {
			return NotRun, "cannot read fixture: " + err.Error()
		}
		body, ok := Fill(loaded, session, cwd).(map[string]any)
		if !ok {
			return NotRun, "fixture is not an object: " + step.Fixture
		}
		body["cwd"] = Norm(cwd)
		body["proj"] = Norm(cwd)
		event, ok := body["event"].(string)
		if !ok {
			return NotRun, "fixture has no event: " + step.Fixture
		}
		return r.evaluate(step.Harness, event, body, step.Expect, env)
	case "payload":
		body, ok := Fill(step.Raw["payload"], session, cwd).(map[string]any)
		event := strOf(step.Raw, "event", "")
		if !ok || event == "" {
			return NotRun, "malformed payload step"
		}
		return r.evaluate(step.Harness, event, body, step.Expect, env)
	case "shell":
		body := ShellPayload(step.Harness, cwd, session, strOf(step.Raw, "command", ""))
		return r.evaluate(step.Harness, "pre_tool", body, step.Expect, env)
	case "edit":
		body := EditPayload(step.Harness, cwd, session, strOf(step.Raw, "file_path", ""),
			strOf(step.Raw, "old_string", ""), strOf(step.Raw, "new_string", ""))
		return r.evaluate(step.Harness, "pre_tool", body, step.Expect, env)
	}
	return NotRun, "step type not wired at payload level: " + step.Type
}

func (r Runner) buildSetup(fixtures []string) (map[string]string, error) {
	if len(fixtures) == 0 {
		return map[string]string{}, nil
	}
	records := make([]any, 0, len(fixtures))
	for _, fixture := range fixtures {
		data, err := LoadJSON(r.path(fixture))
		if err != nil {
			return nil, err
		}
		records = append(records, map[string]any{"fixture": fixture, "data": data})
	}
	raw, err := marshalPlain(records)
	if err != nil {
		return nil, err
	}
	file, err := os.CreateTemp("", "*.json")
	if err != nil {
		return nil, err
	}
	name := file.Name()
	_, werr := file.Write(raw)
	cerr := file.Close()
	if werr != nil || cerr != nil {
		os.Remove(name)
		if werr != nil {
			return nil, werr
		}
		return nil, cerr
	}
	return map[string]string{"LEGION_QUAL_SETUP": name}, nil
}

func cleanupSetup(env map[string]string) {
	if name := env["LEGION_QUAL_SETUP"]; name != "" {
		os.Remove(name)
	}
}

func sessionFor(seed int64, index int) string {
	value := new(big.Int).Mul(big.NewInt(seed), big.NewInt(1000003))
	value.Add(value, big.NewInt(int64(index)))
	return fmt.Sprintf("q%08x", newPyRandom(value).bits32())
}

func (r Runner) RunScenario(row map[string]any, runs int, seed int64) (ScenarioResult, error) {
	var counts Counts
	failures := []Failure{}
	notes := []string{}
	steps, err := r.stepsFor(row)
	if err != nil {
		return ScenarioResult{}, err
	}
	negative := truthy(row["negative"])
	for index := 0; index < runs; index++ {
		session := sessionFor(seed, index)
		counts.Runs++
		if negative {
			counts.NegativeRuns++
		}
		for _, step := range steps {
			env, err := r.buildSetup(step.Setup)
			if err != nil {
				return ScenarioResult{}, err
			}
			status, detail := r.runStep(step, r.Root, session, env)
			switch status {
			case Pass:
				counts.Pass++
			case Fail:
				counts.Fail++
				if len(failures) < 3 {
					failures = append(failures, Failure{Run: index, Step: step.ID, Detail: detail})
				}
			default:
				counts.NotRun++
				if !contains(notes, detail) && len(notes) < 5 {
					notes = append(notes, step.ID+": "+detail)
				}
			}
			cleanupSetup(env)
		}
	}
	status := NotRun
	if counts.Fail > 0 {
		status = Fail
	} else if counts.Pass > 0 && counts.NotRun == 0 {
		status = Pass
	}
	return ScenarioResult{ID: strOf(row, "id", ""), Q: row["q"], Title: strOf(row, "title", ""),
		Outcome: strOf(row, "outcome", ""), Negative: negative, Status: status, Counts: counts,
		Failures: failures, Notes: notes}, nil
}

func Summarize(results []ScenarioResult) Summary {
	var s Summary
	s.Scenarios = len(results)
	for _, item := range results {
		s.Runs += item.Counts.Runs
		s.NegativeRuns += item.Counts.NegativeRuns
		switch item.Status {
		case Pass:
			s.Pass++
		case Fail:
			s.Fail++
		case NotRun:
			s.NotRun++
		}
	}
	share := 0.0
	if s.Runs > 0 {
		share = float64(s.NegativeRuns) / float64(s.Runs)
	}
	s.NegativeShare = Float(round(share, 4))
	s.NegativeShareOK = share >= NegativeShareFloor
	return s
}

func ValidateRows(rows []map[string]any, root string) []string {
	problems := []string{}
	seen := map[string]bool{}
	isFile := func(rel string) bool {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		return err == nil && info.Mode().IsRegular()
	}
	for _, row := range rows {
		id, ok := row["id"].(string)
		if !ok {
			problems = append(problems, "row without id")
			continue
		}
		if seen[id] {
			problems = append(problems, "duplicate id "+id)
		}
		seen[id] = true
		for _, entry := range listOf(row, "steps") {
			step, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			if _, has := step["fixture"]; has {
				fixture := strOf(step, "fixture", "")
				if !isFile(fixture) {
					problems = append(problems, id+": missing fixture "+fixture)
				}
			}
			for _, setup := range strsOf(step, "setup") {
				if !isFile(setup) {
					problems = append(problems, id+": missing setup "+setup)
				}
			}
		}
	}
	return problems
}

func (r Runner) Run(rows []map[string]any, only []string, runs int, seed int64) (Document, error) {
	results := []ScenarioResult{}
	for _, row := range rows {
		if len(only) > 0 && !contains(only, strOf(row, "id", "")) {
			continue
		}
		result, err := r.RunScenario(row, runs, seed)
		if err != nil {
			return Document{}, err
		}
		results = append(results, result)
	}
	return Document{Root: Norm(r.Root), Seed: seed, RunsPerScenario: runs,
		Summary: Summarize(results), Scenarios: results}, nil
}
