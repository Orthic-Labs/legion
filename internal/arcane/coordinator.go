// Package arcane contains the opt-in, durable Delivery coordinator.
//
// This package owns execution state only. It does not plan source changes,
// invoke workers, interpret model output, or grant host permissions. Callers
// submit an already frozen plan and receive revision-bound leases, receipts,
// and durable events.
package arcane

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bogusyogi/rightkit/rundb"
	_ "modernc.org/sqlite"
)

const schemaVersion = 1

// Persisted run states. Keep these strings stable: CLI and recovery tooling
// read them from SQLite without importing coordinator internals.
const (
	RunReady         = "ready"
	RunRunning       = "running"
	RunPaused        = "paused"
	RunCancelPending = "cancel_pending"
	RunClosed        = "closed"
)

const (
	MilestoneIntegrated = "integrated"
	MilestoneLanded     = "landed"
	MilestoneQualified  = "qualified"
)

var (
	ErrNotFound       = errors.New("arcane: record not found")
	ErrConflict       = errors.New("arcane: revision or identity conflict")
	ErrStaleLease     = errors.New("arcane: stale lease")
	ErrNotEligible    = errors.New("arcane: order is not eligible")
	ErrAlreadySettled = errors.New("arcane: receipt already settled")
)

type Coordinator struct {
	db      *sql.DB
	now     func() time.Time
	mu      sync.Mutex
	journal rundb.Journal
}

type StartRequest struct {
	RequestID    string       `json:"requestId"`
	Repo         string       `json:"repo"`
	PlanDigest   string       `json:"planDigest"`
	PlanRevision int          `json:"planRevision"`
	Commit       string       `json:"commit"`
	Tree         string       `json:"tree"`
	Target       string       `json:"target"`
	Mode         string       `json:"mode"`
	Policy       string       `json:"policy"`
	BudgetUnits  int64        `json:"budgetUnits"`
	Orders       []OrderInput `json:"orders"`
	Edges        []EdgeInput  `json:"edges"`
}

type OrderInput struct {
	ID         string   `json:"id"`
	Revision   int      `json:"revision"`
	Goal       string   `json:"goal"`
	Base       string   `json:"base"`
	Target     string   `json:"target"`
	Required   string   `json:"required"`
	Milestone  string   `json:"milestone"`
	Hold       string   `json:"hold,omitempty"`
	WriteScope []string `json:"writeScope"`
	Check      string   `json:"check"`
}

type EdgeInput struct {
	UpstreamID         string `json:"upstreamId"`
	UpstreamRevision   int    `json:"upstreamRevision"`
	DownstreamID       string `json:"downstreamId"`
	DownstreamRevision int    `json:"downstreamRevision"`
	Milestone          string `json:"milestone"`
}

