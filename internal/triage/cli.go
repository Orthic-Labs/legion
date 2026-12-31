package triage

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

const cliUsage = `Usage: legion triage <subcommand> [flags]
Subcommands:
  freeze     --run DIR --repo OWNER/NAME [--ids 1,2,3] [--filter FILTER] [--run-id ID]
  lease      --run DIR [--worker ID] [--batch N] [--ttl DURATION]
  submit     --run DIR --receipts FILE [--leased FILE]
  search     --run DIR --query TEXT [--limit N]
  validate   --run DIR [--live]
  supervise  --run DIR --repo OWNER/NAME [--worker-cmd CMD | --fake-provider FILE] [--batch N] [--concurrency N] [--max-restarts N] [--worker-timeout D]
             [--deps body|FILE] [--check-cmd CMD] [--land-cmd CMD] [--check-timeout D]
  coordinate --run DIR --repo OWNER/NAME [--worker-cmd CMD | --fake-provider FILE] [--batch N] [--concurrency N] [--worker-timeout D]
             [--deps body|FILE] [--check-cmd CMD] [--land-cmd CMD] [--check-timeout D]
  plan       --run DIR [--deps body|FILE] [--cannot-finish 1,2]
  requeue    --run DIR --ids 1,2 --reason TEXT
  apply      --run DIR [--close-implemented] [--close-duplicates] [--post-comments] [--max-closes N] [--write-plan FILE] [--approved-plan FILE --confirm]
  worker     [--import FILE,...] [--import-only] [--model NAME] [--model-timeout D] [--chunk N] [--repo-dir DIR] [--claude-bin PATH]
             (model worker; shell-backed supervise/coordinate supported on macOS/Linux only)
  quality    --run DIR --reviews FILE
  reconcile  --run DIR

Worker Receipt Contract (v2-digest-required):
  Receipts for close/merge-eligible dispositions (implemented, superseded_by,
  pr_ready_for_authorized_merge) MUST include "issueContentDigest" (64-char hex SHA-256
  over canonical {"title","body"}) matching the leased AssignedItem.issueContentDigest.
  Blank or mismatching digests are never auto-filled and are requeued for review.

Dependencies, checks and landing (off unless asked for):
  --deps leases an issue only when the issues it names in "Depends on:" or "Blocked by:" lines are
  finished; issues nothing can open end as blocked, naming what they wait for. "plan" shows this first.
  --check-cmd reads LEGION_TRIAGE_VERDICT_REQUEST_FILE ({"items","receipts"}) and writes
  [{"repo","issueNumber","attemptId","accepted","reason"}] to LEGION_TRIAGE_VERDICTS_FILE.
  A receipt it does not accept goes back to a worker with the reason in "feedback".
  --land-cmd has the same contract, runs for finished work only and never beside another landing.
  Each issue keeps one "workDir" across attempts, so a worker can resume what it left there.
`

