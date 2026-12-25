package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

var squeezeDigits = regexp.MustCompile(`[0-9]+`)

// The tools that were the lg-* programs are legion subcommands now, and their
// output is already a digest.
var liveSqueezeToolsExempt = regexp.MustCompile(`^\s*legion\s+(hook|guard|task|verify|ctx|decide|doctor|files|hunks|risk|ci|squeeze|stats|orders|handoff|council|route|seo|research|apple|install|host|foundation|conflicts|hotspots|mobile-build|brand-identity|skill-evidence|verify-skills)\b`)

// The opt-out markers are always honoured, whatever squeeze.exempt holds.
var liveSqueezeMarkerExempt = []*regexp.Regexp{
	regexp.MustCompile(`(?i)#\s*no-squeeze`),
	regexp.MustCompile(`LEGION_NO_SQUEEZE=1`),
}

// liveSqueezeExempt is the built-in exemption list, used when no merged
// configuration is supplied.
var liveSqueezeExempt = append([]*regexp.Regexp{
	regexp.MustCompile(`^\s*(cat|bat|less|head|tail|sed\s+-n|awk|jq|yq|git\s+(show|diff|blame)|lg-)\b`),
	liveSqueezeToolsExempt,
}, liveSqueezeMarkerExempt...)

const (
	liveSqueezeMaxChars = 6000
	liveSqueezeHead     = 25
	liveSqueezeTail     = 60
)

// squeezeSettings is the effective squeeze configuration of one call.
type squeezeSettings struct {
	max, head, tail int
	exempt          []*regexp.Regexp
}

// liveSqueezeSettings reads squeeze.enabled, squeeze.max_chars, squeeze.head,
// squeeze.tail and squeeze.exempt from the merged settings (defaults, user
// layer, then repository layer). ok is false when squeezing is disabled. A nil
// map means no configuration was supplied and the built-in values apply.
func liveSqueezeSettings(cfg map[string]any) (s squeezeSettings, ok bool) {
	s = squeezeSettings{max: liveSqueezeMaxChars, head: liveSqueezeHead, tail: liveSqueezeTail, exempt: liveSqueezeExempt}
	if cfg == nil {
		return s, true
	}
	if !cfgBool(cfg, "squeeze.enabled", true) {
		return s, false
	}
	if n := int(cfgNumber(cfg, "squeeze.max_chars", liveSqueezeMaxChars)); n > 0 {
		s.max = n
	}
	s.head = max(0, int(cfgNumber(cfg, "squeeze.head", liveSqueezeHead)))
	s.tail = max(0, int(cfgNumber(cfg, "squeeze.tail", liveSqueezeTail)))
	if _, present := cfgLookup(cfg, "squeeze.exempt"); present {
		s.exempt = append([]*regexp.Regexp{liveSqueezeToolsExempt}, liveSqueezeMarkerExempt...)
		for _, pattern := range cfgStrings(cfg, "squeeze.exempt") {
			// A pattern that does not compile exempts nothing.
			if rx, err := regexp.Compile(pattern); err == nil {
				s.exempt = append(s.exempt, rx)
			}
		}
	}
	return s, true
}

var liveSqueezeANSI = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
var liveSqueezeSignal = regexp.MustCompile(`(?i)(error|err!|fail|failed|failure|exception|traceback|panic|fatal|assert|expected|received|undefined|cannot|can't|unable|denied|refused|not found|no such|segfault|timeout|timed out|warning:|warn\b|✗|✘|×|\bFAIL\b|^E\s|^\s+at\s|\w+\.\w+:\d+(:\d+)?|line \d+|exit (code|status) [1-9])`)
var liveSqueezeNoise = regexp.MustCompile(`(?i)^\s*$|^\s*[|/\\-]\s*$|\d{1,3}%\s*[|\[]|[█▓▒░#=]{6,}|^\s*(Downloading|Downloaded|Fetching|Resolving|Compiling|Installing|Collecting|Using cached|Requirement already|Progress|Receiving objects|Resolving deltas|remote: (Counting|Compressing|Enumerating)|npm (WARN|notice)|added \d+ packages)`)
var liveSqueezePass = regexp.MustCompile(`(?i)^\s*(✓|✔|√|PASS\b|ok\b|\[ok\]|passed\b|test .* \.\.\. ok$|•|\.+$)`)

func liveSqueezePost(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	return liveSqueezePostCfg(ctx, db, env, nil, "")
}

