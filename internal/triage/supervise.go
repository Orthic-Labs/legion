package triage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

func ComputeIssueContentDigest(title, body string) string {
	payload := struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}{Title: title, Body: body}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func ComputePlanDigest(runID, repo string, postComments bool, targets []ApprovedTarget) string {
	sorted := append([]ApprovedTarget(nil), targets...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Repo != sorted[j].Repo {
			return sorted[i].Repo < sorted[j].Repo
		}
		return sorted[i].IssueNumber < sorted[j].IssueNumber
	})
	payload := struct {
		RunID        string           `json:"runId"`
		Repo         string           `json:"repo"`
		PostComments bool             `json:"postComments,omitempty"`
		Targets      []ApprovedTarget `json:"targets"`
	}{RunID: runID, Repo: repo, PostComments: postComments, Targets: sorted}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func ValidateApprovedPlan(plan ApprovedPlan, runID, repo string, postComments bool, planned []ApprovedTarget) error {
	if strings.TrimSpace(plan.PlanDigest) == "" {
		return errors.New("triage apply: approved plan is missing planDigest")
	}
	if strings.TrimSpace(plan.RunID) == "" || strings.TrimSpace(plan.Repo) == "" {
		return errors.New("triage apply: approved plan must bind non-empty runId and repo")
	}
	if plan.RunID != runID {
		return fmt.Errorf("triage apply: approved plan runId %q does not match run %q", plan.RunID, runID)
	}
	if plan.Repo != repo {
		return fmt.Errorf("triage apply: approved plan repo %q does not match run repo %q", plan.Repo, repo)
	}
	if plan.PostComments != postComments {
		return fmt.Errorf("triage apply: approved plan postComments=%v does not match requested postComments=%v", plan.PostComments, postComments)
	}
	for _, t := range plan.Targets {
		if strings.TrimSpace(t.IssueContentDigest) == "" {
			return fmt.Errorf("triage apply: approved plan target %s#%d is missing issueContentDigest", t.Repo, t.IssueNumber)
		}
	}
	if got := ComputePlanDigest(plan.RunID, plan.Repo, plan.PostComments, plan.Targets); got != plan.PlanDigest {
		return fmt.Errorf("triage apply: approved plan digest mismatch (computed=%s declared=%s)", got, plan.PlanDigest)
	}
	if planned != nil {
		approvedByKey := make(map[nodeKey]ApprovedTarget, len(plan.Targets))
		for _, t := range plan.Targets {
			approvedByKey[nodeKey{t.Repo, t.IssueNumber}] = t
		}
		for _, cur := range planned {
			if prev, ok := approvedByKey[nodeKey{cur.Repo, cur.IssueNumber}]; ok && prev.IssueContentDigest != cur.IssueContentDigest {
				return fmt.Errorf("triage apply: issue %s#%d title/body changed since approval; fresh review required", cur.Repo, cur.IssueNumber)
			}
		}
		wantDigest := ComputePlanDigest(plan.RunID, plan.Repo, postComments, planned)
		if wantDigest != plan.PlanDigest {
			return fmt.Errorf("triage apply: live planned close targets diverged from approved plan (planned=%d approved=%d)", len(planned), len(plan.Targets))
		}
	}
	return nil
}

// FileFakeState backs FileFakeProvider across independent OS processes for qualification.
type FileFakeState struct {
	Repo          string              `json:"repo"`
	Issues        []IssueSummary      `json:"issues"`
	States        map[int]string      `json:"states"`
	Bodies        map[int]string      `json:"bodies,omitempty"`
	Comments      map[int][]string    `json:"comments,omitempty"`
	CloseReceipts map[int][]string    `json:"closeReceipts,omitempty"`
	PRs           map[int]LivePRState `json:"prs,omitempty"`
	StepMs        int                 `json:"stepMs,omitempty"`
}

type FileFakeProvider struct {
	Path string
}