func RunCLI(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(out, cliUsage)
		return 0
	}
	sub := args[0]
	ctx := context.Background()

	switch sub {
	case "worker":
		return runWorkerCLI(ctx, args[1:], errOut)
	case "freeze":
		fs := flag.NewFlagSet("triage freeze", flag.ContinueOnError)
		fs.SetOutput(errOut)
		runDir := fs.String("run", "", "run directory")
		repo := fs.String("repo", "", "GitHub owner/repo")
		ids := fs.String("ids", "", "optional comma-separated issue numbers to freeze")
		filter := fs.String("filter", "state:open", "issue filter")
		runID := fs.String("run-id", "", "run identifier")
		if err := fs.Parse(args[1:]); err != nil || *runDir == "" || *repo == "" {
			fmt.Fprint(errOut, cliUsage)
			return 2
		}
		fixed, err := parseIssueNumbers(*ids)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 2
		}
		st, err := OpenStore(*runDir)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		defer st.Close()
		meta, err := st.FreezeIntake(ctx, &GitHubProvider{FixedNumbers: fixed}, FreezeOptions{
			RunID:  *runID,
			Repo:   *repo,
			Filter: *filter,
		})
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return writeIndented(out, meta)

	case "lease":
		fs := flag.NewFlagSet("triage lease", flag.ContinueOnError)
		fs.SetOutput(errOut)
		runDir := fs.String("run", "", "run directory")
		workerID := fs.String("worker", "worker", "worker id")
		batchSize := fs.Int("batch", 25, "batch size")
		ttl := fs.Duration("ttl", 10*time.Minute, "lease duration")
		if err := fs.Parse(args[1:]); err != nil || *runDir == "" {
			fmt.Fprint(errOut, cliUsage)
			return 2
		}
		st, err := OpenStore(*runDir)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		defer st.Close()
		batch, err := st.LeaseBatch(ctx, *workerID, *batchSize, *ttl, 0)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return writeIndented(out, batch)

	case "submit":
		fs := flag.NewFlagSet("triage submit", flag.ContinueOnError)
		fs.SetOutput(errOut)
		runDir := fs.String("run", "", "run directory")
		receiptsFile := fs.String("receipts", "", "JSON file of Receipt[]")
		leasedFile := fs.String("leased", "", "optional JSON file of WorkerBatch or AssignedItem[]")
		if err := fs.Parse(args[1:]); err != nil || *runDir == "" || *receiptsFile == "" {
			fmt.Fprint(errOut, cliUsage)
			return 2
		}
		rawRecs, err := os.ReadFile(*receiptsFile)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		var receipts []Receipt
		if err := json.Unmarshal(rawRecs, &receipts); err != nil {
			fmt.Fprintln(errOut, err)
			return 2
		}
		var leased []AssignedItem
		if *leasedFile != "" {
			rawLeased, err := os.ReadFile(*leasedFile)
			if err != nil {
				fmt.Fprintln(errOut, err)
				return 1
			}
			var wb WorkerBatch
			if json.Unmarshal(rawLeased, &wb) == nil && len(wb.Items) > 0 {
				leased = wb.Items
			} else if err := json.Unmarshal(rawLeased, &leased); err != nil {
				fmt.Fprintln(errOut, err)
				return 2
			}
		}
		st, err := OpenStore(*runDir)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		defer st.Close()
		res, err := st.SubmitBatch(ctx, leased, receipts, 0)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return writeIndented(out, res)

	case "search":
		fs := flag.NewFlagSet("triage search", flag.ContinueOnError)
		fs.SetOutput(errOut)
		runDir := fs.String("run", "", "run directory")
		query := fs.String("query", "", "search query")
		limit := fs.Int("limit", 25, "max results")
		if err := fs.Parse(args[1:]); err != nil || *runDir == "" {
			fmt.Fprint(errOut, cliUsage)
			return 2
		}
		st, err := OpenStore(*runDir)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		indexPath := st.IndexPath()
		st.Close()
		hits, err := SearchIndex(indexPath, *query, *limit)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return writeIndented(out, hits)

	case "validate":
		fs := flag.NewFlagSet("triage validate", flag.ContinueOnError)
		fs.SetOutput(errOut)
		runDir := fs.String("run", "", "run directory")
		live := fs.Bool("live", false, "verify unindexed canonical/PR targets against GitHub read-only")
		if err := fs.Parse(args[1:]); err != nil || *runDir == "" {
			fmt.Fprint(errOut, cliUsage)
			return 2
		}
		st, err := OpenStore(*runDir)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		defer st.Close()
		var prov Provider
		if *live {
			prov = &GitHubProvider{AllowMutations: false}
		}
		plan, err := st.ValidateGraph(ctx, prov, 0)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return writeIndented(out, plan)

	case "plan":
		fs := flag.NewFlagSet("triage plan", flag.ContinueOnError)
		fs.SetOutput(errOut)
		runDir := fs.String("run", "", "run directory")
		deps := fs.String("deps", DepsFromBody, "dependency source: \"body\" or a JSON file")
		cannot := fs.String("cannot-finish", "", "comma-separated issues known to be impossible here")
		fakeProv := fs.String("fake-provider", "", "file-backed fake provider JSON (qualification/testing)")
		if err := fs.Parse(args[1:]); err != nil || *runDir == "" {
			fmt.Fprint(errOut, cliUsage)
			return 2
		}
		nums, err := parseIssueNumbers(*cannot)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 2
		}
		st, err := OpenStore(*runDir)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		defer st.Close()
		if err := st.RecordDependencies(ctx, readProvider(*fakeProv), *deps); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		plan, err := st.Plan(ctx, nums)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return writeIndented(out, plan)

	case "requeue":
		fs := flag.NewFlagSet("triage requeue", flag.ContinueOnError)
		fs.SetOutput(errOut)
		runDir := fs.String("run", "", "run directory")
		ids := fs.String("ids", "", "comma-separated settled issues to run again")
		reason := fs.String("reason", "", "what changed; the next worker reads it")
		fakeProv := fs.String("fake-provider", "", "file-backed fake provider JSON (qualification/testing)")
		if err := fs.Parse(args[1:]); err != nil || *runDir == "" || *ids == "" || *reason == "" {
			fmt.Fprint(errOut, cliUsage)
			return 2
		}
		nums, err := parseIssueNumbers(*ids)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 2
		}
		st, err := OpenStore(*runDir)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		defer st.Close()
		_, meta, err := st.HasFrozenIntake(ctx)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		n, err := st.Requeue(ctx, readProvider(*fakeProv), meta.Repo, nums, *reason, 0)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return writeIndented(out, map[string]int{"opened": n})

	case "supervise":
		return runSuperviseCLI(ctx, args[1:], out, errOut)

	case "coordinate":
		return runCoordinateCLI(ctx, args[1:], out, errOut)

	case "apply":
		return runApplyCLI(ctx, args[1:], nil, out, errOut)

	case "quality":
		fs := flag.NewFlagSet("triage quality", flag.ContinueOnError)
		fs.SetOutput(errOut)
		runDir := fs.String("run", "", "run directory")
		reviewsFile := fs.String("reviews", "", "JSON file of QualityReview[]")
		if err := fs.Parse(args[1:]); err != nil || *runDir == "" || *reviewsFile == "" {
			fmt.Fprint(errOut, cliUsage)
			return 2
		}
		raw, err := os.ReadFile(*reviewsFile)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		var reviews []QualityReview
		if err := json.Unmarshal(raw, &reviews); err != nil {
			fmt.Fprintln(errOut, err)
			return 2
		}
		st, err := OpenStore(*runDir)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		defer st.Close()
		summary, err := st.RecordQualityReviews(ctx, reviews, 0)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return writeIndented(out, summary)

	case "reconcile", "status":
		fs := flag.NewFlagSet("triage reconcile", flag.ContinueOnError)
		fs.SetOutput(errOut)
		runDir := fs.String("run", "", "run directory")
		if err := fs.Parse(args[1:]); err != nil || *runDir == "" {
			fmt.Fprint(errOut, cliUsage)
			return 2
		}
		st, err := OpenStore(*runDir)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		defer st.Close()
		rep, err := st.Reconcile(ctx, 0)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return writeIndented(out, rep)
	default:
		fmt.Fprint(errOut, cliUsage)
		return 2
	}
}

