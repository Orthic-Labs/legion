package arcane

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/telemetry"
	"github.com/Orthic-Labs/legion/internal/workorder"
)

const deliveryUsage = `legion delivery start GRAPH --request ID --authority REF [--budget-micros N] [--dir DIR]
legion delivery status RUN [--dir DIR]
legion delivery gate-binding REQUEST (read-only, canonical account coordinator)
legion delivery pause|resume|cancel RUN [--order ID] [--dir DIR]
legion delivery amend RUN --graph GRAPH --expected REV --authority REF [--dir DIR]

legion delivery supervise RUN [--dir DIR] (reattach after host restart)

Explicit scratch mode. The request identifies a single immutable start.
Delivery never invokes the legacy Commit alias. No production effects.`

type options struct {
	action, subject, dir, request, authority, order, graphFile string
	expected                                                   int
	budget                                                     int64
}

func parseCLI(args []string) (options, error) {
	var o options
	if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
		return o, errors.New(deliveryUsage)
	}
	o.action, o.subject = args[0], args[1]
	f := flag.NewFlagSet("delivery", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&o.dir, "dir", "", "local coordinator directory")
	switch o.action {
	case "start":
		o.graphFile = o.subject
		f.StringVar(&o.request, "request", "", "idempotency key")
		f.StringVar(&o.authority, "authority", "", "authority reference")
		f.Int64Var(&o.budget, "budget-micros", 0, "budget in millionths")
	case "amend":
		f.StringVar(&o.graphFile, "graph", "", "full amended graph")
		f.IntVar(&o.expected, "expected", 0, "expected plan revision")
		f.StringVar(&o.authority, "authority", "", "authority reference")
	case "pause", "resume", "cancel":
		f.StringVar(&o.order, "order", "", "order ID")
	case "status", "supervise", "watch":
	default:
		return o, errors.New(deliveryUsage)
	}
	if err := f.Parse(args[2:]); err != nil {
		return o, err
	}
	if f.NArg() != 0 || o.budget < 0 || o.action == "start" && strings.TrimSpace(o.request) == "" ||
		(o.action == "start" || o.action == "amend") && strings.TrimSpace(o.authority) == "" ||
		o.action == "amend" && (o.expected < 1 || o.graphFile == "") {
		return o, errors.New(deliveryUsage)
	}
	if o.dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return o, err
		}
		o.dir = filepath.Join(home, ".legion", "delivery")
	}
	dir, err := filepath.Abs(o.dir)
	o.dir = dir
	if strings.ContainsAny(dir, "?#") {
		return o, errors.New("invalid coordinator directory")
	}
	return o, err
}

func RunCLI(args []string, out, diag io.Writer) int {
	if len(args) > 0 && args[0] == "gate-binding" {
		return gateBindingCLI(args[1:], out, diag)
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, deliveryUsage)
		return 0
	}
	opts, err := parseCLI(args)
	if err != nil {
		fmt.Fprintln(diag, err)
		return 2
	}
	result, err := operate(context.Background(), opts)
	if err == nil {
		err = json.NewEncoder(out).Encode(result)
	}
	if err != nil {
		fmt.Fprintln(diag, "delivery:", err)
		return 1
	}
	return 0
}

func openLocal(opts options) (*Coordinator, error) {
	file := filepath.Join(opts.dir, "delivery.db")
	if opts.action == "start" {
		if err := os.MkdirAll(opts.dir, 0700); err != nil {
			return nil, err
		}
	} else if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
		return nil, ErrNotFound
	}
	if opts.action != "status" {
		c, err := Open(file)
		if err != nil {
			return nil, err
		}
		return c.SetJournal(telemetry.Journal(opts.dir)), nil
	}
	p := filepath.ToSlash(file)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro&_pragma=busy_timeout%285000%29"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return &Coordinator{db: db, now: time.Now}, nil
}

func readFrozen(path string) (workorder.Graph, error) {
	f, err := os.Open(path)
	if err != nil {
		return workorder.Graph{}, err
	}
	defer f.Close()
	const limit = 16 << 20
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return workorder.Graph{}, err
	}
	if len(b) > limit {
		return workorder.Graph{}, errors.New("oversized work-order graph")
	}
	return workorder.DecodeGraph(b)
}