func WriteFileFakeState(path string, st FileFakeState) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (f *FileFakeProvider) load() (FileFakeState, error) {
	raw, err := os.ReadFile(f.Path)
	if err != nil {
		return FileFakeState{}, err
	}
	var st FileFakeState
	if err := json.Unmarshal(raw, &st); err != nil {
		return FileFakeState{}, err
	}
	if st.States == nil {
		st.States = map[int]string{}
	}
	if st.Comments == nil {
		st.Comments = map[int][]string{}
	}
	if st.CloseReceipts == nil {
		st.CloseReceipts = map[int][]string{}
	}
	return st, nil
}

func (f *FileFakeProvider) ListIssuesPage(_ context.Context, _, _, cursor string) (Page, error) {
	st, err := f.load()
	if err != nil {
		return Page{}, err
	}
	start := 0
	if cursor != "" {
		n, err := strconv.Atoi(cursor)
		if err != nil {
			return Page{}, err
		}
		start = n
	}
	const pageSize = 20
	end := start + pageSize
	if end > len(st.Issues) {
		end = len(st.Issues)
	}
	hasMore := end < len(st.Issues)
	next := ""
	if hasMore {
		next = strconv.Itoa(end)
	}
	items := make([]IssueSummary, 0, end-start)
	for _, iss := range st.Issues[start:end] {
		if iss.Body == "" && st.Bodies != nil {
			iss.Body = st.Bodies[iss.Number]
		}
		if iss.IssueContentDigest == "" && !iss.IsPullRequest {
			iss.IssueContentDigest = ComputeIssueContentDigest(iss.Title, iss.Body)
		}
		items = append(items, iss)
	}
	return Page{Items: items, NextCursor: next, HasNextPage: hasMore}, nil
}

func (f *FileFakeProvider) GetIssueState(_ context.Context, repo string, number int) (LiveIssueState, error) {
	st, err := f.load()
	if err != nil {
		return LiveIssueState{}, err
	}
	s, ok := st.States[number]
	if !ok {
		return LiveIssueState{}, fmt.Errorf("unknown issue %d", number)
	}
	var title string
	for _, iss := range st.Issues {
		if iss.Number == number {
			title = iss.Title
			break
		}
	}
	var body string
	if st.Bodies != nil {
		body = st.Bodies[number]
	}
	return LiveIssueState{
		Repo:            repo,
		Number:          number,
		State:           s,
		Title:           title,
		Body:            body,
		CommentBodies:   append([]string(nil), st.Comments[number]...),
		CloseReceiptIDs: append([]string(nil), st.CloseReceipts[number]...),
	}, nil
}

func (f *FileFakeProvider) GetPRState(_ context.Context, _ string, number int) (LivePRState, error) {
	st, err := f.load()
	if err != nil {
		return LivePRState{}, err
	}
	pr, ok := st.PRs[number]
	if !ok {
		return LivePRState{}, fmt.Errorf("unknown PR %d", number)
	}
	return pr, nil
}

func (f *FileFakeProvider) CloseIssue(_ context.Context, _ string, number int, _, comment string) (CloseResult, error) {
	st, err := f.load()
	if err != nil {
		return CloseResult{CommentOutcome: CommentOutcomeNone}, err
	}
	wasOpen := st.States[number] != "CLOSED"
	st.States[number] = "CLOSED"
	var receiptID string
	if wasOpen {
		receiptID = fmt.Sprintf("CE_filefake_%d_%d", number, len(st.CloseReceipts[number])+1)
		st.CloseReceipts[number] = append(st.CloseReceipts[number], receiptID)
	}
	commentOut := CommentOutcomeNone
	if wasOpen && comment != "" {
		st.Comments[number] = append(st.Comments[number], comment)
		commentOut = CommentOutcomePosted
	}
	if err := WriteFileFakeState(f.Path, st); err != nil {
		return CloseResult{CommentOutcome: CommentOutcomeNone}, err
	}
	return CloseResult{CloseConfirmed: wasOpen, CloseReceiptID: receiptID, CommentOutcome: commentOut}, nil
}