func parseIssueNumbers(list string) ([]int, error) {
	if strings.TrimSpace(list) == "" {
		return nil, nil
	}
	var out []int
	for _, part := range strings.Split(list, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("legion triage: invalid issue id %q", part)
		}
		out = append(out, n)
	}
	return out, nil
}

func readProvider(fakePath string) Provider {
	if fakePath != "" {
		return &FileFakeProvider{Path: fakePath}
	}
	return &GitHubProvider{AllowMutations: false}
}

func writeIndented(w io.Writer, v any) int {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return 1
	}
	return 0
}

type applyDryRunReport struct {
	Mode              string            `json:"mode"`
	RunID             string            `json:"runId"`
	Repo              string            `json:"repo"`
	PostComments      bool              `json:"postComments,omitempty"`
	PlanDigest        string            `json:"planDigest"`
	PlanFile          string            `json:"planFile,omitempty"`
	MaxCloses         int               `json:"maxCloses"`
	PlannedCount      int               `json:"plannedCount"`
	CapExceeded       bool              `json:"capExceeded"`
	PlannedCloses     []ApprovedTarget  `json:"plannedCloses"`
	AlreadySatisfied  []ApprovedTarget  `json:"alreadySatisfied,omitempty"`
	InFlightRecovery  []ApprovedTarget  `json:"inFlightRecovery,omitempty"`
	RequeuedForReview []RequeuedTarget  `json:"requeuedForReview,omitempty"`
	Blocked           map[string]string `json:"blocked,omitempty"`
	MutationsIssued   int               `json:"mutationsIssued"`
}

