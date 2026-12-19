package lgtools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/repoctx"
	"github.com/Orthic-Labs/legion/internal/route"
)

// This file ports bin/lg-ci: the latest failed CI run of the current branch,
// its failed jobs, a full log and an excerpt for each job, and a model
// classification of each job when a decider is configured.

const ciUsage = `legion ci                 latest failed run for the current branch
legion ci --run ID        a specific run
legion ci --no-model      skip classification
`

const (
	ciChunk        = 32
	ciItemCap      = 4000
	ciExcerptChars = 2500
	ciHead         = 5
	ciTail         = 40
	ciTestsMax     = 8
	ciTailLines    = 25
	ciAutoP        = 0.8
	ciGhTimeout    = 60 * time.Second
	ciGhStderrMax  = 500
)

// ciClasses is CLASSES: the failure classes the model picks from, with the
// criteria the model reads.
var ciClasses = map[string]any{
	"real":       "A test or check fails because of the code change: assertion mismatch, type error, exception in project code. Not: timeouts on network calls, runner crashes.",
	"flaky":      "Non-deterministic: timeouts, races, ordering, network hiccups, a test that passes on retry. Not: a consistent assertion on changed code.",
	"infra":      "CI machinery failed: runner lost, out of disk/memory, docker pull or cache failures, permissions on the runner.",
	"lint":       "Formatting, lint or style rule violations only.",
	"dependency": "Install or resolution failure: package not found, version conflict, lockfile out of date.",
	"config":     "Workflow/config error: missing secret or env var, bad YAML, wrong path in CI config.",
}

var (
	ciStampRE = regexp.MustCompile(`^\d{4}-\d\d-\d\dT[\d:.]+Z `)
	ciTestIDs = []*regexp.Regexp{
		regexp.MustCompile(`FAILED ([\w/.\-]+::[\w\[\]\-.:]+)`),
		regexp.MustCompile(`--- FAIL: (\w+)`),
		regexp.MustCompile(`● (.+?) › (.+)`),
		regexp.MustCompile(`test ([\w:]+) \.\.\. FAILED`),
		regexp.MustCompile(`✕ (.+?) \(\d+`),
		regexp.MustCompile(`Failure/Error: (.+)`),
		regexp.MustCompile(`(\S+\.(?:ts|js|py|go|rs|rb)):(\d+):\d+: error`),
	}
)

// GhFailure is a gh call that exited non-zero. Message is its stderr, trimmed
// and cut to 500 characters.
type GhFailure struct {
	Message string
}

// Error returns the gh failure message.
func (e *GhFailure) Error() string {
	return e.Message
}

// RunGh is lg-ci's gh(): it runs the gh CLI with a 60 second cap and returns
// its stdout. A missing gh binary returns an error that wraps exec.ErrNotFound.
func RunGh(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ciGhTimeout)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return string(out), nil
	}
	if ctx.Err() != nil {
		return "", &GhFailure{Message: "timed out"}
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		msg := repoctx.RunePrefix(strings.TrimSpace(stderr.String()), ciGhStderrMax)
		return "", &GhFailure{Message: msg}
	}
	return "", err
}

// CIDeps are the host services lg-ci uses. Proj empty resolves the project
// root. GH nil uses RunGh. Ask nil skips classification. Events nil records
// nothing. SaveLog nil uses repoctx.SaveFullLog.
type CIDeps struct {
	Proj    string
	GH      func(args ...string) (string, error)
	Ask     route.Decider
	Events  EventSink
	SaveLog func(text, proj, prefix string) (string, error)
}

// ciJob is one failed job: its key (j1, j2, ...), its name, its full log path,
// the failing test names and the excerpt shown to the reader.
type ciJob struct {
	key     string
	job     string
	log     string
	tests   []string
	excerpt string
}

// ciLabel is the model's classification of one job.
type ciLabel struct {
	Choice string
	P      float64
}

