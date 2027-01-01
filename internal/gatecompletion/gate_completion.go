// Package gatecompletion contains the durable Gate completion interface used
// by Arcane Delivery and interactive Pulse adapters.
//
// This file owns the consumer-side Gate completion contract. Gate remains the
// producer of the receipt. No Ledger observation can create or alter a receipt.
package gatecompletion

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const Schema = "legion.gate-completion.v1"

const gateCompletionSchema = Schema

var validTerminalStates = map[string]bool{
	"pass": true, "fail": true, "changed": true, "refused": true,
	"cancelled": true, "interrupted": true, "unknown": true,
}

var ErrWakeUnavailable = errors.New("gate completion: originating chat wake unavailable")

// WakeAdapter is supplied by the authenticated host. This package never
// implements transport or starts a replacement chat.
type WakeAdapter interface {
	WakeExisting(context.Context, Origin, string, RoutedEvent) error
}

type WakeExistingFunc func(context.Context, Origin, string, RoutedEvent) error

func (f WakeExistingFunc) WakeExisting(ctx context.Context, origin Origin, eventID string, notice RoutedEvent) error {
	return f(ctx, origin, eventID, notice)
}

// Origin identifies the chat or automated attempt that submitted a request.
// Interactive origins must be authenticated. A title or timestamp is not an
// origin identity.
type Origin struct {
	Principal     string `json:"principal"`
	SessionID     string `json:"session_id"`
	Host          string `json:"host"`
	Authenticated bool   `json:"authenticated"`
}

type Request struct {
	RequestID      string    `json:"request_id"`
	Origin         Origin    `json:"origin"`
	Repository     string    `json:"repository"`
	Route          string    `json:"route"`
	Target         string    `json:"target"`
	SourceRevision string    `json:"source_revision"`
	SourceTree     string    `json:"source_tree"`
	PlanDigest     string    `json:"plan_digest"`
	PolicyDigest   string    `json:"policy_digest"`
	ArtifactID     string    `json:"artifact_id"`
	RequiredProof  string    `json:"required_proof"`
	CreatedAt      time.Time `json:"created_at"`
}

type Receipt struct {
	EventID          string    `json:"event_id,omitempty"`
	ReceiptID        string    `json:"receipt_id"`
	RequestID        string    `json:"request_id"`
	BuildID          string    `json:"build_id"`
	AttemptID        string    `json:"attempt_id"`
	Repository       string    `json:"repository"`
	Route            string    `json:"route"`
	Target           string    `json:"target"`
	SourceRevision   string    `json:"source_revision"`
	SourceTree       string    `json:"source_tree"`
	PlanDigest       string    `json:"plan_digest"`
	PolicyDigest     string    `json:"policy_digest"`
	ArtifactID       string    `json:"artifact_id"`
	ProofDigest      string    `json:"proof_digest"`
	ReceiptRef       string    `json:"receipt_ref"`
	RawReceiptSHA256 string    `json:"receipt_sha256"`
	Status           string    `json:"status"`
	Reason           string    `json:"reason,omitempty"`
	IssuedAt         time.Time `json:"issued_at"`
	Digest           string    `json:"digest"`
}

type CompletionEvent struct {
	EventID        string    `json:"event_id"`
	RequestID      string    `json:"request_id"`
	ReceiptID      string    `json:"receipt_id"`
	Status         string    `json:"status"`
	Repository     string    `json:"repo"`
	Route          string    `json:"route"`
	SourceRevision string    `json:"source_revision"`
	SourceTree     string    `json:"source_tree"`
	Target         string    `json:"target"`
	BuildID        string    `json:"build_id"`
	AttemptID      string    `json:"attempt_id"`
	ReceiptRef     string    `json:"receipt_ref"`
	ReceiptSHA256  string    `json:"receipt_sha256"`
	CreatedAt      time.Time `json:"created_at"`
}

// RoutedEvent is the interactive projection. The caller hands Payload to
// Pulse. This package never starts a chat or calls a model.
type RoutedEvent struct {
	Event   CompletionEvent `json:"event"`
	Origin  Origin          `json:"origin"`
	Payload Receipt         `json:"receipt"`
}

type Store struct{ DB *sql.DB }