func runSuperviseCLI(ctx context.Context, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("triage supervise", flag.ContinueOnError)
	fs.SetOutput(errOut)
	runDir := fs.String("run", "", "run directory")
	repo := fs.String("repo", "", "GitHub owner/repo")
	filter := fs.String("filter", "state:open", "issue filter")
	runID := fs.String("run-id", "", "run identifier")
	fakeProv := fs.String("fake-provider", "", "file-backed fake provider JSON (qualification/testing)")
	workerCmd := fs.String("worker-cmd", "", "shell command executed per leased batch")
	checkCmd := fs.String("check-cmd", "", "shell command that judges finished and blocked receipts before they count")
	landCmd := fs.String("land-cmd", "", "shell command that merges accepted work, one receipt batch at a time")
	checkTimeout := fs.Duration("check-timeout", defaultWorkerTimeout, "maximum time for one check or land command")
	deps := fs.String("deps", "", "lease an issue only after its dependencies: \"body\" or a JSON file")
	batchSize := fs.Int("batch", 10, "batch size")
	concurrency := fs.Int("concurrency", 2, "worker concurrency")
	leaseTTL := fs.Duration("lease-ttl", 2*time.Minute, "worker lease TTL")
	coordTTL := fs.Duration("coord-ttl", 1*time.Minute, "coordinator lease TTL")
	stepDelay := fs.Duration("step-delay", 0, "optional delay per batch in fake mode")
	maxRestarts := fs.Int("max-restarts", 8, "maximum child restarts")
	quotaBackoff := fs.Duration("quota-backoff", time.Minute, "first pause after a worker hits quota; doubles to 30m")
	workerTimeout := fs.Duration("worker-timeout", defaultWorkerTimeout, "maximum time for a leased worker batch")
	if err := fs.Parse(args); err != nil || (*runDir == "" || *workerTimeout <= 0 || *checkTimeout <= 0) {
		fmt.Fprint(errOut, cliUsage)
		return 2
	}
	rep, err := RunProcessSupervisor(ctx, ProcessSupervisorConfig{
		RunDir:        *runDir,
		Repo:          *repo,
		Filter:        *filter,
		RunID:         *runID,
		FakeProvider:  *fakeProv,
		WorkerCmd:     *workerCmd,
		CheckCmd:      *checkCmd,
		LandCmd:       *landCmd,
		CheckTimeout:  *checkTimeout,
		Deps:          *deps,
		QuotaBackoff:  *quotaBackoff,
		WorkerTimeout: *workerTimeout,
		BatchSize:     *batchSize,
		Concurrency:   *concurrency,
		LeaseTTL:      *leaseTTL,
		CoordTTL:      *coordTTL,
		StepDelay:     *stepDelay,
		MaxRestarts:   *maxRestarts,
	})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return writeIndented(out, rep)
}