// RunCI is bin/lg-ci. It returns the exit status.
func RunCI(args []string, stdout, stderr io.Writer, deps CIDeps) int {
	if hasFlag(args, "--help") || hasFlag(args, "-h") {
		emit(stdout, ciUsage)
		return 0
	}
	proj := deps.Proj
	if proj == "" {
		p, err := repoctx.ProjectRoot()
		if err != nil {
			return fail(stderr, "lg-ci", err.Error())
		}
		proj = p
	}
	gh := deps.GH
	if gh == nil {
		gh = RunGh
	}

	runID := ""
	if hasFlag(args, "--run") {
		value, ok, err := strFlag(args, "--run")
		if err != nil || !ok {
			return fail(stderr, "lg-ci", "--run needs an ID")
		}
		runID = value
	} else {
		branch := repoctx.CurrentBranch(proj)
		out, err := gh("run", "list", "--branch", branch, "--limit", "10", "--json", "databaseId,conclusion,status,name,headSha,createdAt")
		if err != nil {
			return ciGhFailed(stderr, err)
		}
		var runs []map[string]any
		if json.Unmarshal([]byte(out), &runs) != nil {
			return fail(stderr, "lg-ci", "gh failed: unreadable run list")
		}
		var failed []map[string]any
		pending := 0
		for _, r := range runs {
			conclusion, _ := r["conclusion"].(string)
			switch conclusion {
			case "failure", "timed_out", "startup_failure":
				failed = append(failed, r)
			}
			if status, _ := r["status"].(string); status != "completed" {
				pending++
			}
		}
		if len(failed) == 0 {
			msg := "lg-ci: no failed runs on " + branch
			if pending > 0 {
				msg += fmt.Sprintf("; %d still running", pending)
			}
			emit(stdout, msg+"\n")
			return 0
		}
		runID = ciID(failed[0]["databaseId"])
	}

	logText, err := gh("run", "view", runID, "--log-failed")
	if err != nil {
		return ciGhFailed(stderr, err)
	}

	jobs := ciJobs(logText, runID, proj, deps.SaveLog)
	texts := map[string]string{}
	for _, j := range jobs {
		texts[j.key] = "job: " + j.job + "\n" + j.excerpt
	}
	labels := map[string]ciLabel{}
	if !hasFlag(args, "--no-model") && deps.Ask != nil && len(jobs) > 0 {
		got, err := ciClassify(deps.Ask, jobs, texts)
		if err != nil {
			emit(stderr, fmt.Sprintf("(classification unavailable: %s)\n", err.Error()))
		} else {
			labels = got
		}
	}

	emit(stdout, fmt.Sprintf("lg-ci: run %s: %d failed job/step(s)\n", runID, len(jobs)))
	for _, j := range jobs {
		tag := "unclassified"
		if lab, ok := labels[j.key]; ok {
			auto := "review"
			if lab.P >= ciAutoP {
				auto = "auto"
			}
			tag = fmt.Sprintf("%s p=%.2f %s", lab.Choice, lab.P, auto)
		}
		emit(stdout, fmt.Sprintf("\n## %s [%s] %s\nlog: %s\n", j.key, tag, j.job, j.log))
		if len(j.tests) > 0 {
			emit(stdout, "failing: "+strings.Join(j.tests, "; ")+"\n")
		}
		lines := strings.Split(j.excerpt, "\n")
		if len(lines) > ciTailLines {
			lines = lines[len(lines)-ciTailLines:]
		}
		emit(stdout, strings.Join(lines, "\n")+"\n")
	}

	if err := appendEvent(deps.Events, "ci", map[string]any{"run": runID, "jobs": len(jobs), "classified": len(labels)}); err != nil {
		emit(stderr, "lg-ci: event not recorded: "+err.Error()+"\n")
	}
	return 0
}

