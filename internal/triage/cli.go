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
  apply      --run DIR [--close-implemented] [--close-duplicates] [--max-closes N] [--confirm]
  quality    --run DIR --reviews FILE
  reconcile  --run DIR
`

func RunCLI(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(out, cliUsage)
		return 0
	}
	sub := args[0]
	ctx := context.Background()

	switch sub {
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
		var fixed []int
		if strings.TrimSpace(*ids) != "" {
			for _, part := range strings.Split(*ids, ",") {
				n, err := strconv.Atoi(strings.TrimSpace(part))
				if err != nil || n <= 0 {
					fmt.Fprintf(errOut, "legion triage freeze: invalid issue id %q\n", part)
					return 2
				}
				fixed = append(fixed, n)
			}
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

func writeIndented(w io.Writer, v any) int {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return 1
	}
	return 0
}

type applyDryRunAction struct {
	Repo           string `json:"repo"`
	IssueNumber    int    `json:"issueNumber"`
	Disposition    string `json:"disposition"`
	RequiredEffect string `json:"requiredEffect"`
	ProposedTarget string `json:"proposedTarget,omitempty"`
	EvidenceURL    string `json:"evidenceUrl,omitempty"`
}

type applyDryRunReport struct {
	Mode             string              `json:"mode"`
	MaxCloses        int                 `json:"maxCloses"`
	PlannedCount     int                 `json:"plannedCount"`
	CapExceeded      bool                `json:"capExceeded"`
	PlannedCloses    []applyDryRunAction `json:"plannedCloses"`
	AlreadySatisfied []applyDryRunAction `json:"alreadySatisfied,omitempty"`
	InFlightRecovery []applyDryRunAction `json:"inFlightRecovery,omitempty"`
	Blocked          map[string]string   `json:"blocked,omitempty"`
	MutationsIssued  int                 `json:"mutationsIssued"`
}

func runApplyCLI(ctx context.Context, args []string, providerOverride Provider, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("triage apply", flag.ContinueOnError)
	fs.SetOutput(errOut)
	runDir := fs.String("run", "", "run directory")
	closeImpl := fs.Bool("close-implemented", false, "authorize closing verified implemented issues")
	closeDups := fs.Bool("close-duplicates", false, "authorize closing verified duplicate/superseded issues")
	maxCloses := fs.Int("max-closes", 5, "maximum close mutations allowed in this invocation (refuses if exceeded)")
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

	readProv := providerOverride
	if readProv == nil {
		readProv = &GitHubProvider{AllowMutations: false}
	}
	// Dry-run and pre-cap planning use PreviewGraph so local manifest.db is never mutated before --confirm.
	plan, err := st.PreviewGraph(ctx, readProv, 0)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}

	var planned []applyDryRunAction
	var alreadyClosed []applyDryRunAction
	var inFlight []applyDryRunAction
	for _, row := range plan.OrderedApply {
		if row.VerifiedResult == VerifyChangedByRun || row.VerifiedResult == VerifyAlreadySatisfied || row.VerifiedResult == VerifyBlocked || row.VerifiedResult == VerifyUnknown {
			continue
		}
		if (row.Disposition == DispImplemented && *closeImpl) || (row.Disposition == DispSupersededBy && *closeDups) {
			action := applyDryRunAction{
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
			if live, lerr := readProv.GetIssueState(ctx, row.Repo, row.IssueNumber); lerr == nil && live.State == "CLOSED" {
				alreadyClosed = append(alreadyClosed, action)
				continue
			}
			planned = append(planned, action)
		}
	}
	capExceeded := len(planned) > *maxCloses
	if !*confirm {
		return writeIndented(out, applyDryRunReport{
			Mode:             "dry_run",
			MaxCloses:        *maxCloses,
			PlannedCount:     len(planned),
			CapExceeded:      capExceeded,
			PlannedCloses:    planned,
			AlreadySatisfied: alreadyClosed,
			InFlightRecovery: inFlight,
			Blocked:          plan.Blocked,
			MutationsIssued:  0,
		})
	}
	if capExceeded {
		fmt.Fprintf(errOut, "legion triage apply: refusing live apply because %d planned closes exceed --max-closes=%d\n", len(planned), *maxCloses)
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
		AuthorizeMergePRs:         false,
		MaxMutations:              *maxCloses,
	})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return writeIndented(out, rep)
}
