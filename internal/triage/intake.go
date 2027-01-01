package triage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/Orthic-Labs/legion/internal/workorder"
)

// These tables extend the existing manifest.db. They do not change the frozen
// legacy run, issue items, execution scheduler, or provider apply path.
const intakeSchema = `
CREATE TABLE IF NOT EXISTS intake_events (
 id TEXT PRIMARY KEY, scope TEXT NOT NULL, subject TEXT NOT NULL, family TEXT NOT NULL,
 revision INTEGER NOT NULL, content_digest TEXT NOT NULL, policy_digest TEXT NOT NULL,
 source_digest TEXT NOT NULL, recorded_ms INTEGER NOT NULL, status TEXT NOT NULL,
 reason TEXT NOT NULL, admitted INTEGER NOT NULL CHECK(admitted IN (0,1)), packet TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS intake_events_scope_time ON intake_events(scope, recorded_ms);
CREATE INDEX IF NOT EXISTS intake_events_family ON intake_events(family, admitted, recorded_ms);
CREATE TABLE IF NOT EXISTS intake_heads (
 subject TEXT PRIMARY KEY, revision INTEGER NOT NULL, id TEXT NOT NULL REFERENCES intake_events(id)
);
CREATE TABLE IF NOT EXISTS intake_deliveries (
 scope TEXT NOT NULL, sequence INTEGER NOT NULL, id TEXT NOT NULL REFERENCES intake_events(id),
 envelope TEXT NOT NULL, recorded_ms INTEGER NOT NULL, PRIMARY KEY(scope, sequence)
);
CREATE INDEX IF NOT EXISTS intake_deliveries_scope_time ON intake_deliveries(scope, recorded_ms);
CREATE TABLE IF NOT EXISTS intake_cursors (
 scope TEXT PRIMARY KEY, sequence INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS intake_cursor_settlements (
 scope TEXT NOT NULL, sequence INTEGER NOT NULL, id TEXT NOT NULL REFERENCES intake_events(id),
 envelope TEXT NOT NULL, receipt_digest TEXT NOT NULL, recorded_ms INTEGER NOT NULL,
 PRIMARY KEY(scope, sequence)
);
CREATE TABLE IF NOT EXISTS intake_findings (
 event_id TEXT PRIMARY KEY REFERENCES intake_events(id), receipt_digest TEXT NOT NULL,
 source_digest TEXT NOT NULL, result TEXT NOT NULL, recorded_ms INTEGER NOT NULL
);`

// No public decoder/CLI or live constructor admits a verified source. The
// in-process adapter must first authenticate its transport and check the exact
// source receipt, immutable provider IDs, classification and approved policy.
// The bounded local core and synthetic fixtures below cannot prove that adapter.
const (
	intakeGitHub     = "github"
	intakeGate       = "gate"
	intakeCandidate  = "candidate"
	intakeHeld       = "held"
	intakeSuperseded = "superseded"
)