// ciGhFailed reports a gh failure the way lg-ci does and returns the exit status.
func ciGhFailed(stderr io.Writer, err error) int {
	if errors.Is(err, exec.ErrNotFound) {
		emit(stderr, "lg-ci: gh CLI not found\n")
		return 1
	}
	var failure *GhFailure
	if errors.As(err, &failure) {
		emit(stderr, "lg-ci: gh failed: "+failure.Message+"\n")
		return 1
	}
	emit(stderr, "lg-ci: gh failed: "+err.Error()+"\n")
	return 1
}

// ciJobs groups the failed-run log by job ("workflow / step"), saves each job's
// full log and builds its excerpt and failing tests. Jobs keep their first-seen order.
func ciJobs(logText, runID, proj string, saveLog func(text, proj, prefix string) (string, error)) []ciJob {
	if saveLog == nil {
		saveLog = repoctx.SaveFullLog
	}
	var order []string
	lines := map[string][]string{}
	for _, line := range strings.Split(logText, "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		key := parts[0] + " / " + parts[1]
		if _, seen := lines[key]; !seen {
			order = append(order, key)
		}
		lines[key] = append(lines[key], ciStampRE.ReplaceAllString(parts[2], ""))
	}
	var jobs []ciJob
	for i, key := range order {
		text := strings.Join(lines[key], "\n")
		full, _ := saveLog(text, proj, fmt.Sprintf("ci-%s-%d", runID, i+1))
		excerpt, _ := repoctx.Squeeze(text, ciExcerptChars, ciHead, ciTail)
		tests := ciTests(text)
		if len(tests) > ciTestsMax {
			tests = tests[:ciTestsMax]
		}
		jobs = append(jobs, ciJob{key: fmt.Sprintf("j%d", i+1), job: key, log: full, tests: tests, excerpt: excerpt})
	}
	return jobs
}

// ciTests returns the failing test names in a log, unique and in order of
// appearance. Each pattern's groups are joined with " › ".
func ciTests(text string) []string {
	var tests []string
	seen := map[string]bool{}
	for _, rx := range ciTestIDs {
		for _, m := range rx.FindAllStringSubmatch(text, -1) {
			var parts []string
			for _, g := range m[1:] {
				if g != "" {
					parts = append(parts, g)
				}
			}
			t := strings.Join(parts, " › ")
			if !seen[t] {
				seen[t] = true
				tests = append(tests, t)
			}
		}
	}
	return tests
}

// ciClassify is lg-ci's classify: the model's choice for each job, in chunks of
// 32 jobs. A job without a choice has no label.
func ciClassify(ask route.Decider, jobs []ciJob, texts map[string]string) (map[string]ciLabel, error) {
	labels := map[string]ciLabel{}
	for start := 0; start < len(jobs); start += ciChunk {
		end := start + ciChunk
		if end > len(jobs) {
			end = len(jobs)
		}
		itemsState := map[string]any{}
		questions := map[string]any{}
		for _, j := range jobs[start:end] {
			itemsState[j.key] = repoctx.RunePrefix(texts[j.key], ciItemCap)
			questions[j.key] = map[string]any{
				"type":         "choice",
				"instructions": fmt.Sprintf("Classify why this CI job failed. Judge only `items.%s`.", j.key),
				"criteria":     ciClasses,
			}
		}
		answers, err := ask(map[string]any{"items": itemsState}, questions, "ci")
		if err != nil {
			return nil, err
		}
		for _, j := range jobs[start:end] {
			a, ok := answers[j.key].(map[string]any)
			if !ok {
				continue
			}
			choice, _ := a["choice"].(string)
			if choice == "" {
				continue
			}
			p, _ := a["p"].(float64)
			labels[j.key] = ciLabel{Choice: choice, P: p}
		}
	}
	return labels, nil
}

// ciID is str(databaseId) for a decoded JSON value.
func ciID(v any) string {
	switch t := v.(type) {
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case string:
		return t
	}
	return ""
}
