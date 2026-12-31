package triage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const defaultWorkerTimeout = 15 * time.Minute

type DriverConfig struct {
	QuotaBackoff   time.Duration
	WorkerTimeout  time.Duration
	Deps           string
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
	coordTTL := cfg.CoordinatorTTL
	if coordTTL <= 0 {
		coordTTL = 5 * time.Minute
	}
	epoch, err := store.AcquireCoordinator(ctx, coordID, coordTTL, cfg.now())
	if err != nil {
		return ReconcileReport{}, err
	}
	defer func() { _ = store.ReleaseCoordinator(context.Background(), coordID, epoch) }()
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

	if err := store.RecordDependencies(ctx, provider, cfg.Deps); err != nil {
		return ReconcileReport{}, err
	}
	if err := store.OpenMetDependencies(ctx, cfg.now()); err != nil {
		return ReconcileReport{}, err
	}
	if err := store.RecoverSavedReceipts(ctx, cfg.now()); err != nil {
		return ReconcileReport{}, err
	}
	if _, err := store.ReclaimExpiredLeases(ctx, cfg.now()); err != nil {
		return ReconcileReport{}, err
	}

	quotaBase := cfg.QuotaBackoff
	if quotaBase <= 0 {
		quotaBase = time.Minute
	}
	heartbeat := min(coordTTL, leaseTTL) / 3
	heartbeat = max(heartbeat, 10*time.Millisecond)
	workerTimeout := cfg.WorkerTimeout
	if workerTimeout <= 0 {
		workerTimeout = defaultWorkerTimeout
	}

	type workerResult struct {
		batch     WorkerBatch
		receipts  []Receipt
		err       error
		startedAt time.Time
	}
	results := make(chan workerResult, concurrency)
	inflight := map[string]WorkerBatch{}
	workerCtx, stopWorkers := context.WithCancel(ctx)

	// Every exit, including an error from the store, first commits what running workers completed.
	defer func() {
		stopWorkers()
		if len(inflight) == 0 {
			return
		}
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		for len(inflight) > 0 {
			select {
			case other := <-results:
				delete(inflight, other.batch.WorkerID)
				if len(other.receipts) == 0 {
					continue
				}
				if err := store.RenewCoordinator(saveCtx, coordID, epoch, coordTTL, cfg.now()); err != nil {
					return
				}
				done, _ := splitByReceipt(other.batch.Items, other.receipts)
				_, _ = store.SubmitBatch(saveCtx, done, other.receipts, cfg.now())
			case <-saveCtx.Done():
				return
			}
		}
	}()

	var workerSeq int
	resumeAt, pause, err := store.QuotaPause(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	for {
		if err := ctx.Err(); err != nil {
			return ReconcileReport{}, err
		}
		if err := store.RenewCoordinator(ctx, coordID, epoch, coordTTL, cfg.now()); err != nil {
			return ReconcileReport{}, err
		}
		// Keep running workers' leases alive so a slow batch is never reclaimed and redone.
		for _, b := range inflight {
			if err := store.ExtendLeases(ctx, b.Items, leaseTTL, cfg.now()); err != nil {
				return ReconcileReport{}, err
			}
		}
		for len(inflight) < concurrency && !time.Now().Before(resumeAt) {
			workerSeq++
			batch, err := store.LeaseBatch(ctx, fmt.Sprintf("worker-%d", workerSeq), batchSize, leaseTTL, cfg.now())
			if err != nil {
				return ReconcileReport{}, err
			}
			if len(batch.Items) == 0 {
				break
			}
			inflight[batch.WorkerID] = batch
			startedAt := time.Now()
			go func() {
				batchCtx, cancel := context.WithTimeout(workerCtx, workerTimeout)
				defer cancel()
				recs, werr := worker(batchCtx, batch)
				if errors.Is(batchCtx.Err(), context.DeadlineExceeded) && workerCtx.Err() == nil {
					werr = fmt.Errorf("triage worker batch exceeded %s: %w", workerTimeout, context.DeadlineExceeded)
				}
				results <- workerResult{batch: batch, receipts: recs, err: werr, startedAt: startedAt}
			}()
		}

		if len(inflight) == 0 && !time.Now().Before(resumeAt) {
			rep, err := store.Reconcile(ctx, cfg.now())
			if err != nil {
				return ReconcileReport{}, err
			}
			if rep.ReadyCount == 0 && rep.LeasedCount == 0 {
				return rep, nil
			}
			if rep.LeasedCount == 0 {
				blocked, err := store.BlockWaiting(ctx, cfg.now())
				if err != nil {
					return ReconcileReport{}, err
				}
				if blocked > 0 {
					continue
				}
			}
		}

		wait := heartbeat
		if len(inflight) == 0 {
			wait = 15 * time.Millisecond
		}
		idleStart := time.Now()
		var res workerResult
		select {
		case <-ctx.Done():
			return ReconcileReport{}, ctx.Err()
		case <-time.After(wait):
			if len(inflight) == 0 {
				_ = store.AddIdleMs(ctx, time.Since(idleStart).Milliseconds())
				if _, err := store.ReclaimExpiredLeases(ctx, cfg.now()); err != nil {
					return ReconcileReport{}, err
				}
			}
			continue
		case res = <-results:
		}
		if ctx.Err() != nil {
			results <- res // the slot just freed; the deferred save commits it with the rest
			return ReconcileReport{}, errors.Join(res.err, ctx.Err())
		}
		delete(inflight, res.batch.WorkerID)
		// A cancel arriving from here on must not drop a result already taken off the channel.
		saveCtx := context.WithoutCancel(ctx)
		if err := store.RenewCoordinator(saveCtx, coordID, epoch, coordTTL, cfg.now()); err != nil {
			return ReconcileReport{}, err
		}
		leased, unattempted := res.batch.Items, []AssignedItem(nil)
		if errors.Is(res.err, ErrWorkerQuota) {
			// Quota is not the issue's fault: keep what finished, return the rest without using an attempt.
			leased, unattempted = splitByReceipt(res.batch.Items, res.receipts)
		}
		if _, err := store.SubmitBatch(saveCtx, leased, res.receipts, cfg.now()); err != nil {
			return ReconcileReport{}, err
		}
		switch {
		case errors.Is(res.err, ErrWorkerQuota):
			if !time.Now().Before(resumeAt) {
				pause = min(max(pause*2, quotaBase), 30*time.Minute)
				resumeAt = time.Now().Add(pause)
				if err := store.SetQuotaPause(saveCtx, resumeAt, pause); err != nil {
					return ReconcileReport{}, err
				}
				appendSupervisorEvent(store.Dir(), SupervisorEvent{
					Event: "quota_pause", CoordID: coordID, AcceptedCount: len(res.receipts), ExitError: fmt.Sprintf("pausing %s", pause), TimestampMs: cfg.now(),
				})
			}
			if err := store.ReleaseLeases(saveCtx, unattempted, cfg.now()); err != nil {
				return ReconcileReport{}, err
			}
		case res.err == nil && pause > 0 && !res.startedAt.Before(resumeAt):
			pause = 0
			if err := store.SetQuotaPause(saveCtx, resumeAt, 0); err != nil {
				return ReconcileReport{}, err
			}
		case res.err == nil:
		default:
			appendSupervisorEvent(store.Dir(), SupervisorEvent{
				Event: "worker_error", CoordID: coordID, AcceptedCount: len(res.receipts), ExitError: res.err.Error(), TimestampMs: cfg.now(),
			})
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
		// A live foreign coordinator is refused here and keeps its rows.
		_ = store.RecoverDeadLeases(context.Background(), fmt.Sprintf("recover-%d", attempt), cfg.now())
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
	coordTTL := opts.CoordinatorTTL
	if coordTTL <= 0 {
		coordTTL = 5 * time.Minute
	}
	epoch, err := store.AcquireCoordinator(ctx, coordID, coordTTL, nowFn())
	if err != nil {
		return ReconcileReport{}, err
	}
	defer func() { _ = store.ReleaseCoordinator(context.Background(), coordID, epoch) }()
	plan, err := store.ValidateGraphFenced(ctx, coordID, epoch, coordTTL, provider, nowFn())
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
	_, meta, err := store.HasFrozenIntake(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	runID := meta.RunID
	var approvedByKey map[nodeKey]ApprovedTarget
	if opts.ApprovedPlan != nil {
		if strings.TrimSpace(opts.ApprovedPlan.RunID) == "" || strings.TrimSpace(opts.ApprovedPlan.Repo) == "" {
			return ReconcileReport{}, errors.New("triage apply: approved plan must bind non-empty runId and repo")
		}
		if opts.ApprovedPlan.RunID != runID {
			return ReconcileReport{}, fmt.Errorf("triage apply: approved plan runId %q does not match store runId %q", opts.ApprovedPlan.RunID, runID)
		}
		if opts.ApprovedPlan.Repo != meta.Repo {
			return ReconcileReport{}, fmt.Errorf("triage apply: approved plan repo %q does not match store repo %q", opts.ApprovedPlan.Repo, meta.Repo)
		}
		if opts.ApprovedPlan.PostComments != opts.AuthorizePostComments {
			return ReconcileReport{}, fmt.Errorf("triage apply: approved plan postComments=%v does not match requested postComments=%v", opts.ApprovedPlan.PostComments, opts.AuthorizePostComments)
		}
		if expected := ComputePlanDigest(opts.ApprovedPlan.RunID, opts.ApprovedPlan.Repo, opts.ApprovedPlan.PostComments, opts.ApprovedPlan.Targets); expected != opts.ApprovedPlan.PlanDigest {
			return ReconcileReport{}, fmt.Errorf("triage apply: approved plan digest mismatch (want %s got %s)", expected, opts.ApprovedPlan.PlanDigest)
		}
		approvedByKey = map[nodeKey]ApprovedTarget{}
		for _, t := range opts.ApprovedPlan.Targets {
			if strings.TrimSpace(t.IssueContentDigest) == "" {
				return ReconcileReport{}, fmt.Errorf("triage apply: approved plan target %s#%d is missing issueContentDigest", t.Repo, t.IssueNumber)
			}
			it, exists := byKey[nodeKey{t.Repo, t.IssueNumber}]
			if !exists || it.State != StateAccepted {
				return ReconcileReport{}, fmt.Errorf("triage apply: approved target %s#%d is not in accepted state (state=%q); fresh review required", t.Repo, t.IssueNumber, it.State)
			}
			if strings.TrimSpace(it.ReviewedContentDigest) == "" || t.IssueContentDigest != it.ReviewedContentDigest {
				return ReconcileReport{}, fmt.Errorf("triage apply: approved target %s#%d digest does not match worker-reviewed revision; fresh review required", t.Repo, t.IssueNumber)
			}
			approvedByKey[nodeKey{t.Repo, t.IssueNumber}] = t
		}
	}

	haltedTargets := map[nodeKey]string{}
	mutationsThisCall := 0

	for _, row := range plan.OrderedApply {
		if err := store.RenewCoordinator(ctx, coordID, epoch, coordTTL, nowFn()); err != nil {
			return ReconcileReport{}, err
		}
		if row.VerifiedResult == VerifyChangedByRun || row.VerifiedResult == VerifyAlreadySatisfied || row.VerifiedResult == VerifyClosedAttributionUnknown || row.VerifiedResult == VerifyBlocked || row.VerifiedResult == VerifyUnknown {
			continue
		}
		if row.Disposition == DispKeepOpen {
			if rerr := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "", CloseResult{}, VerifyKeepOpen, "", nowFn()); rerr != nil {
				return ReconcileReport{}, rerr
			}
			continue
		}
		if row.Disposition == DispCodedQualificationPending && !opts.AuthorizeAdminCloseCoded {
			if rerr := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "", CloseResult{}, VerifyKeepOpen, "", nowFn()); rerr != nil {
				return ReconcileReport{}, rerr
			}
			continue
		}

		// If this duplicate points to a canonical target whose cluster halted with unknown/blocked state, halt this item too.
		if row.Disposition == DispSupersededBy {
			if tRepo, tNum, ok := parseTargetRef(row.Repo, row.ProposedTarget); ok {
				tk := nodeKey{tRepo, tNum}
				if reason, halted := haltedTargets[tk]; halted {
					if qerr := store.QuarantineItemFenced(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "canonical cluster halted: "+reason, nowFn()); qerr != nil {
						return ReconcileReport{}, qerr
					}
					continue
				}
				// Verify canonical target still survives on live GitHub and has not changed text since review before closing duplicate.
				canon, inManifest := byKey[tk]
				if inManifest && canon.State != StateAccepted {
					continue
				}
				mustSurviveOpen := !inManifest || canon.Disposition != DispImplemented
				if inManifest || mustSurviveOpen {
					liveCanon, err := provider.GetIssueState(ctx, tk.repo, tk.num)
					if err != nil {
						reason := fmt.Sprintf("canonical issue %s failed live read before duplicate close: %v", tk.String(), err)
						haltedTargets[tk] = reason
						if qerr := store.QuarantineItemFenced(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, reason, nowFn()); qerr != nil {
							return ReconcileReport{}, qerr
						}
						continue
					}
					if inManifest {
						canonDigest := ComputeIssueContentDigest(liveCanon.Title, liveCanon.Body)
						if strings.TrimSpace(canon.ReviewedContentDigest) == "" || canonDigest != canon.ReviewedContentDigest {
							_ = store.SendBackForReviewFenced(ctx, coordID, epoch, coordTTL, tk.repo, tk.num, liveCanon.Title, liveCanon.Body, canonDigest, "canonical issue changed since worker review; sent back for review", nowFn())
							canon.State = StateReady
							byKey[tk] = canon
							if approvedByKey != nil {
								return ReconcileReport{}, fmt.Errorf("triage apply: canonical issue %s#%d changed since worker review; fresh review required", tk.repo, tk.num)
							}
							continue
						}
					}
					if mustSurviveOpen && liveCanon.State != "OPEN" {
						reason := fmt.Sprintf("canonical issue %s failed live survival check before duplicate close", tk.String())
						haltedTargets[tk] = reason
						if qerr := store.QuarantineItemFenced(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, reason, nowFn()); qerr != nil {
							return ReconcileReport{}, qerr
						}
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
			priorIntent, hasIntent, ierr := store.getApplyIntent(ctx, row.Repo, row.IssueNumber)
			if ierr != nil {
				return ReconcileReport{}, ierr
			}
			if hasIntent && priorIntent.Status == "in_flight" {
				liveAfter, readErr := provider.GetIssueState(ctx, row.Repo, row.IssueNumber)
				if readErr == nil && liveAfter.State == "CLOSED" {
					verdict := VerifyClosedAttributionUnknown
					if priorIntent.BeforeState == "CLOSED" {
						verdict = VerifyAlreadySatisfied
					} else if hasAuthoritativeCloseEvidence(priorIntent.BeforeReceipts, priorIntent.CloseReceiptID, liveAfter) {
						verdict = VerifyChangedByRun
					}
					if err := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "resolved", CloseResult{}, verdict, "", nowFn()); err != nil {
						return ReconcileReport{}, err
					}
					continue
				}
				reason := "interrupted apply intent unresolved on restart readback; refusing blind retry"
				haltedTargets[nodeKey{row.Repo, row.IssueNumber}] = reason
				if err := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "unknown", CloseResult{}, VerifyUnknown, reason, nowFn()); err != nil {
					return ReconcileReport{}, err
				}
				continue
			}
			liveBefore, err := provider.GetIssueState(ctx, row.Repo, row.IssueNumber)
			if err != nil {
				reason := fmt.Sprintf("pre-apply live read failed: %v", err)
				haltedTargets[nodeKey{row.Repo, row.IssueNumber}] = reason
				if rerr := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "", CloseResult{}, VerifyUnknown, reason, nowFn()); rerr != nil {
					return ReconcileReport{}, rerr
				}
				continue
			}
			if liveBefore.State == "CLOSED" {
				if rerr := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "", CloseResult{}, VerifyAlreadySatisfied, "", nowFn()); rerr != nil {
					return ReconcileReport{}, rerr
				}
				continue
			}

			liveBeforeDigest := ComputeIssueContentDigest(liveBefore.Title, liveBefore.Body)
			reviewedDigest := strings.TrimSpace(row.ReviewedContentDigest)
			if reviewedDigest == "" || liveBeforeDigest != reviewedDigest {
				_ = store.SendBackForReviewFenced(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, liveBefore.Title, liveBefore.Body, liveBeforeDigest, "issue title/body changed since worker review; sent back for review", nowFn())
				k := nodeKey{row.Repo, row.IssueNumber}
				if cur, ok := byKey[k]; ok {
					cur.State = StateReady
					byKey[k] = cur
				}
				if approvedByKey != nil {
					return ReconcileReport{}, fmt.Errorf("triage apply: issue %s#%d title/body changed since review; fresh review required", row.Repo, row.IssueNumber)
				}
				continue
			}

			var approvedTarget ApprovedTarget
			if approvedByKey != nil {
				at, ok := approvedByKey[nodeKey{row.Repo, row.IssueNumber}]
				if !ok {
					continue
				}
				if at.Disposition != row.Disposition || at.RequiredEffect != row.RequiredEffect || at.ProposedTarget != row.ProposedTarget || at.EvidenceURL != row.EvidenceURL {
					return ReconcileReport{}, fmt.Errorf("triage apply: %s#%d diverged from approved plan", row.Repo, row.IssueNumber)
				}
				if liveBeforeDigest != at.IssueContentDigest {
					_ = store.SendBackForReviewFenced(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, liveBefore.Title, liveBefore.Body, liveBeforeDigest, "issue title/body changed since approval; sent back for review", nowFn())
					return ReconcileReport{}, fmt.Errorf("triage apply: issue %s#%d title/body changed since approval; fresh review required", row.Repo, row.IssueNumber)
				}
				approvedTarget = at
			}

			runMarker := closeRunMarker(runID, row.IssueNumber, epoch)
			closeReason := "completed"
			if row.Disposition == DispSupersededBy {
				closeReason = "not_planned"
			}
			// Default to close-only (no extra comments) unless comments are explicitly authorized.
			// When comments are authorized, count both external effects (close + comment) toward MaxMutations.
			comment := ""
			effectUnits := 1
			if opts.AuthorizePostComments {
				effectUnits = 2
				switch row.Disposition {
				case DispSupersededBy:
					comment = fmt.Sprintf("Superseded by %s (%s)\n\n%s", row.ProposedTarget, row.EvidenceURL, runMarker)
				case DispCodedQualificationPending:
					comment = "Administrative close (coded, qualification pending): " + row.EvidenceURL + "\n\n" + runMarker
				default:
					comment = "Verified implemented: " + row.EvidenceURL + "\n\n" + runMarker
				}
			}

			if opts.MaxMutations > 0 && mutationsThisCall+effectUnits > opts.MaxMutations {
				return ReconcileReport{}, fmt.Errorf("triage apply: max mutations cap (%d) would be exceeded before %s#%d (need %d external effects)", opts.MaxMutations, row.Repo, row.IssueNumber, effectUnits)
			}
			if err := store.AdmitApplyIntent(ctx, coordID, epoch, coordTTL, applyIntent{
				Repo:           row.Repo,
				IssueNumber:    row.IssueNumber,
				Action:         row.RequiredEffect,
				TargetRef:      row.ProposedTarget,
				BeforeState:    liveBefore.State,
				BeforeReceipts: liveBefore.CloseReceiptIDs,
				RunMarker:      runMarker,
			}, 1, nowFn()); err != nil {
				if errors.Is(err, ErrIntentAlreadyExists) {
					continue
				}
				return ReconcileReport{}, err
			}
			mutationsThisCall += effectUnits
			if opts.AfterIntentBeforeEffect != nil {
				if hookErr := opts.AfterIntentBeforeEffect(row.Repo, row.IssueNumber); hookErr != nil {
					return ReconcileReport{}, hookErr
				}
			}
			// Re-verify active ownership and approved title/body digest immediately before PATCH.
			if err := store.RenewCoordinator(ctx, coordID, epoch, coordTTL, nowFn()); err != nil {
				return ReconcileReport{}, err
			}
			if approvedByKey != nil {
				livePrePatch, perr := provider.GetIssueState(ctx, row.Repo, row.IssueNumber)
				if perr != nil {
					_ = store.AbortUnfiredApplyIntent(ctx, coordID, epoch, row.Repo, row.IssueNumber, nowFn())
					return ReconcileReport{}, fmt.Errorf("triage apply: pre-PATCH live read failed for %s#%d: %w", row.Repo, row.IssueNumber, perr)
				}
				livePrePatchDigest := ComputeIssueContentDigest(livePrePatch.Title, livePrePatch.Body)
				if livePrePatchDigest != approvedTarget.IssueContentDigest {
					_ = store.AbortUnfiredApplyIntent(ctx, coordID, epoch, row.Repo, row.IssueNumber, nowFn())
					_ = store.SendBackForReviewFenced(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, livePrePatch.Title, livePrePatch.Body, livePrePatchDigest, "issue title/body changed before PATCH; sent back for review", nowFn())
					return ReconcileReport{}, fmt.Errorf("triage apply: issue %s#%d title/body changed before PATCH; fresh review required", row.Repo, row.IssueNumber)
				}
				if livePrePatch.State == "CLOSED" {
					if err := store.AbortUnfiredApplyIntent(ctx, coordID, epoch, row.Repo, row.IssueNumber, nowFn()); err != nil {
						return ReconcileReport{}, err
					}
					if rerr := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "", CloseResult{}, VerifyAlreadySatisfied, "", nowFn()); rerr != nil {
						return ReconcileReport{}, rerr
					}
					continue
				}
			}
			closeRes, writeErr := provider.CloseIssue(ctx, row.Repo, row.IssueNumber, closeReason, comment)
			if writeErr != nil {
				// Even if a faulty adapter returned CloseConfirmed=true alongside an error without an authoritative receipt ID,
				// treat synchronous close confirmation as unconfirmed on error unless CloseConfirmed was explicitly separated
				// from a post-close comment failure.
				if !closeRes.CloseConfirmed || closeRes.CommentOutcome != CommentOutcomeFailed {
					closeRes.CloseConfirmed = false
				}
			}
			if opts.AfterEffectBeforeReceipt != nil {
				if crashErr := opts.AfterEffectBeforeReceipt(row.Repo, row.IssueNumber); crashErr != nil {
					return ReconcileReport{}, crashErr
				}
			}
			liveAfter, readErr := provider.GetIssueState(ctx, row.Repo, row.IssueNumber)
			if opts.BeforeOutcomeCommit != nil {
				if crashErr := opts.BeforeOutcomeCommit(row.Repo, row.IssueNumber); crashErr != nil {
					return ReconcileReport{}, crashErr
				}
			}
			if readErr == nil && liveAfter.State == "CLOSED" {
				verdict := VerifyClosedAttributionUnknown
				if hasAuthoritativeCloseEvidence(liveBefore.CloseReceiptIDs, closeRes.CloseReceiptID, liveAfter) {
					verdict = VerifyChangedByRun
				}
				if err := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "resolved", closeRes, verdict, "", nowFn()); err != nil {
					return ReconcileReport{}, err
				}
				continue
			}
			reason := "close returned ok but live readback could not confirm CLOSED"
			if writeErr != nil {
				reason = fmt.Sprintf("close ack failed (%v) and live readback unresolved", writeErr)
			}
			haltedTargets[nodeKey{row.Repo, row.IssueNumber}] = reason
			closeRes.CloseConfirmed = false
			if err := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "unknown", closeRes, VerifyUnknown, reason, nowFn()); err != nil {
				return ReconcileReport{}, err
			}

		case DispPRReadyForAuthorizedMerge:
			if !opts.AuthorizeMergePRs {
				continue
			}
			prRepo, prNum, ok := parseTargetRef(row.Repo, row.ProposedTarget)
			if !ok {
				if qerr := store.QuarantineItemFenced(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "invalid PR target", nowFn()); qerr != nil {
					return ReconcileReport{}, qerr
				}
				continue
			}
			prBefore, err := provider.GetPRState(ctx, prRepo, prNum)
			if err != nil {
				if rerr := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "", CloseResult{}, VerifyUnknown, err.Error(), nowFn()); rerr != nil {
					return ReconcileReport{}, rerr
				}
				continue
			}
			if prBefore.Merged {
				if rerr := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "", CloseResult{}, VerifyAlreadySatisfied, "", nowFn()); rerr != nil {
					return ReconcileReport{}, rerr
				}
				continue
			}
			if prBefore.HeadSHA != row.PRHeadSHA || !prBefore.ChecksGreen {
				if qerr := store.QuarantineItemFenced(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "PR head SHA drifted or checks not green", nowFn()); qerr != nil {
					return ReconcileReport{}, qerr
				}
				continue
			}
			if opts.MaxMutations > 0 && mutationsThisCall >= opts.MaxMutations {
				return ReconcileReport{}, fmt.Errorf("triage apply: max mutations cap (%d) reached before PR %s#%d", opts.MaxMutations, prRepo, prNum)
			}
			if err := store.AdmitApplyIntent(ctx, coordID, epoch, coordTTL, applyIntent{
				Repo:        row.Repo,
				IssueNumber: row.IssueNumber,
				Action:      row.RequiredEffect,
				TargetRef:   row.ProposedTarget,
				BeforeState: prBefore.State,
				RunMarker:   row.PRHeadSHA,
			}, 1, nowFn()); err != nil {
				if errors.Is(err, ErrIntentAlreadyExists) {
					continue
				}
				return ReconcileReport{}, err
			}
			mutationsThisCall++
			if err := store.RenewCoordinator(ctx, coordID, epoch, coordTTL, nowFn()); err != nil {
				return ReconcileReport{}, err
			}
			merr := provider.MergePR(ctx, prRepo, prNum, row.PRHeadSHA)
			prAfter, rerr := provider.GetPRState(ctx, prRepo, prNum)
			if merr != nil {
				if rerr == nil && prAfter.Merged {
					if cerr := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "resolved", CloseResult{}, VerifyClosedAttributionUnknown, "", nowFn()); cerr != nil {
						return ReconcileReport{}, cerr
					}
					continue
				}
				if cerr := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "unknown", CloseResult{}, VerifyUnknown, "merge ack failed and readback unresolved", nowFn()); cerr != nil {
					return ReconcileReport{}, cerr
				}
				continue
			}
			if rerr != nil || !prAfter.Merged {
				if cerr := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "unknown", CloseResult{}, VerifyUnknown, "merge readback did not confirm merged", nowFn()); cerr != nil {
					return ReconcileReport{}, cerr
				}
				continue
			}
			if cerr := store.ReconcileApplyOutcome(ctx, coordID, epoch, coordTTL, row.Repo, row.IssueNumber, "resolved", CloseResult{CloseConfirmed: true}, VerifyChangedByRun, "", nowFn()); cerr != nil {
				return ReconcileReport{}, cerr
			}
		}
	}

	return store.Reconcile(ctx, nowFn())
}