var (
	intakeProviderID = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
	intakeToken      = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,128}$`)
	intakeRepo       = regexp.MustCompile(`^[a-z0-9_.-]{1,100}/[a-z0-9_.-]{1,100}$`)
	intakeHash       = regexp.MustCompile(`^[0-9a-f]{64}$`)
	intakeRevision   = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	errIntakeRefused = errors.New("triage: intake authority, identity, quota or continuity refused")
)

// Metric mode selects the approved deterministic condition; quantities use
// integer milliseconds or counts. MaxBound prevents overflow in relative
// comparisons, not a threshold. A cache miss is a separate measured condition.
const intakeMaxBound int64 = 1_000_000_000_000

type intakeThreshold struct {
	Metric              string
	Mode                string // queue, slowdown, cache, failure
	CohortDigest        string
	Units               string
	MinimumSamples      int64
	Absolute            int64
	Extra               int64
	RelativeBasisPoints int64
}
type intakePolicy struct {
	Adapter         string
	Source          string
	RepoID          string
	Repo            string
	Target          string
	Version         string
	AuthorityDigest string
	WindowMS        int64
	CooldownMS      int64
	MaxAgeMS        int64
	MaxEvents       int64
	MaxCandidates   int64
	Threshold       *intakeThreshold
}

func intakeDigest(v any) string { b, _ := json.Marshal(v); return digestText(string(b)) }
func (p intakePolicy) valid() bool {
	return intakeToken.MatchString(p.Adapter) && intakeProviderID.MatchString(p.RepoID) && intakeRepo.MatchString(p.Repo) && intakeToken.MatchString(p.Target) && intakeToken.MatchString(p.Version) && intakeHash.MatchString(p.AuthorityDigest) &&
		(p.Source == intakeGitHub && p.Threshold == nil || p.Source == intakeGate && p.Threshold != nil && p.Threshold.valid()) && p.WindowMS > 0 && p.WindowMS <= int64((30*24*time.Hour)/time.Millisecond) && p.CooldownMS >= 0 && p.CooldownMS <= p.WindowMS && p.MaxAgeMS > 0 && p.MaxAgeMS <= int64((30*24*time.Hour)/time.Millisecond) && p.MaxEvents > 0 && p.MaxEvents <= 10000 && p.MaxCandidates > 0 && p.MaxCandidates <= p.MaxEvents
}
func (p intakeThreshold) valid() bool {
	if !intakeToken.MatchString(p.Metric) || !intakeHash.MatchString(p.CohortDigest) || p.MinimumSamples < 1 || p.MinimumSamples > 100000 || p.Absolute < 0 || p.Absolute > intakeMaxBound || p.Extra < 0 || p.Extra > intakeMaxBound || p.RelativeBasisPoints < 0 || p.RelativeBasisPoints > 1000000 {
		return false
	}
	switch p.Mode {
	case "queue":
		return p.Units == "ms" && p.Absolute > 0
	case "slowdown":
		return p.Units == "ms" && p.Absolute > 0 && p.Extra > 0 && p.RelativeBasisPoints > 10000
	case "cache":
		return p.Units == "count"
	case "failure":
		return p.Units == "count" && p.Absolute > 0
	}
	return false
}

type intakeIssue struct {
	Number              int64
	ContentDigest       string
	Public, PullRequest bool
	// Maintainer-verified classification is from the verified receiver, never a
	// report-supplied flag or label. Unclassified/sensitive events must be held.
	Classification string // benign, sensitive, unknown
}
type intakeAnomaly struct {
	Metric, CohortDigest, Units     string
	ReceiptID, ReceiptDigest        string
	Workspace, Commit, Tree         string
	WindowStartMS, WindowEndMS      int64
	Observed, Baseline, SampleCount *int64
	Status                          string
	// The receiving verifier binds both complete effective compiler unit/input
	// identities from the canonical measured receipts; equality is meaningful
	// only when those inputs are observed, not guessed from crate names.
	ExpectedInputDigest, ObservedInputDigest string
	ExpectedReuse, ActualMiss                *bool
}
type verifiedIntake struct {
	Adapter, Source, RepoID, Repo string
	PolicyDigest                  string
	Sequence, Revision, EventMS   int64
	Issue                         *intakeIssue
	Anomaly                       *intakeAnomaly
}

// IntakePacket has no text, command, write scope, URL, credentials or model
// authority. It is a read-only investigation descriptor, not a frozen plan.
// The current V5 scratch runner deliberately refuses the investigation method.
type intakePacket struct {
	ID, Subject, SourceDigest, InputDigest, PolicyDigest, Repo, RepoID, Target, Method, Role string
	EventMS                                                                                  int64
	Source, Adapter, Classification                                                          string
	Policy                                                                                   intakePolicy
	Measurement                                                                              *intakeAnomaly `json:",omitempty"`
	Revision                                                                                 int64
	IssueNumber                                                                              int64  `json:",omitempty"`
	Metric, ReceiptID                                                                        string `json:",omitempty"`
	ExecutionHold                                                                            string
}
type intakeResult struct {
	Packet         intakePacket
	Status, Reason string
	Duplicate      bool
}

func boundedInt(v *int64) bool { return v != nil && *v >= 0 && *v <= intakeMaxBound }
func (p intakeThreshold) classify(a intakeAnomaly) string {
	if a.Metric != p.Metric || a.CohortDigest != p.CohortDigest || a.Units != p.Units {
		return "unmatched_cohort"
	}
	if !boundedInt(a.Observed) || !boundedInt(a.Baseline) || !boundedInt(a.SampleCount) || *a.SampleCount < p.MinimumSamples {
		return "insufficient_measurement"
	}
	// Explicit measured status; no caller-provided "anomalous" flag, and no
	// missing/unknown status interpreted as success or confirmed failure.
	if a.Status != "pass" && a.Status != "fail" && a.Status != "cancelled" && a.Status != "timeout" {
		return "unknown_outcome"
	}
	switch p.Mode {
	case "queue":
		if *a.Observed >= p.Absolute {
			return ""
		}
	case "slowdown":
		if *a.Observed >= p.Absolute && *a.Observed-*a.Baseline > p.Extra && *a.Observed*10000 > *a.Baseline*p.RelativeBasisPoints {
			return ""
		}
	case "cache":
		if !intakeHash.MatchString(a.ExpectedInputDigest) || !intakeHash.MatchString(a.ObservedInputDigest) || a.ExpectedReuse == nil || a.ActualMiss == nil {
			return "unknown_compiler_identity"
		}
		if a.ExpectedInputDigest == a.ObservedInputDigest && *a.ExpectedReuse && *a.ActualMiss {
			return ""
		}
	case "failure":
		if a.Status == "fail" && *a.Observed >= p.Absolute {
			return ""
		}
	}
	return "threshold_not_met"
}

// prepareIntake accepts only finite, tightly shaped verified records. Actual
// authenticating GitHub/Gate adapters remain held; no model text is processed.
func prepareIntake(p intakePolicy, e verifiedIntake, now int64) (intakePacket, string, string, string, error) {
	var out intakePacket
	if !p.valid() || now <= 0 || e.Sequence <= 0 || e.Revision <= 0 || e.EventMS <= 0 || e.EventMS > now || e.Adapter != p.Adapter || e.Source != p.Source || e.RepoID != p.RepoID || e.Repo != p.Repo || e.PolicyDigest != intakeDigest(p) {
		return out, "", "", "", errIntakeRefused
	}
	scope := intakeDigest([]string{e.Adapter, e.Source, e.RepoID})
	reason := ""
	family, subject, content, sourceDigest := "", "", "", ""
	method := "triage"
	switch e.Source {
	case intakeGitHub:
		if e.Issue == nil || e.Anomaly != nil || e.Issue.Number <= 0 || !intakeHash.MatchString(e.Issue.ContentDigest) || !e.Issue.Public || e.Issue.PullRequest || (e.Issue.Classification != "benign" && e.Issue.Classification != "sensitive" && e.Issue.Classification != "unknown") {
			return out, "", "", "", errIntakeRefused
		}
		i := e.Issue
		subject = intakeDigest([]any{scope, i.Number})
		family = subject
		content = intakeDigest(i)
		sourceDigest = i.ContentDigest
		out.IssueNumber = i.Number
		out.Classification = i.Classification
		if i.Classification != "benign" {
			reason = "maintainer_review"
		}
	case intakeGate:
		if e.Issue != nil || e.Anomaly == nil {
			return out, "", "", "", errIntakeRefused
		}
		a := e.Anomaly
		method = "debug"
		if !intakeToken.MatchString(a.Metric) || !intakeHash.MatchString(a.CohortDigest) || !intakeToken.MatchString(a.ReceiptID) || !intakeHash.MatchString(a.ReceiptDigest) || !intakeToken.MatchString(a.Workspace) || !intakeRevision.MatchString(a.Commit) || !intakeRevision.MatchString(a.Tree) || !intakeToken.MatchString(a.Status) || !intakeToken.MatchString(a.Units) || (a.ExpectedInputDigest != "" && !intakeHash.MatchString(a.ExpectedInputDigest)) || (a.ObservedInputDigest != "" && !intakeHash.MatchString(a.ObservedInputDigest)) || a.WindowStartMS <= 0 || a.WindowEndMS <= a.WindowStartMS || a.WindowEndMS > e.EventMS || a.WindowEndMS-a.WindowStartMS > p.WindowMS {
			return out, "", "", "", errIntakeRefused
		}
		family = intakeDigest([]string{scope, a.Metric, a.CohortDigest})
		subject = intakeDigest([]any{family, a.WindowStartMS, a.WindowEndMS})
		content = intakeDigest(a)
		sourceDigest = a.ReceiptDigest
		out.Metric = a.Metric
		out.ReceiptID = a.ReceiptID
		for _, v := range []*int64{a.Observed, a.Baseline, a.SampleCount} {
			if v != nil && !boundedInt(v) {
				return out, "", "", "", errIntakeRefused
			}
		}
		out.Measurement = a
		reason = p.Threshold.classify(*a)
	default:
		return out, "", "", "", errIntakeRefused
	}
	out.ID = intakeDigest([]any{subject, e.Revision, content})
	out.Subject = subject
	out.SourceDigest = sourceDigest
	out.InputDigest = content
	out.EventMS = e.EventMS
	out.PolicyDigest = e.PolicyDigest
	out.Policy = p
	out.Source = e.Source
	out.Adapter = e.Adapter
	out.Repo = e.Repo
	out.RepoID = e.RepoID
	out.Target = p.Target
	out.Method = method
	out.Role = "scout"
	out.Revision = e.Revision
	out.ExecutionHold = workorder.ScratchAdmissionProblem(workorder.Order{Method: workorder.Method{Type: "investigation", InputHash: out.ID}})
	return out, scope, family, reason, nil
}

// admitIntake writes only the existing manifest. Every observed event and
// verified delivery keeps its immutable binding; source identity or cursor
// failure cannot advance it. The caller supplies trusted receiver time.
func (s *Store) admitIntake(ctx context.Context, p intakePolicy, e verifiedIntake, now int64) (intakeResult, error) {
	var result intakeResult
	packet, scope, family, reason, err := prepareIntake(p, e, now)
	if err != nil {
		return result, err
	}
	envelope := intakeDigest(e)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	read := func(id string) (intakeResult, error) {
		var r intakeResult
		var raw string
		err := tx.QueryRowContext(ctx, `SELECT packet,status,reason FROM intake_events WHERE id=?`, id).Scan(&raw, &r.Status, &r.Reason)
		if err == nil {
			err = json.Unmarshal([]byte(raw), &r.Packet)
		}
		return r, err
	}
	var deliveryID, priorEnvelope string
	err = tx.QueryRowContext(ctx, `SELECT id,envelope FROM intake_deliveries WHERE scope=? AND sequence=?`, scope, e.Sequence).Scan(&deliveryID, &priorEnvelope)
	if err == nil {
		if deliveryID != packet.ID || priorEnvelope != envelope {
			return result, errIntakeRefused
		}
		result, err = read(deliveryID)
		if err == nil {
			result.Duplicate = true
			err = tx.Commit()
		}
		return result, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	var cursor int64
	err = tx.QueryRowContext(ctx, `SELECT sequence FROM intake_cursors WHERE scope=?`, scope).Scan(&cursor)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	if e.Sequence != cursor+1 {
		return result, errIntakeRefused
	}
	var events int64
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM intake_deliveries WHERE scope=? AND recorded_ms>?`, scope, now-p.WindowMS).Scan(&events); err != nil {
		return result, err
	}
	if events >= p.MaxEvents {
		return result, errIntakeRefused
	}
	recordDelivery := func(settle bool) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO intake_deliveries VALUES(?,?,?,?,?)`, scope, e.Sequence, packet.ID, envelope, now); err != nil {
			return err
		}
		if settle {
			_, err := tx.ExecContext(ctx, `INSERT INTO intake_cursors VALUES(?,?) ON CONFLICT(scope) DO UPDATE SET sequence=excluded.sequence`, scope, e.Sequence)
			return err
		}
		return nil
	}
	if existing, err := read(packet.ID); err == nil {
		// A changed classification or policy cannot launder an immutable report.
		if intakeDigest(existing.Packet) != intakeDigest(packet) {
			return result, errIntakeRefused
		}
		if err = recordDelivery(existing.Reason != "stale_revision" && existing.Reason != "conflicting_revision"); err != nil {
			return result, err
		}
		existing.Duplicate = true
		return existing, tx.Commit()
	} else if !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	if now-e.EventMS > p.MaxAgeMS {
		return result, errIntakeRefused
	}
	var head string
	var revision int64
	err = tx.QueryRowContext(ctx, `SELECT id,revision FROM intake_heads WHERE subject=?`, packet.Subject).Scan(&head, &revision)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	settle := true
	if head != "" && e.Revision <= revision {
		settle = false
		if e.Revision == revision {
			reason = "conflicting_revision"
		} else {
			reason = "stale_revision"
		}
	}
	var admitted int64
	if reason == "" {
		var n int64
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM intake_events WHERE scope=? AND admitted=1 AND recorded_ms>?`, scope, now-p.WindowMS).Scan(&n); err != nil {
			return result, err
		}
		if n >= p.MaxCandidates {
			reason = "admission_budget"
		}
	}
	if reason == "" {
		var n int64
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM intake_events WHERE family=? AND admitted=1 AND (recorded_ms>? OR (status='candidate' AND subject<>?))`, family, now-p.CooldownMS, packet.Subject).Scan(&n); err != nil {
			return result, err
		}
		if n > 0 {
			reason = "cooldown_or_open_investigation"
		}
	}
	status := intakeHeld
	if reason == "" {
		status = intakeCandidate
		admitted = 1
	}
	raw, _ := json.Marshal(packet)
	if _, err := tx.ExecContext(ctx, `INSERT INTO intake_events(id,scope,subject,family,revision,content_digest,policy_digest,source_digest,recorded_ms,status,reason,admitted,packet) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, packet.ID, scope, packet.Subject, family, e.Revision, packet.InputDigest, packet.PolicyDigest, packet.SourceDigest, now, status, reason, admitted, string(raw)); err != nil {
		return result, err
	}
	if settle {
		if head != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE intake_events SET status='superseded' WHERE id=? AND status='candidate'`, head); err != nil {
				return result, err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO intake_heads VALUES(?,?,?) ON CONFLICT(subject) DO UPDATE SET revision=excluded.revision,id=excluded.id`, packet.Subject, e.Revision, packet.ID); err != nil {
			return result, err
		}
	}
	if err := recordDelivery(settle); err != nil {
		return result, err
	}
	result = intakeResult{Packet: packet, Status: status, Reason: reason}
	return result, tx.Commit()
}

