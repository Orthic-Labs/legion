package arcane

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AttemptSpec is the supervisor-facing packet for one isolated bounded
// attempt. Both commands are argv and must be explicitly trusted by the
// caller; neither accepts a shell string or worker-produced command.
type AttemptSpec struct {
	Repo               string
	Base               string
	ScratchRoot        string
	Worker             WorkerSpec
	Judge              JudgeSpec
	TrustedExecutables []string
}

type AttemptResult struct {
	State   string       `json:"state"` // pass, fail, blocked, not-run
	Worker  WorkerResult `json:"worker"`
	Judge   JudgeReceipt `json:"judge"`
	Scratch string       `json:"scratch,omitempty"`
	Reason  string       `json:"reason,omitempty"`
}

// RunBoundedAttempt creates an independent checkout, runs one admitted
// worker, then runs one independent judge against the worker's actual dirty
// candidate. The scratch checkout is retained as evidence. It never invokes a
// shell, model, build system, or publish operation itself.
func RunBoundedAttempt(ctx context.Context, s AttemptSpec) AttemptResult {
	result := AttemptResult{State: "not-run"}
	if err := validateAttempt(s); err != nil {
		result.State, result.Reason = "blocked", err.Error()
		return result
	}
	scratch, err := os.MkdirTemp(s.ScratchRoot, "arcane-attempt-")
	if err != nil {
		result.State, result.Reason = "blocked", fmt.Sprintf("scratch: %v", err)
		return result
	}
	result.Scratch = scratch
	if err := cloneAtBase(s.Repo, scratch, s.Base); err != nil {
		result.State, result.Reason = "blocked", err.Error()
		return result
	}
	base, err := git(scratch, "rev-parse", "HEAD")
	if err != nil {
		result.State, result.Reason = "blocked", fmt.Sprintf("scratch base: %v", err)
		return result
	}

	workerSpec := s.Worker
	workerSpec.Dir, workerSpec.Base = scratch, base
	result.Worker = RunWorker(ctx, workerSpec)
	if result.Worker.State != "candidate" {
		result.State = result.Worker.State
		if result.State == "candidate" {
			result.State = "not-run"
		}
		result.Reason = result.Worker.Reason
		return result
	}

	judgeSpec := s.Judge
	judgeSpec.Dir = scratch
	judgeSpec.Baseline = base
	judgeSpec.Candidate = result.Worker.Candidate
	result.Judge = Judge(ctx, judgeSpec)
	result.State = result.Judge.Result
	result.Reason = result.Judge.Reason
	return result
}

func validateAttempt(s AttemptSpec) error {
	if strings.TrimSpace(s.Repo) == "" || strings.TrimSpace(s.Base) == "" || strings.TrimSpace(s.ScratchRoot) == "" {
		return fmt.Errorf("missing isolated attempt repository, base, or scratch root")
	}
	if err := validateTrustedArgv(s.Worker.Command, s.TrustedExecutables); err != nil {
		return fmt.Errorf("worker: %w", err)
	}
	if err := validateTrustedArgv(s.Judge.Command, s.TrustedExecutables); err != nil {
		return fmt.Errorf("judge: %w", err)
	}
	if s.Worker.AttemptID == "" || s.Worker.OrderID == "" || s.Worker.Lease == "" {
		return fmt.Errorf("missing worker identity")
	}
	if s.Judge.CheckID == "" || s.Judge.OrderID == "" || s.Judge.AttemptID == "" {
		return fmt.Errorf("missing judge identity")
	}
	return nil
}

func validateTrustedArgv(argv, trusted []string) error {
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		return fmt.Errorf("empty argv")
	}
	want, err := filepath.Abs(argv[0])
	if err != nil {
		return fmt.Errorf("executable path: %w", err)
	}
	for _, candidate := range trusted {
		got, e := filepath.Abs(candidate)
		if e == nil && filepath.Clean(got) == filepath.Clean(want) {
			return nil
		}
	}
	return fmt.Errorf("executable %q is not trusted", argv[0])
}

func cloneAtBase(repo, dir, base string) error {
	clone := isolatedGitCommand(context.Background(), "", "clone", "--no-local", "--no-hardlinks", "--no-checkout", repo, dir)
	if out, err := clone.CombinedOutput(); err != nil {
		return fmt.Errorf("scratch clone: %w: %s", err, strings.TrimSpace(string(out)))
	}
	checkout := isolatedGitCommand(context.Background(), dir, "checkout", "--detach", base)
	if out, err := checkout.CombinedOutput(); err != nil {
		return fmt.Errorf("scratch checkout: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// CombinedSpec describes the post-candidate integration proof. It is kept
// separate from candidate qualification so a coordinator can require a fresh
// scratch proof after all selected candidates have been integrated.
type CombinedSpec struct {
	CheckID            string
	OrderID            string
	OrderRevision      int
	AttemptID          string
	Candidate          Candidate
	Baseline           string
	Host               Host
	Dir                string
	Command            []string
	AllowedWrites      []string
	Timeout            time.Duration
	TrustedExecutables []string
	Env                []string `json:"-"`
}

// RunCombinedScratch proves the current scratch tree is still the candidate
// identified by the packet, then executes the fixed combined check and proves
// the identity again. Any judge-side mutation is blocked.
func RunCombinedScratch(ctx context.Context, s CombinedSpec) JudgeReceipt {
	r := JudgeReceipt{CheckID: s.CheckID, OrderID: s.OrderID, OrderRevision: s.OrderRevision, AttemptID: s.AttemptID, Candidate: s.Candidate, Baseline: s.Baseline, Result: "not-run"}
	if err := validateTrustedArgv(s.Command, s.TrustedExecutables); err != nil {
		r.Result, r.Reason = "blocked", err.Error()
		return r
	}
	if s.Dir == "" || s.Baseline == "" {
		r.Result, r.Reason = "blocked", "missing combined scratch binding"
		return r
	}
	return Judge(ctx, JudgeSpec{CheckID: s.CheckID, OrderID: s.OrderID, OrderRevision: s.OrderRevision, AttemptID: s.AttemptID, Candidate: s.Candidate, Baseline: s.Baseline, Host: s.Host, Dir: s.Dir, Command: s.Command, Timeout: s.Timeout, AllowedWrites: s.AllowedWrites, Env: s.Env})
}
