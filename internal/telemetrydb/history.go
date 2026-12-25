package telemetrydb

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/hooks"
	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// history reads the transcript of one past session, of Claude Code or Codex. It
// takes the tool calls, their programs and how they ended, and no words of
// anyone: no prompt, reply, argument or output.
type history struct {
	harness, producer, origin, file, session string

	cwd, repo, version, model string
	calls                     map[string]call // without an end so far
	ended                     map[string]bool
	lines                     map[string]bool // the ids of a Claude transcript's lines
	made                      int             // records of the line that is being read
}

type call struct{ name, tool, skill string }

// What happened to the history itself. These stand among the calls as runs.
const (
	compacted = "the history was compacted here"
	missing   = "an earlier part of the history is missing here"
)

func newHistory(harness, origin, path string) *history {
	return &history{harness: harness, producer: "extract:" + harness, origin: origin, file: filepath.Base(path), session: sessionOf(path),
		calls: map[string]call{}, ended: map[string]bool{}, lines: map[string]bool{}}
}

var sessionID = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// sessionOf is the session that a transcript is named after.
func sessionOf(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	return cmp.Or(sessionID.FindString(name), name)
}

// harnessOf says whose transcript a file is.
func harnessOf(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var first struct {
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.NewDecoder(f).Decode(&first); err != nil {
		return "", err
	}
	if len(first.Payload) > 0 {
		return "codex", nil
	}
	return "claude", nil
}

func (h *history) read(line rundb.Line) ([]rundb.Record, error) {
	h.made = 0
	if h.harness == "codex" {
		return h.codex(line)
	}
	return h.claude(line)
}

func (h *history) record(line rundb.Line, at, run, half string, data any) (r rundb.Record, err error) {
	h.made++
	r = rundb.Record{Schema: rundb.RecordVersion, Producer: h.producer, ProducerVersion: cmp.Or(h.version, "unknown"), OriginID: h.origin,
		EventID: rundb.ImportedID(h.producer, h.origin, h.file, "1", strconv.FormatInt(line.Offset, 10)+"."+strconv.Itoa(h.made)),
		Kind:    h.producer + ".tool" + half, RunID: h.file + "/" + run, SessionID: h.session, Evidence: rundb.Observed, Harness: h.harness, Repo: h.repo, Model: h.model}
	if when, err := time.Parse(time.RFC3339, at); err == nil {
		r.At = rundb.Stamp(when)
	}
	r.Data, err = json.Marshal(data)
	return r, err
}

func (h *history) begin(line rundb.Line, at, id string, c call) ([]rundb.Record, error) {
	h.calls[id] = c
	r, err := h.record(line, at, id, telemetry.Started, telemetry.Begun{Name: c.name, Source: "history", Tool: c.tool})
	return []rundb.Record{r}, err
}

// ending is how a call ended, as far as the transcript says it.
type ending struct {
	outcome, evidence, code string
	exit                    *int
	ms                      *float64
}

func (h *history) end(line rundb.Line, at, id string, e ending) ([]rundb.Record, error) {
	if h.ended[id] {
		return nil, nil // Codex can tell the same end twice
	}
	h.ended[id] = true
	c, known := h.calls[id]
	if !known {
		c.name = "unknown"
	}
	delete(h.calls, id)
	d := telemetry.Ended{Name: c.name, Source: "history", Tool: c.tool, Code: e.code, Exit: e.exit}
	if e.outcome == rundb.Fail {
		d.Says = c.name + ": " + cmp.Or(e.code, "failed")
	}
	if c.skill != "" {
		d.Actions = []telemetry.Action{{Kind: telemetry.SkillCalled, Code: c.skill}}
	}
	r, err := h.record(line, at, id, telemetry.Finished, d)
	r.Outcome, r.DurationMS = rundb.OutcomeOf(e.outcome), e.ms
	r.Evidence = cmp.Or(e.evidence, rundb.Observed)
	return []rundb.Record{r}, err
}

// note puts something that happened to the history among the calls.
func (h *history) note(line rundb.Line, at, what string) ([]rundb.Record, error) {
	id := "line " + strconv.FormatInt(line.Offset, 10) + " " + what
	begun, err := h.begin(line, at, id, call{name: what})
	if err != nil {
		return nil, err
	}
	ended, err := h.end(line, at, id, ending{outcome: rundb.Unknown})
	return append(begun, ended...), err
}

func (h *history) in(cwd string) {
	if cwd != "" && cwd != h.cwd {
		h.cwd, h.repo = cwd, hooks.CheckoutRoot(filepath.Clean(cwd))
	}
}

var skillName = regexp.MustCompile(`^[\w.:-]{1,80}$`)

func (h *history) claude(line rundb.Line) (all []rundb.Record, err error) {
	var l struct {
		Type, Subtype, Timestamp, Version, UUID, ParentUUID, CWD string
		Message                                                  struct {
			Model   string
			Content json.RawMessage
		}
		ToolUseResult json.RawMessage
	}
	if err := json.Unmarshal(line.Text, &l); err != nil {
		return nil, err
	}
	h.version = cmp.Or(l.Version, h.version)
	h.in(l.CWD)
	add := func(more []rundb.Record, err error) error {
		all = append(all, more...)
		return err
	}
	if l.ParentUUID != "" && !h.lines[l.ParentUUID] {
		if err := add(h.note(line, l.Timestamp, missing)); err != nil {
			return nil, err
		}
	}
	h.lines[l.UUID] = true
	if l.Subtype == "compact_boundary" {
		return all, add(h.note(line, l.Timestamp, compacted))
	}
	if l.Type != "assistant" && l.Type != "user" {
		return all, nil
	}
	if l.Message.Model != "" && l.Message.Model[0] != '<' {
		h.model = l.Message.Model
	}
	var blocks []struct {
		Type, ID, Name string
		Input          json.RawMessage
		ToolUseID      string `json:"tool_use_id"`
		IsError        bool   `json:"is_error"`
		Content        json.RawMessage
	}
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return all, nil // words of a person
	}
	for _, b := range blocks {
		switch b.Type {
		case "tool_use":
			c := call{name: b.Name, tool: b.Name}
			var in struct{ Command, Skill string }
			_ = json.Unmarshal(b.Input, &in) // another tool can use these names for something else
			if in.Command != "" {
				c.name = cmp.Or(hooks.ProgramOf(in.Command), b.Name)
			}
			if b.Name == "Skill" && skillName.MatchString(in.Skill) {
				c.skill = in.Skill
			}
			err = add(h.begin(line, l.Timestamp, b.ID, c))
		case "tool_result":
			err = add(h.end(line, l.Timestamp, b.ToolUseID, claudeEnding(b.IsError, textOf(b.Content), l.ToolUseResult)))
		}
		if err != nil {
			return nil, err
		}
	}
	return all, nil
}

