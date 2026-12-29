package hooks

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
)

// A chat outside a repository, or in one whose store cannot be read, has no
// recorded turn. Its transcript holds the same facts. Only the end is read: a
// transcript can grow to hundreds of megabytes.
const nudgeTail = 8 << 20

// transcriptTail is the whole lines in the last nudgeTail bytes of a file.
func transcriptTail(path string) [][]byte {
	if !strings.HasSuffix(strings.ToLower(path), ".jsonl") {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	from := max(0, info.Size()-nudgeTail)
	raw, err := io.ReadAll(io.NewSectionReader(f, from, info.Size()-from))
	if err != nil {
		return nil
	}
	lines := bytes.Split(raw, []byte("\n"))
	if from > 0 {
		lines = lines[1:]
	}
	return lines
}

// transcriptNudges reads them from a Claude Code transcript.
func transcriptNudges(env Envelope) (past nudges, ok bool) {
	if env.Host != HostClaude || env.TranscriptPath == "" {
		return past, false
	}
	said := ""
	for _, raw := range transcriptTail(env.TranscriptPath) {
		var line struct {
			Type    string `json:"type"`
			Side    bool   `json:"isSidechain"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(raw, &line) != nil || line.Side {
			continue
		}
		text := strings.TrimSpace(compactMessageText(line.Message.Content))
		switch {
		case line.Type == "assistant":
			var blocks []struct {
				Type string `json:"type"`
			}
			_ = json.Unmarshal(line.Message.Content, &blocks)
			for _, block := range blocks {
				if block.Type == "tool_use" {
					past.calls++
				}
			}
			if text != "" {
				said = text
			}
		case line.Type != "user" || text == "":
		case strings.HasPrefix(text, "Stop hook feedback") && strings.Contains(text, "legion nudge:"):
			past.add(nudgeAsk(said), strings.Contains(text, "you say you are not done"))
			past.calls = 0
		case livePromptTyped(text):
			past, ok = nudges{}, true
		}
	}
	return past, ok
}

// agyFinalMessage is the reply that ends an Antigravity turn. Its stop hook
// sends the path of the transcript instead of the text.
func agyFinalMessage(path string) *string {
	lines := transcriptTail(path)
	for i := len(lines) - 1; i >= 0; i-- {
		var line struct {
			Source  string            `json:"source"`
			Type    string            `json:"type"`
			Content string            `json:"content"`
			Calls   []json.RawMessage `json:"tool_calls"`
		}
		if json.Unmarshal(lines[i], &line) != nil || line.Source == "SYSTEM" || line.Source == "SYSTEM_SDK" {
			continue
		}
		if line.Type != "PLANNER_RESPONSE" || len(line.Calls) > 0 || strings.TrimSpace(line.Content) == "" {
			return nil
		}
		return &line.Content
	}
	return nil
}