func bindBase(ctx context.Context, g workorder.Graph) (string, error) {
	raw, err := isolatedGitCommand(ctx, "", "rev-parse", "--show-toplevel", "HEAD", "HEAD^{tree}").Output()
	if err != nil {
		return "", errors.New("start or amend from the approved repository")
	}
	parts := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(raw), "\r\n", "\n")), "\n")
	if len(parts) != 3 || g.Evidence.Commit != parts[1] || g.Evidence.Tree != parts[2] {
		return "", errors.New("base moved since planning, revalidate the affected orders")
	}
	if err = workorder.CheckFiles(parts[0], g); err != nil {
		return "", err
	}
	return parts[0], nil
}

// Save the immutable graph before publishing its identity. An interrupted
// admission can leave an unreferenced graph, never a run with no graph.
func (c *Coordinator) saveGraph(ctx context.Context, g workorder.Graph) error {
	b, err := json.Marshal(g)
	if err != nil {
		return err
	}
	if _, err = c.db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS delivery_graphs (digest TEXT PRIMARY KEY, graph BLOB NOT NULL)"); err != nil {
		return err
	}
	if _, err = c.db.ExecContext(ctx, "INSERT OR IGNORE INTO delivery_graphs(digest,graph) VALUES(?,?)", g.Digest, b); err != nil {
		return err
	}
	_, err = c.loadGraph(ctx, g.Digest)
	return err
}
func (c *Coordinator) loadGraph(ctx context.Context, digest string) (workorder.Graph, error) {
	return readGraph(ctx, c.db, digest)
}
func readGraph(ctx context.Context, q rowQuery, digest string) (workorder.Graph, error) {
	var b []byte
	if err := q.QueryRowContext(ctx, "SELECT graph FROM delivery_graphs WHERE digest=?", digest).Scan(&b); err != nil {
		return workorder.Graph{}, err
	}
	g, err := workorder.DecodeGraph(b)
	if err == nil && g.Digest != digest {
		err = ErrConflict
	}
	return g, err
}

func toStart(o options, repo string, g workorder.Graph) StartRequest {
	r := StartRequest{RequestID: o.request, Repo: repo, PlanDigest: g.Digest, PlanRevision: g.Plan.Revision,
		Commit: g.Evidence.Commit, Tree: g.Evidence.Tree, Target: g.Plan.Target, Mode: "scratch", Policy: o.authority, BudgetUnits: o.budget}
	for _, w := range g.Plan.Orders {
		r.Orders = append(r.Orders, OrderInput{ID: w.ID, Revision: w.Revision, Goal: w.Goal, Base: r.Commit, Target: r.Target, Required: "integrated", WriteScope: w.Writes, Check: w.Check, Hold: g.Held[w.ID]})
		for _, edge := range w.After {
			r.Edges = append(r.Edges, EdgeInput{UpstreamID: edge.Order, UpstreamRevision: edge.Revision, DownstreamID: w.ID, DownstreamRevision: w.Revision, Milestone: edge.Milestone})
		}
	}
	return r
}