// A genuinely stale or same-version conflicting new delivery stops that source
// scope. Only an independently verified continuity receipt can acknowledge this
// exact quarantined delivery, not replace its contents or grant work authority.
// The live receiver is not wired. Exact replay is idempotent after recovery.
type verifiedIntakeContinuity struct {
	Adapter, Source, RepoID, PolicyDigest, EventID, EnvelopeDigest, ReceiptDigest string
	Sequence                                                                      int64
}

func (s *Store) settleIntakeCursor(ctx context.Context, p intakePolicy, v verifiedIntakeContinuity, now int64) error {
	if !p.valid() || v.Adapter != p.Adapter || v.Source != p.Source || v.RepoID != p.RepoID || v.PolicyDigest != intakeDigest(p) || !intakeHash.MatchString(v.EventID) || !intakeHash.MatchString(v.EnvelopeDigest) || !intakeHash.MatchString(v.ReceiptDigest) || v.Sequence <= 0 || now <= 0 {
		return errIntakeRefused
	}
	scope := intakeDigest([]string{p.Adapter, p.Source, p.RepoID})
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var eventID, envelope, proof string
	err = tx.QueryRowContext(ctx, `SELECT id,envelope,receipt_digest FROM intake_cursor_settlements WHERE scope=? AND sequence=?`, scope, v.Sequence).Scan(&eventID, &envelope, &proof)
	if err == nil {
		if eventID != v.EventID || envelope != v.EnvelopeDigest || proof != v.ReceiptDigest {
			return errIntakeRefused
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var status, reason, policy string
	var recorded int64
	err = tx.QueryRowContext(ctx, `SELECT d.id,d.envelope,e.status,e.reason,e.policy_digest,d.recorded_ms FROM intake_deliveries d JOIN intake_events e ON e.id=d.id WHERE d.scope=? AND d.sequence=?`, scope, v.Sequence).Scan(&eventID, &envelope, &status, &reason, &policy, &recorded)
	if err != nil {
		return err
	}
	if eventID != v.EventID || envelope != v.EnvelopeDigest || status != intakeHeld || (reason != "stale_revision" && reason != "conflicting_revision") || policy != v.PolicyDigest || now < recorded {
		return errIntakeRefused
	}
	var cursor int64
	err = tx.QueryRowContext(ctx, `SELECT sequence FROM intake_cursors WHERE scope=?`, scope).Scan(&cursor)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if v.Sequence != cursor+1 {
		return errIntakeRefused
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO intake_cursor_settlements VALUES(?,?,?,?,?,?)`, scope, v.Sequence, v.EventID, v.EnvelopeDigest, v.ReceiptDigest, now); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO intake_cursors VALUES(?,?) ON CONFLICT(scope) DO UPDATE SET sequence=excluded.sequence`, scope, v.Sequence); err != nil {
		return err
	}
	return tx.Commit()
}

// Verified read-only finding evidence is retained without allowing a worker
// to decide completion, mutation or downstream code execution. The live host
// verifier is deliberately not wired. Current candidate and exact digest are
// fenced; a synthetic fixture may exercise this storage path without a model.
type verifiedIntakeFinding struct {
	EventID, SourceDigest, PolicyDigest, ReceiptDigest, Result string
	Revision                                                   int64
}

func (s *Store) recordIntakeFinding(ctx context.Context, f verifiedIntakeFinding, now int64) error {
	if !intakeHash.MatchString(f.EventID) || !intakeHash.MatchString(f.SourceDigest) || !intakeHash.MatchString(f.PolicyDigest) || !intakeHash.MatchString(f.ReceiptDigest) || f.Revision <= 0 || now <= 0 || (f.Result != "observed" && f.Result != "inconclusive") {
		return errIntakeRefused
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status, source, policy, head string
	var rev, recorded int64
	err = tx.QueryRowContext(ctx, `SELECT e.status,e.source_digest,e.policy_digest,e.revision,h.id,e.recorded_ms FROM intake_events e JOIN intake_heads h ON h.subject=e.subject WHERE e.id=?`, f.EventID).Scan(&status, &source, &policy, &rev, &head, &recorded)
	if err != nil {
		return err
	}
	if status != intakeCandidate || head != f.EventID || source != f.SourceDigest || policy != f.PolicyDigest || rev != f.Revision || now < recorded {
		return errIntakeRefused
	}
	var prior, priorResult string
	err = tx.QueryRowContext(ctx, `SELECT receipt_digest,result FROM intake_findings WHERE event_id=?`, f.EventID).Scan(&prior, &priorResult)
	if err == nil {
		if prior == f.ReceiptDigest && priorResult == f.Result {
			return tx.Commit()
		}
		return errIntakeRefused
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO intake_findings VALUES(?,?,?,?,?)`, f.EventID, f.ReceiptDigest, f.SourceDigest, f.Result, now)
	if err != nil {
		return err
	}
	return tx.Commit()
}