func (f *FileFakeProvider) MergePR(_ context.Context, _ string, number int, _ string) error {
	st, err := f.load()
	if err != nil {
		return err
	}
	pr := st.PRs[number]
	pr.Merged = true
	pr.State = "MERGED"
	st.PRs[number] = pr
	return WriteFileFakeState(f.Path, st)
}

type SupervisorEvent struct {
	Event         string `json:"event"`
	Attempt       int    `json:"attempt"`
	ChildPID      int    `json:"childPid,omitempty"`
	CoordID       string `json:"coordId,omitempty"`
	RunID         string `json:"runId,omitempty"`
	AcceptedCount int    `json:"acceptedCount,omitempty"`
	ExitError     string `json:"exitError,omitempty"`
	TimestampMs   int64  `json:"timestampMs"`
}

type ProcessSupervisorConfig struct {
	QuotaBackoff  time.Duration
	WorkerTimeout time.Duration
	RunDir        string
	Repo          string
	Filter        string
	RunID         string
	BinaryPath    string
	BinaryArgs    []string // prefix args before "coordinate", default ["triage"]
	FakeProvider  string
	WorkerCmd     string
	CheckCmd      string
	LandCmd       string
	CheckTimeout  time.Duration
	Deps          string
	BatchSize     int
	Concurrency   int
	LeaseTTL      time.Duration
	CoordTTL      time.Duration
	StepDelay     time.Duration
	MaxRestarts   int
}

