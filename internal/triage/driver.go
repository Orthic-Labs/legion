package triage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type DriverConfig struct {
	RunID          string
	Repo           string
	Filter         string
	PolicyVersion  string
	CoordinatorID  string
	CoordinatorTTL time.Duration
	BatchSize      int
	Concurrency    int
	LeaseTTL       time.Duration
	MaxAttempts    int
	NowMs          func() int64
}

func (c DriverConfig) now() int64 {
	if c.NowMs != nil {
		return c.NowMs()
	}
	return time.Now().UnixMilli()
}

func RunDriverOnce(ctx context.Context, store *Store, provider Provider, worker WorkerRunner, cfg DriverConfig) (ReconcileReport, error) {
	if store == nil {
		return ReconcileReport{}, errors.New("triage: store is required")
	}
	if worker == nil {
		return ReconcileReport{}, errors.New("triage: worker runner is required")
	}
	coordID := cfg.CoordinatorID
	if coordID == "" {
		coordID = fmt.Sprintf("coord-%d", cfg.now())
	}
	if err := store.AcquireCoordinator(ctx, coordID, cfg.CoordinatorTTL, cfg.now()); err != nil {
		return ReconcileReport{}, err
	}
	defer func() { _ = store.ReleaseCoordinator(context.Background(), coordID) }()
	if _, err := store.FreezeIntake(ctx, provider, FreezeOptions{
		RunID:         cfg.RunID,
		Repo:          cfg.Repo,
		Filter:        cfg.Filter,
		PolicyVersion: cfg.PolicyVersion,
		MaxAttempts:   cfg.MaxAttempts,
		NowMs:         cfg.now(),
	}); err != nil {
		return ReconcileReport{}, err
	}

	batchSize := cfg.BatchSize
	if batchSize <= 0 {
		batchSize = 25
	}
	concurrency := cfg.Concurrency
	if concurrency <= 0 {
		concurrency = 2
	}
	leaseTTL := cfg.LeaseTTL
	if leaseTTL <= 0 {
		leaseTTL = 5 * time.Minute
	}

	if _, err := store.ReclaimExpiredLeases(ctx, cfg.now()); err != nil {
		return ReconcileReport{}, err
	}

	var workerSeq atomic.Int64
	for {
		if err := ctx.Err(); err != nil {
			return ReconcileReport{}, err
		}
		var batches []WorkerBatch
		for i := 0; i < concurrency; i++ {
			wID := fmt.Sprintf("worker-%d", workerSeq.Add(1))
			batch, err := store.LeaseBatch(ctx, wID, batchSize, leaseTTL, cfg.now())
			if err != nil {
				return ReconcileReport{}, err
			}
			if len(batch.Items) == 0 {
				break
			}
			batches = append(batches, batch)
		}

		if len(batches) == 0 {
			rep, err := store.Reconcile(ctx, cfg.now())
			if err != nil {
				return ReconcileReport{}, err
			}
			if rep.ReadyCount == 0 && rep.LeasedCount == 0 {
				return rep, nil
			}
			idleStart := time.Now()
			select {
			case <-ctx.Done():
				return ReconcileReport{}, ctx.Err()
			case <-time.After(15 * time.Millisecond):
			}
			_ = store.AddIdleMs(ctx, time.Since(idleStart).Milliseconds())
			if _, err := store.ReclaimExpiredLeases(ctx, cfg.now()); err != nil {
				return ReconcileReport{}, err
			}
			continue
		}

		type workerResult struct {
			batch    WorkerBatch
			receipts []Receipt
			err      error
		}
		results := make([]workerResult, len(batches))
		var wg sync.WaitGroup
		for i, b := range batches {
			wg.Add(1)
			go func(idx int, wb WorkerBatch) {
				defer wg.Done()
				recs, werr := worker(ctx, wb)
				results[idx] = workerResult{batch: wb, receipts: recs, err: werr}
			}(i, b)
		}
		wg.Wait()

		for _, res := range results {
			if errors.Is(res.err, context.Canceled) || errors.Is(res.err, context.DeadlineExceeded) {
				return ReconcileReport{}, res.err
			}
			if _, err := store.SubmitBatch(ctx, res.batch.Items, res.receipts, cfg.now()); err != nil {
				return ReconcileReport{}, err
			}
		}
	}
}

