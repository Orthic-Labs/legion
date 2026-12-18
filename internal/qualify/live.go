package qualify

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"
	"unicode/utf8"
)

const (
	DefaultLiveRuns    = 10
	DefaultMaxTurns    = 30
	LiveRunTimeout     = 900 * time.Second
	DefaultLiveScratch = "/Volumes/D/scratch/legion-1.0.1-review/L14"
	Recorded           = "recorded"
	liveRunnerName     = "qualify-live-claude"
	liveDocumentNote   = "live results are recorded, not judged, and are not verified here"
	liveNotExecuted    = "runner not executed: pass --execute in a live Claude Code session"
	liveNoBinary       = "claude binary not found on PATH"
	liveNoDefinition   = "no live prompt defined in scenarios.jsonl"
)

func LiveIDs() []string {
	ids := make([]string, 0, 22)
	for number := 1; number <= 20; number++ {
		ids = append(ids, fmt.Sprintf("Q%02d", number))
	}
	return append(ids, "Q31", "Q32")
}

func LiveDefinitions(rows []map[string]any) map[string]map[string]any {
	definitions := map[string]map[string]any{}
	for _, row := range rows {
		live := mapOf(row, "live")
		id := strOf(row, "id", "")
		if live != nil && id != "" {
			definitions[id] = live
		}
	}
	return definitions
}

type LiveOptions struct {
	Execute   bool
	IDs       []string
	Runs      int
	ClaudeBin string
	Scratch   string
	Exec      ExecFunc
	LookPath  func(string) (string, error)
}

func unexecuted(id, reason string) map[string]any {
	return map[string]any{"id": id, "status": NotRun, "reason": reason, "runs": []any{}}
}

func runOnce(run ExecFunc, claudeBin, prompt, sandbox string, maxTurns, index int) (map[string]any, string, error) {
	started := time.Now()
	res, err := run(ExecRequest{Path: claudeBin, Dir: sandbox, Timeout: LiveRunTimeout,
		Args: []string{"-p", prompt, "--output-format", "json", "--max-turns", strconv.Itoa(maxTurns)}})
	if err != nil {
		return nil, "", err
	}
	var code any
	text := ""
	if !res.TimedOut {
		code = res.Exit
		text = string([]rune(string(res.Stdout)))
	}
	record := map[string]any{"index": index, "exit": code, "seconds": Float(round(time.Since(started).Seconds(), 1)),
		"stdout_bytes": utf8.RuneCountInString(text)}
	return record, text, nil
}

func executeLive(id string, definition map[string]any, claudeBin string, opts LiveOptions) (map[string]any, error) {
	if err := os.MkdirAll(opts.Scratch, 0o755); err != nil {
		return nil, err
	}
	sandbox, err := os.MkdirTemp(opts.Scratch, "l14-live-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(sandbox)
	maxTurns := intOf(definition["max_turns"], DefaultMaxTurns)
	runs := []any{}
	transcripts := []any{}
	for index := 0; index < opts.Runs; index++ {
		record, text, err := runOnce(opts.Exec, claudeBin, strOf(definition, "prompt", ""), sandbox, maxTurns, index)
		if err != nil {
			return nil, err
		}
		runs = append(runs, record)
		transcripts = append(transcripts, text)
	}
	return map[string]any{"id": id, "status": Recorded, "judged": false, "runs": runs, "transcripts": transcripts}, nil
}

func RunLive(rows []map[string]any, opts LiveOptions) (map[string]any, error) {
	if opts.Exec == nil {
		opts.Exec = osExec
	}
	if opts.LookPath == nil {
		opts.LookPath = exec.LookPath
	}
	definitions := LiveDefinitions(rows)
	claudePath := ""
	if opts.Execute {
		if found, err := opts.LookPath(opts.ClaudeBin); err == nil {
			claudePath = found
		}
	}
	results := []any{}
	for _, id := range opts.IDs {
		switch {
		case !opts.Execute:
			results = append(results, unexecuted(id, liveNotExecuted))
		case claudePath == "":
			results = append(results, unexecuted(id, liveNoBinary))
		case definitions[id] == nil:
			results = append(results, unexecuted(id, liveNoDefinition))
		default:
			item, err := executeLive(id, definitions[id], claudePath, opts)
			if err != nil {
				return nil, err
			}
			results = append(results, item)
		}
	}
	return map[string]any{"runner": liveRunnerName, "executed": opts.Execute, "runs_per_scenario": opts.Runs,
		"results": results, "note": liveDocumentNote}, nil
}
