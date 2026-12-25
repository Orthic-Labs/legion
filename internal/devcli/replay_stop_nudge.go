package devcli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/hooks"
)

var replayBareYes = regexp.MustCompile(`(?i)^\W*(?:yes|yeah|yep|ok(?:ay)?|sure|do it|go\b|proceed|continue|please do|obviously|of course|i (?:already|told|said)|why (?:are|did) you (?:ask|stop))`)

type replayLine struct {
	Type      string `json:"type"`
	Sidechain bool   `json:"isSidechain"`
	Meta      bool   `json:"isMeta"`
	Message   struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type replayBlock struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	Name  string `json:"name"`
	Input struct {
		FilePath string `json:"file_path"`
	} `json:"input"`
}

type replayTally struct {
	turns   int
	counts  map[string]int
	yes     map[string]int
	samples []string
}

// replayStopNudge runs the stop nudge's rules over the turns of the last 14
// days of Claude Code transcripts. It reads local files and sends nothing.
func replayStopNudge(dir string, out, errOut io.Writer) int {
	if dir == "" || dir == "." {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(errOut, "legion-dev: replay-stop-nudge:", err)
			return 1
		}
		dir = filepath.Join(home, ".claude", "projects")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*", "*.jsonl"))
	if err != nil || len(files) == 0 {
		fmt.Fprintln(errOut, "legion-dev: replay-stop-nudge: no transcripts under", dir)
		return 1
	}
	sort.Strings(files)
	tally := &replayTally{counts: map[string]int{}, yes: map[string]int{}}
	cut := time.Now().AddDate(0, 0, -14)
	sessions := 0
	for _, name := range files {
		if info, err := os.Stat(name); err != nil || info.ModTime().Before(cut) {
			continue
		}
		file, err := os.Open(name)
		if err != nil {
			continue
		}
		sessions++
		tally.session(bufio.NewReader(file))
		file.Close()
	}
	fmt.Fprintf(out, "sessions %d, turns answered by the user %d\n", sessions, tally.turns)
	keys := make([]string, 0, len(tally.counts))
	for key := range tally.counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Fprintf(out, "%-22s %5d   next message was a bare yes: %d\n", key, tally.counts[key], tally.yes[key])
	}
	// Every n-th nudge, so a reader can judge them across sessions.
	step := max(1, len(tally.samples)/12)
	for i := 0; i < len(tally.samples); i += step {
		fmt.Fprintln(out, "---\n"+tally.samples[i])
	}
	return 0
}

func (t *replayTally) session(r *bufio.Reader) {
	var final string
	var prompts []string // newest first
	var acted, edited, code bool
	for {
		raw, readErr := r.ReadBytes('\n')
		var line replayLine
		if json.Unmarshal(raw, &line) == nil && !line.Sidechain && !line.Meta {
			var text string
			var blocks []replayBlock
			if json.Unmarshal(line.Message.Content, &text) != nil {
				_ = json.Unmarshal(line.Message.Content, &blocks)
			}
			var parts []string
			result := false
			for _, block := range blocks {
				switch block.Type {
				case "text":
					parts = append(parts, block.Text)
				case "tool_use":
					a, e := hooks.NudgeTool(block.Name)
					acted, edited = acted || a, edited || e
					code = code || e && !hooks.NudgeProse([]string{block.Input.FilePath})
				case "tool_result":
					result = true
				}
			}
			if len(parts) > 0 {
				text = strings.Join(parts, "\n\n")
			}
			text = strings.TrimSpace(text)
			switch {
			case line.Type == "assistant" && text != "":
				final = text
			case line.Type == "user" && !result && text != "" && hooks.HumanPrompt(text):
				t.count(prompts, final, text, acted, edited, code)
				prompts = append([]string{text}, prompts...)
				prompts, final, acted, edited, code = prompts[:min(40, len(prompts))], "", false, false, false
			}
		}
		if readErr != nil {
			return
		}
	}
}

func (t *replayTally) count(prompts []string, final, next string, acted, edited, code bool) {
	if len(prompts) == 0 || final == "" {
		return
	}
	t.turns++
	why, left := hooks.NudgeCheck(prompts[0], final, acted, edited, code, hooks.NudgeDelivers(prompts...))
	key := "nudge: " + why
	switch {
	case left != "":
		key = "left alone: " + left
	case why == "":
		key = "finished"
	default:
		tail := []rune(final)
		if len(tail) > 260 {
			tail = tail[len(tail)-260:]
		}
		t.samples = append(t.samples, "["+why+"] ..."+string(tail)+"\n  next: "+string([]rune(next)[:min(80, len([]rune(next)))]))
	}
	t.counts[key]++
	if replayBareYes.MatchString(next) {
		t.yes[key]++
	}
}