// liveSqueezePostCfg squeezes a long shell output under the merged settings.
// home is the user's home, whose .legion/logs holds the full output when the
// project is not a git repository (or there is no project). It never needs a
// repository.
func liveSqueezePostCfg(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any, home string) (HookResult, error) {
	if env.Host == HostAgy || env.Host == HostGrok || env.Tool == nil || env.Tool.Kind != "shell" || env.Tool.Command == nil {
		return HookResult{}, nil
	}
	settings, enabled := liveSqueezeSettings(cfg)
	if !enabled {
		return HookResult{}, nil
	}
	cmd := *env.Tool.Command
	if liveSqueezeExemptWith(settings.exempt, cmd) {
		return HookResult{}, nil
	}
	stdout, stderr := "", ""
	if env.Tool.Output != nil {
		stdout = *env.Tool.Output
	}
	if len(env.Tool.OutputObj) > 0 {
		var obj struct {
			Stdout, Stderr string
			IsImage        bool
		}
		if json.Unmarshal(env.Tool.OutputObj, &obj) == nil {
			if obj.IsImage {
				return HookResult{}, nil
			}
			if obj.Stdout != "" || obj.Stderr != "" {
				stdout, stderr = obj.Stdout, obj.Stderr
			}
		}
	}
	full := stdout
	if stderr != "" {
		full += "\n[stderr]\n" + stderr
	}
	if utf8.RuneCountInString(full) <= settings.max {
		return HookResult{}, nil
	}
	text, raw, squeezed := liveSqueezeText(full, settings.max, settings.head, settings.tail)
	if !squeezed {
		return HookResult{}, nil
	}
	compressedLen := utf8.RuneCountInString(text)
	path, err := liveSqueezeLog(env.ProjectRoot, home, full)
	if errors.Is(err, errSqueezeNoLogLocation) {
		// Nowhere to keep the full output: leave it whole rather than drop it.
		return HookResult{}, nil
	}
	if err != nil {
		return HookResult{}, err
	}
	text += fmt.Sprintf("\n[legion: output squeezed %s to %s chars; full: %s (read ranges with sed -n 'A,Bp' or grep)]", formatComma(raw), formatComma(compressedLen), path)
	if err := liveSqueezeEvent(ctx, db, env, raw-compressedLen, cmd); err != nil {
		return HookResult{}, err
	}
	if run := telemetry.From(ctx); run != nil {
		run.Shortened(shortened(env.Tool, full, path))
	}
	if len(env.Tool.OutputObj) > 0 {
		var obj map[string]any
		if json.Unmarshal(env.Tool.OutputObj, &obj) == nil && obj != nil {
			if _, ok := obj["isImage"]; !ok {
				obj["isImage"] = false
			}
			if _, ok := obj["interrupted"]; !ok {
				obj["interrupted"] = false
			}
			obj["stdout"], obj["stderr"] = text, ""
			return HookResult{ReplaceOutput: obj}, nil
		}
	}
	return HookResult{ReplaceOutput: text}, nil
}

// shortened describes an output for telemetry. The text of a failure is kept only
// where a build or test that Legion can read printed it.
func shortened(tool *Tool, full, path string) telemetry.Output {
	o := telemetry.Output{Program: ProgramOf(*tool.Command), Exit: tool.ExitCode, Bytes: len(full), SHA256: rundb.Digest(full), Ref: path, Without: "it did not fail"}
	if tool.ExitCode == nil || *tool.ExitCode != 0 {
		o.Without = "no build or test that Legion can read"
		if found := ledgerEvidence(full); found.certain {
			o.Excerpt, o.Without = strings.Join(found.lines, "\n"), ""
		}
	}
	return o
}

// ProgramOf names what a command line runs: its check, else its first program
// that is not there to prepare the shell.
func ProgramOf(command string) string {
	first := ""
	for _, e := range ParseShellEntries(strings.ReplaceAll(command, "\r", "")) {
		name := rundb.CommandName(append([]string{e.Exe}, e.Argv...))
		if liveIsCheck(e) {
			return name
		}
		if first == "" && e.Exe != "cd" && e.Exe != "set" && e.Exe != "export" {
			first = name
		}
	}
	return first
}

func liveSqueezeExemptCommand(cmd string) bool {
	return liveSqueezeExemptWith(liveSqueezeExempt, cmd)
}

func liveSqueezeExemptWith(exempt []*regexp.Regexp, cmd string) bool {
	for _, r := range exempt {
		if r.MatchString(cmd) {
			return true
		}
	}
	return false
}