func runCoordinateCLI(ctx context.Context, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("triage coordinate", flag.ContinueOnError)
	fs.SetOutput(errOut)
	runDir := fs.String("run", "", "run directory")
	repo := fs.String("repo", "", "GitHub owner/repo")
	filter := fs.String("filter", "state:open", "issue filter")
	runID := fs.String("run-id", "", "run identifier")
	coordID := fs.String("coord-id", "", "explicit coordinator owner id")
	fakeProv := fs.String("fake-provider", "", "file-backed fake provider JSON (qualification/testing)")
	workerCmd := fs.String("worker-cmd", "", "shell command executed per leased batch")
	checkCmd := fs.String("check-cmd", "", "shell command that judges finished and blocked receipts before they count")
	landCmd := fs.String("land-cmd", "", "shell command that merges accepted work, one receipt batch at a time")
	checkTimeout := fs.Duration("check-timeout", defaultWorkerTimeout, "maximum time for one check or land command")
	deps := fs.String("deps", "", "lease an issue only after its dependencies: \"body\" or a JSON file")
	batchSize := fs.Int("batch", 10, "batch size")
	concurrency := fs.Int("concurrency", 2, "worker concurrency")
	leaseTTL := fs.Duration("lease-ttl", 2*time.Minute, "worker lease TTL")
	coordTTL := fs.Duration("coord-ttl", 1*time.Minute, "coordinator lease TTL")
	stepDelay := fs.Duration("step-delay", 0, "optional delay per batch in fake mode")
	quotaBackoff := fs.Duration("quota-backoff", time.Minute, "first pause after a worker hits quota; doubles to 30m")
	workerTimeout := fs.Duration("worker-timeout", defaultWorkerTimeout, "maximum time for a leased worker batch")
	if err := fs.Parse(args); err != nil || (*runDir == "" || *workerTimeout <= 0 || *checkTimeout <= 0) {
		fmt.Fprint(errOut, cliUsage)
		return 2
	}
	rep, err := RunCoordinatorProcess(ctx, CoordinatorProcessConfig{
		RunDir:        *runDir,
		Repo:          *repo,
		Filter:        *filter,
		RunID:         *runID,
		CoordID:       *coordID,
		FakeProvider:  *fakeProv,
		WorkerCmd:     *workerCmd,
		CheckCmd:      *checkCmd,
		LandCmd:       *landCmd,
		CheckTimeout:  *checkTimeout,
		Deps:          *deps,
		QuotaBackoff:  *quotaBackoff,
		WorkerTimeout: *workerTimeout,
		BatchSize:     *batchSize,
		Concurrency:   *concurrency,
		LeaseTTL:      *leaseTTL,
		CoordTTL:      *coordTTL,
		StepDelay:     *stepDelay,
	})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return writeIndented(out, rep)
}

