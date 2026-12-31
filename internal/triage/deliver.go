package triage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxDeliveryAttempts = 2
	checkBlockedExit    = 3
	blockedFile         = "BLOCKED.md"
	deliverTools        = "Bash,Read,Edit,Write,Grep,Glob"
)

var ticketIDRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Ticket is one delivery job: what to do, which files it may touch, and the command that decides.
type Ticket struct {
	ID     string   `json:"id"`
	Number int      `json:"number"`
	Title  string   `json:"title"`
	Brief  string   `json:"brief"`
	Files  []string `json:"files"`
	Check  string   `json:"check"`
}

func (t Ticket) validate() error {
	switch {
	case !ticketIDRE.MatchString(t.ID):
		return fmt.Errorf("ticket id %q is not usable as a branch and folder name", t.ID)
	case t.Number <= 0:
		return fmt.Errorf("ticket %s has no stable number", t.ID)
	case strings.TrimSpace(t.Brief) == "":
		return fmt.Errorf("ticket %s has no brief", t.ID)
	case len(t.Files) == 0:
		return fmt.Errorf("ticket %s names no files", t.ID)
	case strings.TrimSpace(t.Check) == "":
		return fmt.Errorf("ticket %s has no check command", t.ID)
	}
	for _, file := range t.Files {
		clean := filepath.ToSlash(filepath.Clean(file))
		if strings.TrimSpace(file) == "" || filepath.IsAbs(file) || (len(clean) >= 2 && clean[1] == ':') || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "//") {
			return fmt.Errorf("ticket %s has an unsafe file scope: %q", t.ID, file)
		}
	}
	return nil
}