func closeRunMarker(runID string, issueNumber int, epoch int64) string {
	if strings.TrimSpace(runID) == "" {
		runID = "triage"
	}
	return fmt.Sprintf("[legion-triage:%s#%d:e%d]", runID, issueNumber, epoch)
}

// hasAuthoritativeCloseEvidence credits verified_changed_by_run only when a non-empty close-event
// receipt ID was produced after liveBefore (not present in beforeReceiptIDs) and is verified in
// liveAfter.CloseReceiptIDs. A PATCH response reporting "closed" without a new attributable close
// event falls back to closed_attribution_unknown.
func hasAuthoritativeCloseEvidence(beforeReceiptIDs []string, closeReceiptID string, liveAfter LiveIssueState) bool {
	id := strings.TrimSpace(closeReceiptID)
	if liveAfter.State != "CLOSED" || id == "" {
		return false
	}
	if slices.Contains(beforeReceiptIDs, id) {
		return false
	}
	return slices.Contains(liveAfter.CloseReceiptIDs, id)
}

// splitByReceipt separates leased items that have a receipt from those the worker never reached.
func splitByReceipt(items []AssignedItem, receipts []Receipt) (done, rest []AssignedItem) {
	got := map[int64]bool{}
	for _, r := range receipts {
		got[r.AttemptID] = true
	}
	for _, it := range items {
		if got[it.AttemptID] {
			done = append(done, it)
		} else {
			rest = append(rest, it)
		}
	}
	return done, rest
}