func NewStore(db *sql.DB) (*Store, error) {
	if db == nil {
		return nil, errors.New("gate completion: nil database")
	}
	s := &Store{DB: db}
	if err := s.migrate(context.Background()); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS gate_completion_requests (
 request_id TEXT PRIMARY KEY, principal TEXT NOT NULL, session_id TEXT NOT NULL,
 host TEXT NOT NULL, authenticated INTEGER NOT NULL, repository TEXT NOT NULL, route TEXT NOT NULL,
 target TEXT NOT NULL, source_revision TEXT NOT NULL, source_tree TEXT NOT NULL,
 plan_digest TEXT NOT NULL, policy_digest TEXT NOT NULL, artifact_id TEXT NOT NULL,
 required_proof TEXT NOT NULL, created_at TEXT NOT NULL, state TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS gate_completion_receipts (
 event_id TEXT NOT NULL, receipt_id TEXT PRIMARY KEY, request_id TEXT NOT NULL UNIQUE REFERENCES gate_completion_requests(request_id),
 build_id TEXT NOT NULL, attempt_id TEXT NOT NULL, repository TEXT NOT NULL, route TEXT NOT NULL, target TEXT NOT NULL,
 source_revision TEXT NOT NULL, source_tree TEXT NOT NULL, plan_digest TEXT NOT NULL,
 policy_digest TEXT NOT NULL, artifact_id TEXT NOT NULL, proof_digest TEXT NOT NULL,
 receipt_ref TEXT NOT NULL, receipt_sha256 TEXT NOT NULL,
 status TEXT NOT NULL, reason TEXT NOT NULL, issued_at TEXT NOT NULL, digest TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS gate_completion_events (
 event_id TEXT PRIMARY KEY, request_id TEXT NOT NULL, receipt_id TEXT NOT NULL UNIQUE,
 status TEXT NOT NULL, repository TEXT NOT NULL, route TEXT NOT NULL, target TEXT NOT NULL,
 source_revision TEXT NOT NULL, source_tree TEXT NOT NULL, build_id TEXT NOT NULL,
 attempt_id TEXT NOT NULL, receipt_ref TEXT NOT NULL, receipt_sha256 TEXT NOT NULL,
 created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS gate_completion_deliveries (
 event_id TEXT NOT NULL REFERENCES gate_completion_events(event_id), consumer TEXT NOT NULL,
 delivered_at TEXT NOT NULL, acknowledged_at TEXT, PRIMARY KEY(event_id, consumer)
);
CREATE TABLE IF NOT EXISTS gate_completion_wakes (
 event_id TEXT NOT NULL REFERENCES gate_completion_events(event_id), session_id TEXT NOT NULL,
 delivered_at TEXT NOT NULL, acknowledged_at TEXT, PRIMARY KEY(event_id, session_id)
);`)
	if err != nil {
		return err
	}
	// Earlier scratch revisions created the same tables without producer event
	// identity and routing columns. Keep recovery safe across that upgrade.
	for _, stmt := range []string{
		`ALTER TABLE gate_completion_requests ADD COLUMN route TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_receipts ADD COLUMN event_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_receipts ADD COLUMN route TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_receipts ADD COLUMN receipt_ref TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_receipts ADD COLUMN receipt_sha256 TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_events ADD COLUMN repository TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_events ADD COLUMN route TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_events ADD COLUMN target TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_events ADD COLUMN source_revision TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_events ADD COLUMN source_tree TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_events ADD COLUMN build_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_events ADD COLUMN attempt_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_events ADD COLUMN receipt_ref TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE gate_completion_events ADD COLUMN receipt_sha256 TEXT NOT NULL DEFAULT ''`,
	} {
		if _, alterErr := s.DB.ExecContext(ctx, stmt); alterErr != nil && !strings.Contains(strings.ToLower(alterErr.Error()), "duplicate column") {
			return alterErr
		}
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE gate_completion_receipts SET event_id='evt-'||receipt_id WHERE event_id=''`)
	return err
}

func nonempty(name, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("gate completion: %s is required", name)
	}
	if strings.ContainsAny(value, "\x00\r\n") {
		return fmt.Errorf("gate completion: %s contains control characters", name)
	}
	return nil
}

func validateRequest(r Request) error {
	for n, v := range map[string]string{"request_id": r.RequestID, "principal": r.Origin.Principal, "session_id": r.Origin.SessionID, "host": r.Origin.Host, "repository": r.Repository, "route": r.Route, "target": r.Target, "source_revision": r.SourceRevision, "source_tree": r.SourceTree, "plan_digest": r.PlanDigest, "policy_digest": r.PolicyDigest, "artifact_id": r.ArtifactID, "required_proof": r.RequiredProof} {
		if err := nonempty(n, v); err != nil {
			return err
		}
	}
	if !r.Origin.Authenticated {
		return errors.New("gate completion: origin is not authenticated")
	}
	return nil
}

func (s *Store) Submit(ctx context.Context, r Request) (Request, error) {
	if err := validateRequest(r); err != nil {
		return Request{}, err
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO gate_completion_requests(request_id,principal,session_id,host,authenticated,repository,route,target,source_revision,source_tree,plan_digest,policy_digest,artifact_id,required_proof,created_at,state) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, r.RequestID, r.Origin.Principal, r.Origin.SessionID, r.Origin.Host, r.Origin.Authenticated, r.Repository, r.Route, r.Target, r.SourceRevision, r.SourceTree, r.PlanDigest, r.PolicyDigest, r.ArtifactID, r.RequiredProof, r.CreatedAt.Format(time.RFC3339Nano), "pending")
	if err == nil {
		return r, nil
	}
	var existing Request
	row := s.DB.QueryRowContext(ctx, `SELECT request_id,principal,session_id,host,authenticated,repository,route,target,source_revision,source_tree,plan_digest,policy_digest,artifact_id,required_proof,created_at FROM gate_completion_requests WHERE request_id=?`, r.RequestID)
	if scanErr := scanRequest(row, &existing); scanErr != nil {
		return Request{}, err
	}
	existing.Origin.Authenticated = true
	if requestKey(existing) != requestKey(r) {
		return Request{}, fmt.Errorf("gate completion: request %s already has different binding", r.RequestID)
	}
	return existing, nil
}

func scanRequest(row interface{ Scan(...any) error }, r *Request) error {
	var auth int
	var created string
	err := row.Scan(&r.RequestID, &r.Origin.Principal, &r.Origin.SessionID, &r.Origin.Host, &auth, &r.Repository, &r.Route, &r.Target, &r.SourceRevision, &r.SourceTree, &r.PlanDigest, &r.PolicyDigest, &r.ArtifactID, &r.RequiredProof, &created)
	r.Origin.Authenticated = auth != 0
	r.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return err
}

func requestKey(r Request) string {
	b, _ := json.Marshal(struct {
		O                                                             Origin
		Repo, Route, Target, Rev, Tree, Plan, Policy, Artifact, Proof string
	}{r.Origin, r.Repository, r.Route, r.Target, r.SourceRevision, r.SourceTree, r.PlanDigest, r.PolicyDigest, r.ArtifactID, r.RequiredProof})
	return string(b)
}

func receiptDigest(r Receipt) string {
	b, _ := json.Marshal(struct{ EventID, RequestID, BuildID, AttemptID, Repo, Route, Target, Rev, Tree, Plan, Policy, Artifact, Proof, ReceiptRef, RawReceiptSHA256, Status, Reason string }{r.EventID, r.RequestID, r.BuildID, r.AttemptID, r.Repository, r.Route, r.Target, r.SourceRevision, r.SourceTree, r.PlanDigest, r.PolicyDigest, r.ArtifactID, r.ProofDigest, r.ReceiptRef, r.RawReceiptSHA256, r.Status, r.Reason})
	d := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(d[:])
}

// VerifyRawReceipt verifies the immutable receipt object named by Gate's
// receipt_ref before a host admits its typed terminal projection. The caller
// still supplies the parsed, request-bound fields to RecordTerminal; this
// helper never infers an identity from arbitrary JSON keys.
func VerifyRawReceipt(ref, expectedSHA256 string) ([]byte, error) {
	if err := nonempty("receipt_ref", ref); err != nil {
		return nil, err
	}
	if err := nonempty("receipt_sha256", expectedSHA256); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(ref)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	actual := hex.EncodeToString(sum[:])
	expected := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(expectedSHA256)), "sha256:")
	if actual != expected {
		return nil, fmt.Errorf("gate completion: raw receipt hash mismatch for %s", ref)
	}
	return b, nil
}