func runApplyCLI(ctx context.Context, args []string, providerOverride Provider, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("triage apply", flag.ContinueOnError)
	fs.SetOutput(errOut)
	runDir := fs.String("run", "", "run directory")
	closeImpl := fs.Bool("close-implemented", false, "authorize closing verified implemented issues")
	closeDups := fs.Bool("close-duplicates", false, "authorize closing verified duplicate/superseded issues")
	postComments := fs.Bool("post-comments", false, "also post closing comments after close succeeds (default is close-only with no extra comments; counts toward effect cap)")
	maxCloses := fs.Int("max-closes", 5, "maximum external write effects allowed in this invocation (refuses if exceeded)")
	writePlan := fs.String("write-plan", "", "dry-run only: write exact ApprovedPlan JSON bound by SHA-256 digest")
	approvedPlanPath := fs.String("approved-plan", "", "required with --confirm: exact ApprovedPlan JSON file previously reviewed")
	confirm := fs.Bool("confirm", false, "execute live close mutations (default is read-only dry-run)")
	if err := fs.Parse(args); err != nil || *runDir == "" || *maxCloses < 1 {
		fmt.Fprint(errOut, cliUsage)
		return 2
	}
	if !*closeImpl && !*closeDups {
		fmt.Fprintln(errOut, "legion triage apply: pass --close-implemented and/or --close-duplicates")
		return 2
	}
	st, err := OpenStore(*runDir)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	defer st.Close()
	_, meta, err := st.HasFrozenIntake(ctx)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}

	readProv := providerOverride
	if readProv == nil {
		readProv = &GitHubProvider{AllowMutations: false}
	}
	allItems, err := st.ListItems(ctx)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	itemsByKey := make(map[nodeKey]ItemRow, len(allItems))
	for _, it := range allItems {
		itemsByKey[nodeKey{it.Repo, it.IssueNumber}] = it
	}

	// Dry-run and pre-cap planning use PreviewGraph so graph cycle checks do not mutate rows before --confirm.
	plan, err := st.PreviewGraph(ctx, readProv, 0)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}

	var planned []ApprovedTarget
	var alreadyClosed []ApprovedTarget
	var inFlight []ApprovedTarget
	var requeued []RequeuedTarget
	requeuedSet := map[nodeKey]bool{}
	for _, row := range plan.OrderedApply {
		if row.VerifiedResult == VerifyChangedByRun || row.VerifiedResult == VerifyAlreadySatisfied || row.VerifiedResult == VerifyClosedAttributionUnknown || row.VerifiedResult == VerifyBlocked || row.VerifiedResult == VerifyUnknown {
			continue
		}
		if (row.Disposition == DispImplemented && *closeImpl) || (row.Disposition == DispSupersededBy && *closeDups) {
			action := ApprovedTarget{
				Repo:           row.Repo,
				IssueNumber:    row.IssueNumber,
				Disposition:    row.Disposition,
				RequiredEffect: row.RequiredEffect,
				ProposedTarget: row.ProposedTarget,
				EvidenceURL:    row.EvidenceURL,
			}
			if priorIntent, hasIntent, ierr := st.getApplyIntent(ctx, row.Repo, row.IssueNumber); ierr == nil && hasIntent && priorIntent.Status == "in_flight" {
				inFlight = append(inFlight, action)
				continue
			}
			if row.Disposition == DispSupersededBy {
				if tRepo, tNum, ok := parseTargetRef(row.Repo, row.ProposedTarget); ok {
					tk := nodeKey{tRepo, tNum}
					if requeuedSet[tk] {
						continue
					}
					if canonRow, inManifest := itemsByKey[tk]; inManifest {
						if canonRow.State != StateAccepted {
							continue
						}
						liveCanon, cerr := readProv.GetIssueState(ctx, tk.repo, tk.num)
						if cerr != nil {
							fmt.Fprintf(errOut, "legion triage apply: live read failed for canonical %s#%d: %v\n", tk.repo, tk.num, cerr)
							return 1
						}
						canonDigest := ComputeIssueContentDigest(liveCanon.Title, liveCanon.Body)
						canonReviewed := strings.TrimSpace(canonRow.ReviewedContentDigest)
						if canonReviewed == "" || canonDigest != canonReviewed {
							reason := "canonical issue title/body changed after worker review; sent back for review"
							sent, serr := st.SendBackForReview(ctx, tk.repo, tk.num, liveCanon.Title, liveCanon.Body, canonDigest, reason, 0)
							if serr != nil {
								fmt.Fprintln(errOut, serr)
								return 1
							}
							if sent {
								requeuedSet[tk] = true
								canonRow.State = StateReady
								itemsByKey[tk] = canonRow
								requeued = append(requeued, RequeuedTarget{
									Repo:                  tk.repo,
									IssueNumber:           tk.num,
									PreviousDisposition:   canonRow.Disposition,
									ReviewedContentDigest: canonReviewed,
									CurrentContentDigest:  canonDigest,
									Reason:                reason,
								})
							}
							continue
						}
					}
				}
			}
			live, lerr := readProv.GetIssueState(ctx, row.Repo, row.IssueNumber)
			if lerr != nil {
				fmt.Fprintf(errOut, "legion triage apply: live read failed for %s#%d: %v\n", row.Repo, row.IssueNumber, lerr)
				return 1
			}
			if live.State == "CLOSED" {
				alreadyClosed = append(alreadyClosed, action)
				continue
			}
			liveDigest := ComputeIssueContentDigest(live.Title, live.Body)
			reviewedDigest := strings.TrimSpace(row.ReviewedContentDigest)
			if reviewedDigest == "" || liveDigest != reviewedDigest {
				reason := "issue title/body changed after worker review before plan creation; sent back for review"
				if reviewedDigest == "" {
					reason = "missing worker-reviewed content digest; sent back for versioned review"
				}
				sent, serr := st.SendBackForReview(ctx, row.Repo, row.IssueNumber, live.Title, live.Body, liveDigest, reason, 0)
				if serr != nil {
					fmt.Fprintln(errOut, serr)
					return 1
				}
				if sent {
					k := nodeKey{row.Repo, row.IssueNumber}
					requeuedSet[k] = true
					if prev, ok := itemsByKey[k]; ok {
						prev.State = StateReady
						itemsByKey[k] = prev
					}
					requeued = append(requeued, RequeuedTarget{
						Repo:                  row.Repo,
						IssueNumber:           row.IssueNumber,
						PreviousDisposition:   row.Disposition,
						ReviewedContentDigest: reviewedDigest,
						CurrentContentDigest:  liveDigest,
						Reason:                reason,
					})
				}
				continue
			}
			// Carry the exact issue revision the worker reviewed into the close plan.
			action.IssueContentDigest = reviewedDigest
			planned = append(planned, action)
		}
	}
	digest := ComputePlanDigest(meta.RunID, meta.Repo, *postComments, planned)
	effectsPerClose := 1
	if *postComments {
		effectsPerClose = 2
	}
	capExceeded := len(planned)*effectsPerClose > *maxCloses
	if !*confirm {
		if *writePlan != "" {
			ap := ApprovedPlan{
				RunID:        meta.RunID,
				Repo:         meta.Repo,
				PostComments: *postComments,
				PlanDigest:   digest,
				Targets:      planned,
			}
			raw, err := json.MarshalIndent(ap, "", "  ")
			if err != nil {
				fmt.Fprintln(errOut, err)
				return 1
			}
			if err := os.WriteFile(*writePlan, append(raw, '\n'), 0o644); err != nil {
				fmt.Fprintln(errOut, err)
				return 1
			}
		}
		return writeIndented(out, applyDryRunReport{
			Mode:              "dry_run",
			RunID:             meta.RunID,
			Repo:              meta.Repo,
			PostComments:      *postComments,
			PlanDigest:        digest,
			PlanFile:          *writePlan,
			MaxCloses:         *maxCloses,
			PlannedCount:      len(planned),
			CapExceeded:       capExceeded,
			PlannedCloses:     planned,
			AlreadySatisfied:  alreadyClosed,
			InFlightRecovery:  inFlight,
			RequeuedForReview: requeued,
			Blocked:           plan.Blocked,
			MutationsIssued:   0,
		})
	}
	if len(requeued) > 0 {
		fmt.Fprintf(errOut, "legion triage apply: refusing live apply because %d issue(s) changed since review and were sent back for review; fresh review required\n", len(requeued))
		return 2
	}
	if capExceeded {
		fmt.Fprintf(errOut, "legion triage apply: refusing live apply because %d planned external effects (%d closes) exceed --max-closes=%d\n", len(planned)*effectsPerClose, len(planned), *maxCloses)
		return 2
	}
	if strings.TrimSpace(*approvedPlanPath) == "" {
		fmt.Fprintln(errOut, "legion triage apply: --confirm requires --approved-plan FILE binding exact reviewed IDs and dispositions")
		return 2
	}
	rawPlan, err := os.ReadFile(*approvedPlanPath)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	var approved ApprovedPlan
	if err := json.Unmarshal(rawPlan, &approved); err != nil {
		fmt.Fprintf(errOut, "legion triage apply: invalid --approved-plan JSON: %v\n", err)
		return 2
	}
	var plannedToCheck []ApprovedTarget
	if len(planned) > 0 {
		plannedToCheck = planned
	}
	if approved.PostComments != *postComments {
		fmt.Fprintf(errOut, "legion triage apply: approved plan postComments=%v does not match --post-comments=%v\n", approved.PostComments, *postComments)
		return 2
	}
	for _, at := range approved.Targets {
		curRow, exists := itemsByKey[nodeKey{at.Repo, at.IssueNumber}]
		if !exists || curRow.State != StateAccepted {
			fmt.Fprintf(errOut, "legion triage apply: approved target %s#%d is not in accepted state (state=%q); fresh review required\n", at.Repo, at.IssueNumber, curRow.State)
			return 2
		}
		if strings.TrimSpace(curRow.ReviewedContentDigest) == "" || at.IssueContentDigest != curRow.ReviewedContentDigest {
			fmt.Fprintf(errOut, "legion triage apply: approved target %s#%d digest does not match worker-reviewed revision; fresh review required\n", at.Repo, at.IssueNumber)
			return 2
		}
	}
	if err := ValidateApprovedPlan(approved, meta.RunID, meta.Repo, *postComments, plannedToCheck); err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}

	writeProv := providerOverride
	if writeProv == nil {
		writeProv = &GitHubProvider{AllowMutations: true}
	}
	rep, err := ApplyAuthorized(ctx, st, writeProv, ApplyOptions{
		AuthorizeCloseImplemented: *closeImpl,
		AuthorizeCloseDuplicates:  *closeDups,
		AuthorizeAdminCloseCoded:  false,
		AuthorizePostComments:     *postComments,
		AuthorizeMergePRs:         false,
		MaxMutations:              *maxCloses,
		ApprovedPlan:              &approved,
	})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return writeIndented(out, rep)
}
