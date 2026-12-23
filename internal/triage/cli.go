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
