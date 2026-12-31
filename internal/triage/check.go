package triage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Verdict is what --check-cmd and --land-cmd write for each receipt they were given.
type Verdict struct {
	Repo        string `json:"repo"`
	IssueNumber int    `json:"issueNumber"`
	AttemptID   int64  `json:"attemptId"`
	Accepted    bool   `json:"accepted"`
	Reason      string `json:"reason,omitempty"`
}

type VerdictRequest struct {
	Items    []AssignedItem `json:"items"`
	Receipts []Receipt      `json:"receipts"`
}

type workerCommands struct {
	worker, check, land string
	workerTimeout       time.Duration
	checkTimeout        time.Duration
}

func (c workerCommands) verified() bool { return c.check != "" || c.land != "" }

func resultClaimed(r Receipt) bool {
	return r.Disposition == DispDelivered || r.Disposition == DispImplemented || r.Disposition == DispCodedQualificationPending || r.Disposition == DispPRReadyForAuthorizedMerge
}

// verifiedWorkerRunner accepts a receipt only after another command has judged it. The worker's own claims
// are kept as *.claims.json; only judged receipts become *.out.json, the file a restart may accept.
func verifiedWorkerRunner(runDir string, cmds workerCommands) WorkerRunner {
	worker := externalWorkerRunner(runDir, cmds.worker)
	if !cmds.verified() {
		return worker
	}
	worker = runShellWorker(runDir, cmds.worker, ".claims.json")
	var landing sync.Mutex
	return func(ctx context.Context, batch WorkerBatch) ([]Receipt, error) {
		workCtx, cancel := context.WithTimeout(ctx, cmds.workerTimeout)
		recs, werr := worker(workCtx, batch)
		cancel()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for i := range recs {
			recs[i].CheckedBy, recs[i].Rejection = "", ""
		}
		var err error
		if cmds.check != "" {
			err = applyVerdicts(ctx, runDir, "check", cmds.check, cmds.checkTimeout, batch, recs, func(r Receipt) bool {
				return resultClaimed(r) || r.Disposition == DispBlocked
			})
		}
		if err == nil && cmds.land != "" {
			landing.Lock()
			err = applyVerdicts(ctx, runDir, "land", cmds.land, cmds.checkTimeout, batch, recs, resultClaimed)
			landing.Unlock()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return recs, errors.Join(werr, err)
		}
		if len(recs) > 0 {
			out := filepath.Join(runDir, "batches", fmt.Sprintf("%s-%d.out.json", batch.WorkerID, time.Now().UnixNano()))
			if err := writeReceipts(out, recs); err != nil {
				return recs, errors.Join(werr, err)
			}
		}
		return recs, werr
	}
}

func applyVerdicts(ctx context.Context, runDir, kind, line string, timeout time.Duration, batch WorkerBatch, recs []Receipt, wanted func(Receipt) bool) error {
	req := VerdictRequest{}
	open := map[int64]int{}
	for i, r := range recs {
		if r.Rejection != "" || !wanted(r) {
			continue
		}
		for _, it := range batch.Items {
			if it.AttemptID == r.AttemptID {
				open[r.AttemptID] = i
				req.Items = append(req.Items, it)
				req.Receipts = append(req.Receipts, r)
				break
			}
		}
	}
	if len(open) == 0 {
		return nil
	}
	verdicts, runErr := runVerdictCommand(ctx, runDir, kind, line, timeout, batch, req)
	for _, v := range verdicts {
		i, ok := open[v.AttemptID]
		if !ok {
			continue
		}
		delete(open, v.AttemptID)
		if kind == "check" {
			recs[i].CheckedBy = kind
		}
		if !v.Accepted {
			recs[i].Rejection = kind + ": " + firstNonEmpty(strings.TrimSpace(v.Reason), "not accepted, no reason given")
		}
	}
	for _, i := range open {
		recs[i].Rejection = fmt.Sprintf("%s: no verdict was returned (%v)", kind, runErr)
	}
	return runErr
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func runVerdictCommand(ctx context.Context, runDir, kind, line string, timeout time.Duration, batch WorkerBatch, req VerdictRequest) ([]Verdict, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	tag := filepath.Join(runDir, "batches", fmt.Sprintf("%s-%d.%s", batch.WorkerID, time.Now().UnixNano(), kind))
	raw, err := json.MarshalIndent(req, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(tag+".in.json", raw, 0o600); err != nil {
		return nil, err
	}
	cmd, err := safeCommand(ctx, line)
	if err != nil {
		return nil, err
	}
	cmd.Env = append(os.Environ(),
		"LEGION_TRIAGE_VERDICT_REQUEST_FILE="+tag+".in.json",
		"LEGION_TRIAGE_VERDICTS_FILE="+tag+".verdicts.json",
		"LEGION_TRIAGE_RUN_DIR="+runDir,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		runErr = ctx.Err()
	}
	if runErr != nil {
		runErr = fmt.Errorf("%s command: %w: %s", kind, runErr, tail(stderr.String()))
	}
	raw, err = os.ReadFile(tag + ".verdicts.json")
	if err != nil {
		return nil, errors.Join(runErr, err)
	}
	var out []Verdict
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.Join(runErr, fmt.Errorf("%s command: %w", kind, err))
	}
	return out, runErr
}