type Run struct {
	ID            string    `json:"id"`
	RequestID     string    `json:"requestId"`
	Repo          string    `json:"repo"`
	PlanDigest    string    `json:"planDigest"`
	PlanRevision  int       `json:"planRevision"`
	Commit        string    `json:"commit"`
	Tree          string    `json:"tree"`
	Target        string    `json:"target"`
	Mode          string    `json:"mode"`
	Policy        string    `json:"policy"`
	BudgetUnits   int64     `json:"budgetUnits"`
	ReservedUnits int64     `json:"reservedUnits"`
	SpentUnits    int64     `json:"spentUnits"`
	Status        string    `json:"status"`
	Epoch         int64     `json:"epoch"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type Lease struct {
	RunID         string    `json:"runId"`
	OrderID       string    `json:"orderId"`
	OrderRevision int       `json:"orderRevision"`
	Attempt       int64     `json:"attempt"`
	Generation    int64     `json:"generation"`
	Worker        string    `json:"worker"`
	ExpiresAt     time.Time `json:"expiresAt"`
}

type Receipt struct {
	EventID       string `json:"eventId"`
	ReceiptID     string `json:"receiptId"`
	RunID         string `json:"runId"`
	OrderID       string `json:"orderId"`
	OrderRevision int    `json:"orderRevision"`
	Attempt       int64  `json:"attempt"`
	Generation    int64  `json:"generation"`
	Commit        string `json:"commit"`
	Candidate     string `json:"candidate,omitempty"`
	Tree          string `json:"tree"`
	Target        string `json:"target"`
	Policy        string `json:"policy"`
	Result        string `json:"result"` // pass, fail, cancelled, interrupted, unknown, changed, refused
	Milestone     string `json:"milestone"`
	ProofDigest   string `json:"proofDigest"`
	Evidence      string `json:"evidence,omitempty"`
}

type Event struct {
	ID         int64      `json:"id"`
	EventID    string     `json:"eventId"`
	Kind       string     `json:"kind"`
	RunID      string     `json:"runId"`
	ReceiptID  string     `json:"receiptId,omitempty"`
	Payload    string     `json:"payload"`
	CreatedAt  time.Time  `json:"createdAt"`
	ConsumedAt *time.Time `json:"consumedAt,omitempty"`
}

type Amendment struct {
	RunID            string       `json:"runId"`
	ExpectedRevision int          `json:"expectedRevision"`
	NewPlanDigest    string       `json:"newPlanDigest"`
	Orders           []OrderInput `json:"orders"`
	Edges            []EdgeInput  `json:"edges"`
}

func validMilestone(s string) bool {
	return s == MilestoneIntegrated || s == MilestoneLanded || s == MilestoneQualified
}

// validateGraph enforces the coordinator's structural boundary. Workorder
// normally supplies this proof, but Arcane must fail closed if a host submits
// an edge to an unknown order/revision or a cyclic graph.
func validateGraph(orders map[string]int, edges []EdgeInput) error {
	adj := make(map[string][]string, len(orders))
	for _, e := range edges {
		if e.UpstreamID == "" || e.DownstreamID == "" || e.UpstreamRevision < 1 || e.DownstreamRevision < 1 || !validMilestone(e.Milestone) {
			return errors.New("arcane: invalid dependency edge")
		}
		if orders[e.UpstreamID] != e.UpstreamRevision || orders[e.DownstreamID] != e.DownstreamRevision {
			return fmt.Errorf("arcane: dependency references unknown order or revision (%s -> %s)", e.UpstreamID, e.DownstreamID)
		}
		adj[e.UpstreamID] = append(adj[e.UpstreamID], e.DownstreamID)
	}
	state := make(map[string]uint8, len(orders))
	var visit func(string) error
	visit = func(node string) error {
		switch state[node] {
		case 1:
			return fmt.Errorf("arcane: dependency cycle at %s", node)
		case 2:
			return nil
		}
		state[node] = 1
		for _, next := range adj[node] {
			if err := visit(next); err != nil {
				return err
			}
		}
		state[node] = 2
		return nil
	}
	for node := range orders {
		if err := visit(node); err != nil {
			return err
		}
	}
	return nil
}

func Open(path string) (*Coordinator, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("arcane: database path is required")
	}
	if path != ":memory:" {
		path = filepath.Clean(path)
	}
	// Reserve the writer before reading the admission snapshot. A deferred
	// transaction cannot upgrade a snapshot after another process commits.
	if strings.ContainsAny(path, "?#") {
		return nil, errors.New("ambiguous coordinator database path")
	}
	db, err := sql.Open("sqlite", path+"?_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{"PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL", "PRAGMA synchronous=FULL", "PRAGMA foreign_keys=ON"} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	c := &Coordinator{db: db, now: time.Now}
	if err := c.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return c, nil
}

func (c *Coordinator) Close() error {
	if c == nil || c.db == nil {
		return nil
	}
	return c.db.Close()
}

// SetJournal enables optional observational export to Legion's existing local
// rundb journal. It does not change coordinator durability and never performs
// archive, network, or Ledger writes. A zero Journal disables the hook.
func (c *Coordinator) SetJournal(journal rundb.Journal) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.journal = journal
	return c
}

// recordObservation is deliberately best-effort: coordinator state is already
// committed and an unavailable journal must not make callers retry a settled
// delivery operation. The event contains only typed, privacy-safe fields.
func (c *Coordinator) recordObservation(kind, runID, eventID, outcome string, data map[string]any, at time.Time) {
	if c.journal.Dir == "" {
		return
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	r := rundb.Record{
		Schema:          rundb.RecordVersion,
		Producer:        "legion-arcane",
		ProducerVersion: "1",
		OriginID:        runID,
		EventID:         eventID,
		Kind:            kind,
		RunID:           runID,
		At:              rundb.Stamp(at),
		Outcome:         outcome,
		Evidence:        rundb.Observed,
		Data:            raw,
	}
	_ = rundb.Append(c.journal.File(runID, at), r)
}

func (c *Coordinator) init() error {
	_, err := c.db.Exec(`
CREATE TABLE IF NOT EXISTS arcane_meta (id INTEGER PRIMARY KEY CHECK(id=1), schema_version INTEGER NOT NULL);
INSERT OR IGNORE INTO arcane_meta(id,schema_version) VALUES(1,1);
CREATE TABLE IF NOT EXISTS arcane_runs (
 id TEXT PRIMARY KEY, request_id TEXT NOT NULL UNIQUE, repo TEXT NOT NULL, plan_digest TEXT NOT NULL,
 plan_revision INTEGER NOT NULL, commit_sha TEXT NOT NULL, tree_sha TEXT NOT NULL, target TEXT NOT NULL,
 mode TEXT NOT NULL, policy TEXT NOT NULL, budget_units INTEGER NOT NULL, reserved_units INTEGER NOT NULL DEFAULT 0,
 spent_units INTEGER NOT NULL DEFAULT 0, status TEXT NOT NULL, epoch INTEGER NOT NULL DEFAULT 1,
 created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS arcane_orders (
 run_id TEXT NOT NULL REFERENCES arcane_runs(id) ON DELETE CASCADE, order_id TEXT NOT NULL,
 revision INTEGER NOT NULL, goal TEXT NOT NULL, base_sha TEXT NOT NULL, target TEXT NOT NULL,
 required TEXT NOT NULL, required_milestone TEXT NOT NULL DEFAULT 'integrated', hold TEXT NOT NULL DEFAULT '', scope_json TEXT NOT NULL, check_text TEXT NOT NULL,
 status TEXT NOT NULL DEFAULT 'ready', attempt INTEGER NOT NULL DEFAULT 0, generation INTEGER NOT NULL DEFAULT 0,
 worker TEXT NOT NULL DEFAULT '', lease_until INTEGER NOT NULL DEFAULT 0, candidate_sha TEXT NOT NULL DEFAULT '',
 PRIMARY KEY(run_id,order_id));
CREATE TABLE IF NOT EXISTS arcane_edges (
 run_id TEXT NOT NULL REFERENCES arcane_runs(id) ON DELETE CASCADE, upstream_id TEXT NOT NULL,
 upstream_revision INTEGER NOT NULL, downstream_id TEXT NOT NULL, downstream_revision INTEGER NOT NULL,
 milestone TEXT NOT NULL, PRIMARY KEY(run_id,upstream_id,downstream_id));
CREATE TABLE IF NOT EXISTS arcane_receipts (
 receipt_id TEXT PRIMARY KEY, event_id TEXT NOT NULL UNIQUE, run_id TEXT NOT NULL,
 order_id TEXT NOT NULL, order_revision INTEGER NOT NULL, attempt INTEGER NOT NULL, generation INTEGER NOT NULL,
 commit_sha TEXT NOT NULL, tree_sha TEXT NOT NULL, target TEXT NOT NULL, policy TEXT NOT NULL,
 result TEXT NOT NULL, milestone TEXT NOT NULL DEFAULT '', candidate_sha TEXT NOT NULL DEFAULT '', proof_digest TEXT NOT NULL, evidence TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL,
 UNIQUE(run_id,order_id,order_revision,attempt,generation));
CREATE TABLE IF NOT EXISTS arcane_events (
 id INTEGER PRIMARY KEY AUTOINCREMENT, event_id TEXT NOT NULL UNIQUE, kind TEXT NOT NULL, run_id TEXT NOT NULL,
 receipt_id TEXT NOT NULL DEFAULT '', payload TEXT NOT NULL, created_at INTEGER NOT NULL, consumed_at INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS arcane_event_consumers (
 event_id TEXT NOT NULL, consumer TEXT NOT NULL, consumed_at INTEGER NOT NULL,
 PRIMARY KEY(event_id,consumer));
CREATE TABLE IF NOT EXISTS arcane_reservations (
 run_id TEXT NOT NULL REFERENCES arcane_runs(id) ON DELETE CASCADE, reservation_id TEXT NOT NULL,
 units INTEGER NOT NULL, state TEXT NOT NULL, order_id TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL,
 PRIMARY KEY(run_id,reservation_id));
CREATE TABLE IF NOT EXISTS arcane_order_tombstones (
 run_id TEXT NOT NULL, order_id TEXT NOT NULL, revision INTEGER NOT NULL, attempt INTEGER NOT NULL,
 generation INTEGER NOT NULL, reason TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS arcane_ready ON arcane_orders(run_id,status,lease_until);
CREATE INDEX IF NOT EXISTS arcane_events_run ON arcane_events(run_id,id);
`)
	if err != nil {
		return err
	}
	for _, alter := range []string{
		`ALTER TABLE arcane_orders ADD COLUMN required_milestone TEXT NOT NULL DEFAULT 'integrated'`,
		`ALTER TABLE arcane_orders ADD COLUMN hold TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE arcane_receipts ADD COLUMN milestone TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE arcane_receipts ADD COLUMN candidate_sha TEXT NOT NULL DEFAULT ''`,
	} {
		_, _ = c.db.Exec(alter)
	}
	return nil
}

func id(prefix string) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}
func millis(t time.Time) int64     { return t.UnixMilli() }
func fromMillis(v int64) time.Time { return time.UnixMilli(v).UTC() }
func validResult(s string) bool {
	switch s {
	case "pass", "fail", "cancelled", "interrupted", "unknown", "changed", "refused":
		return true
	}
	return false
}

func sameReceipt(a, b Receipt) bool {
	return a.EventID == b.EventID && a.ReceiptID == b.ReceiptID && a.RunID == b.RunID &&
		a.OrderID == b.OrderID && a.OrderRevision == b.OrderRevision && a.Attempt == b.Attempt &&
		a.Generation == b.Generation && a.Commit == b.Commit && a.Tree == b.Tree &&
		a.Target == b.Target && a.Policy == b.Policy && a.Result == b.Result &&
		a.Milestone == b.Milestone && a.Candidate == b.Candidate && a.ProofDigest == b.ProofDigest &&
		a.Evidence == b.Evidence
}

func (c *Coordinator) Begin(ctx context.Context, req StartRequest) (Run, error) {
	if strings.TrimSpace(req.RequestID) == "" || strings.TrimSpace(req.Repo) == "" || strings.TrimSpace(req.PlanDigest) == "" || req.PlanRevision < 1 || strings.TrimSpace(req.Commit) == "" || strings.TrimSpace(req.Tree) == "" || strings.TrimSpace(req.Target) == "" {
		return Run{}, errors.New("arcane: incomplete start binding")
	}
	if req.Mode == "" {
		req.Mode = "delivery"
	}
	if req.Policy == "" {
		req.Policy = "v1"
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var existing Run
	err := c.scanRun(c.db.QueryRowContext(ctx, `SELECT id,request_id,repo,plan_digest,plan_revision,commit_sha,tree_sha,target,mode,policy,budget_units,reserved_units,spent_units,status,epoch,created_at,updated_at FROM arcane_runs WHERE request_id=?`, req.RequestID), &existing)
	if err == nil {
		if existing.Repo != req.Repo || existing.PlanDigest != req.PlanDigest || existing.PlanRevision != req.PlanRevision || existing.Commit != req.Commit || existing.Tree != req.Tree || existing.Target != req.Target || existing.Mode != req.Mode || existing.Policy != req.Policy || existing.BudgetUnits != req.BudgetUnits {
			return Run{}, ErrConflict
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Run{}, err
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return Run{}, err
	}
	defer tx.Rollback()
	now := millis(c.now().UTC())
	runID := id("run")
	if _, err = tx.ExecContext(ctx, `INSERT INTO arcane_runs(id,request_id,repo,plan_digest,plan_revision,commit_sha,tree_sha,target,mode,policy,budget_units,status,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, runID, req.RequestID, req.Repo, req.PlanDigest, req.PlanRevision, req.Commit, req.Tree, req.Target, req.Mode, req.Policy, req.BudgetUnits, "ready", now, now); err != nil {
		return Run{}, err
	}
	for _, o := range req.Orders {
		if o.ID == "" || o.Revision < 1 || o.Check == "" {
			return Run{}, fmt.Errorf("arcane: invalid order %q", o.ID)
		}
		milestone := o.Milestone
		if milestone == "" {
			milestone = MilestoneIntegrated
		}
		if !validMilestone(milestone) {
			return Run{}, fmt.Errorf("arcane: invalid order milestone %q", milestone)
		}
		raw, _ := json.Marshal(o.WriteScope)
		if _, err = tx.ExecContext(ctx, `INSERT INTO arcane_orders(run_id,order_id,revision,goal,base_sha,target,required,required_milestone,hold,scope_json,check_text) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, runID, o.ID, o.Revision, o.Goal, o.Base, o.Target, o.Required, milestone, o.Hold, string(raw), o.Check); err != nil {
			return Run{}, err
		}
	}
	orderRevisions := make(map[string]int, len(req.Orders))
	for _, o := range req.Orders {
		if _, exists := orderRevisions[o.ID]; exists {
			return Run{}, fmt.Errorf("arcane: duplicate order %q", o.ID)
		}
		orderRevisions[o.ID] = o.Revision
	}
	if err = validateGraph(orderRevisions, req.Edges); err != nil {
		return Run{}, err
	}
	for _, e := range req.Edges {
		if _, err = tx.ExecContext(ctx, `INSERT INTO arcane_edges(run_id,upstream_id,upstream_revision,downstream_id,downstream_revision,milestone) VALUES(?,?,?,?,?,?)`, runID, e.UpstreamID, e.UpstreamRevision, e.DownstreamID, e.DownstreamRevision, e.Milestone); err != nil {
			return Run{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return Run{}, err
	}
	run, err := c.Run(ctx, runID)
	if err == nil {
		c.recordObservation("arcane.run.started", run.ID, "start-"+run.ID, "", nil, run.CreatedAt)
	}
	return run, err
}

func (c *Coordinator) scanRun(row *sql.Row, r *Run) error {
	var cr, ut int64
	err := row.Scan(&r.ID, &r.RequestID, &r.Repo, &r.PlanDigest, &r.PlanRevision, &r.Commit, &r.Tree, &r.Target, &r.Mode, &r.Policy, &r.BudgetUnits, &r.ReservedUnits, &r.SpentUnits, &r.Status, &r.Epoch, &cr, &ut)
	if err == nil {
		r.CreatedAt = fromMillis(cr)
		r.UpdatedAt = fromMillis(ut)
	}
	return err
}

type rowQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (c *Coordinator) Run(ctx context.Context, runID string) (Run, error) {
	return c.readRun(ctx, c.db, runID)
}
func (c *Coordinator) readRun(ctx context.Context, q rowQuery, runID string) (Run, error) {
	var r Run
	err := c.scanRun(q.QueryRowContext(ctx, `SELECT id,request_id,repo,plan_digest,plan_revision,commit_sha,tree_sha,target,mode,policy,budget_units,reserved_units,spent_units,status,epoch,created_at,updated_at FROM arcane_runs WHERE id=?`, runID), &r)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return r, err
}

func (c *Coordinator) transition(ctx context.Context, runID, want string, allowed ...string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var cur string
	err := c.db.QueryRowContext(ctx, `SELECT status FROM arcane_runs WHERE id=?`, runID).Scan(&cur)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	ok := false
	for _, s := range allowed {
		if cur == s {
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("arcane: cannot transition %s from %s", want, cur)
	}
	res, err := c.db.ExecContext(ctx, `UPDATE arcane_runs SET status=?,updated_at=? WHERE id=? AND status=?`, want, millis(c.now().UTC()), runID, cur)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrConflict
	}
	return nil
}
func (c *Coordinator) Pause(ctx context.Context, id string) error {
	return c.transition(ctx, id, "paused", "ready", "running")
}
func (c *Coordinator) Resume(ctx context.Context, id string) error {
	return c.transition(ctx, id, "running", "paused")
}
func (c *Coordinator) Cancel(ctx context.Context, id string) error {
	return c.transition(ctx, id, "cancel_pending", "ready", "running", "paused", "cancel_pending")
}

// Control changes one order's execution state. It never changes a plan or
// accepts a receipt. A cancelled or paused order remains recoverable evidence.
func (c *Coordinator) Control(ctx context.Context, runID, orderID, verb string) error {
	if runID == "" || orderID == "" {
		return errors.New("arcane: run and order are required")
	}
	to, allowed := "", []string{"ready"}
	switch verb {
	case "pause":
		allowed = []string{"ready", "leased", "running"}
		to = "paused"
	case "cancel":
		allowed = []string{"ready", "leased", "running", "paused"}
		to = "cancel_pending"
	case "resume":
		to, allowed = "ready", []string{"paused"}
	default:
		return fmt.Errorf("arcane: unknown order control %q", verb)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var status string
	var leaseUntil int64
	if err := c.db.QueryRowContext(ctx, `SELECT status,lease_until FROM arcane_orders WHERE run_id=? AND order_id=?`, runID, orderID).Scan(&status, &leaseUntil); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if verb == "resume" && leaseUntil != 0 {
		return ErrNotEligible
	}
	ok := false
	for _, s := range allowed {
		if status == s {
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("arcane: cannot %s order from %s", verb, status)
	}
	// `hold` belongs to the frozen planner graph. Operator state is represented
	// by status; never overwrite a planner hold during pause/resume/cancel.
	res, err := c.db.ExecContext(ctx, `UPDATE arcane_orders SET status=? WHERE run_id=? AND order_id=? AND status=? AND lease_until=?`, to, runID, orderID, status, leaseUntil)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrConflict
	}
	return nil
}

// Reserve atomically accounts machine/model budget. A reservation ID is
// idempotent. Unsettled reservations remain counted across restart.
func (c *Coordinator) Reserve(ctx context.Context, runID, reservationID, orderID string, units int64) (bool, error) {
	if runID == "" || reservationID == "" || units <= 0 {
		return false, errors.New("arcane: invalid reservation")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var state, originalOrder string
	var originalUnits int64
	if err = tx.QueryRowContext(ctx, `SELECT state,order_id,units FROM arcane_reservations WHERE run_id=? AND reservation_id=?`, runID, reservationID).Scan(&state, &originalOrder, &originalUnits); err == nil {
		if originalOrder != orderID || originalUnits != units {
			return false, ErrConflict
		}
		return state == "reserved", nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	var budget, reserved, spent int64
	if err = tx.QueryRowContext(ctx, `SELECT budget_units,reserved_units,spent_units FROM arcane_runs WHERE id=?`, runID).Scan(&budget, &reserved, &spent); errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	} else if err != nil {
		return false, err
	}
	if budget <= 0 || spent > budget || reserved > budget-spent || units > budget-spent-reserved {
		return false, fmt.Errorf("arcane: budget exhausted")
	}
	now := millis(c.now().UTC())
	if _, err = tx.ExecContext(ctx, `INSERT INTO arcane_reservations(run_id,reservation_id,units,state,order_id,created_at) VALUES(?,?,?,?,?,?)`, runID, reservationID, units, "reserved", orderID, now); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE arcane_runs SET reserved_units=reserved_units+?,updated_at=? WHERE id=?`, units, now, runID); err != nil {
		return false, err
	}
	err = tx.Commit()
	return err == nil, err
}

// Settle releases a reservation exactly once. spent=true moves its units into
// settled spend. A duplicate settlement is harmless.
func (c *Coordinator) Settle(ctx context.Context, runID, reservationID string, spent bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var units int64
	var state string
	if err = tx.QueryRowContext(ctx, `SELECT units,state FROM arcane_reservations WHERE run_id=? AND reservation_id=?`, runID, reservationID).Scan(&units, &state); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if state != "reserved" {
		return nil
	}
	next := "released"
	if spent {
		next = "settled"
	}
	now := millis(c.now().UTC())
	if _, err = tx.ExecContext(ctx, `UPDATE arcane_reservations SET state=? WHERE run_id=? AND reservation_id=?`, next, runID, reservationID); err != nil {
		return err
	}
	if spent {
		_, err = tx.ExecContext(ctx, `UPDATE arcane_runs SET reserved_units=reserved_units-?,spent_units=spent_units+?,updated_at=? WHERE id=?`, units, units, now, runID)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE arcane_runs SET reserved_units=reserved_units-?,updated_at=? WHERE id=?`, units, now, runID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Complete marks a run complete only when every order has an accepted receipt.
// Complete atomically checks the current frontier and unsettled costs.
func (c *Coordinator) Complete(ctx context.Context, runID string) error {
	return c.completeRevision(ctx, runID, "")
}
func (c *Coordinator) completeRevision(ctx context.Context, runID, plan string) error {
	res, err := c.db.ExecContext(ctx, `UPDATE arcane_runs SET status='closed',updated_at=?
 WHERE id=? AND status IN ('ready','running') AND reserved_units=0
 AND (?='' OR plan_digest=?)
 AND NOT EXISTS(SELECT 1 FROM arcane_orders WHERE run_id=? AND status<>'passed')`, millis(c.now().UTC()), runID, plan, plan, runID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotEligible
	}
	return nil
}

func (c *Coordinator) Lease(ctx context.Context, runID, worker string, limit int, ttl time.Duration) ([]Lease, error) {
	if worker == "" || limit < 1 || ttl <= 0 {
		return nil, errors.New("arcane: invalid lease request")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var status string
	if err = tx.QueryRowContext(ctx, `SELECT status FROM arcane_runs WHERE id=?`, runID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if status != "ready" && status != "running" {
		return nil, ErrNotEligible
	}
	now := c.now().UTC()
	rows, err := tx.QueryContext(ctx, `SELECT o.order_id,o.revision,o.attempt,o.generation FROM arcane_orders o WHERE o.run_id=? AND o.status='ready' AND o.hold='' AND NOT EXISTS (SELECT 1 FROM arcane_edges e LEFT JOIN arcane_orders p ON p.run_id=e.run_id AND p.order_id=e.upstream_id AND p.revision=e.upstream_revision WHERE e.run_id=o.run_id AND e.downstream_id=o.order_id AND e.downstream_revision=o.revision AND (p.order_id IS NULL OR p.status <> 'passed' OR p.required_milestone <> e.milestone OR e.milestone NOT IN ('integrated','landed','qualified'))) ORDER BY o.order_id LIMIT ?`, runID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var leases []Lease
	for rows.Next() {
		var oid string
		var rev, attempt, generation int64
		if err = rows.Scan(&oid, &rev, &attempt, &generation); err != nil {
			return nil, err
		}
		generation++
		attempt++
		exp := now.Add(ttl)
		if _, err = tx.ExecContext(ctx, `UPDATE arcane_orders SET status='leased',worker=?,attempt=?,generation=?,lease_until=? WHERE run_id=? AND order_id=? AND status='ready'`, worker, attempt, generation, millis(exp), runID, oid); err != nil {
			return nil, err
		}
		leases = append(leases, Lease{RunID: runID, OrderID: oid, OrderRevision: int(rev), Attempt: attempt, Generation: generation, Worker: worker, ExpiresAt: exp})
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(leases) > 0 {
		_, err = tx.ExecContext(ctx, `UPDATE arcane_runs SET status='running',updated_at=? WHERE id=?`, millis(now), runID)
	}
	if err == nil {
		err = tx.Commit()
	}
	return leases, err
}

func (c *Coordinator) Submit(ctx context.Context, r Receipt) (bool, error) {
	return c.submitReceipt(ctx, r, nil)
}

func (c *Coordinator) submitReceipt(ctx context.Context, r Receipt, review *observedReviewFence) (bool, error) {
	if r.ReceiptID == "" || r.EventID == "" || r.RunID == "" || r.OrderID == "" || r.OrderRevision < 1 || r.Attempt < 1 || r.Generation < 1 || !validResult(r.Result) || strings.TrimSpace(r.ProofDigest) == "" {
		return false, errors.New("arcane: incomplete receipt")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	// Check event identity before current-order fencing. A retry of an already
	// committed event remains idempotent even if an amendment has since fenced
	// the old attempt. A different receipt under same event ID is conflict.
	var existed Receipt
	err = tx.QueryRowContext(ctx, `SELECT receipt_id,event_id,run_id,order_id,order_revision,attempt,generation,commit_sha,tree_sha,target,policy,result,milestone,candidate_sha,proof_digest,evidence FROM arcane_receipts WHERE event_id=?`, r.EventID).Scan(
		&existed.ReceiptID, &existed.EventID, &existed.RunID, &existed.OrderID, &existed.OrderRevision,
		&existed.Attempt, &existed.Generation, &existed.Commit, &existed.Tree, &existed.Target,
		&existed.Policy, &existed.Result, &existed.Milestone, &existed.Candidate, &existed.ProofDigest, &existed.Evidence)
	if err == nil {
		if sameReceipt(existed, r) {
			return true, nil
		}
		return false, ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if Digest([]byte(r.Evidence)) != r.ProofDigest {
		return false, ErrConflict
	}
	var rev int
	var attempt, generation, leaseUntil int64
	var status, requiredMilestone, hold, currentCandidate, commit, tree, target, policy, runStatus string
	err = tx.QueryRowContext(ctx, `SELECT revision,attempt,generation,status,required_milestone,hold,candidate_sha,lease_until FROM arcane_orders WHERE run_id=? AND order_id=?`, r.RunID, r.OrderID).Scan(&rev, &attempt, &generation, &status, &requiredMilestone, &hold, &currentCandidate, &leaseUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if rev != r.OrderRevision || attempt != r.Attempt || generation != r.Generation {
		return false, ErrStaleLease
	}
	if err = tx.QueryRowContext(ctx, `SELECT commit_sha,tree_sha,target,policy,status FROM arcane_runs WHERE id=?`, r.RunID).Scan(&commit, &tree, &target, &policy, &runStatus); err != nil {
		return false, err
	}
	if r.Commit != commit || r.Tree != tree || r.Target != target || r.Policy != policy {
		return false, ErrConflict
	}
	// A returned, exact cancelled attempt may settle its own pending
	// cancellation; no other receipt can cross that fence.
	stopped := status == "cancel_pending" && r.Result == "cancelled" && r.Candidate == "" && r.Milestone == ""
	if status != "leased" && status != "running" && !stopped {
		return false, ErrAlreadySettled
	}
	if leaseUntil <= millis(c.now().UTC()) {
		return false, ErrStaleLease
	}
	if hold != "" {
		return false, ErrNotEligible
	}
	if r.Result == "pass" {
		if review != nil && runStatus != RunReady && runStatus != RunRunning {
			return false, ErrNotEligible
		}
		if err := checkObservedReviewFence(ctx, tx, r, review); err != nil {
			return false, err
		}
		if strings.TrimSpace(r.Candidate) == "" {
			return false, errors.New("arcane: pass receipt requires candidate")
		}
		if currentCandidate != "" {
			return false, ErrConflict
		}
		if runStatus == RunCancelPending || runStatus == RunClosed || runStatus == "cancelled" {
			return false, ErrNotEligible
		}
		if r.Milestone == "" {
			r.Milestone = requiredMilestone
		}
		if r.Milestone != requiredMilestone {
			return false, ErrConflict
		}
	}
	now := millis(c.now().UTC())
	var settledReceipt string
	if err = tx.QueryRowContext(ctx, `SELECT receipt_id FROM arcane_receipts WHERE run_id=? AND order_id=? AND order_revision=? AND attempt=? AND generation=?`, r.RunID, r.OrderID, r.OrderRevision, r.Attempt, r.Generation).Scan(&settledReceipt); err == nil {
		if settledReceipt == r.ReceiptID {
			return true, nil
		}
		return false, ErrAlreadySettled
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO arcane_receipts(receipt_id,event_id,run_id,order_id,order_revision,attempt,generation,commit_sha,tree_sha,target,policy,result,milestone,candidate_sha,proof_digest,evidence,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, r.ReceiptID, r.EventID, r.RunID, r.OrderID, r.OrderRevision, r.Attempt, r.Generation, r.Commit, r.Tree, r.Target, r.Policy, r.Result, r.Milestone, r.Candidate, r.ProofDigest, r.Evidence, now); err != nil {
		return false, err
	}
	payload, _ := json.Marshal(r)
	eventKind := "gate.completion"
	if review != nil {
		eventKind = "test.independent-review-accepted"
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO arcane_events(event_id,kind,run_id,receipt_id,payload,created_at) VALUES(?,?,?,?,?,?)`, r.EventID, eventKind, r.RunID, r.ReceiptID, string(payload), now); err != nil {
		return false, err
	}
	next := r.Result
	if r.Result == "pass" {
		next = "passed"
	} else if r.Result == "cancelled" || r.Result == "interrupted" {
		next = "blocked"
	} else {
		next = r.Result
	}
	if _, err = tx.ExecContext(ctx, `UPDATE arcane_orders SET status=?,candidate_sha=?,lease_until=0 WHERE run_id=? AND order_id=?`, next, r.Candidate, r.RunID, r.OrderID); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE arcane_runs SET updated_at=? WHERE id=?`, now, r.RunID); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	c.recordObservation("arcane.order.settled", r.RunID, r.EventID, r.Result, map[string]any{"attempt": r.Attempt, "result": r.Result}, c.now().UTC())
	return true, nil
}

func (c *Coordinator) Events(ctx context.Context, runID string, after int64, limit int) ([]Event, error) {
	if limit < 1 || limit > 1000 {
		limit = 100
	}
	rows, err := c.db.QueryContext(ctx, `SELECT id,event_id,kind,run_id,receipt_id,payload,created_at,consumed_at FROM arcane_events WHERE run_id=? AND id>? ORDER BY id LIMIT ?`, runID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var cr, co int64
		if err := rows.Scan(&e.ID, &e.EventID, &e.Kind, &e.RunID, &e.ReceiptID, &e.Payload, &cr, &co); err != nil {
			return nil, err
		}
		e.CreatedAt = fromMillis(cr)
		if co > 0 {
			t := fromMillis(co)
			e.ConsumedAt = &t
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (c *Coordinator) Consume(ctx context.Context, eventID, consumer string) (bool, error) {
	if consumer == "" {
		return false, errors.New("arcane: consumer is required")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	now := millis(c.now().UTC())
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO arcane_event_consumers(event_id,consumer,consumed_at) SELECT event_id,?,? FROM arcane_events WHERE event_id=?`, consumer, now, eventID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n == 1 {
		// Keep aggregate timestamp for status output; per-consumer rows preserve
		// independent acknowledgement for Arcane, Pulse and future consumers.
		if _, err = tx.ExecContext(ctx, `UPDATE arcane_events SET consumed_at=? WHERE event_id=? AND consumed_at=0`, now, eventID); err != nil {
			return false, err
		}
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return n == 1, nil
}

func (c *Coordinator) Amend(ctx context.Context, a Amendment) (Run, error) {
	if a.RunID == "" || a.ExpectedRevision < 1 || a.NewPlanDigest == "" {
		return Run{}, errors.New("arcane: incomplete amendment")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return Run{}, err
	}
	defer tx.Rollback()
	var rev int
	var status string
	if err = tx.QueryRowContext(ctx, `SELECT plan_revision,status FROM arcane_runs WHERE id=?`, a.RunID).Scan(&rev, &status); errors.Is(err, sql.ErrNoRows) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, err
	}
	if rev != a.ExpectedRevision {
		return Run{}, ErrConflict
	}
	if status == RunCancelPending || status == "cancelled" || status == RunClosed {
		return Run{}, ErrNotEligible
	}
	orderRevisions := make(map[string]int)
	rows, queryErr := tx.QueryContext(ctx, `SELECT order_id,revision FROM arcane_orders WHERE run_id=?`, a.RunID)
	if queryErr != nil {
		return Run{}, queryErr
	}
	for rows.Next() {
		var id string
		var orderRevision int
		if queryErr = rows.Scan(&id, &orderRevision); queryErr != nil {
			_ = rows.Close()
			return Run{}, queryErr
		}
		orderRevisions[id] = orderRevision
	}
	if queryErr = rows.Err(); queryErr != nil {
		_ = rows.Close()
		return Run{}, queryErr
	}
	_ = rows.Close()
	for _, o := range a.Orders {
		if o.ID == "" || o.Revision < 1 || o.Check == "" {
			return Run{}, fmt.Errorf("arcane: invalid amendment order %q", o.ID)
		}
		if o.Revision != orderRevisions[o.ID]+1 {
			return Run{}, ErrConflict
		}
		var previousStatus string
		statusErr := tx.QueryRowContext(ctx, `SELECT status FROM arcane_orders WHERE run_id=? AND order_id=?`, a.RunID, o.ID).Scan(&previousStatus)
		if statusErr == nil && previousStatus == "passed" {
			return Run{}, ErrNotEligible
		}
		if statusErr != nil && !errors.Is(statusErr, sql.ErrNoRows) {
			return Run{}, statusErr
		}
		orderRevisions[o.ID] = o.Revision
	}
	var existingEdges []EdgeInput
	rows, queryErr = tx.QueryContext(ctx, `SELECT upstream_id,upstream_revision,downstream_id,downstream_revision,milestone FROM arcane_edges WHERE run_id=?`, a.RunID)
	if queryErr != nil {
		return Run{}, queryErr
	}
	for rows.Next() {
		var e EdgeInput
		if queryErr = rows.Scan(&e.UpstreamID, &e.UpstreamRevision, &e.DownstreamID, &e.DownstreamRevision, &e.Milestone); queryErr != nil {
			_ = rows.Close()
			return Run{}, queryErr
		}
		existingEdges = append(existingEdges, e)
	}
	if queryErr = rows.Err(); queryErr != nil {
		_ = rows.Close()
		return Run{}, queryErr
	}
	_ = rows.Close()
	replacedDownstream := make(map[string]bool, len(a.Edges)+len(a.Orders))
	for _, o := range a.Orders {
		replacedDownstream[o.ID] = true
	}
	for _, e := range a.Edges {
		replacedDownstream[e.DownstreamID] = true
	}
	combinedEdges := make([]EdgeInput, 0, len(existingEdges)+len(a.Edges))
	for _, e := range existingEdges {
		if !replacedDownstream[e.DownstreamID] {
			combinedEdges = append(combinedEdges, e)
		}
	}
	combinedEdges = append(combinedEdges, a.Edges...)
	if err = validateGraph(orderRevisions, combinedEdges); err != nil {
		return Run{}, err
	}
	now := millis(c.now().UTC())
	newRev := rev + 1
	if _, err = tx.ExecContext(ctx, `UPDATE arcane_runs SET plan_revision=?,plan_digest=?,epoch=epoch+1,updated_at=? WHERE id=?`, newRev, a.NewPlanDigest, now, a.RunID); err != nil {
		return Run{}, err
	}
	for _, o := range a.Orders {
		milestone := o.Milestone
		if milestone == "" {
			milestone = MilestoneIntegrated
		}
		raw, _ := json.Marshal(o.WriteScope)
		if !validMilestone(milestone) {
			return Run{}, fmt.Errorf("arcane: invalid amendment milestone %q", milestone)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO arcane_order_tombstones(run_id,order_id,revision,attempt,generation,reason,created_at) SELECT run_id,order_id,revision,attempt,generation,'superseded by amendment',? FROM arcane_orders WHERE run_id=? AND order_id=?`, now, a.RunID, o.ID); err != nil {
			return Run{}, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO arcane_orders(run_id,order_id,revision,goal,base_sha,target,required,required_milestone,hold,scope_json,check_text) VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(run_id,order_id) DO UPDATE SET revision=excluded.revision,goal=excluded.goal,base_sha=excluded.base_sha,target=excluded.target,required=excluded.required,required_milestone=excluded.required_milestone,hold=excluded.hold,scope_json=excluded.scope_json,check_text=excluded.check_text,status=CASE WHEN arcane_orders.status='paused' THEN 'paused' ELSE 'ready' END,worker='',lease_until=0,attempt=0,candidate_sha=''`, a.RunID, o.ID, o.Revision, o.Goal, o.Base, o.Target, o.Required, milestone, o.Hold, string(raw), o.Check); err != nil {
			return Run{}, err
		}
	}
	if len(replacedDownstream) > 0 {
		ids := make([]string, 0, len(replacedDownstream))
		args := []any{a.RunID}
		for orderID := range replacedDownstream {
			ids = append(ids, orderID)
			args = append(args, orderID)
		}
		marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		if _, err = tx.ExecContext(ctx, `DELETE FROM arcane_edges WHERE run_id=? AND downstream_id IN (`+marks+`)`, args...); err != nil {
			return Run{}, err
		}
	}
	for _, e := range a.Edges {
		if _, err = tx.ExecContext(ctx, `INSERT INTO arcane_edges(run_id,upstream_id,upstream_revision,downstream_id,downstream_revision,milestone) VALUES(?,?,?,?,?,?) ON CONFLICT(run_id,upstream_id,downstream_id) DO UPDATE SET upstream_revision=excluded.upstream_revision,downstream_revision=excluded.downstream_revision,milestone=excluded.milestone`, a.RunID, e.UpstreamID, e.UpstreamRevision, e.DownstreamID, e.DownstreamRevision, e.Milestone); err != nil {
			return Run{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return Run{}, err
	}
	return c.Run(ctx, a.RunID)
}

func (c *Coordinator) Recover(ctx context.Context, runID string, now time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Expiry is quarantined. The coordinator must reconcile the worker/process
	// before a new lease can reuse mutable resources.
	_, err := c.db.ExecContext(ctx, `UPDATE arcane_orders SET status='quarantined',worker='',lease_until=0 WHERE run_id=? AND status='leased' AND lease_until<?`, runID, millis(now))
	return err
}

// Reconcile returns a quarantined attempt to the ready frontier only after the
// host adapter has observed that the old process is stopped or isolated.
func (c *Coordinator) Reconcile(ctx context.Context, runID, orderID, action string) error {
	if action != "release" && action != "cancel" {
		return errors.New("arcane: reconciliation action must be release or cancel")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	status := "ready"
	if action == "cancel" {
		status = "blocked"
	}
	res, err := c.db.ExecContext(ctx, `UPDATE arcane_orders SET status=?,worker='',lease_until=0,candidate_sha='' WHERE run_id=? AND order_id=? AND status='quarantined'`, status, runID, orderID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
