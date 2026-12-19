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
)

var squeezeDigits = regexp.MustCompile(`[0-9]+`)
var liveSqueezeExempt = []*regexp.Regexp{
	regexp.MustCompile(`^\s*(cat|bat|less|head|tail|sed\s+-n|awk|jq|yq|git\s+(show|diff|blame)|lg-)\b`),
	// The tools that were the lg-* programs are legion subcommands now, and their
	// output is already a digest.
	regexp.MustCompile(`^\s*legion\s+(hook|guard|task|verify|ctx|decide|doctor|files|hunks|risk|ci|squeeze|stats|orders|handoff|council|route|seo|research|apple|install|host|foundation|conflicts|hotspots|mobile-build|brand-identity|skill-evidence|verify-skills)\b`),
	regexp.MustCompile(`(?i)#\s*no-squeeze`),
	regexp.MustCompile(`LEGION_NO_SQUEEZE=1`),
}

var liveSqueezeANSI = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
var liveSqueezeSignal = regexp.MustCompile(`(?i)(error|err!|fail|failed|failure|exception|traceback|panic|fatal|assert|expected|received|undefined|cannot|can't|unable|denied|refused|not found|no such|segfault|timeout|timed out|warning:|warn\b|✗|✘|×|\bFAIL\b|^E\s|^\s+at\s|\w+\.\w+:\d+(:\d+)?|line \d+|exit (code|status) [1-9])`)
var liveSqueezeNoise = regexp.MustCompile(`(?i)^\s*$|^\s*[|/\\-]\s*$|\d{1,3}%\s*[|\[]|[█▓▒░#=]{6,}|^\s*(Downloading|Downloaded|Fetching|Resolving|Compiling|Installing|Collecting|Using cached|Requirement already|Progress|Receiving objects|Resolving deltas|remote: (Counting|Compressing|Enumerating)|npm (WARN|notice)|added \d+ packages)`)
var liveSqueezePass = regexp.MustCompile(`(?i)^\s*(✓|✔|√|PASS\b|ok\b|\[ok\]|passed\b|test .* \.\.\. ok$|•|\.+$)`)

func liveSqueezePost(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	if env.Host == HostAgy || env.Tool == nil || env.Tool.Kind != "shell" || env.Tool.Command == nil {
		return HookResult{}, nil
	}
	cmd := *env.Tool.Command
	if liveSqueezeExemptCommand(cmd) {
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
	if utf8.RuneCountInString(full) <= 6000 {
		return HookResult{}, nil
	}
	text, raw, squeezed := liveSqueezeText(full, 6000, 25, 60)
	if !squeezed {
		return HookResult{}, nil
	}
	compressedLen := utf8.RuneCountInString(text)
	path, err := liveSqueezeLog(env.ProjectRoot, full)
	if err != nil {
		return HookResult{}, err
	}
	text += fmt.Sprintf("\n[legion: output squeezed %s to %s chars; full: %s (read ranges with sed -n 'A,Bp' or grep)]", formatComma(raw), formatComma(compressedLen), path)
	if err := liveSqueezeEvent(ctx, db, env, raw-compressedLen, cmd); err != nil {
		return HookResult{}, err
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

func liveSqueezeExemptCommand(cmd string) bool {
	for _, r := range liveSqueezeExempt {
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

func liveSqueezeLog(root, text string) (string, error) {
	if root == "" || !filepath.IsAbs(root) {
		return "", errors.New("squeeze: missing repository root")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	if _, err = os.Stat(filepath.Join(realRoot, ".git")); err != nil {
		return "", errors.New("squeeze: repository is not validated")
	}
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
	return filepath.ToSlash(path), nil
}

func liveSqueezeEvent(ctx context.Context, db *sql.DB, env Envelope, saved int, cmd string) error {
	if db == nil {
		return nil
	}
	b, _ := json.Marshal(map[string]any{"saved": saved, "cmd": truncatePrompt(cmd, 120)})
	s := env.Session
	if s == "" {
		s = "default"
	}
	_, e := db.ExecContext(ctx, "INSERT INTO events (ts,kind,session,harness,task_id,data_json) VALUES(?,?,?,?,NULL,?)", time.Now().Unix(), "squeeze", s, env.Host, string(b))
	return e
}
func formatComma(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
