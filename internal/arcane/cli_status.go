package arcane

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/Orthic-Labs/legion/internal/workorder"
	"os"
	"time"
)

type orderReport struct {
	ID           string           `json:"id"`
	Revision     int              `json:"revision"`
	Status       string           `json:"status"`
	Reason       string           `json:"reason,omitempty"`
	Attempt      int64            `json:"attempt"`
	Generation   int64            `json:"generation"`
	Worker       string           `json:"worker,omitempty"`
	LeaseUntil   *time.Time       `json:"lease_until,omitempty"`
	Candidate    string           `json:"candidate,omitempty"`
	Milestone    string           `json:"proved,omitempty"`
	Proof        string           `json:"proof,omitempty"`
	Receipt      string           `json:"receipt,omitempty"`
	Source       []string         `json:"source"`
	Requirements []string         `json:"requirements"`
	Waiting      []workorder.Edge `json:"waiting,omitempty"`
}

type report struct {
	Run        Run           `json:"run"`
	Batch      string        `json:"batch"`
	Host       string        `json:"host"`
	Elapsed    int64         `json:"elapsed_seconds"`
	Observed   time.Time     `json:"observed"`
	Supervisor string        `json:"supervisor"`
	Estimated  float64       `json:"estimated_cost"`
	Orders     []orderReport `json:"orders"`
}

// Read the order and receipt join in one snapshot. Never infer qualification
// from worker exit, event delivery, an earlier revision or a stale candidate.
func (c *Coordinator) describe(ctx context.Context, id string) (report, error) {
	var p report
	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	r, err := c.readRun(ctx, tx, id)
	if err != nil {
		return p, err
	}
	g, err := readGraph(ctx, tx, r.PlanDigest)
	if err != nil {
		return p, err
	}
	p = report{Run: r, Batch: g.Plan.Batch, Host: g.Plan.Host, Estimated: g.Plan.Cost.Estimated, Observed: c.now().UTC(), Supervisor: "unattached"}
	if host, _ := os.Hostname(); p.Host != "local" && p.Host != host {
		p.Supervisor = "awaiting named host"
	}
	if r.Status == RunClosed || r.Status == "cancelled" {
		p.Supervisor = "stopped"
		p.Observed = r.UpdatedAt
	}
	p.Elapsed = int64(p.Observed.Sub(r.CreatedAt).Seconds())
	rows, err := tx.QueryContext(ctx, `SELECT o.order_id,o.revision,o.status,o.attempt,o.generation,o.worker,o.lease_until,o.candidate_sha,o.hold,o.required_milestone,COALESCE(a.receipt_id,''),COALESCE(a.proof_digest,''),COALESCE(a.evidence,'')
 FROM arcane_orders o LEFT JOIN arcane_receipts a ON a.run_id=o.run_id AND a.order_id=o.order_id AND a.order_revision=o.revision AND a.attempt=o.attempt AND a.generation=o.generation
 WHERE o.run_id=? ORDER BY o.order_id`, id)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	proved := map[string]string{}
	for rows.Next() {
		var x orderReport
		var until int64
		var required, evidence string
		if err = rows.Scan(&x.ID, &x.Revision, &x.Status, &x.Attempt, &x.Generation, &x.Worker, &until, &x.Candidate, &x.Reason, &required, &x.Receipt, &x.Proof, &evidence); err != nil {
			return p, err
		}
		var observation struct{ Reason string }
		if evidence != "" && json.Unmarshal([]byte(evidence), &observation) == nil && observation.Reason != "" && x.Reason == "" {
			x.Reason = observation.Reason
		}
		i := len(p.Orders)
		if i >= len(g.Plan.Orders) || g.Plan.Orders[i].ID != x.ID || g.Plan.Orders[i].Revision != x.Revision {
			return p, ErrConflict
		}
		w := g.Plan.Orders[i]
		x.Source, x.Requirements = w.Source, w.Requirements
		if x.Status == "passed" && x.Proof != "" {
			x.Milestone = required
			proved[x.ID] = required
		}
		if until > 0 {
			t := fromMillis(until)
			x.LeaseUntil = &t
			if !t.After(p.Observed) {
				x.Reason = "lease expired, reconciliation required"
			} else {
				// An unexpired lease is coordinator state, not a liveness probe.
				// The worker may have exited while the lease remains durable.
				p.Supervisor = "worker lease unexpired; liveness unknown"
			}
		}
		if x.Reason != "" && x.Status == "ready" {
			x.Status = "held"
		}
		p.Orders = append(p.Orders, x)
	}
	if err = rows.Err(); err != nil {
		return p, err
	}
	if len(p.Orders) != len(g.Plan.Orders) {
		return p, ErrConflict
	}
	for i, w := range g.Plan.Orders {
		x := &p.Orders[i]
		for _, e := range w.After {
			if proved[e.Order] != e.Milestone {
				x.Waiting = append(x.Waiting, e)
			}
		}
		if len(x.Waiting) > 0 && x.Status == "ready" {
			x.Status = "waiting"
			x.Reason = "missing prerequisite proof"
		}
	}
	return p, tx.Commit()
}
