package ladder

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Ported from lg.py: squeeze and save_full_log.

var (
	ansiRe   = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
	signalRe = regexp.MustCompile(`(?i)(error|err!|fail|failed|failure|exception|traceback|panic|fatal|assert|expected|received|undefined|cannot|can't|unable|denied|refused|not found|no such|segfault|timeout|timed out|warning:|warn\b|✗|✘|×|\bFAIL\b|^E\s|^\s+at\s|\w+\.\w+:\d+(:\d+)?|line \d+|exit (code|status) [1-9])`)
	noiseRe  = regexp.MustCompile(`(?i)^\s*$|^\s*[\|/\\\-]\s*$|\d{1,3}%\s*[|\[]|[█▓▒░#=]{6,}|^\s*(Downloading|Downloaded|Fetching|Resolving|Compiling|Installing|Collecting|Using cached|Requirement already|Progress|Receiving objects|Resolving deltas|remote: (Counting|Compressing|Enumerating)|npm (WARN|notice)|added \d+ packages)`)
	passRe   = regexp.MustCompile(`(?i)^\s*(✓|✔|√|PASS\b|ok\b|\[ok\]|passed\b|test .* \.\.\. ok$|•|\.+$)`)
	digitRe  = regexp.MustCompile(`\d+`)
)

// SqueezeText shortens command output to its signal: noise, passing lines
// and repeats are dropped and the head, tail and lines around errors stay.
func SqueezeText(text string, maxChars, head, tail int) string {
	text = ansiRe.ReplaceAllString(text, "")
	if len([]rune(text)) <= maxChars {
		return text
	}
	raw := strings.Split(text, "\n")
	lines := make([]string, len(raw))
	for i, ln := range raw {
		parts := strings.Split(ln, "\r")
		lines[i] = parts[len(parts)-1]
	}
	var kept []string
	passes, dup := 0, 0
	prev, havePrev := "", false
	for _, ln := range lines {
		signal := signalRe.MatchString(ln)
		if noiseRe.MatchString(ln) && !signal {
			continue
		}
		if passRe.MatchString(ln) && !signal {
			passes++
			continue
		}
		norm := digitRe.ReplaceAllString(strings.TrimSpace(ln), "#")
		if havePrev && norm == prev {
			dup++
			continue
		}
		if dup > 0 {
			kept = append(kept, fmt.Sprintf("    … [previous line repeated %d×]", dup))
			dup = 0
		}
		prev, havePrev = norm, true
		kept = append(kept, ln)
	}
	if dup > 0 {
		kept = append(kept, fmt.Sprintf("    … [previous line repeated %d×]", dup))
	}
	n := len(kept)
	keep := map[int]bool{}
	for i := 0; i < head && i < n; i++ {
		keep[i] = true
	}
	for i := maxInt(0, n-tail); i < n; i++ {
		keep[i] = true
	}
	for i, ln := range kept {
		if signalRe.MatchString(ln) {
			for j := maxInt(0, i-2); j < minInt(n, i+3); j++ {
				keep[j] = true
			}
		}
	}
	idx := make([]int, 0, len(keep))
	for i := range keep {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	var out []string
	last := -1
	for _, i := range idx {
		if i != last+1 {
			out = append(out, fmt.Sprintf("    … [%d lines omitted]", i-last-1))
		}
		out = append(out, kept[i])
		last = i
	}
	if passes > 0 {
		out = append(out, fmt.Sprintf("[legion: %d passing/ok lines omitted]", passes))
	}
	result := strings.Join(out, "\n")
	if runes := []rune(result); len(runes) > maxChars {
		budget := maxChars - 200
		first := budget / 3
		lastN := 2 * budget / 3
		if first < 0 {
			first = 0
		}
		if lastN < 0 {
			lastN = 0
		}
		if first > len(runes) {
			first = len(runes)
		}
		if lastN > len(runes) {
			lastN = len(runes)
		}
		result = string(runes[:first]) + "\n    … [trimmed] …\n" + string(runes[len(runes)-lastN:])
	}
	return result
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// legionDir returns <proj>/.legion/<sub>, creating it and the ignore file.
func legionDir(proj, sub string) (string, error) {
	dir := filepath.Join(proj, StateDir)
	if sub != "" {
		dir = filepath.Join(dir, sub)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return dir, err
	}
	gi := filepath.Join(proj, StateDir, ".gitignore")
	if _, err := os.Stat(gi); err != nil {
		_ = os.WriteFile(gi, []byte("logs/\nhandoff/\n"), 0o644)
	}
	return dir, nil
}

// LegionDir is the exported form of legionDir for the CLIs (lg._legion_dir).
func LegionDir(proj, sub string) (string, error) { return legionDir(proj, sub) }

// SaveLog writes the full output under .legion/logs and returns its
// project-relative path, keeping the newest 200 logs.
func SaveLog(text, proj, prefix string) string {
	dir, err := legionDir(proj, "logs")
	if err != nil {
		return ""
	}
	head := text
	if r := []rune(head); len(r) > 5000 {
		head = string(r[:5000])
	}
	sum := sha1.Sum([]byte(head))
	name := fmt.Sprintf("%s-%s-%s.log", prefix, time.Now().Format("20060102-150405"), hex.EncodeToString(sum[:])[:6])
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o644); err == nil {
		entries, _ := os.ReadDir(dir)
		type logFile struct {
			path string
			mod  time.Time
		}
		var logs []logFile
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") {
				continue
			}
			if info, err := e.Info(); err == nil {
				logs = append(logs, logFile{filepath.Join(dir, e.Name()), info.ModTime()})
			}
		}
		sort.SliceStable(logs, func(i, j int) bool { return logs[i].mod.Before(logs[j].mod) })
		for len(logs) > 200 {
			_ = os.Remove(logs[0].path)
			logs = logs[1:]
		}
	}
	rel, err := filepath.Rel(proj, path)
	if err != nil {
		return Slash(path)
	}
	return Slash(rel)
}