func RunSupervised(ctx context.Context, runDir string, provider Provider, makeDriver func(attempt int) WorkerRunner, cfg DriverConfig, maxSupervisorRestarts int) (ReconcileReport, error) {
	if maxSupervisorRestarts <= 0 {
		maxSupervisorRestarts = 8
	}
	for attempt := 0; attempt <= maxSupervisorRestarts; attempt++ {
		store, err := OpenStore(runDir)
		if err != nil {
			return ReconcileReport{}, err
		}
		if attempt > 0 {
			if err := store.RecordDriverRestart(ctx); err != nil {
				store.Close()
				return ReconcileReport{}, err
			}
			if _, err := store.ReclaimExpiredLeases(ctx, cfg.now()); err != nil {
				store.Close()
				return ReconcileReport{}, err
			}
		}

		attemptCtx, cancel := context.WithCancel(ctx)
		runner := makeDriver(attempt)
		rep, runErr := RunDriverOnce(attemptCtx, store, provider, func(wctx context.Context, batch WorkerBatch) ([]Receipt, error) {
			recs, err := runner(wctx, batch)
			if errors.Is(err, ErrSimulatedDriverCrash) {
				cancel()
			}
			return recs, err
		}, cfg)
		cancel()

		if runErr == nil && rep.Complete {
			store.Close()
			return rep, nil
		}
		// Reclaim any in-flight leased rows owned by the crashed driver instance before relaunching.
		if _, err := store.db.ExecContext(context.Background(),
			`UPDATE items SET lease_expires_at = 1 WHERE state = 'leased'`,
		); err == nil {
			_, _ = store.ReclaimExpiredLeases(context.Background(), cfg.now()+10)
		}
		checkRep, checkErr := store.Reconcile(context.Background(), cfg.now())
		store.Close()
		if checkErr == nil && checkRep.Complete {
			return checkRep, nil
		}
		if ctx.Err() != nil {
			return ReconcileReport{}, ctx.Err()
		}
	}
	return ReconcileReport{}, fmt.Errorf("triage supervisor exhausted %d restarts before completion", maxSupervisorRestarts)
}

var ErrSimulatedDriverCrash = errors.New("triage: simulated driver crash")

