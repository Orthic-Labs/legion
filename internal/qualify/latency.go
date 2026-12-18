package qualify

import (
	"fmt"
	"math"
	"runtime"
	"time"
)

var LatencyEvents = []string{"session_start", "prompt", "pre_tool", "post_tool", "post_tool_batch", "stop",
	"pre_compact", "post_compact", "subagent_start", "model_switch"}

const (
	P95BudgetMS       = 150.0
	StopBudgetMS      = 2000.0
	DefaultLatencyRun = 50
	latencyHarness    = "claude"
)

func Sample(event, cwd, session string) map[string]any {
	base := BasePayload(latencyHarness, event, cwd, session)
	switch event {
	case "session_start":
		base["source"] = "startup"
	case "prompt":
		base["prompt"] = "Summarize the open tasks."
	case "pre_tool":
		return ShellPayload(latencyHarness, cwd, session, "ls")
	case "post_tool":
		base["tool"] = map[string]any{"name": "Bash", "kind": "shell", "input": map[string]any{"command": "ls"},
			"command": "ls", "output": "README.md", "output_obj": nil, "exit_code": 0}
	case "post_tool_batch":
		base["calls"] = []any{map[string]any{"name": "Bash", "kind": "shell",
			"input": map[string]any{"command": "ls"}, "output": "README.md"}}
	case "stop":
		base["final_message"] = "Listed the directory."
	case "pre_compact", "post_compact":
		base["trigger"] = "manual"
	case "model_switch":
		base["extra"] = map[string]any{"to_model": "claude-haiku-5-5", "source": "user", "context_tokens": 1200}
	}
	return base
}

type EventStat struct {
	N     int   `json:"n"`
	P95MS Float `json:"p95_ms"`
	MaxMS Float `json:"max_ms"`
}

func maxOf(values []float64) float64 {
	best := math.Inf(-1)
	for _, v := range values {
		if v > best {
			best = v
		}
	}
	return best
}

func Measure(d Dispatcher, root string, runs int) (map[string]EventStat, []float64, string) {
	perEvent := map[string]EventStat{}
	var stopMS []float64
	for _, event := range LatencyEvents {
		samples := make([]float64, 0, runs)
		for index := 0; index < runs; index++ {
			body := Sample(event, root, fmt.Sprintf("lat%08x", index))
			result, problem := d.Dispatch(root, latencyHarness, event, body, nil)
			if result == nil {
				return perEvent, stopMS, problem
			}
			samples = append(samples, result.ElapsedMS)
		}
		p95, _ := P95(samples)
		perEvent[event] = EventStat{N: len(samples), P95MS: Float(round(p95, 3)), MaxMS: Float(round(maxOf(samples), 3))}
		if event == "stop" {
			stopMS = samples
		}
	}
	return perEvent, stopMS, ""
}

func platformName() string {
	switch runtime.GOOS {
	case "darwin":
		return "Darwin"
	case "linux":
		return "Linux"
	case "windows":
		return "Windows"
	}
	return runtime.GOOS
}

func LatencyStatus(highestP95, stopMax float64) string {
	if highestP95 <= P95BudgetMS && stopMax <= StopBudgetMS {
		return Pass
	}
	return Fail
}

func RunLatency(d Dispatcher, root, host string, runs int) (map[string]any, int) {
	started := time.Now()
	perEvent, stopMS, unavailable := Measure(d, root, runs)
	hook := Norm(d.Hook)
	if unavailable != "" {
		return map[string]any{"host": host, "status": NotRun, "reason": unavailable, "hook": hook,
			"platform": platformName(), "runs": runs}, 0
	}
	highest := 0.0
	for _, item := range perEvent {
		highest = math.Max(highest, float64(item.P95MS))
	}
	stopMax := round(maxOf(stopMS), 3)
	status := LatencyStatus(highest, stopMax)
	document := map[string]any{"host": host, "status": status, "hook": hook, "platform": platformName(),
		"runs": runs, "events": perEvent, "highest_event_p95_ms": Float(highest),
		"p95_budget_ms": Float(P95BudgetMS), "stop_max_ms": Float(stopMax),
		"stop_budget_ms": Float(StopBudgetMS), "started_at": started.Unix(),
		"measured_seconds": Float(round(time.Since(started).Seconds(), 1))}
	if status == Fail {
		return document, 1
	}
	return document, 0
}