func appendSupervisorEvent(runDir string, ev SupervisorEvent) {
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(runDir, "supervisor.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(raw, '\n'))
}

// RunProcessSupervisor launches `legion triage coordinate` as a real child OS process,
// monitors it via cmd.Wait(), and automatically relaunches a new OS process on abrupt crash/SIGKILL
// until manifest.db reconciles Complete == true.
func RunProcessSupervisor(ctx context.Context, cfg ProcessSupervisorConfig) (ReconcileReport, error) {
	if strings.TrimSpace(cfg.RunDir) == "" {
		return ReconcileReport{}, errors.New("triage supervise: --run is required")
	}
	if err := checkWorkerCommand(cfg.WorkerCmd); err != nil {
		return ReconcileReport{}, err
	}
	if err := os.MkdirAll(cfg.RunDir, 0o755); err != nil {
		return ReconcileReport{}, err
	}
	// One supervisor per run: restart cleanup expires leases, so it must never run beside a live owner.
	unlock, err := lockRun(cfg.RunDir)
	if err != nil {
		return ReconcileReport{}, err
	}
	defer unlock()
	bin := cfg.BinaryPath
	if bin == "" {
		exe, err := os.Executable()
		if err != nil {
			return ReconcileReport{}, err
		}
		bin = exe
	}
	prefix := cfg.BinaryArgs
	if len(prefix) == 0 {
		prefix = []string{"triage"}
	}
	maxRestarts := cfg.MaxRestarts
	if maxRestarts <= 0 {
		maxRestarts = 8
	}
	_ = os.WriteFile(filepath.Join(cfg.RunDir, "supervisor.pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644)

	var prevCoordID string
	for attempt := 0; attempt <= maxRestarts; attempt++ {
		// Cleanup needs coordinator ownership: a coordinator that outlived its supervisor keeps
		// its leases and receipts, and this supervisor waits for it.
		rep, waited, err := recoverWhenOwned(ctx, cfg.RunDir, attempt, prevCoordID)
		if err != nil {
			return ReconcileReport{}, err
		}
		if (attempt > 0 || waited) && rep.Complete {
			appendSupervisorEvent(cfg.RunDir, SupervisorEvent{
				Event: "complete", Attempt: attempt, RunID: rep.Meta.RunID, AcceptedCount: rep.AcceptedCount, TimestampMs: time.Now().UnixMilli(),
			})
			return rep, nil
		}

		coordID := fmt.Sprintf("sup-%d-a%d-%d", os.Getpid(), attempt, time.Now().UnixNano())
		prevCoordID = coordID
		args := append([]string(nil), prefix...)
		args = append(args, "coordinate", "--run", cfg.RunDir, "--coord-id", coordID)
		if cfg.Repo != "" {
			args = append(args, "--repo", cfg.Repo)
		}
		if cfg.Filter != "" {
			args = append(args, "--filter", cfg.Filter)
		}
		if cfg.RunID != "" {
			args = append(args, "--run-id", cfg.RunID)
		}
		if cfg.FakeProvider != "" {
			args = append(args, "--fake-provider", cfg.FakeProvider)
		}
		if cfg.WorkerCmd != "" {
			args = append(args, "--worker-cmd", cfg.WorkerCmd)
		}
		if cfg.CheckCmd != "" {
			args = append(args, "--check-cmd", cfg.CheckCmd)
		}
		if cfg.LandCmd != "" {
			args = append(args, "--land-cmd", cfg.LandCmd)
		}
		if cfg.CheckTimeout > 0 {
			args = append(args, "--check-timeout", cfg.CheckTimeout.String())
		}
		if cfg.Deps != "" {
			args = append(args, "--deps", cfg.Deps)
		}
		if cfg.WorkerTimeout > 0 {
			args = append(args, "--worker-timeout", cfg.WorkerTimeout.String())
		}
		if cfg.QuotaBackoff > 0 {
			args = append(args, "--quota-backoff", cfg.QuotaBackoff.String())
		}
		if cfg.BatchSize > 0 {
			args = append(args, "--batch", strconv.Itoa(cfg.BatchSize))
		}
		if cfg.Concurrency > 0 {
			args = append(args, "--concurrency", strconv.Itoa(cfg.Concurrency))
		}
		if cfg.LeaseTTL > 0 {
			args = append(args, "--lease-ttl", cfg.LeaseTTL.String())
		}
		if cfg.CoordTTL > 0 {
			args = append(args, "--coord-ttl", cfg.CoordTTL.String())
		}
		if cfg.StepDelay > 0 {
			args = append(args, "--step-delay", cfg.StepDelay.String())
		}

		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Env = os.Environ()
		if err := cmd.Start(); err != nil {
			return ReconcileReport{}, fmt.Errorf("triage supervise: spawn coordinator: %w", err)
		}
		childPID := cmd.Process.Pid
		_ = os.WriteFile(filepath.Join(cfg.RunDir, "coordinator.pid"), []byte(strconv.Itoa(childPID)+"\n"), 0o644)
		appendSupervisorEvent(cfg.RunDir, SupervisorEvent{
			Event: "spawn", Attempt: attempt, ChildPID: childPID, CoordID: coordID, RunID: cfg.RunID, TimestampMs: time.Now().UnixMilli(),
		})

		waitErr := cmd.Wait()
		exitMsg := ""
		if waitErr != nil {
			exitMsg = waitErr.Error()
		}

		st, err := OpenStore(cfg.RunDir)
		if err != nil {
			return ReconcileReport{}, err
		}
		rep, rerr := st.Reconcile(ctx, 0)
		st.Close()
		appendSupervisorEvent(cfg.RunDir, SupervisorEvent{
			Event: "exit", Attempt: attempt, ChildPID: childPID, CoordID: coordID, RunID: rep.Meta.RunID, AcceptedCount: rep.AcceptedCount, ExitError: exitMsg, TimestampMs: time.Now().UnixMilli(),
		})
		if rerr == nil && rep.Complete {
			appendSupervisorEvent(cfg.RunDir, SupervisorEvent{
				Event: "complete", Attempt: attempt, ChildPID: childPID, CoordID: coordID, RunID: rep.Meta.RunID, AcceptedCount: rep.AcceptedCount, TimestampMs: time.Now().UnixMilli(),
			})
			return rep, nil
		}
		if ctx.Err() != nil {
			return ReconcileReport{}, ctx.Err()
		}
	}
	return ReconcileReport{}, fmt.Errorf("triage supervise: exhausted %d restarts without completion", maxRestarts)
}

func recoverWhenOwned(ctx context.Context, runDir string, attempt int, deadCoordID string) (ReconcileReport, bool, error) {
	st, err := OpenStore(runDir)
	if err != nil {
		return ReconcileReport{}, false, err
	}
	defer st.Close()
	if attempt > 0 {
		_ = st.RecordDriverRestart(ctx)
		// Only release the coordinator lease if our own dead child owned it (never clobber a foreign active coordinator).
		_ = st.ForceExpireDeadCoordinator(ctx, deadCoordID)
	}
	ownerID := fmt.Sprintf("recover-%d-%d", os.Getpid(), time.Now().UnixNano())
	waited := false
	for {
		err := st.RecoverDeadLeases(ctx, ownerID, time.Now().UnixMilli())
		if err == nil {
			break
		}
		if !errors.Is(err, ErrCoordinatorActive) {
			return ReconcileReport{}, waited, err
		}
		if !waited {
			waited = true
			appendSupervisorEvent(runDir, SupervisorEvent{Event: "waiting_for_coordinator", Attempt: attempt, ExitError: err.Error(), TimestampMs: time.Now().UnixMilli()})
		}
		select {
		case <-ctx.Done():
			return ReconcileReport{}, waited, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	rep, err := st.Reconcile(ctx, 0)
	if err != nil {
		rep = ReconcileReport{} // an unreadable or unfrozen run is not complete; the coordinator reports why
	}
	return rep, waited, nil
}

type CoordinatorProcessConfig struct {
	QuotaBackoff  time.Duration
	WorkerTimeout time.Duration
	RunDir        string
	Repo          string
	Filter        string
	RunID         string
	CoordID       string
	FakeProvider  string
	WorkerCmd     string
	CheckCmd      string
	LandCmd       string
	CheckTimeout  time.Duration
	Deps          string
	BatchSize     int
	Concurrency   int
	LeaseTTL      time.Duration
	CoordTTL      time.Duration
	StepDelay     time.Duration
}

func RunCoordinatorProcess(ctx context.Context, cfg CoordinatorProcessConfig) (ReconcileReport, error) {
	if err := checkWorkerCommand(cfg.WorkerCmd); err != nil {
		return ReconcileReport{}, err
	}
	st, err := OpenStore(cfg.RunDir)
	if err != nil {
		return ReconcileReport{}, err
	}
	defer st.Close()

	var prov Provider = &GitHubProvider{AllowMutations: false}
	if cfg.FakeProvider != "" {
		prov = &FileFakeProvider{Path: cfg.FakeProvider}
	}

	var worker WorkerRunner
	batchTimeout := cfg.WorkerTimeout
	if strings.TrimSpace(cfg.WorkerCmd) != "" {
		cmds := workerCommands{
			worker: cfg.WorkerCmd, check: strings.TrimSpace(cfg.CheckCmd), land: strings.TrimSpace(cfg.LandCmd),
			workerTimeout: cfg.WorkerTimeout, checkTimeout: cfg.CheckTimeout,
		}
		if cmds.workerTimeout <= 0 {
			cmds.workerTimeout = defaultWorkerTimeout
		}
		if cmds.checkTimeout <= 0 {
			cmds.checkTimeout = defaultWorkerTimeout
		}
		worker = verifiedWorkerRunner(cfg.RunDir, cmds)
		if cmds.verified() {
			// Another worker's landing can hold this one back, so its wait is part of the batch's time.
			batchTimeout = cmds.workerTimeout + cmds.checkTimeout*time.Duration(1+max(cfg.Concurrency, 2))
		}
	} else if cfg.FakeProvider != "" {
		worker = func(wctx context.Context, batch WorkerBatch) ([]Receipt, error) {
			if cfg.StepDelay > 0 {
				select {
				case <-wctx.Done():
					return nil, wctx.Err()
				case <-time.After(cfg.StepDelay):
				}
			}
			recs := make([]Receipt, 0, len(batch.Items))
			for _, it := range batch.Items {
				recs = append(recs, Receipt{
					Repo:               it.Repo,
					IssueNumber:        it.IssueNumber,
					AttemptID:          it.AttemptID,
					IssueContentDigest: it.IssueContentDigest,
					Disposition:        DispKeepOpen,
					EvidenceURL:        it.URL,
					Notes:              fmt.Sprintf("processed by pid=%d", os.Getpid()),
				})
			}
			return recs, nil
		}
	} else {
		return ReconcileReport{}, errors.New("triage coordinate: --worker-cmd or --fake-provider is required")
	}

	coordID := strings.TrimSpace(cfg.CoordID)
	if coordID == "" {
		coordID = fmt.Sprintf("pid-%d-%d", os.Getpid(), time.Now().UnixNano())
	}
	return RunDriverOnce(ctx, st, prov, worker, DriverConfig{
		RunID:          cfg.RunID,
		Repo:           cfg.Repo,
		Filter:         cfg.Filter,
		CoordinatorID:  coordID,
		CoordinatorTTL: cfg.CoordTTL,
		BatchSize:      cfg.BatchSize,
		Concurrency:    cfg.Concurrency,
		LeaseTTL:       cfg.LeaseTTL,
		QuotaBackoff:   cfg.QuotaBackoff,
		WorkerTimeout:  batchTimeout,
		Deps:           cfg.Deps,
	})
}

func externalWorkerRunner(runDir, workerCmd string) WorkerRunner {
	return runShellWorker(runDir, workerCmd, ".out.json")
}

func runShellWorker(runDir, workerCmd, receiptsSuffix string) WorkerRunner {
	return func(ctx context.Context, batch WorkerBatch) ([]Receipt, error) {
		tmpDir := filepath.Join(runDir, "batches")
		if err := os.MkdirAll(tmpDir, 0o700); err != nil {
			return nil, err
		}
		tag := fmt.Sprintf("%s-%d", batch.WorkerID, time.Now().UnixNano())
		inPath := filepath.Join(tmpDir, tag+".in.json")
		outPath := filepath.Join(tmpDir, tag+receiptsSuffix)
		batch.Items = slices.Clone(batch.Items)
		for i, it := range batch.Items {
			dir, err := filepath.Abs(filepath.Join(runDir, "work", strings.ReplaceAll(it.Repo, "/", "-"), strconv.Itoa(it.IssueNumber)))
			if err != nil {
				return nil, err
			}
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, err
			}
			batch.Items[i].WorkDir = dir
		}
		raw, err := json.MarshalIndent(batch, "", "  ")
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(inPath, raw, 0o600); err != nil {
			return nil, err
		}
		cmd, err := shellWorkerCommand(ctx, workerCmd)
		if err != nil {
			return nil, err
		}
		cmd.Env = append(os.Environ(),
			"LEGION_TRIAGE_BATCH_FILE="+inPath,
			"LEGION_TRIAGE_RECEIPTS_FILE="+outPath,
			"LEGION_TRIAGE_RUN_DIR="+runDir,
			"LEGION_TRIAGE_RECEIPT_CONTRACT="+WorkerContractV2DigestRequired,
		)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, runErr := cmd.Output()
		if ctx.Err() != nil {
			runErr = ctx.Err()
		} else if runErr != nil {
			var exit *exec.ExitError
			if errors.As(runErr, &exit) && exit.ExitCode() == workerQuotaExit {
				runErr = ErrWorkerQuota
			} else {
				runErr = fmt.Errorf("worker: %w: %s", runErr, tail(stderr.String()))
			}
		}
		recBytes, rerr := os.ReadFile(outPath)
		if rerr != nil {
			recBytes = out
		}
		var recs []Receipt
		if err := json.Unmarshal(recBytes, &recs); err != nil {
			if runErr != nil {
				return nil, runErr
			}
			return nil, err
		}
		return recs, runErr
	}
}