func ApplyAuthorized(ctx context.Context, store *Store, provider Provider, opts ApplyOptions) (ReconcileReport, error) {
	if store == nil || provider == nil {
		return ReconcileReport{}, errors.New("triage apply: store and provider are required")
	}
	nowFn := opts.NowMs
	if nowFn == nil {
		nowFn = func() int64 { return time.Now().UnixMilli() }
	}
	coordID := opts.CoordinatorID
	if coordID == "" {
		coordID = fmt.Sprintf("apply-%d", nowFn())
	}
	if err := store.AcquireCoordinator(ctx, coordID, opts.CoordinatorTTL, nowFn()); err != nil {
		return ReconcileReport{}, err
	}
	defer func() { _ = store.ReleaseCoordinator(context.Background(), coordID) }()
	plan, err := store.ValidateGraph(ctx, provider, nowFn())
	if err != nil {
		return ReconcileReport{}, err
	}

	byKey := map[nodeKey]ItemRow{}
	allItems, err := store.ListItems(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	for _, it := range allItems {
		byKey[nodeKey{it.Repo, it.IssueNumber}] = it
	}
	runID := store.runID(ctx)

	haltedTargets := map[nodeKey]string{}
	mutationsThisCall := 0

	for _, row := range plan.OrderedApply {
		if row.VerifiedResult == VerifyChangedByRun || row.VerifiedResult == VerifyAlreadySatisfied || row.VerifiedResult == VerifyBlocked || row.VerifiedResult == VerifyUnknown {
			continue
		}
		if row.Disposition == DispKeepOpen {
			_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyKeepOpen, "", nowFn())
			continue
		}
		if row.Disposition == DispCodedQualificationPending && !opts.AuthorizeAdminCloseCoded {
			_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyKeepOpen, "", nowFn())
			continue
		}

		// If this duplicate points to a canonical target whose cluster halted with unknown/blocked state, halt this item too.
		if row.Disposition == DispSupersededBy {
			if tRepo, tNum, ok := parseTargetRef(row.Repo, row.ProposedTarget); ok {
				tk := nodeKey{tRepo, tNum}
				if reason, halted := haltedTargets[tk]; halted {
					_ = store.quarantineItem(ctx, row.Repo, row.IssueNumber, "canonical cluster halted: "+reason, nowFn())
					continue
				}
				// Verify canonical target still survives on live GitHub before closing duplicate.
				canon, inManifest := byKey[tk]
				mustSurviveOpen := !inManifest || canon.Disposition != DispImplemented
				if mustSurviveOpen {
					liveCanon, err := provider.GetIssueState(ctx, tk.repo, tk.num)
					if err != nil || liveCanon.State != "OPEN" {
						reason := fmt.Sprintf("canonical issue %s failed live survival check before duplicate close", tk.String())
						haltedTargets[tk] = reason
						_ = store.quarantineItem(ctx, row.Repo, row.IssueNumber, reason, nowFn())
						continue
					}
				}
			}
		}

		switch row.Disposition {
		case DispImplemented, DispSupersededBy, DispCodedQualificationPending:
			authorized := (row.Disposition == DispImplemented && opts.AuthorizeCloseImplemented) ||
				(row.Disposition == DispSupersededBy && opts.AuthorizeCloseDuplicates) ||
				(row.Disposition == DispCodedQualificationPending && opts.AuthorizeAdminCloseCoded)
			if !authorized {
				continue
			}
			runMarker := closeRunMarker(runID, row.IssueNumber)
			if priorIntent, hasIntent, ierr := store.getApplyIntent(ctx, row.Repo, row.IssueNumber); ierr == nil && hasIntent && priorIntent.Status == "in_flight" {
				liveAfter, readErr := provider.GetIssueState(ctx, row.Repo, row.IssueNumber)
				if readErr == nil && liveAfter.State == "CLOSED" {
					verdict := VerifyAlreadySatisfied
					if priorIntent.BeforeState != "CLOSED" && hasRunMarker(liveAfter.CommentBodies, runMarker) {
						verdict = VerifyChangedByRun
					}
					_ = store.setApplyIntentStatus(ctx, row.Repo, row.IssueNumber, "resolved", nowFn())
					_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, verdict, "", nowFn())
					continue
				}
				reason := "interrupted apply intent unresolved on restart readback; refusing blind retry"
				haltedTargets[nodeKey{row.Repo, row.IssueNumber}] = reason
				_ = store.setApplyIntentStatus(ctx, row.Repo, row.IssueNumber, "unknown", nowFn())
				_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyUnknown, reason, nowFn())
				continue
			}
			liveBefore, err := provider.GetIssueState(ctx, row.Repo, row.IssueNumber)
			if err != nil {
				reason := fmt.Sprintf("pre-apply live read failed: %v", err)
				haltedTargets[nodeKey{row.Repo, row.IssueNumber}] = reason
				_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyUnknown, reason, nowFn())
				continue
			}
			if liveBefore.State == "CLOSED" {
				_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyAlreadySatisfied, "", nowFn())
				continue
			}

			closeReason := "completed"
			comment := "Verified implemented: " + row.EvidenceURL + "\n\n" + runMarker
			if row.Disposition == DispSupersededBy {
				closeReason = "not_planned"
				comment = fmt.Sprintf("Superseded by %s (%s)\n\n%s", row.ProposedTarget, row.EvidenceURL, runMarker)
			} else if row.Disposition == DispCodedQualificationPending {
				comment = "Administrative close (coded, qualification pending): " + row.EvidenceURL + "\n\n" + runMarker
			}

			if opts.MaxMutations > 0 && mutationsThisCall >= opts.MaxMutations {
				return ReconcileReport{}, fmt.Errorf("triage apply: max mutations cap (%d) reached before %s#%d", opts.MaxMutations, row.Repo, row.IssueNumber)
			}
			if err := store.recordApplyIntent(ctx, applyIntent{
				Repo:        row.Repo,
				IssueNumber: row.IssueNumber,
				Action:      row.RequiredEffect,
				TargetRef:   row.ProposedTarget,
				BeforeState: liveBefore.State,
			}, nowFn()); err != nil {
				return ReconcileReport{}, err
			}
			mutationsThisCall++
			_ = store.incMutationsIssued(ctx)
			writeErr := provider.CloseIssue(ctx, row.Repo, row.IssueNumber, closeReason, comment)
			if opts.AfterEffectBeforeReceipt != nil {
				if crashErr := opts.AfterEffectBeforeReceipt(row.Repo, row.IssueNumber); crashErr != nil {
					return ReconcileReport{}, crashErr
				}
			}
			liveAfter, readErr := provider.GetIssueState(ctx, row.Repo, row.IssueNumber)
			if writeErr != nil {
				if readErr == nil && liveAfter.State == "CLOSED" {
					verdict := VerifyAlreadySatisfied
					if hasRunMarker(liveAfter.CommentBodies, runMarker) {
						verdict = VerifyChangedByRun
					}
					_ = store.setApplyIntentStatus(ctx, row.Repo, row.IssueNumber, "resolved", nowFn())
					_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, verdict, "", nowFn())
					continue
				}
				reason := fmt.Sprintf("close ack failed (%v) and live readback unresolved", writeErr)
				haltedTargets[nodeKey{row.Repo, row.IssueNumber}] = reason
				_ = store.setApplyIntentStatus(ctx, row.Repo, row.IssueNumber, "unknown", nowFn())
				_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyUnknown, reason, nowFn())
				continue
			}
			if readErr != nil || liveAfter.State != "CLOSED" {
				reason := "close returned ok but live readback could not confirm CLOSED"
				haltedTargets[nodeKey{row.Repo, row.IssueNumber}] = reason
				_ = store.setApplyIntentStatus(ctx, row.Repo, row.IssueNumber, "unknown", nowFn())
				_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyUnknown, reason, nowFn())
				continue
			}
			_ = store.setApplyIntentStatus(ctx, row.Repo, row.IssueNumber, "resolved", nowFn())
			_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyChangedByRun, "", nowFn())

		case DispPRReadyForAuthorizedMerge:
			if !opts.AuthorizeMergePRs {
				continue
			}
			prRepo, prNum, ok := parseTargetRef(row.Repo, row.ProposedTarget)
			if !ok {
				_ = store.quarantineItem(ctx, row.Repo, row.IssueNumber, "invalid PR target", nowFn())
				continue
			}
			prBefore, err := provider.GetPRState(ctx, prRepo, prNum)
			if err != nil {
				_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyUnknown, err.Error(), nowFn())
				continue
			}
			if prBefore.Merged {
				_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyAlreadySatisfied, "", nowFn())
				continue
			}
			if prBefore.HeadSHA != row.PRHeadSHA || !prBefore.ChecksGreen {
				_ = store.quarantineItem(ctx, row.Repo, row.IssueNumber, "PR head SHA drifted or checks not green", nowFn())
				continue
			}
			if opts.MaxMutations > 0 && mutationsThisCall >= opts.MaxMutations {
				return ReconcileReport{}, fmt.Errorf("triage apply: max mutations cap (%d) reached before PR %s#%d", opts.MaxMutations, prRepo, prNum)
			}
			mutationsThisCall++
			_ = store.incMutationsIssued(ctx)
			merr := provider.MergePR(ctx, prRepo, prNum, row.PRHeadSHA)
			prAfter, rerr := provider.GetPRState(ctx, prRepo, prNum)
			if merr != nil {
				if rerr == nil && prAfter.Merged {
					_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyAlreadySatisfied, "", nowFn())
					continue
				}
				_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyUnknown, "merge ack failed and readback unresolved", nowFn())
				continue
			}
			if rerr != nil || !prAfter.Merged {
				_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyUnknown, "merge readback did not confirm merged", nowFn())
				continue
			}
			_ = store.setVerifiedResult(ctx, row.Repo, row.IssueNumber, VerifyChangedByRun, "", nowFn())
		}
	}

	return store.Reconcile(ctx, nowFn())
}

func (s *Store) setVerifiedResult(ctx context.Context, repo string, num int, verified, blocker string, nowMs int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE items SET verified_result = ?, blocker = CASE WHEN ? != '' THEN ? ELSE blocker END, updated_at = ?
		 WHERE repo = ? AND issue_number = ?`,
		verified, blocker, blocker, nowMs, repo, num,
	)
	return err
}

func (s *Store) incMutationsIssued(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE run_meta SET mutations_issued = mutations_issued + 1 WHERE id = 1`)
	return err
}

func (s *Store) runID(ctx context.Context) string {
	var id string
	_ = s.db.QueryRowContext(ctx, `SELECT run_id FROM run_meta WHERE id = 1`).Scan(&id)
	return id
}

func closeRunMarker(runID string, issueNumber int) string {
	if strings.TrimSpace(runID) == "" {
		runID = "triage"
	}
	return fmt.Sprintf("[legion-triage:%s#%d]", runID, issueNumber)
}

func hasRunMarker(comments []string, marker string) bool {
	if marker == "" {
		return false
	}
	for _, body := range comments {
		if strings.Contains(body, marker) {
			return true
		}
	}
	return false
}