func validateReceipt(r Receipt) error {
	for n, v := range map[string]string{"receipt_id": r.ReceiptID, "request_id": r.RequestID, "attempt_id": r.AttemptID, "repository": r.Repository, "route": r.Route, "target": r.Target, "source_revision": r.SourceRevision, "source_tree": r.SourceTree, "plan_digest": r.PlanDigest, "policy_digest": r.PolicyDigest, "artifact_id": r.ArtifactID, "receipt_ref": r.ReceiptRef, "receipt_sha256": r.RawReceiptSHA256, "status": r.Status} {
		if err := nonempty(n, v); err != nil {
			return err
		}
	}
	if !validTerminalStates[r.Status] {
		return fmt.Errorf("gate completion: invalid terminal status %q", r.Status)
	}
	if r.Status == "pass" && strings.TrimSpace(r.ProofDigest) == "" {
		return errors.New("gate completion: passing receipt requires proof_digest")
	}
	return nil
}

// RecordTerminal atomically persists the authoritative receipt and its event.
// Repeating an identical terminal result is idempotent. A conflicting result
// for the same request is rejected.
func (s *Store) RecordTerminal(ctx context.Context, r Receipt) (Receipt, CompletionEvent, error) {
	if err := validateReceipt(r); err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	if r.IssuedAt.IsZero() {
		r.IssuedAt = time.Now().UTC()
	}
	if r.EventID == "" {
		r.EventID = "evt-" + r.ReceiptID
	}
	r.Digest = receiptDigest(r)
	var req Request
	row := s.DB.QueryRowContext(ctx, `SELECT request_id,principal,session_id,host,authenticated,repository,route,target,source_revision,source_tree,plan_digest,policy_digest,artifact_id,required_proof,created_at FROM gate_completion_requests WHERE request_id=?`, r.RequestID)
	if err := scanRequest(row, &req); err != nil {
		return Receipt{}, CompletionEvent{}, fmt.Errorf("gate completion: unknown request %s", r.RequestID)
	}
	if req.Repository != r.Repository || req.Route != r.Route || req.Target != r.Target || req.SourceRevision != r.SourceRevision || req.SourceTree != r.SourceTree || req.PlanDigest != r.PlanDigest || req.PolicyDigest != r.PolicyDigest || req.ArtifactID != r.ArtifactID {
		return Receipt{}, CompletionEvent{}, errors.New("gate completion: receipt binding differs from request")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	defer tx.Rollback()
	var old Receipt
	row = tx.QueryRowContext(ctx, `SELECT event_id,receipt_id,request_id,build_id,attempt_id,repository,route,target,source_revision,source_tree,plan_digest,policy_digest,artifact_id,proof_digest,receipt_ref,receipt_sha256,status,reason,issued_at,digest FROM gate_completion_receipts WHERE request_id=?`, r.RequestID)
	if err := scanReceipt(row, &old); err == nil {
		if old.Digest != r.Digest {
			return Receipt{}, CompletionEvent{}, errors.New("gate completion: conflicting terminal receipt")
		}
		ev, err := eventFor(ctx, tx, old)
		return old, ev, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO gate_completion_receipts(event_id,receipt_id,request_id,build_id,attempt_id,repository,route,target,source_revision,source_tree,plan_digest,policy_digest,artifact_id,proof_digest,receipt_ref,receipt_sha256,status,reason,issued_at,digest) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, r.EventID, r.ReceiptID, r.RequestID, r.BuildID, r.AttemptID, r.Repository, r.Route, r.Target, r.SourceRevision, r.SourceTree, r.PlanDigest, r.PolicyDigest, r.ArtifactID, r.ProofDigest, r.ReceiptRef, r.RawReceiptSHA256, r.Status, r.Reason, r.IssuedAt.Format(time.RFC3339Nano), r.Digest); err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	e := CompletionEvent{EventID: r.EventID, RequestID: r.RequestID, ReceiptID: r.ReceiptID, Status: r.Status, Repository: r.Repository, Route: r.Route, SourceRevision: r.SourceRevision, SourceTree: r.SourceTree, Target: r.Target, BuildID: r.BuildID, AttemptID: r.AttemptID, ReceiptRef: r.ReceiptRef, ReceiptSHA256: r.RawReceiptSHA256, CreatedAt: r.IssuedAt}
	if _, err = tx.ExecContext(ctx, `INSERT INTO gate_completion_events(event_id,request_id,receipt_id,status,repository,route,target,source_revision,source_tree,build_id,attempt_id,receipt_ref,receipt_sha256,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, e.EventID, e.RequestID, e.ReceiptID, e.Status, e.Repository, e.Route, e.Target, e.SourceRevision, e.SourceTree, e.BuildID, e.AttemptID, e.ReceiptRef, e.ReceiptSHA256, e.CreatedAt.Format(time.RFC3339Nano)); err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	if err = tx.Commit(); err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	return r, e, nil
}

// RecordTerminalVerified admits a terminal receipt only after reading back
// the referenced raw Gate receipt and matching its SHA-256. Use this for a
// local hosted-recovery adapter; remote object stores must perform equivalent
// authenticated read-back before calling RecordTerminal.
func (s *Store) RecordTerminalVerified(ctx context.Context, r Receipt) (Receipt, CompletionEvent, error) {
	if _, err := VerifyRawReceipt(r.ReceiptRef, r.RawReceiptSHA256); err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	return s.RecordTerminal(ctx, r)
}

func scanReceipt(row interface{ Scan(...any) error }, r *Receipt) error {
	var t string
	err := row.Scan(&r.EventID, &r.ReceiptID, &r.RequestID, &r.BuildID, &r.AttemptID, &r.Repository, &r.Route, &r.Target, &r.SourceRevision, &r.SourceTree, &r.PlanDigest, &r.PolicyDigest, &r.ArtifactID, &r.ProofDigest, &r.ReceiptRef, &r.RawReceiptSHA256, &r.Status, &r.Reason, &t, &r.Digest)
	r.IssuedAt, _ = time.Parse(time.RFC3339Nano, t)
	return err
}
func eventFor(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, r Receipt) (CompletionEvent, error) {
	var e CompletionEvent
	var t string
	err := q.QueryRowContext(ctx, `SELECT event_id,request_id,receipt_id,status,repository,route,target,source_revision,source_tree,build_id,attempt_id,receipt_ref,receipt_sha256,created_at FROM gate_completion_events WHERE receipt_id=?`, r.ReceiptID).Scan(&e.EventID, &e.RequestID, &e.ReceiptID, &e.Status, &e.Repository, &e.Route, &e.Target, &e.SourceRevision, &e.SourceTree, &e.BuildID, &e.AttemptID, &e.ReceiptRef, &e.ReceiptSHA256, &t)
	e.CreatedAt, _ = time.Parse(time.RFC3339Nano, t)
	if err == nil && !eventMatchesReceipt(e, r) {
		return CompletionEvent{}, errors.New("gate completion: event binding does not verify")
	}
	return e, err
}

func eventMatchesReceipt(e CompletionEvent, r Receipt) bool {
	return e.EventID == r.EventID && e.RequestID == r.RequestID && e.ReceiptID == r.ReceiptID && e.Status == r.Status &&
		e.Repository == r.Repository && e.Route == r.Route && e.Target == r.Target &&
		e.SourceRevision == r.SourceRevision && e.SourceTree == r.SourceTree &&
		e.BuildID == r.BuildID && e.AttemptID == r.AttemptID && e.ReceiptRef == r.ReceiptRef &&
		e.ReceiptSHA256 == r.RawReceiptSHA256
}

// Events returns durable events not yet acknowledged by consumer. Events are
// retained forever by this layer so disconnected chats can replay them.
func (s *Store) Events(ctx context.Context, consumer string, limit int) ([]CompletionEvent, error) {
	if err := validateConsumer(consumer); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	query := `SELECT e.event_id,e.request_id,e.receipt_id,e.status,e.repository,e.route,e.target,e.source_revision,e.source_tree,e.build_id,e.attempt_id,e.receipt_ref,e.receipt_sha256,e.created_at FROM gate_completion_events e JOIN gate_completion_requests q ON q.request_id=e.request_id LEFT JOIN gate_completion_deliveries d ON d.event_id=e.event_id AND d.consumer=? WHERE d.acknowledged_at IS NULL AND q.authenticated=1 AND q.session_id=? ORDER BY e.created_at,e.event_id LIMIT ?`
	args := []any{consumer, strings.TrimPrefix(consumer, "pulse:"), limit}
	if consumer == "arcane:delivery" {
		query = `SELECT e.event_id,e.request_id,e.receipt_id,e.status,e.repository,e.route,e.target,e.source_revision,e.source_tree,e.build_id,e.attempt_id,e.receipt_ref,e.receipt_sha256,e.created_at FROM gate_completion_events e LEFT JOIN gate_completion_deliveries d ON d.event_id=e.event_id AND d.consumer=? WHERE d.acknowledged_at IS NULL ORDER BY e.created_at,e.event_id LIMIT ?`
		args = []any{consumer, limit}
	}
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CompletionEvent
	for rows.Next() {
		var e CompletionEvent
		var t string
		if err := rows.Scan(&e.EventID, &e.RequestID, &e.ReceiptID, &e.Status, &e.Repository, &e.Route, &e.Target, &e.SourceRevision, &e.SourceTree, &e.BuildID, &e.AttemptID, &e.ReceiptRef, &e.ReceiptSHA256, &t); err != nil {
			return nil, err
		}
		e.CreatedAt, _ = time.Parse(time.RFC3339Nano, t)
		out = append(out, e)
	}
	return out, rows.Err()
}
func (s *Store) Receipt(ctx context.Context, id string) (Receipt, error) {
	var r Receipt
	var t string
	err := s.DB.QueryRowContext(ctx, `SELECT event_id,receipt_id,request_id,build_id,attempt_id,repository,route,target,source_revision,source_tree,plan_digest,policy_digest,artifact_id,proof_digest,receipt_ref,receipt_sha256,status,reason,issued_at,digest FROM gate_completion_receipts WHERE receipt_id=?`, id).Scan(&r.EventID, &r.ReceiptID, &r.RequestID, &r.BuildID, &r.AttemptID, &r.Repository, &r.Route, &r.Target, &r.SourceRevision, &r.SourceTree, &r.PlanDigest, &r.PolicyDigest, &r.ArtifactID, &r.ProofDigest, &r.ReceiptRef, &r.RawReceiptSHA256, &r.Status, &r.Reason, &t, &r.Digest)
	r.IssuedAt, _ = time.Parse(time.RFC3339Nano, t)
	return r, err
}

// VerifiedReceipt recovers a receipt only when its content digest and request
// binding still match the durable records. It does not treat a pass as proof
// of qualification; Gate's proof and the caller's policy remain authoritative.
func (s *Store) VerifiedReceipt(ctx context.Context, id string) (Receipt, error) {
	r, err := s.Receipt(ctx, id)
	if err != nil {
		return Receipt{}, err
	}
	if err := validateReceipt(r); err != nil {
		return Receipt{}, err
	}
	if r.Digest == "" || r.Digest != receiptDigest(r) {
		return Receipt{}, errors.New("gate completion: receipt digest does not verify")
	}
	var req Request
	row := s.DB.QueryRowContext(ctx, `SELECT request_id,principal,session_id,host,authenticated,repository,route,target,source_revision,source_tree,plan_digest,policy_digest,artifact_id,required_proof,created_at FROM gate_completion_requests WHERE request_id=?`, r.RequestID)
	if err := scanRequest(row, &req); err != nil {
		return Receipt{}, errors.New("gate completion: receipt request is missing")
	}
	if !req.Origin.Authenticated || req.Repository != r.Repository || req.Route != r.Route || req.Target != r.Target || req.SourceRevision != r.SourceRevision || req.SourceTree != r.SourceTree || req.PlanDigest != r.PlanDigest || req.PolicyDigest != r.PolicyDigest || req.ArtifactID != r.ArtifactID {
		return Receipt{}, errors.New("gate completion: receipt binding does not verify")
	}
	return r, nil
}
func (s *Store) Ack(ctx context.Context, consumer, eventID string) error {
	if err := validateConsumer(consumer); err != nil {
		return err
	}
	if err := nonempty("event_id", eventID); err != nil {
		return err
	}
	var exists int
	if err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM gate_completion_events WHERE event_id=?`, eventID).Scan(&exists); err != nil {
		return fmt.Errorf("gate completion: unknown event %s", eventID)
	}
	if err := s.authorizeConsumerEvent(ctx, consumer, eventID); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.DB.ExecContext(ctx, `INSERT INTO gate_completion_deliveries(event_id,consumer,delivered_at,acknowledged_at) VALUES(?,?,?,?) ON CONFLICT(event_id,consumer) DO UPDATE SET acknowledged_at=excluded.acknowledged_at`, eventID, consumer, now, now)
	return err
}

func validateConsumer(consumer string) error {
	if consumer == "arcane:delivery" {
		return nil
	}
	if strings.HasPrefix(consumer, "pulse:") {
		return nonempty("consumer", strings.TrimPrefix(consumer, "pulse:"))
	}
	return errors.New("gate completion: consumer must be arcane:delivery or pulse:<session>")
}

func (s *Store) authorizeConsumerEvent(ctx context.Context, consumer, eventID string) error {
	if consumer == "arcane:delivery" {
		return nil
	}
	var session string
	var authenticated int
	err := s.DB.QueryRowContext(ctx, `SELECT q.session_id,q.authenticated FROM gate_completion_events e JOIN gate_completion_requests q ON q.request_id=e.request_id WHERE e.event_id=?`, eventID).Scan(&session, &authenticated)
	if err != nil || authenticated == 0 || "pulse:"+session != consumer {
		return errors.New("gate completion: consumer is not the originating authenticated session")
	}
	return nil
}

// WakeExisting invokes a host-provided wake adapter only after a fresh
// request/receipt/event readback. The adapter must treat eventID as its
// idempotency key. Offline or unknown adapters return an error and the event
// remains replayable; no real transport is implemented here.
func (s *Store) WakeExisting(ctx context.Context, origin Origin, eventID string, notice RoutedEvent, wake WakeAdapter) error {
	if wake == nil {
		return ErrWakeUnavailable
	}
	if !origin.Authenticated || strings.TrimSpace(origin.SessionID) == "" {
		return errors.New("gate completion: wake origin is not authenticated")
	}
	routed, err := s.RouteInteractive(ctx, "pulse:"+origin.SessionID, eventID)
	if err != nil {
		return err
	}
	if routed.Origin != origin || routed.Event.EventID != notice.Event.EventID || routed.Payload.Digest != notice.Payload.Digest {
		return errors.New("gate completion: wake notice failed readback verification")
	}
	var acknowledged sql.NullString
	err = s.DB.QueryRowContext(ctx, `SELECT acknowledged_at FROM gate_completion_wakes WHERE event_id=? AND session_id=?`, eventID, origin.SessionID).Scan(&acknowledged)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && acknowledged.Valid && acknowledged.String != "" {
		return nil
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO gate_completion_wakes(event_id,session_id,delivered_at,acknowledged_at) VALUES(?,?,?,NULL) ON CONFLICT(event_id,session_id) DO UPDATE SET delivered_at=excluded.delivered_at`, eventID, origin.SessionID, now)
	if err != nil {
		return err
	}
	if err := wake.WakeExisting(ctx, origin, eventID, routed); err != nil {
		return err
	}
	if err := s.Ack(ctx, "pulse:"+origin.SessionID, eventID); err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE gate_completion_wakes SET acknowledged_at=? WHERE event_id=? AND session_id=?`, now, eventID, origin.SessionID)
	return err
}

// RouteInteractive creates the authorized Pulse projection. It does not send
// or wake anything. Callers acknowledge only after Pulse accepts the payload.
func (s *Store) RouteInteractive(ctx context.Context, consumer, eventID string) (RoutedEvent, error) {
	if !strings.HasPrefix(consumer, "pulse:") {
		return RoutedEvent{}, errors.New("gate completion: interactive consumer must be pulse:<session>")
	}
	var e CompletionEvent
	var t string
	if err := s.DB.QueryRowContext(ctx, `SELECT event_id,request_id,receipt_id,status,repository,route,target,source_revision,source_tree,build_id,attempt_id,receipt_ref,receipt_sha256,created_at FROM gate_completion_events WHERE event_id=?`, eventID).Scan(&e.EventID, &e.RequestID, &e.ReceiptID, &e.Status, &e.Repository, &e.Route, &e.Target, &e.SourceRevision, &e.SourceTree, &e.BuildID, &e.AttemptID, &e.ReceiptRef, &e.ReceiptSHA256, &t); err != nil {
		return RoutedEvent{}, err
	}
	e.CreatedAt, _ = time.Parse(time.RFC3339Nano, t)
	r, err := s.VerifiedReceipt(ctx, e.ReceiptID)
	if err != nil {
		return RoutedEvent{}, err
	}
	if !eventMatchesReceipt(e, r) {
		return RoutedEvent{}, errors.New("gate completion: event binding does not verify")
	}
	var o Origin
	var auth int
	err = s.DB.QueryRowContext(ctx, `SELECT principal,session_id,host,authenticated FROM gate_completion_requests WHERE request_id=?`, r.RequestID).Scan(&o.Principal, &o.SessionID, &o.Host, &auth)
	o.Authenticated = auth != 0
	if err != nil || !o.Authenticated || "pulse:"+o.SessionID != consumer {
		return RoutedEvent{}, errors.New("gate completion: origin does not authorize this consumer")
	}
	return RoutedEvent{Event: e, Origin: o, Payload: r}, nil
}
