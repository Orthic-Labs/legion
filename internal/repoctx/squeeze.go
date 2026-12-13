package repoctx

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// SqueezeStats is the stats dict lg.squeeze returns. Lines is set only when
// the text was squeezed.
type SqueezeStats struct {
	Raw      int
	Out      int
	Squeezed bool
	Lines    int
}

var (
	ansiRE   = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07]*\x07")
	signalRE = regexp.MustCompile(`(?i)(error|err!|fail|failed|failure|exception|traceback|panic|fatal|assert|expected|received|` +
		`undefined|cannot|can't|unable|denied|refused|not found|no such|segfault|timeout|timed out|warning:|warn\b|✗|✘|×|\bFAIL\b|` +
		`^E\s|^\s+at\s|\w+\.\w+:\d+(:\d+)?|line \d+|exit (code|status) [1-9])`)
	noiseRE = regexp.MustCompile(`(?i)^\s*$|^\s*[\|/\\\-]\s*$|\d{1,3}%\s*[|\[]|[█▓▒░#=]{6,}|^\s*(Downloading|Downloaded|Fetching|Resolving|` +
		`Compiling|Installing|Collecting|Using cached|Requirement already|Progress|Receiving objects|` +
		`Resolving deltas|remote: (Counting|Compressing|Enumerating)|npm (WARN|notice)|added \d+ packages)`)
	passRE   = regexp.MustCompile(`(?i)^\s*(✓|✔|√|PASS\b|ok\b|\[ok\]|passed\b|test .* \.\.\. ok$|•|\.+$)`)
	digitsRE = regexp.MustCompile(`\d+`)
)

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Squeeze shortens command output to about maxChars characters, keeping the
// head, the tail and lines near a failure signal (lg.squeeze). Text within the
// limit is returned with the ANSI sequences removed and Squeezed false.
func Squeeze(text string, maxChars, head, tail int) (string, SqueezeStats) {
	rawLen := RuneLen(text)
	text = ansiRE.ReplaceAllString(text, "")
	var lines []string
	for _, ln := range strings.Split(text, "\n") {
		parts := strings.Split(ln, "\r")
		lines = append(lines, parts[len(parts)-1])
	}
	if RuneLen(text) <= maxChars {
		return text, SqueezeStats{Raw: rawLen, Out: RuneLen(text), Squeezed: false}
	}
	var kept []string
	passes := 0
	prev := ""
	hasPrev := false
	dup := 0
	for _, ln := range lines {
		if noiseRE.MatchString(ln) && !signalRE.MatchString(ln) {
			continue
		}
		if passRE.MatchString(ln) && !signalRE.MatchString(ln) {
			passes++
			continue
		}
		norm := digitsRE.ReplaceAllString(strings.TrimSpace(ln), "#")
		if hasPrev && norm == prev {
			dup++
			continue
		}
		if dup > 0 {
			kept = append(kept, fmt.Sprintf("    … [previous line repeated %d×]", dup))
			dup = 0
		}
		prev = norm
		hasPrev = true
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
		if signalRE.MatchString(ln) {
			for j := maxInt(0, i-2); j < n && j <= i+2; j++ {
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
	if RuneLen(result) > maxChars {
		budget := maxChars - 200
		rs := []rune(result)
		headPart := string(runeSliceTo(rs, floorDiv(budget, 3)))
		tailPart := string(runeSliceFrom(rs, -floorDiv(2*budget, 3)))
		result = headPart + "\n    … [trimmed] …\n" + tailPart
	}
	return result, SqueezeStats{Raw: rawLen, Out: RuneLen(result), Squeezed: true, Lines: len(lines)}
}