var (
	claudeExit = regexp.MustCompile(`^Exit code (\d+)`)
	codexExit  = regexp.MustCompile(`(?m)^(?:Process exited with code|Exit code:) (-?\d+)|^\{.*"exit_code":(-?\d+)`)
)

func claudeEnding(failed bool, text string, result json.RawMessage) ending {
	var r struct {
		Interrupted bool
		DurationMS  *float64 `json:"durationMs"`
	}
	_ = json.Unmarshal(result, &r) // for some tools it is a text
	e := ending{outcome: rundb.Pass, ms: r.DurationMS}
	switch {
	case r.Interrupted:
		e.outcome = rundb.Cancelled
	case !failed:
	case strings.HasPrefix(text, "The user doesn't want to"), strings.HasPrefix(text, "[Request interrupted"):
		e.outcome, e.evidence = rundb.Cancelled, rundb.Pattern
	case strings.Contains(text[:min(len(text), 200)], "hook error"):
		e.outcome, e.evidence, e.code = rundb.Refused, rundb.Pattern, "hook"
	default:
		e.outcome = rundb.Fail
		e.exited(claudeExit.FindStringSubmatch(text))
	}
	return e
}

func (e *ending) exited(found []string) bool {
	if len(found) == 0 {
		return false
	}
	n, err := strconv.Atoi(strings.Join(found[1:], ""))
	if err != nil {
		return false
	}
	e.exit, e.code = &n, "exit "+strconv.Itoa(n)
	return true
}

// textOf is a tool's answer as one text, whether it is one or a list of parts.
func textOf(raw json.RawMessage) string {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return one
	}
	var parts []struct{ Text string }
	_ = json.Unmarshal(raw, &parts)
	for _, p := range parts {
		one += p.Text + "\n"
	}
	return one
}

func (h *history) codex(line rundb.Line) ([]rundb.Record, error) {
	var l struct {
		Type, Timestamp string
		Payload         struct {
			Type, CWD, Model, Name, Arguments string
			CLIVersion                        string `json:"cli_version"`
			CallID                            string `json:"call_id"`
			Output                            json.RawMessage
			ExitCode                          *int `json:"exit_code"`
			Duration                          json.RawMessage
		}
	}
	if err := json.Unmarshal(line.Text, &l); err != nil {
		return nil, err
	}
	p := l.Payload
	h.version, h.model = cmp.Or(p.CLIVersion, h.version), cmp.Or(p.Model, h.model)
	h.in(p.CWD)
	switch {
	case l.Type == "compacted":
		return h.note(line, l.Timestamp, compacted)
	case p.CallID == "":
		return nil, nil
	case p.Type == "function_call", p.Type == "custom_tool_call", p.Type == "local_shell_call":
		name := cmp.Or(p.Name, "shell")
		return h.begin(line, l.Timestamp, p.CallID, call{name: cmp.Or(codexProgram(p.Arguments), name), tool: name})
	case p.Type == "exec_command_end" && p.ExitCode != nil:
		var e ending
		var took struct{ Secs, Nanos float64 }
		if json.Unmarshal(p.Duration, &took) == nil {
			ms := took.Secs*1000 + took.Nanos/1e6
			e.ms = &ms
		}
		e.exited([]string{"", strconv.Itoa(*p.ExitCode)})
		e.outcome = passed(*p.ExitCode)
		return h.end(line, l.Timestamp, p.CallID, e)
	case p.Type == "function_call_output", p.Type == "custom_tool_call_output":
		e := ending{outcome: rundb.Unknown}
		text := textOf(p.Output)
		if e.exited(codexExit.FindStringSubmatch(text[:min(len(text), 2000)])) {
			e.outcome, e.evidence = passed(*e.exit), rundb.Pattern
		}
		return h.end(line, l.Timestamp, p.CallID, e)
	}
	return nil, nil
}

func passed(exit int) string {
	if exit == 0 {
		return rundb.Pass
	}
	return rundb.Fail
}

// codexProgram names what the shell of Codex was asked to run, "" when the
// arguments hold no command.
func codexProgram(arguments string) string {
	var a struct {
		Cmd     string
		Command json.RawMessage
	}
	if json.Unmarshal([]byte(arguments), &a) != nil {
		return ""
	}
	if a.Cmd == "" && json.Unmarshal(a.Command, &a.Cmd) != nil {
		var words []string
		_ = json.Unmarshal(a.Command, &words)
		if len(words) == 3 && strings.HasPrefix(words[1], "-") { // bash -lc "..."
			words = words[2:]
		}
		a.Cmd = strings.Join(words, " ")
	}
	if a.Cmd == "" {
		return ""
	}
	return hooks.ProgramOf(a.Cmd)
}