func runTicketsCLI(args []string, errOut io.Writer) int {
	fs := flag.NewFlagSet("triage tickets", flag.ContinueOnError)
	fs.SetOutput(errOut)
	in := fs.String("file", "", "ticket file: {\"tickets\":[...]}")
	outPath := fs.String("out", "", "provider file to write")
	repo := fs.String("repo", "local/tickets", "repository name of the run")
	if err := fs.Parse(args); err != nil || *in == "" || *outPath == "" {
		fmt.Fprint(errOut, cliUsage)
		return 2
	}
	raw, err := os.ReadFile(*in)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	state, err := ticketState(*repo, raw)
	if err == nil {
		err = WriteFileFakeState(*outPath, state)
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func ticketState(repo string, raw []byte) (FileFakeState, error) {
	var file struct {
		Tickets []Ticket `json:"tickets"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return FileFakeState{}, err
	}
	state := FileFakeState{Repo: repo, States: map[int]string{}, Bodies: map[int]string{}}
	seen := map[string]bool{}
	for _, ticket := range file.Tickets {
		if err := ticket.validate(); err != nil {
			return FileFakeState{}, err
		}
		if seen[ticket.ID] {
			return FileFakeState{}, fmt.Errorf("ticket %s is listed twice", ticket.ID)
		}
		seen[ticket.ID] = true
		body, err := json.Marshal(ticket)
		if err != nil {
			return FileFakeState{}, err
		}
		number := ticket.Number
		if _, exists := state.States[number]; exists {
			return FileFakeState{}, fmt.Errorf("ticket number %d is listed twice", number)
		}
		state.Issues = append(state.Issues, IssueSummary{Repo: repo, Number: number, Title: ticket.ID + ": " + ticket.Title, Body: string(body), State: "OPEN"})
		state.States[number], state.Bodies[number] = "OPEN", string(body)
	}
	return state, nil
}

type deliverer struct {
	bin, model, budget, repoDir, base, runDir string
	attemptTimeout, checkTimeout              time.Duration
	safeChecks                                bool
	planRevision, orderRevision               int
}

type deliveryResult struct {
	Disposition   string `json:"disposition"`
	Branch        string `json:"branch"`
	Commit        string `json:"commit"`
	TicketID      string `json:"ticketId"`
	TicketHash    string `json:"ticketHash"`
	Base          string `json:"base"`
	CheckHash     string `json:"checkHash"`
	PlanRevision  int    `json:"planRevision"`
	OrderRevision int    `json:"orderRevision"`
	Attempts      int    `json:"attempts"`
	Notes         string `json:"notes"`
	Blocker       string `json:"blocker,omitempty"`
}

func runDeliverCLI(ctx context.Context, args []string, errOut io.Writer) int {
	fs := flag.NewFlagSet("triage deliver", flag.ContinueOnError)
	fs.SetOutput(errOut)
	d := deliverer{}
	fs.StringVar(&d.bin, "claude-bin", "claude", "Claude CLI")
	fs.StringVar(&d.model, "model", "sonnet", "model")
	fs.StringVar(&d.budget, "budget", "4", "spend cap per attempt, USD")
	fs.StringVar(&d.repoDir, "repo-dir", "", "repository the worktrees are made from")
	fs.StringVar(&d.base, "base", "HEAD", "revision each ticket starts from")
	fs.DurationVar(&d.attemptTimeout, "attempt-timeout", 20*time.Minute, "time cap per attempt")
	fs.DurationVar(&d.checkTimeout, "check-timeout", 30*time.Minute, "time cap for the check")
	if err := fs.Parse(args); err != nil || d.repoDir == "" {
		fmt.Fprint(errOut, cliUsage)
		return 2
	}
	err := d.runBatch(ctx)
	if errors.Is(err, ErrWorkerQuota) {
		fmt.Fprintln(errOut, err)
		return workerQuotaExit
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func (d deliverer) runBatch(ctx context.Context) error {
	inPath, outPath := os.Getenv("LEGION_TRIAGE_BATCH_FILE"), os.Getenv("LEGION_TRIAGE_RECEIPTS_FILE")
	d.runDir = os.Getenv("LEGION_TRIAGE_RUN_DIR")
	if inPath == "" || outPath == "" || d.runDir == "" {
		return errors.New("triage deliver: run it through --worker-cmd")
	}
	runDir, err := filepath.Abs(d.runDir)
	if err != nil {
		return err
	}
	d.runDir = runDir
	raw, err := os.ReadFile(inPath)
	if err != nil {
		return err
	}
	var batch WorkerBatch
	if err := json.Unmarshal(raw, &batch); err != nil {
		return err
	}
	recs := []Receipt{}
	for _, item := range batch.Items {
		var ticket Ticket
		if err := json.Unmarshal([]byte(item.Body), &ticket); err != nil {
			return fmt.Errorf("triage deliver: item %d is not a ticket: %w", item.IssueNumber, err)
		}
		if err := ticket.validate(); err != nil {
			return err
		}
		result, err := d.deliver(ctx, ticket)
		if err != nil {
			return err
		}
		recs = append(recs, Receipt{
			Repo: item.Repo, IssueNumber: item.IssueNumber, AttemptID: item.AttemptID, IssueContentDigest: item.IssueContentDigest,
			Disposition: result.Disposition, EvidenceURL: "branch:" + result.Branch + "@" + result.Commit, Notes: result.Notes, Blocker: result.Blocker,
		})
		if err := writeReceipts(outPath, recs); err != nil {
			return err
		}
	}
	return nil
}

// deliver finishes one ticket. A coordinator that died may have left this ticket's worker running, so the ticket is
// locked, and a finished result is stored and answered again instead of being worked twice.
func (d deliverer) deliver(ctx context.Context, ticket Ticket) (deliveryResult, error) {
	dir := filepath.Join(d.runDir, "deliver", ticket.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return deliveryResult{}, err
	}
	unlock, err := lockTicket(ctx, filepath.Join(dir, "lock"))
	if err != nil {
		return deliveryResult{}, err
	}
	defer unlock()
	branch := "legion/" + ticket.ID
	tree := filepath.Join(d.runDir, "worktrees", ticket.ID)
	resultPath := filepath.Join(dir, "result.json")
	if raw, err := os.ReadFile(resultPath); err == nil {
		var saved deliveryResult
		if err := json.Unmarshal(raw, &saved); err != nil {
			return deliveryResult{}, err
		}
		if err := d.validateSavedResult(ctx, tree, ticket, saved); err != nil {
			return deliveryResult{}, err
		}
		return saved, nil
	}
	if err := d.worktree(ctx, tree, branch); err != nil {
		return deliveryResult{}, err
	}
	ticketHash := digestTicket(ticket)
	result := deliveryResult{Disposition: DispBlocked, Branch: branch, TicketID: ticket.ID, TicketHash: ticketHash, Base: d.base, CheckHash: digestText(ticket.Check), PlanRevision: d.planRevision, OrderRevision: d.orderRevision}
	feedback := lastCheck(dir)
	for attempt := startedAttempts(dir) + 1; attempt <= maxDeliveryAttempts; attempt++ {
		attemptDir := filepath.Join(dir, "attempt-"+strconv.Itoa(attempt))
		if err := os.MkdirAll(attemptDir, 0o755); err != nil {
			return deliveryResult{}, err
		}
		started := time.Now()
		workErr := d.work(ctx, ticket, tree, attemptDir, feedback)
		if errors.Is(workErr, ErrWorkerQuota) || ctx.Err() != nil {
			_ = os.RemoveAll(attemptDir)
			return deliveryResult{}, errors.Join(workErr, ctx.Err())
		}
		commit, err := d.commit(ctx, tree, ticket, attempt)
		if err != nil {
			return deliveryResult{}, err
		}
		code, output, err := d.check(ctx, ticket, tree)
		if err != nil {
			return deliveryResult{}, err
		}
		if err := os.WriteFile(filepath.Join(attemptDir, "check.log"), output, 0o644); err != nil {
			return deliveryResult{}, err
		}
		note := fmt.Sprintf("attempt %d: worker %s, check exit %d, %s", attempt, outcome(workErr), code, time.Since(started).Round(time.Second))
		result.Commit, result.Attempts, result.Notes = commit, attempt, strings.TrimPrefix(result.Notes+"; "+note, "; ")
		if code == 0 {
			result.Disposition, result.Blocker = DispDelivered, ""
			break
		}
		if code == checkBlockedExit {
			raw, err := os.ReadFile(filepath.Join(tree, blockedFile))
			if err != nil {
				return deliveryResult{}, err
			}
			result.Blocker = strings.TrimSpace(string(raw))
			break
		}
		feedback = output
		result.Blocker = fmt.Sprintf("check failed %d times; last: %s", attempt, lastLine(output))
	}
	if result.Commit == "" {
		result.Blocker = "every attempt was started and none finished"
		commit, err := d.commit(ctx, tree, ticket, maxDeliveryAttempts)
		if err != nil {
			return deliveryResult{}, err
		}
		result.Commit = commit
	}
	raw, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return deliveryResult{}, err
	}
	return result, os.WriteFile(resultPath, raw, 0o644)
}

func (d deliverer) worktree(ctx context.Context, tree, branch string) error {
	if _, err := os.Stat(filepath.Join(tree, ".git")); err == nil {
		if _, err := git(ctx, tree, "merge-base", "--is-ancestor", d.base, "HEAD"); err != nil {
			return fmt.Errorf("triage deliver: existing worktree is not based on requested revision")
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(tree), 0o755); err != nil {
		return fmt.Errorf("triage deliver: worktree parent: %w", err)
	}
	if out, err := git(ctx, d.repoDir, "worktree", "add", "-b", branch, tree, d.base); err != nil {
		return fmt.Errorf("triage deliver: worktree: %w: %s", err, out)
	}
	return nil
}

func (d deliverer) work(ctx context.Context, ticket Ticket, tree, attemptDir string, feedback []byte) error {
	prompt := deliveryPrompt(ticket, feedback)
	if err := os.WriteFile(filepath.Join(attemptDir, "prompt.md"), []byte(prompt), 0o644); err != nil {
		return err
	}
	workCtx, cancel := context.WithTimeout(ctx, d.attemptTimeout)
	defer cancel()
	cmd := exec.CommandContext(workCtx, d.bin, "-p", "--model", d.model, "--output-format", "stream-json", "--verbose",
		"--permission-mode", "acceptEdits", "--allowedTools", deliverTools, "--max-budget-usd", d.budget)
	groupCommand(cmd)
	cmd.Dir = tree
	cmd.Stdin = strings.NewReader(prompt)
	transcript, err := os.Create(filepath.Join(attemptDir, "worker.jsonl"))
	if err != nil {
		return err
	}
	defer transcript.Close()
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = transcript, &stderr
	runErr := cmd.Run()
	if err := os.WriteFile(filepath.Join(attemptDir, "worker.stderr"), stderr.Bytes(), 0o644); err != nil {
		return err
	}
	if runErr == nil {
		return nil
	}
	if workCtx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("stopped at the time cap of %s", d.attemptTimeout)
	}
	raw, err := os.ReadFile(transcript.Name())
	if err != nil {
		return err
	}
	if quotaRE.Match([]byte(lastLine(raw) + " " + stderr.String())) {
		return ErrWorkerQuota
	}
	return runErr
}

func deliveryPrompt(ticket Ticket, feedback []byte) string {
	text := fmt.Sprintf(`You are working alone on one ticket in your own git worktree, the current folder.

# Ticket %s: %s

%s

Change only these files:
- %s

When you exit, the supervisor runs this check itself. Only its result counts, not what you say:

    %s

Do not push, merge or touch another branch. If the ticket cannot honestly be finished, write %s in the top folder: what
blocks it, the evidence, and what would unblock it. Do not make the check pass by any other means.
`, ticket.ID, ticket.Title, ticket.Brief, strings.Join(ticket.Files, "\n- "), ticket.Check, blockedFile)
	if len(feedback) > 0 {
		text += "\n# The last attempt failed the check\n\nIts work is still in this folder. The end of the check's output:\n\n" + tail(string(feedback)) + "\n"
	}
	return text
}

func (d deliverer) commit(ctx context.Context, tree string, ticket Ticket, attempt int) (string, error) {
	if out, err := git(ctx, tree, "add", "-A"); err != nil {
		return "", fmt.Errorf("triage deliver: add: %w: %s", err, out)
	}
	if _, err := git(ctx, tree, "diff", "--cached", "--quiet"); err != nil {
		if out, err := git(ctx, tree, "commit", "-q", "-m", fmt.Sprintf("%s: attempt %d", ticket.ID, attempt)); err != nil {
			return "", fmt.Errorf("triage deliver: commit: %w: %s", err, out)
		}
	}
	return git(ctx, tree, "rev-parse", "HEAD")
}

func (d deliverer) check(ctx context.Context, ticket Ticket, tree string) (int, []byte, error) {
	checkCtx, cancel := context.WithTimeout(ctx, d.checkTimeout)
	defer cancel()
	var cmd *exec.Cmd
	var err error
	if d.safeChecks {
		cmd, err = safeCommand(checkCtx, ticket.Check)
	} else {
		cmd, err = shellWorkerCommand(checkCtx, ticket.Check)
	}
	if err != nil {
		return 0, nil, err
	}
	cmd.Dir = tree
	output, runErr := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return 0, nil, ctx.Err()
	}
	var exit *exec.ExitError
	switch {
	case runErr == nil:
		return 0, output, nil
	case checkCtx.Err() != nil:
		return 124, append(output, []byte("\nthe check passed its time cap\n")...), nil
	case errors.As(runErr, &exit):
		return exit.ExitCode(), output, nil
	}
	return 0, nil, runErr
}

func startedAttempts(dir string) int {
	n := 0
	for n < maxDeliveryAttempts {
		if _, err := os.Stat(filepath.Join(dir, "attempt-"+strconv.Itoa(n+1), "check.log")); err != nil {
			return n
		}
		n++
	}
	return n
}

func lastCheck(dir string) []byte {
	n := startedAttempts(dir)
	if n == 0 {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, "attempt-"+strconv.Itoa(n), "check.log"))
	if err != nil {
		return nil
	}
	return raw
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func lastLine(raw []byte) string {
	text := strings.TrimSpace(string(raw))
	return text[strings.LastIndexByte(text, '\n')+1:]
}

func outcome(err error) string {
	if err == nil {
		return "exited"
	}
	return err.Error()
}