func liveSqueezeText(text string, max, head, tail int) (string, int, bool) {
	raw := utf8.RuneCountInString(text)
	text = liveSqueezeANSI.ReplaceAllString(text, "")
	if utf8.RuneCountInString(text) <= max {
		return text, raw, false
	}
	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	passes := 0
	prev := ""
	dup := 0
	for _, line := range lines {
		parts := strings.Split(line, "\r")
		line = parts[len(parts)-1]
		if liveSqueezeNoise.MatchString(line) && !liveSqueezeSignal.MatchString(line) {
			continue
		}
		if liveSqueezePass.MatchString(line) && !liveSqueezeSignal.MatchString(line) {
			passes++
			continue
		}
		norm := squeezeDigits.ReplaceAllString(strings.TrimSpace(line), "#")
		if norm == prev {
			dup++
			continue
		}
		if dup > 0 {
			kept = append(kept, fmt.Sprintf("    … [previous line repeated %d×]", dup))
			dup = 0
		}
		prev, kept = norm, append(kept, line)
	}
	if dup > 0 {
		kept = append(kept, fmt.Sprintf("    … [previous line repeated %d×]", dup))
	}
	keep := map[int]bool{}
	for i := 0; i < len(kept) && i < head; i++ {
		keep[i] = true
	}
	for i := len(kept) - tail; i < len(kept); i++ {
		if i >= 0 {
			keep[i] = true
		}
	}
	for i, line := range kept {
		if liveSqueezeSignal.MatchString(line) {
			for j := i - 2; j <= i+2; j++ {
				if j >= 0 && j < len(kept) {
					keep[j] = true
				}
			}
		}
	}
	var out []string
	last := -1
	for i := 0; i < len(kept); i++ {
		if !keep[i] {
			continue
		}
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
	if r := []rune(result); len(r) > max {
		budget := max - 200
		if budget < 0 {
			return string(r[:max]), raw, true
		}
		result = string(r[:budget/3]) + "\n    ... [trimmed] ...\n" + string(r[len(r)-2*budget/3:])
	}
	return result, raw, true
}

// errSqueezeNoLogLocation means neither a git repository nor a user Legion
// folder is available to hold the full output. It is not a failure.
var errSqueezeNoLogLocation = errors.New("squeeze: no place to keep the full output")

// liveSqueezeLog keeps the full output. A validated git repository keeps it in
// its own .legion/logs and the returned path is relative to the repository. Any
// other project (or none) keeps it in the user's own <home>/.legion/logs and the
// returned path is absolute.
func liveSqueezeLog(root, home, text string) (string, error) {
	if root != "" && filepath.IsAbs(root) {
		if realRoot, err := filepath.EvalSymlinks(root); err == nil {
			if _, err = os.Stat(filepath.Join(realRoot, ".git")); err == nil {
				return liveSqueezeWriteLog(realRoot, text, false)
			}
		}
	}
	if home == "" || !filepath.IsAbs(home) {
		return "", errSqueezeNoLogLocation
	}
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return "", errSqueezeNoLogLocation
	}
	return liveSqueezeWriteLog(realHome, text, true)
}

func liveSqueezeWriteLog(realRoot, text string, absolute bool) (string, error) {
	repo, err := os.OpenRoot(realRoot)
	if err != nil {
		return "", err
	}
	defer repo.Close()
	dir := filepath.Join(".legion", "logs")
	for _, part := range []string{".legion", dir} {
		if err := repo.Mkdir(part, 0700); err != nil && !os.IsExist(err) {
			return "", err
		}
		info, err := repo.Lstat(part)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("squeeze: unsafe log directory")
		}
	}
	path := filepath.Join(dir, fmt.Sprintf("bash-%d.log", time.Now().UnixNano()))
	f, err := repo.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	if _, err = f.WriteString(text); err != nil {
		_ = f.Close()
		return "", err
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	if absolute {
		return filepath.ToSlash(filepath.Join(realRoot, path)), nil
	}
	return filepath.ToSlash(path), nil
}

func liveSqueezeEvent(ctx context.Context, db *sql.DB, env Envelope, saved int, cmd string) error {
	return logEvent(ctx, db, time.Now().Unix(), "squeeze", liveSession(env), env.Host, map[string]any{"saved": saved, "cmd": truncatePrompt(cmd, 120)})
}
func formatComma(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