func amendment(r Run, prev, next workorder.Graph, in StartRequest, expected int) (Amendment, error) {
	a := Amendment{RunID: r.ID, ExpectedRevision: expected, NewPlanDigest: next.Digest, Edges: in.Edges}
	if r.PlanRevision != expected || next.Plan.Revision != expected+1 || prev.Plan.Batch != next.Plan.Batch ||
		r.Repo != in.Repo || r.Target != in.Target || r.Policy != in.Policy || r.Commit != in.Commit || r.Tree != in.Tree {
		return a, ErrConflict
	}
	for _, req := range prev.Plan.Requirements {
		if !slices.Contains(next.Plan.Requirements, req) {
			return a, fmt.Errorf("amendment drops requirement %s", req)
		}
	}
	old := map[string]workorder.Order{}
	for _, w := range prev.Plan.Orders {
		old[w.ID] = w
	}
	for i, w := range next.Plan.Orders {
		if before, exists := old[w.ID]; exists {
			delete(old, w.ID)
			if workorder.Digest(before) == workorder.Digest(w) && prev.Held[w.ID] == next.Held[w.ID] {
				continue
			}
			if w.Revision != before.Revision+1 {
				return a, fmt.Errorf("%s: changed contract needs the next individual revision", w.ID)
			}
		}
		a.Orders = append(a.Orders, in.Orders[i])
	}
	if next.Plan.Host != prev.Plan.Host || next.Plan.Cost != prev.Plan.Cost || next.Plan.Resources != prev.Plan.Resources || next.Plan.Time != prev.Plan.Time {
		return a, errors.New("amendment must preserve approved host, resource, time and spend bounds")
	}
	if len(old) > 0 {
		return a, errors.New("preserve prior orders and explicitly settle superseded work")
	}
	if len(a.Orders) == 0 {
		return a, errors.New("no amended orders")
	}
	return a, nil
}

func operate(ctx context.Context, o options) (report, error) {
	var g workorder.Graph
	var repo string
	var err error
	if o.graphFile != "" {
		if g, err = readFrozen(o.graphFile); err != nil {
			return report{}, err
		}
		if g.Plan.Mode != "scratch" || g.Plan.Authority != o.authority || g.Plan.SourceCommit != g.Evidence.Commit || g.Plan.SourceTree != g.Evidence.Tree {
			return report{}, errors.New("frozen mode, source or authority mismatch")
		}
		if float64(o.budget) > math.Round(g.Plan.Cost.Maximum*1e6) {
			return report{}, errors.New("budget exceeds approved maximum")
		}
		for _, w := range g.Plan.Orders {
			if w.Authority != o.authority || w.Base != g.Evidence.Commit {
				return report{}, fmt.Errorf("%s: order base or authority mismatch", w.ID)
			}
		}
		if repo, err = bindBase(ctx, g); err != nil {
			return report{}, err
		}
	}
	c, err := openLocal(o)
	if err != nil {
		return report{}, err
	}
	defer c.Close()
	runID := o.subject
	switch o.action {
	case "start":
		if err = c.saveGraph(ctx, g); err != nil {
			return report{}, err
		}
		r, err := c.Begin(ctx, toStart(o, repo, g))
		if err != nil {
			return report{}, err
		}
		runID = r.ID
	case "amend":
		r, err := c.Run(ctx, runID)
		if err != nil {
			return report{}, err
		}
		prev, err := c.loadGraph(ctx, r.PlanDigest)
		if err != nil {
			return report{}, err
		}
		a, err := amendment(r, prev, g, toStart(o, repo, g), o.expected)
		if err != nil {
			return report{}, err
		}
		if err = c.saveGraph(ctx, g); err != nil {
			return report{}, err
		}
		if _, err = c.Amend(ctx, a); err != nil {
			return report{}, err
		}
	case "pause", "resume", "cancel":
		if o.order != "" {
			err = c.Control(ctx, runID, o.order, o.action)
		} else {
			switch o.action {
			case "pause":
				err = c.Pause(ctx, runID)
			case "resume":
				err = c.Resume(ctx, runID)
			case "cancel":
				err = c.Cancel(ctx, runID)
			}
		}
		if err != nil {
			return report{}, err
		}
	case "watch":
		if err = c.watch(ctx, runID, o.dir); err != nil {
			return report{}, err
		}
	case "supervise":
		if err = c.drive(ctx, runID, o.dir); err != nil {
			return report{}, err
		}
	}
	p, err := c.describe(ctx, runID)
	if err == nil && (o.action == "start" || o.action == "amend" || o.action == "resume" || o.action == "cancel") && (p.Run.Status == "ready" || p.Run.Status == "running" || p.Run.Status == "cancel_pending") {
		if e := launchSupervisor(p.Run.ID, o.dir); e != nil {
			p.Supervisor = "pending, failed to launch: " + e.Error()
		} else {
			p.Supervisor = "requested"
		}
	}
	return p, err
}
