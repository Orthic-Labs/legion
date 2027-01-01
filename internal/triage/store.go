package triage

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	dir string
	db  *sql.DB
}

func OpenStore(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("triage: run directory is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dir, "manifest.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, err
		}
	}
	st := &Store{dir: dir, db: db}
	if err := st.initSchema(); err != nil {
		db.Close()
		return nil, err
	}
	return st, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Dir() string       { return s.dir }
func (s *Store) IndexPath() string { return filepath.Join(s.dir, "index.jsonl") }

func (s *Store) initSchema() error {
	ddl := `
CREATE TABLE IF NOT EXISTS run_meta (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	run_id TEXT NOT NULL,
	repo TEXT NOT NULL,
	filter TEXT NOT NULL,
	snapshot_at INTEGER NOT NULL,
	policy_version TEXT NOT NULL,
	expected_total INTEGER NOT NULL,
	next_attempt_id INTEGER NOT NULL DEFAULT 1,
	started_at_ms INTEGER NOT NULL,
	first_accepted_at_ms INTEGER NOT NULL DEFAULT 0,
	lease_retries INTEGER NOT NULL DEFAULT 0,
	stale_rejected INTEGER NOT NULL DEFAULT 0,
	driver_restarts INTEGER NOT NULL DEFAULT 0,
	idle_ms INTEGER NOT NULL DEFAULT 0,
	false_finishes INTEGER NOT NULL DEFAULT 0,
	owner_interventions INTEGER NOT NULL DEFAULT 0,
	mutations_issued INTEGER NOT NULL DEFAULT 0,
	duplicate_mutations INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS items (
	repo TEXT NOT NULL,
	issue_number INTEGER NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL DEFAULT '',
	content_digest TEXT NOT NULL DEFAULT '',
	reviewed_content_digest TEXT NOT NULL DEFAULT '',
	labels_json TEXT NOT NULL DEFAULT '[]',
	linked_prs_json TEXT NOT NULL DEFAULT '[]',
	url TEXT NOT NULL DEFAULT '',
	state TEXT NOT NULL DEFAULT 'ready',
	attempt_id INTEGER NOT NULL DEFAULT 0,
	attempts INTEGER NOT NULL DEFAULT 0,
	max_attempts INTEGER NOT NULL DEFAULT 3,
	lease_expires_at INTEGER NOT NULL DEFAULT 0,
	worker_id TEXT NOT NULL DEFAULT '',
	disposition TEXT NOT NULL DEFAULT '',
	evidence_url TEXT NOT NULL DEFAULT '',
	proposed_target TEXT NOT NULL DEFAULT '',
	pr_head_sha TEXT NOT NULL DEFAULT '',
	pr_checks_green INTEGER NOT NULL DEFAULT 0,
	required_effect TEXT NOT NULL DEFAULT 'none',
	verified_result TEXT NOT NULL DEFAULT 'pending',
	notes TEXT NOT NULL DEFAULT '',
	blocker TEXT NOT NULL DEFAULT '',
	feedback TEXT NOT NULL DEFAULT '',
	waiting INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (repo, issue_number)
);
CREATE TABLE IF NOT EXISTS issue_deps (
	repo TEXT NOT NULL,
	issue_number INTEGER NOT NULL,
	dep_repo TEXT NOT NULL,
	dep_number INTEGER NOT NULL,
	dep_state TEXT NOT NULL,
	PRIMARY KEY (repo, issue_number, dep_repo, dep_number)
);
CREATE TABLE IF NOT EXISTS edges (
	from_repo TEXT NOT NULL,
	from_issue INTEGER NOT NULL,
	kind TEXT NOT NULL,
	target_repo TEXT NOT NULL,
	target_number INTEGER NOT NULL,
	head_sha TEXT NOT NULL DEFAULT '',
	evidence_url TEXT NOT NULL DEFAULT '',
	attempt_id INTEGER NOT NULL,
	PRIMARY KEY (from_repo, from_issue, kind, target_repo, target_number)
);
CREATE TABLE IF NOT EXISTS coordinator_lease (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	owner_id TEXT NOT NULL DEFAULT '',
	epoch INTEGER NOT NULL DEFAULT 0,
	expires_at_ms INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS apply_intents (
	repo TEXT NOT NULL,
	issue_number INTEGER NOT NULL,
	action TEXT NOT NULL,
	target_ref TEXT NOT NULL DEFAULT '',
	before_state TEXT NOT NULL DEFAULT '',
	owner_id TEXT NOT NULL DEFAULT '',
	owner_epoch INTEGER NOT NULL DEFAULT 0,
	run_marker TEXT NOT NULL DEFAULT '',
	before_receipts TEXT NOT NULL DEFAULT '',
	comment_status TEXT NOT NULL DEFAULT 'none',
	close_confirmed INTEGER NOT NULL DEFAULT 0,
	close_receipt_id TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'in_flight',
	created_at_ms INTEGER NOT NULL,
	updated_at_ms INTEGER NOT NULL,
	PRIMARY KEY (repo, issue_number)
);
CREATE TABLE IF NOT EXISTS quota_pause (
	id INTEGER PRIMARY KEY,
	resume_at_ms INTEGER NOT NULL,
	pause_ms INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS quality_reviews (
	repo TEXT NOT NULL,
	issue_number INTEGER NOT NULL,
	reviewer TEXT NOT NULL,
	category TEXT NOT NULL DEFAULT '',
	agreed INTEGER NOT NULL,
	wrong_closure INTEGER NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	reviewed_at_ms INTEGER NOT NULL,
	PRIMARY KEY (repo, issue_number, reviewer)
);`
	_, err := s.db.Exec(ddl + intakeSchema)
	if err != nil {
		return err
	}
	for _, alter := range []string{
		`ALTER TABLE coordinator_lease ADD COLUMN epoch INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE apply_intents ADD COLUMN owner_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE apply_intents ADD COLUMN owner_epoch INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE apply_intents ADD COLUMN run_marker TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE apply_intents ADD COLUMN comment_status TEXT NOT NULL DEFAULT 'none'`,
		`ALTER TABLE apply_intents ADD COLUMN close_confirmed INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE apply_intents ADD COLUMN close_receipt_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE apply_intents ADD COLUMN before_receipts TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE items ADD COLUMN body TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE items ADD COLUMN content_digest TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE items ADD COLUMN reviewed_content_digest TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE items ADD COLUMN feedback TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE items ADD COLUMN waiting INTEGER NOT NULL DEFAULT 0`,
	} {
		_, _ = s.db.Exec(alter)
	}
	return nil
}

func (s *Store) HasFrozenIntake(ctx context.Context) (bool, RunMeta, error) {
	var m RunMeta
	err := s.db.QueryRowContext(ctx,
		`SELECT run_id, repo, filter, snapshot_at, policy_version, expected_total FROM run_meta WHERE id = 1`,
	).Scan(&m.RunID, &m.Repo, &m.Filter, &m.SnapshotAt, &m.PolicyVersion, &m.ExpectedTotal)
	if errors.Is(err, sql.ErrNoRows) {
		return false, RunMeta{}, nil
	}
	if err != nil {
		return false, RunMeta{}, err
	}
	return true, m, nil
}

type FreezeOptions struct {
	RunID         string
	Repo          string
	Filter        string
	PolicyVersion string
	MaxAttempts   int
	NowMs         int64
}

func (s *Store) FreezeIntake(ctx context.Context, provider Provider, opts FreezeOptions) (RunMeta, error) {
	if exists, meta, err := s.HasFrozenIntake(ctx); err != nil || exists {
		return meta, err
	}
	if strings.TrimSpace(opts.Repo) == "" {
		return RunMeta{}, errors.New("triage: repo is required")
	}
	nowMs := opts.NowMs
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	runID := strings.TrimSpace(opts.RunID)
	if runID == "" {
		runID = fmt.Sprintf("triage-%d", nowMs)
	}
	policy := strings.TrimSpace(opts.PolicyVersion)
	if policy == "" {
		policy = "v1"
	}
	maxAttempts := opts.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 3
	}

	type key struct {
		repo string
		num  int
	}
	seen := map[key]bool{}
	var frozen []IssueSummary
	cursor := ""
	for {
		page, err := provider.ListIssuesPage(ctx, opts.Repo, opts.Filter, cursor)
		if err != nil {
			return RunMeta{}, fmt.Errorf("triage intake pagination: %w", err)
		}
		for _, item := range page.Items {
			if item.IsPullRequest || item.Number <= 0 {
				continue
			}
			repo := strings.TrimSpace(item.Repo)
			if repo == "" {
				repo = opts.Repo
			}
			k := key{repo: repo, num: item.Number}
			if seen[k] {
				continue
			}
			seen[k] = true
			item.Repo = repo
			frozen = append(frozen, item)
		}
		if !page.HasNextPage {
			break
		}
		if page.NextCursor == "" || page.NextCursor == cursor {
			return RunMeta{}, errors.New("triage intake pagination stalled: hasNextPage without advancing cursor")
		}
		cursor = page.NextCursor
	}
	sort.Slice(frozen, func(i, j int) bool {
		if frozen[i].Repo != frozen[j].Repo {
			return frozen[i].Repo < frozen[j].Repo
		}
		return frozen[i].Number < frozen[j].Number
	})

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RunMeta{}, err
	}
	defer tx.Rollback()

	snapshotSec := nowMs / 1000
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO run_meta (id, run_id, repo, filter, snapshot_at, policy_version, expected_total, next_attempt_id, started_at_ms)
		 VALUES (1, ?, ?, ?, ?, ?, ?, 1, ?)`,
		runID, opts.Repo, opts.Filter, snapshotSec, policy, len(frozen), nowMs,
	); err != nil {
		return RunMeta{}, err
	}
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO items (repo, issue_number, title, body, content_digest, labels_json, linked_prs_json, url, state, max_attempts, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'ready', ?, ?)`,
	)
	if err != nil {
		return RunMeta{}, err
	}
	defer stmt.Close()

	for i := range frozen {
		item := &frozen[i]
		digest := strings.TrimSpace(item.IssueContentDigest)
		if digest == "" {
			digest = ComputeIssueContentDigest(item.Title, item.Body)
			item.IssueContentDigest = digest
		}
		labels := item.Labels
		if labels == nil {
			labels = []string{}
		}
		prs := item.LinkedPRs
		if prs == nil {
			prs = []int{}
		}
		lb, _ := json.Marshal(labels)
		pb, _ := json.Marshal(prs)
		if _, err := stmt.ExecContext(ctx, item.Repo, item.Number, item.Title, item.Body, digest, string(lb), string(pb), item.URL, maxAttempts, nowMs); err != nil {
			return RunMeta{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return RunMeta{}, err
	}
	if err := s.writeCompactIndex(frozen); err != nil {
		return RunMeta{}, err
	}
	return RunMeta{
		RunID:         runID,
		Repo:          opts.Repo,
		Filter:        opts.Filter,
		SnapshotAt:    snapshotSec,
		PolicyVersion: policy,
		ExpectedTotal: len(frozen),
	}, nil
}

type IndexEntry struct {
	Ref                string   `json:"ref"`
	Repo               string   `json:"repo"`
	Number             int      `json:"number"`
	Title              string   `json:"title"`
	IssueContentDigest string   `json:"issueContentDigest,omitempty"`
	Labels             []string `json:"labels"`
	LinkedPRs          []int    `json:"linkedPrs"`
}

func (s *Store) writeCompactIndex(items []IssueSummary) error {
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for _, it := range items {
		labels := it.Labels
		if labels == nil {
			labels = []string{}
		}
		prs := it.LinkedPRs
		if prs == nil {
			prs = []int{}
		}
		if err := enc.Encode(IndexEntry{
			Ref:                fmt.Sprintf("%s#%d", it.Repo, it.Number),
			Repo:               it.Repo,
			Number:             it.Number,
			Title:              it.Title,
			IssueContentDigest: it.IssueContentDigest,
			Labels:             labels,
			LinkedPRs:          prs,
		}); err != nil {
			return err
		}
	}
	tmp := s.IndexPath() + ".tmp"
	if err := os.WriteFile(tmp, []byte(buf.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.IndexPath())
}

func (s *Store) refreshCompactIndex(ctx context.Context) error {
	rows, err := s.ListItems(ctx)
	if err != nil {
		return err
	}
	summaries := make([]IssueSummary, 0, len(rows))
	for _, r := range rows {
		summaries = append(summaries, IssueSummary{
			Repo:               r.Repo,
			Number:             r.IssueNumber,
			Title:              r.Title,
			Body:               r.Body,
			IssueContentDigest: r.IssueContentDigest,
			Labels:             r.Labels,
			LinkedPRs:          r.LinkedPRs,
			URL:                r.URL,
		})
	}
	return s.writeCompactIndex(summaries)
}

func SearchIndex(indexPath, query string, limit int) ([]IndexEntry, error) {
	f, err := os.Open(indexPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if limit <= 0 {
		limit = 25
	}
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	var out []IndexEntry
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var e IndexEntry
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		hay := strings.ToLower(e.Ref + " " + e.Title + " " + strings.Join(e.Labels, " "))
		for _, pr := range e.LinkedPRs {
			hay += fmt.Sprintf(" pr#%d #%d", pr, pr)
		}
		matched := true
		for _, term := range terms {
			if !strings.Contains(hay, term) {
				matched = false
				break
			}
		}
		if matched {
			out = append(out, e)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, scanner.Err()
}

func (s *Store) ReclaimExpiredLeases(ctx context.Context, nowMs int64) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	reclaimed, err := reclaimExpiredTx(ctx, tx, nowMs)
	if err != nil {
		return 0, err
	}
	return reclaimed, tx.Commit()
}

func reclaimExpiredTx(ctx context.Context, tx *sql.Tx, nowMs int64) (int, error) {
	res1, err := tx.ExecContext(ctx,
		`UPDATE items
		 SET state = 'blocked', verified_result = 'blocked', blocker = 'max lease attempts exhausted without valid receipt', lease_expires_at = 0, updated_at = ?
		 WHERE state = 'leased' AND lease_expires_at > 0 AND lease_expires_at <= ? AND attempts >= max_attempts`,
		nowMs, nowMs,
	)
	if err != nil {
		return 0, err
	}
	n1, _ := res1.RowsAffected()
	res2, err := tx.ExecContext(ctx,
		`UPDATE items
		 SET state = 'ready', lease_expires_at = 0, worker_id = '', updated_at = ?
		 WHERE state = 'leased' AND lease_expires_at > 0 AND lease_expires_at <= ? AND attempts < max_attempts`,
		nowMs, nowMs,
	)
	if err != nil {
		return 0, err
	}
	n2, _ := res2.RowsAffected()
	total := int(n1 + n2)
	if total > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE run_meta SET lease_retries = lease_retries + ? WHERE id = 1`, total); err != nil {
			return 0, err
		}
	}
	return total, nil
}

func (s *Store) LeaseBatch(ctx context.Context, workerID string, batchSize int, leaseTTL time.Duration, nowMs int64) (WorkerBatch, error) {
	if batchSize <= 0 {
		batchSize = 25
	}
	if leaseTTL <= 0 {
		leaseTTL = 5 * time.Minute
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	deps, err := s.loadDependencies(ctx)
	if err != nil {
		return WorkerBatch{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkerBatch{}, err
	}
	defer tx.Rollback()

	if _, err := reclaimExpiredTx(ctx, tx, nowMs); err != nil {
		return WorkerBatch{}, err
	}
	behind := waitingBehind(deps)
	var runID string
	var nextAttempt int64
	if err := tx.QueryRowContext(ctx, `SELECT run_id, next_attempt_id FROM run_meta WHERE id = 1`).Scan(&runID, &nextAttempt); err != nil {
		return WorkerBatch{}, err
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT repo, issue_number, title, body, content_digest, labels_json, linked_prs_json, url, attempts + 1, feedback
		 FROM items WHERE state = 'ready' AND NOT `+unmetDepSQL+`
		 ORDER BY repo ASC, issue_number ASC`,
	)
	if err != nil {
		return WorkerBatch{}, err
	}
	var candidates []AssignedItem
	for rows.Next() {
		var it AssignedItem
		var lb, pb string
		if err := rows.Scan(&it.Repo, &it.IssueNumber, &it.Title, &it.Body, &it.IssueContentDigest, &lb, &pb, &it.URL, &it.Attempt, &it.Feedback); err != nil {
			rows.Close()
			return WorkerBatch{}, err
		}
		_ = json.Unmarshal([]byte(lb), &it.Labels)
		_ = json.Unmarshal([]byte(pb), &it.LinkedPRs)
		candidates = append(candidates, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return WorkerBatch{}, err
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return len(behind[nodeKey{candidates[i].Repo, candidates[i].IssueNumber}]) > len(behind[nodeKey{candidates[j].Repo, candidates[j].IssueNumber}])
	})
	candidates = candidates[:min(batchSize, len(candidates))]
	if len(candidates) == 0 {
		return WorkerBatch{RunID: runID, WorkerID: workerID, ContractVersion: WorkerContractV2DigestRequired, IndexPath: s.IndexPath()}, tx.Commit()
	}

	expiresAt := nowMs + leaseTTL.Milliseconds()
	for i := range candidates {
		attemptID := nextAttempt
		nextAttempt++
		candidates[i].AttemptID = attemptID
		res, err := tx.ExecContext(ctx,
			`UPDATE items
			 SET state = 'leased', attempt_id = ?, attempts = attempts + 1, lease_expires_at = ?, worker_id = ?, updated_at = ?
			 WHERE repo = ? AND issue_number = ? AND state = 'ready'`,
			attemptID, expiresAt, workerID, nowMs, candidates[i].Repo, candidates[i].IssueNumber,
		)
		if err != nil {
			return WorkerBatch{}, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return WorkerBatch{}, fmt.Errorf("triage lease contention on %s#%d", candidates[i].Repo, candidates[i].IssueNumber)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE run_meta SET next_attempt_id = ? WHERE id = 1`, nextAttempt); err != nil {
		return WorkerBatch{}, err
	}
	if err := tx.Commit(); err != nil {
		return WorkerBatch{}, err
	}
	return WorkerBatch{
		RunID:           runID,
		WorkerID:        workerID,
		ContractVersion: WorkerContractV2DigestRequired,
		IndexPath:       s.IndexPath(),
		Items:           candidates,
	}, nil
}

type SubmitOutcome struct {
	Accepted      int `json:"accepted"`
	StaleRejected int `json:"staleRejected"`
	Requeued      int `json:"requeued"`
	Blocked       int `json:"blocked"`
}

var targetRefRE = regexp.MustCompile(`^(?:([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+))?#([0-9]+)$|^PR#([0-9]+)$`)

func parseTargetRef(defaultRepo, raw string) (string, int, bool) {
	m := targetRefRE.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return "", 0, false
	}
	if m[3] != "" {
		n, err := strconv.Atoi(m[3])
		return defaultRepo, n, err == nil && n > 0
	}
	repo := m[1]
	if repo == "" {
		repo = defaultRepo
	}
	n, err := strconv.Atoi(m[2])
	return repo, n, err == nil && n > 0
}

func validateReceipt(r Receipt) (effect string, verified string, err error) {
	d := strings.ToLower(strings.TrimSpace(r.IssueContentDigest))
	if d != "" {
		if _, herr := hex.DecodeString(d); herr != nil || len(d) != 64 {
			return "", "", fmt.Errorf("invalid issueContentDigest %q (want 64-char hex SHA-256)", r.IssueContentDigest)
		}
	}
	switch r.Disposition {
	case DispImplemented:
		if strings.TrimSpace(r.EvidenceURL) == "" {
			return "", "", errors.New("implemented requires evidenceUrl")
		}
		if d == "" {
			return "", "", errors.New("implemented receipt requires issueContentDigest confirming reviewed revision")
		}
		return EffectCloseCompleted, VerifyPending, nil
	case DispCodedQualificationPending:
		return EffectNone, VerifyKeepOpen, nil
	case DispSupersededBy:
		if strings.TrimSpace(r.EvidenceURL) == "" || strings.TrimSpace(r.ProposedTarget) == "" {
			return "", "", errors.New("superseded_by requires proposedTarget and evidenceUrl")
		}
		if _, _, ok := parseTargetRef(r.Repo, r.ProposedTarget); !ok {
			return "", "", fmt.Errorf("invalid proposedTarget %q", r.ProposedTarget)
		}
		if d == "" {
			return "", "", errors.New("superseded_by receipt requires issueContentDigest confirming reviewed revision")
		}
		return EffectCloseDuplicate, VerifyPending, nil
	case DispPRReadyForAuthorizedMerge:
		if strings.TrimSpace(r.EvidenceURL) == "" || strings.TrimSpace(r.ProposedTarget) == "" || strings.TrimSpace(r.PRHeadSHA) == "" {
			return "", "", errors.New("pr_ready_for_authorized_merge requires proposedTarget, prHeadSha and evidenceUrl")
		}
		if d == "" {
			return "", "", errors.New("pr_ready_for_authorized_merge receipt requires issueContentDigest confirming reviewed revision")
		}
		return EffectMergePR, VerifyPending, nil
	case DispKeepOpen:
		return EffectNone, VerifyKeepOpen, nil
	case DispBlocked:
		if strings.TrimSpace(r.Blocker) == "" {
			return "", "", errors.New("blocked disposition requires blocker reason")
		}
		return EffectNone, VerifyBlocked, nil
	default:
		return "", "", fmt.Errorf("unknown disposition %q", r.Disposition)
	}
}

func (s *Store) SubmitBatch(ctx context.Context, leased []AssignedItem, receipts []Receipt, nowMs int64) (SubmitOutcome, error) {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SubmitOutcome{}, err
	}
	defer tx.Rollback()

	type itemKey struct {
		repo string
		num  int
	}
	returned := map[itemKey]bool{}
	var out SubmitOutcome

	for _, r := range receipts {
		var curState, curDigest string
		var curAttempt int64
		err := tx.QueryRowContext(ctx,
			`SELECT state, attempt_id, content_digest FROM items WHERE repo = ? AND issue_number = ?`,
			r.Repo, r.IssueNumber,
		).Scan(&curState, &curAttempt, &curDigest)
		if errors.Is(err, sql.ErrNoRows) || curState != StateLeased || curAttempt != r.AttemptID || r.AttemptID <= 0 {
			out.StaleRejected++
			if _, e := tx.ExecContext(ctx, `UPDATE run_meta SET stale_rejected = stale_rejected + 1 WHERE id = 1`); e != nil {
				return SubmitOutcome{}, e
			}
			continue
		}
		if err != nil {
			return SubmitOutcome{}, err
		}
		returned[itemKey{r.Repo, r.IssueNumber}] = true
		if r.CheckedBy != "" {
			if _, err := tx.ExecContext(ctx,
				`INSERT OR REPLACE INTO quality_reviews (repo, issue_number, reviewer, category, agreed, notes, reviewed_at_ms) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				r.Repo, r.IssueNumber, fmt.Sprintf("%s#%d", r.CheckedBy, r.AttemptID), r.Disposition, !strings.HasPrefix(r.Rejection, r.CheckedBy+":"), r.Rejection, nowMs); err != nil {
				return SubmitOutcome{}, err
			}
		}
		if r.Rejection != "" {
			if err := requeueOrBlockTx(ctx, tx, r.Repo, r.IssueNumber, r.AttemptID, r.Rejection, nowMs, &out); err != nil {
				return SubmitOutcome{}, err
			}
			continue
		}

		effect, verified, verr := validateReceipt(r)
		if verr != nil {
			// Invalid receipt payload returns row to ready (or blocked at max_attempts) rather than accepting corrupt triage.
			if err := requeueOrBlockTx(ctx, tx, r.Repo, r.IssueNumber, r.AttemptID, verr.Error(), nowMs, &out); err != nil {
				return SubmitOutcome{}, err
			}
			continue
		}
		reviewedDigest := strings.ToLower(strings.TrimSpace(r.IssueContentDigest))
		leasedDigest := strings.ToLower(strings.TrimSpace(curDigest))
		// Never backfill a missing worker digest: close/merge-eligible receipts require both digests non-empty and equal;
		// non-close receipts with an explicit digest must also match a non-empty leased digest.
		if effect != EffectNone {
			if reviewedDigest == "" || leasedDigest == "" || reviewedDigest != leasedDigest {
				if err := requeueOrBlockTx(ctx, tx, r.Repo, r.IssueNumber, r.AttemptID, "close-eligible receipt requires non-empty issueContentDigest matching leased snapshot", nowMs, &out); err != nil {
					return SubmitOutcome{}, err
				}
				continue
			}
		} else if reviewedDigest != "" && (leasedDigest == "" || reviewedDigest != leasedDigest) {
			if err := requeueOrBlockTx(ctx, tx, r.Repo, r.IssueNumber, r.AttemptID, "receipt issueContentDigest does not match leased snapshot", nowMs, &out); err != nil {
				return SubmitOutcome{}, err
			}
			continue
		}
		nextState := StateAccepted
		if r.Disposition == DispBlocked {
			nextState = StateBlocked
		}
		checksInt := 0
		if r.PRChecksGreen {
			checksInt = 1
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE items
			 SET state = ?, disposition = ?, reviewed_content_digest = ?, evidence_url = ?, proposed_target = ?, pr_head_sha = ?, pr_checks_green = ?,
			     required_effect = ?, verified_result = ?, notes = ?, blocker = ?, lease_expires_at = 0, updated_at = ?
			 WHERE repo = ? AND issue_number = ? AND attempt_id = ? AND state = 'leased'`,
			nextState, r.Disposition, reviewedDigest, strings.TrimSpace(r.EvidenceURL), strings.TrimSpace(r.ProposedTarget),
			strings.TrimSpace(r.PRHeadSHA), checksInt, effect, verified, strings.TrimSpace(r.Notes),
			strings.TrimSpace(r.Blocker), nowMs, r.Repo, r.IssueNumber, r.AttemptID,
		)
		if err != nil {
			return SubmitOutcome{}, err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			out.StaleRejected++
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM edges WHERE from_repo = ? AND from_issue = ?`, r.Repo, r.IssueNumber); err != nil {
			return SubmitOutcome{}, err
		}
		edges := r.Edges
		if r.Disposition == DispSupersededBy {
			if tRepo, tNum, ok := parseTargetRef(r.Repo, r.ProposedTarget); ok {
				has := false
				for _, e := range edges {
					if e.Kind == EdgeSupersededBy && (e.TargetRepo == tRepo || e.TargetRepo == "") && e.TargetNumber == tNum {
						has = true
						break
					}
				}
				if !has {
					edges = append(edges, ProposedEdge{Kind: EdgeSupersededBy, TargetRepo: tRepo, TargetNumber: tNum, EvidenceURL: r.EvidenceURL})
				}
			}
		}
		if r.Disposition == DispPRReadyForAuthorizedMerge {
			if tRepo, tNum, ok := parseTargetRef(r.Repo, r.ProposedTarget); ok {
				edges = append(edges, ProposedEdge{Kind: EdgeDependsOnPR, TargetRepo: tRepo, TargetNumber: tNum, HeadSHA: r.PRHeadSHA, EvidenceURL: r.EvidenceURL})
			}
		}
		for _, edge := range edges {
			tRepo := strings.TrimSpace(edge.TargetRepo)
			if tRepo == "" {
				tRepo = r.Repo
			}
			if edge.TargetNumber <= 0 || (edge.Kind != EdgeSupersededBy && edge.Kind != EdgeDependsOnPR) {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT OR REPLACE INTO edges (from_repo, from_issue, kind, target_repo, target_number, head_sha, evidence_url, attempt_id)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				r.Repo, r.IssueNumber, edge.Kind, tRepo, edge.TargetNumber, edge.HeadSHA, edge.EvidenceURL, r.AttemptID,
			); err != nil {
				return SubmitOutcome{}, err
			}
		}
		if nextState == StateBlocked {
			out.Blocked++
		} else {
			out.Accepted++
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE run_meta SET first_accepted_at_ms = CASE WHEN first_accepted_at_ms = 0 THEN ? ELSE first_accepted_at_ms END WHERE id = 1`,
			nowMs,
		); err != nil {
			return SubmitOutcome{}, err
		}
	}

	for _, assigned := range leased {
		if returned[itemKey{assigned.Repo, assigned.IssueNumber}] {
			continue
		}
		if err := requeueOrBlockTx(ctx, tx, assigned.Repo, assigned.IssueNumber, assigned.AttemptID, "worker exited without returning disposition", nowMs, &out); err != nil {
			return SubmitOutcome{}, err
		}
	}
	return out, tx.Commit()
}

func requeueOrBlockTx(ctx context.Context, tx *sql.Tx, repo string, issueNum int, attemptID int64, reason string, nowMs int64, out *SubmitOutcome) error {
	var attempts, maxAttempts int
	var curState string
	var curAttempt int64
	err := tx.QueryRowContext(ctx,
		`SELECT state, attempt_id, attempts, max_attempts FROM items WHERE repo = ? AND issue_number = ?`,
		repo, issueNum,
	).Scan(&curState, &curAttempt, &attempts, &maxAttempts)
	if errors.Is(err, sql.ErrNoRows) || curState != StateLeased || curAttempt != attemptID {
		return nil
	}
	if err != nil {
		return err
	}
	if attempts >= maxAttempts {
		if _, err := tx.ExecContext(ctx,
			`UPDATE items SET state = 'blocked', disposition = 'blocked', verified_result = 'blocked', blocker = ?, feedback = ?, lease_expires_at = 0, updated_at = ?
			 WHERE repo = ? AND issue_number = ? AND attempt_id = ? AND state = 'leased'`,
			reason, reason, nowMs, repo, issueNum, attemptID,
		); err != nil {
			return err
		}
		out.Blocked++
		return nil
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE items SET state = 'ready', feedback = ?, lease_expires_at = 0, worker_id = '', updated_at = ?
		 WHERE repo = ? AND issue_number = ? AND attempt_id = ? AND state = 'leased'`,
		reason, nowMs, repo, issueNum, attemptID,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE run_meta SET lease_retries = lease_retries + 1 WHERE id = 1`); err != nil {
		return err
	}
	out.Requeued++
	return nil
}

func (s *Store) RecordDriverRestart(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE run_meta SET driver_restarts = driver_restarts + 1 WHERE id = 1`)
	return err
}

func (s *Store) AddIdleMs(ctx context.Context, deltaMs int64) error {
	if deltaMs <= 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE run_meta SET idle_ms = idle_ms + ? WHERE id = 1`, deltaMs)
	return err
}

func (s *Store) RecordFalseFinish(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE run_meta SET false_finishes = false_finishes + 1 WHERE id = 1`)
	return err
}

func (s *Store) ListItems(ctx context.Context) ([]ItemRow, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT repo, issue_number, title, body, content_digest, reviewed_content_digest, labels_json, linked_prs_json, url, state, attempt_id, attempts, max_attempts,
		        lease_expires_at, disposition, evidence_url, proposed_target, pr_head_sha, pr_checks_green,
		        required_effect, verified_result, notes, blocker, feedback, waiting, updated_at
		 FROM items ORDER BY repo ASC, issue_number ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ItemRow
	for rows.Next() {
		var r ItemRow
		var lb, pb string
		var checks int
		if err := rows.Scan(
			&r.Repo, &r.IssueNumber, &r.Title, &r.Body, &r.IssueContentDigest, &r.ReviewedContentDigest,
			&lb, &pb, &r.URL, &r.State, &r.AttemptID, &r.Attempts, &r.MaxAttempts,
			&r.LeaseExpiresAt, &r.Disposition, &r.EvidenceURL, &r.ProposedTarget, &r.PRHeadSHA, &checks,
			&r.RequiredEffect, &r.VerifiedResult, &r.Notes, &r.Blocker, &r.Feedback, &r.Waiting, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(lb), &r.Labels)
		_ = json.Unmarshal([]byte(pb), &r.LinkedPRs)
		r.PRChecksGreen = checks != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// SendBackForReview resets an accepted item back to state='ready' with the refreshed live title, body,
// and content_digest when an edit occurred after worker review and before plan creation or apply.
func (s *Store) SendBackForReview(ctx context.Context, repo string, num int, newTitle, newBody, newContentDigest, reason string, nowMs int64) (bool, error) {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	if strings.TrimSpace(newContentDigest) == "" {
		newContentDigest = ComputeIssueContentDigest(newTitle, newBody)
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return false, err
	}
	committed := false
	defer func() {
		if conn != nil {
			if !committed {
				_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
			}
			_ = conn.Close()
		}
	}()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return false, err
	}
	var curOwner string
	var curExp int64
	err = conn.QueryRowContext(ctx, `SELECT owner_id, expires_at_ms FROM coordinator_lease WHERE id = 1`).Scan(&curOwner, &curExp)
	if err == nil && curOwner != "" && curExp > nowMs {
		return false, fmt.Errorf("%w (owner=%s)", ErrCoordinatorActive, curOwner)
	}
	var existingIntent string
	if ierr := conn.QueryRowContext(ctx, `SELECT status FROM apply_intents WHERE repo = ? AND issue_number = ?`, repo, num).Scan(&existingIntent); ierr == nil {
		return false, nil
	} else if !errors.Is(ierr, sql.ErrNoRows) {
		return false, ierr
	}
	res, err := conn.ExecContext(ctx,
		`UPDATE items
		 SET title = ?, body = ?, content_digest = ?, reviewed_content_digest = '',
		     state = 'ready', attempt_id = 0, attempts = 0, lease_expires_at = 0, worker_id = '',
		     disposition = '', evidence_url = '', proposed_target = '', pr_head_sha = '', pr_checks_green = 0,
		     required_effect = 'none', verified_result = 'pending', notes = ?, blocker = '', updated_at = ?
		 WHERE repo = ? AND issue_number = ? AND state = 'accepted'`,
		newTitle, newBody, newContentDigest, reason, nowMs, repo, num,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		if _, err := conn.ExecContext(ctx, `DELETE FROM edges WHERE from_repo = ? AND from_issue = ?`, repo, num); err != nil {
			return false, err
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return false, err
	}
	committed = true
	_ = conn.Close()
	conn = nil
	if n > 0 {
		_ = s.refreshCompactIndex(ctx)
	}
	return n > 0, nil
}

// SendBackForReviewFenced atomically resets an accepted item back to state='ready' under the active coordinator lease.
func (s *Store) SendBackForReviewFenced(ctx context.Context, ownerID string, epoch int64, ttl time.Duration, repo string, num int, newTitle, newBody, newContentDigest, reason string, nowMs int64) error {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	if strings.TrimSpace(newContentDigest) == "" {
		newContentDigest = ComputeIssueContentDigest(newTitle, newBody)
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if conn != nil {
			if !committed {
				_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
			}
			_ = conn.Close()
		}
	}()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	var curOwner string
	var curEpoch, curExp int64
	err = conn.QueryRowContext(ctx, `SELECT owner_id, epoch, expires_at_ms FROM coordinator_lease WHERE id = 1`).Scan(&curOwner, &curEpoch, &curExp)
	if err != nil || curOwner != ownerID || curEpoch != epoch || curExp <= nowMs {
		return fmt.Errorf("%w (owner=%s epoch=%d activeOwner=%s activeEpoch=%d)", ErrCoordinatorLost, ownerID, epoch, curOwner, curEpoch)
	}
	if _, err := conn.ExecContext(ctx,
		`UPDATE coordinator_lease SET expires_at_ms = ? WHERE id = 1 AND owner_id = ? AND epoch = ?`,
		nowMs+ttl.Milliseconds(), ownerID, epoch,
	); err != nil {
		return err
	}
	var existingIntent string
	if ierr := conn.QueryRowContext(ctx, `SELECT status FROM apply_intents WHERE repo = ? AND issue_number = ?`, repo, num).Scan(&existingIntent); ierr == nil {
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return err
		}
		committed = true
		return nil
	} else if !errors.Is(ierr, sql.ErrNoRows) {
		return ierr
	}
	res, err := conn.ExecContext(ctx,
		`UPDATE items
		 SET title = ?, body = ?, content_digest = ?, reviewed_content_digest = '',
		     state = 'ready', attempt_id = 0, attempts = 0, lease_expires_at = 0, worker_id = '',
		     disposition = '', evidence_url = '', proposed_target = '', pr_head_sha = '', pr_checks_green = 0,
		     required_effect = 'none', verified_result = 'pending', notes = ?, blocker = '', updated_at = ?
		 WHERE repo = ? AND issue_number = ? AND state = 'accepted'`,
		newTitle, newBody, newContentDigest, reason, nowMs, repo, num,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		if _, err := conn.ExecContext(ctx, `DELETE FROM edges WHERE from_repo = ? AND from_issue = ?`, repo, num); err != nil {
			return err
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	_ = conn.Close()
	conn = nil
	if n > 0 {
		_ = s.refreshCompactIndex(ctx)
	}
	return nil
}

func (s *Store) Reconcile(ctx context.Context, nowMs int64) (ReconcileReport, error) {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	var meta RunMeta
	var tel Telemetry
	err := s.db.QueryRowContext(ctx,
		`SELECT run_id, repo, filter, snapshot_at, policy_version, expected_total,
		        started_at_ms, first_accepted_at_ms, lease_retries, stale_rejected,
		        driver_restarts, idle_ms, false_finishes, owner_interventions,
		        mutations_issued, duplicate_mutations
		 FROM run_meta WHERE id = 1`,
	).Scan(
		&meta.RunID, &meta.Repo, &meta.Filter, &meta.SnapshotAt, &meta.PolicyVersion, &meta.ExpectedTotal,
		&tel.StartedAtMs, &tel.FirstAcceptedAtMs, &tel.LeaseRetries, &tel.StaleRejected,
		&tel.DriverRestarts, &tel.IdleMs, &tel.FalseFinishes, &tel.OwnerInterventions,
		&tel.MutationsIssued, &tel.DuplicateMutations,
	)
	if err != nil {
		return ReconcileReport{}, err
	}
	items, err := s.ListItems(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}

	dispCounts := map[string]int{}
	mutCounts := map[string]int{}
	var readyN, leasedN, acceptedN, blockedN int
	for _, it := range items {
		switch it.State {
		case StateReady:
			readyN++
			dispCounts["unaccounted"]++
		case StateLeased:
			leasedN++
			dispCounts["unaccounted"]++
		case StateAccepted:
			acceptedN++
			dispCounts[it.Disposition]++
		case StateBlocked:
			blockedN++
			dispCounts[DispBlocked]++
		}
		vr := it.VerifiedResult
		if vr == "" {
			vr = VerifyPending
		}
		mutCounts[vr]++
	}

	dispTotal := 0
	for _, v := range dispCounts {
		dispTotal += v
	}
	mutTotal := 0
	for _, v := range mutCounts {
		mutTotal += v
	}
	if tel.FirstAcceptedAtMs > 0 && tel.FirstAcceptedAtMs >= tel.StartedAtMs {
		tel.TimeToFirstAcceptedMs = tel.FirstAcceptedAtMs - tel.StartedAtMs
	}
	elapsed := nowMs - tel.StartedAtMs
	if elapsed <= 0 {
		elapsed = 1
	}
	tel.ElapsedMs = elapsed
	hours := float64(elapsed) / 3600000.0
	tel.DispositionsPerHour = map[string]float64{}
	for k, v := range dispCounts {
		if k == "unaccounted" || v == 0 {
			continue
		}
		tel.DispositionsPerHour[k] = float64(v) / hours
	}

	quality, err := s.qualitySummary(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	accounted := acceptedN + blockedN
	unaccounted := readyN + leasedN
	cov := CoverageSummary{
		ExpectedTotal: meta.ExpectedTotal,
		Accounted:     accounted,
		Decided:       acceptedN,
		Blocked:       blockedN,
		Unaccounted:   unaccounted,
	}
	if meta.ExpectedTotal > 0 {
		cov.DecidedRate = float64(acceptedN) / float64(meta.ExpectedTotal)
		cov.BlockedRate = float64(blockedN) / float64(meta.ExpectedTotal)
	}
	var commentsPosted int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM apply_intents WHERE comment_status = 'posted'`).Scan(&commentsPosted)
	effects := EffectsSummary{
		MutationsIssued:          tel.MutationsIssued,
		CommentsPosted:           commentsPosted,
		DuplicateMutations:       tel.DuplicateMutations,
		VerifiedChangedByRun:     mutCounts[VerifyChangedByRun],
		AlreadySatisfied:         mutCounts[VerifyAlreadySatisfied],
		ClosedAttributionUnknown: mutCounts[VerifyClosedAttributionUnknown],
		Unknown:                  mutCounts[VerifyUnknown],
	}

	return ReconcileReport{
		Meta:              meta,
		Coverage:          cov,
		Quality:           quality,
		Effects:           effects,
		DispositionCounts: dispCounts,
		DispositionTotal:  dispTotal,
		MutationCounts:    mutCounts,
		MutationTotal:     mutTotal,
		ReadyCount:        readyN,
		LeasedCount:       leasedN,
		AcceptedCount:     acceptedN,
		BlockedCount:      blockedN,
		Complete:          readyN == 0 && leasedN == 0 && dispTotal == meta.ExpectedTotal && mutTotal == meta.ExpectedTotal,
		Telemetry:         tel,
	}, nil
}

var (
	ErrCoordinatorActive   = errors.New("triage: another coordinator holds the active lease")
	ErrCoordinatorLost     = errors.New("triage: coordinator lease expired or superseded by another owner")
	ErrIntentAlreadyExists = errors.New("triage: apply intent already exists for issue")
)

func (s *Store) AcquireCoordinator(ctx context.Context, ownerID string, ttl time.Duration, nowMs int64) (int64, error) {
	if strings.TrimSpace(ownerID) == "" {
		return 0, errors.New("triage: coordinator owner id is required")
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	expiresAt := nowMs + ttl.Milliseconds()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return 0, err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	var curOwner string
	var curEpoch, curExp int64
	err = conn.QueryRowContext(ctx, `SELECT owner_id, epoch, expires_at_ms FROM coordinator_lease WHERE id = 1`).Scan(&curOwner, &curEpoch, &curExp)
	var nextEpoch int64
	if errors.Is(err, sql.ErrNoRows) {
		nextEpoch = 1
		if _, err := conn.ExecContext(ctx, `INSERT INTO coordinator_lease (id, owner_id, epoch, expires_at_ms) VALUES (1, ?, ?, ?)`, ownerID, nextEpoch, expiresAt); err != nil {
			return 0, err
		}
	} else if err != nil {
		return 0, err
	} else if curOwner != "" && curOwner != ownerID && curExp > nowMs {
		return 0, fmt.Errorf("%w (owner=%s)", ErrCoordinatorActive, curOwner)
	} else {
		nextEpoch = curEpoch + 1
		if _, err := conn.ExecContext(ctx, `UPDATE coordinator_lease SET owner_id = ?, epoch = ?, expires_at_ms = ? WHERE id = 1`, ownerID, nextEpoch, expiresAt); err != nil {
			return 0, err
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return 0, err
	}
	committed = true
	return nextEpoch, nil
}

func (s *Store) RenewCoordinator(ctx context.Context, ownerID string, epoch int64, ttl time.Duration, nowMs int64) error {
	if strings.TrimSpace(ownerID) == "" || epoch <= 0 {
		return ErrCoordinatorLost
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	expiresAt := nowMs + ttl.Milliseconds()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if conn != nil {
			if !committed {
				_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
			}
			_ = conn.Close()
		}
	}()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	var curOwner string
	var curEpoch, curExp int64
	err = conn.QueryRowContext(ctx, `SELECT owner_id, epoch, expires_at_ms FROM coordinator_lease WHERE id = 1`).Scan(&curOwner, &curEpoch, &curExp)
	if err != nil || curOwner != ownerID || curEpoch != epoch || curExp <= nowMs {
		return fmt.Errorf("%w (owner=%s epoch=%d activeOwner=%s activeEpoch=%d)", ErrCoordinatorLost, ownerID, epoch, curOwner, curEpoch)
	}
	if _, err := conn.ExecContext(ctx, `UPDATE coordinator_lease SET expires_at_ms = ? WHERE id = 1 AND owner_id = ? AND epoch = ?`, expiresAt, ownerID, epoch); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

func (s *Store) ReleaseCoordinator(ctx context.Context, ownerID string, epoch int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE coordinator_lease SET owner_id = '', expires_at_ms = 0 WHERE id = 1 AND owner_id = ? AND epoch = ?`, ownerID, epoch)
	return err
}

func (s *Store) ForceExpireDeadCoordinator(ctx context.Context, deadOwnerID string) error {
	if strings.TrimSpace(deadOwnerID) == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE coordinator_lease SET owner_id = '', expires_at_ms = 0 WHERE id = 1 AND owner_id = ?`, deadOwnerID)
	return err
}

func (s *Store) QuarantineItemFenced(ctx context.Context, ownerID string, epoch int64, ttl time.Duration, repo string, num int, reason string, nowMs int64) error {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if conn != nil {
			if !committed {
				_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
			}
			_ = conn.Close()
		}
	}()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	var curOwner string
	var curEpoch, curExp int64
	err = conn.QueryRowContext(ctx, `SELECT owner_id, epoch, expires_at_ms FROM coordinator_lease WHERE id = 1`).Scan(&curOwner, &curEpoch, &curExp)
	if err != nil || curOwner != ownerID || curEpoch != epoch || curExp <= nowMs {
		return fmt.Errorf("%w (owner=%s epoch=%d activeOwner=%s activeEpoch=%d)", ErrCoordinatorLost, ownerID, epoch, curOwner, curEpoch)
	}
	if _, err := conn.ExecContext(ctx,
		`UPDATE coordinator_lease SET expires_at_ms = ? WHERE id = 1 AND owner_id = ? AND epoch = ?`,
		nowMs+ttl.Milliseconds(), ownerID, epoch,
	); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx,
		`UPDATE items
		 SET state = 'blocked', disposition = 'blocked', required_effect = 'none', verified_result = 'blocked', blocker = ?, updated_at = ?
		 WHERE repo = ? AND issue_number = ?`,
		reason, nowMs, repo, num,
	); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

type applyIntent struct {
	Repo           string
	IssueNumber    int
	Action         string
	TargetRef      string
	BeforeState    string
	BeforeReceipts []string
	OwnerID        string
	OwnerEpoch     int64
	RunMarker      string
	CommentStatus  string
	CloseConfirmed bool
	CloseReceiptID string
	Status         string
}

func (s *Store) getApplyIntent(ctx context.Context, repo string, num int) (applyIntent, bool, error) {
	var in applyIntent
	var closeConf int
	var beforeRecStr string
	err := s.db.QueryRowContext(ctx,
		`SELECT repo, issue_number, action, target_ref, before_state, before_receipts, owner_id, owner_epoch, run_marker, comment_status, close_confirmed, close_receipt_id, status
		 FROM apply_intents WHERE repo = ? AND issue_number = ?`,
		repo, num,
	).Scan(&in.Repo, &in.IssueNumber, &in.Action, &in.TargetRef, &in.BeforeState, &beforeRecStr, &in.OwnerID, &in.OwnerEpoch, &in.RunMarker, &in.CommentStatus, &closeConf, &in.CloseReceiptID, &in.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return applyIntent{}, false, nil
	}
	if err != nil {
		return applyIntent{}, false, err
	}
	if strings.TrimSpace(beforeRecStr) != "" {
		in.BeforeReceipts = strings.Split(beforeRecStr, ",")
	}
	in.CloseConfirmed = closeConf != 0
	return in, true, nil
}

// AdmitApplyIntent atomically verifies coordinator lease ownership + non-expiry,
// rejects duplicate dispatch when an intent already exists, records the in_flight intent,
// renews the coordinator lease, and increments mutations_issued by effectUnits in one BEGIN IMMEDIATE transaction.
func (s *Store) AdmitApplyIntent(ctx context.Context, ownerID string, epoch int64, ttl time.Duration, in applyIntent, effectUnits int, nowMs int64) error {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	if effectUnits <= 0 {
		effectUnits = 1
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	commentStatus := in.CommentStatus
	if commentStatus == "" {
		commentStatus = CommentOutcomeNone
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if conn != nil {
			if !committed {
				_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
			}
			_ = conn.Close()
		}
	}()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	var curOwner string
	var curEpoch, curExp int64
	err = conn.QueryRowContext(ctx, `SELECT owner_id, epoch, expires_at_ms FROM coordinator_lease WHERE id = 1`).Scan(&curOwner, &curEpoch, &curExp)
	if err != nil || curOwner != ownerID || curEpoch != epoch || curExp <= nowMs {
		return fmt.Errorf("%w (owner=%s epoch=%d activeOwner=%s activeEpoch=%d)", ErrCoordinatorLost, ownerID, epoch, curOwner, curEpoch)
	}
	var existingStatus string
	err = conn.QueryRowContext(ctx, `SELECT status FROM apply_intents WHERE repo = ? AND issue_number = ?`, in.Repo, in.IssueNumber).Scan(&existingStatus)
	if err == nil {
		return fmt.Errorf("%w (%s#%d status=%s)", ErrIntentAlreadyExists, in.Repo, in.IssueNumber, existingStatus)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := conn.ExecContext(ctx,
		`UPDATE coordinator_lease SET expires_at_ms = ? WHERE id = 1 AND owner_id = ? AND epoch = ?`,
		nowMs+ttl.Milliseconds(), ownerID, epoch,
	); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO apply_intents (repo, issue_number, action, target_ref, before_state, before_receipts, owner_id, owner_epoch, run_marker, comment_status, close_confirmed, close_receipt_id, status, created_at_ms, updated_at_ms)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, 'in_flight', ?, ?)`,
		in.Repo, in.IssueNumber, in.Action, in.TargetRef, in.BeforeState, strings.Join(in.BeforeReceipts, ","), ownerID, epoch, in.RunMarker, commentStatus, in.CloseReceiptID, nowMs, nowMs,
	); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `UPDATE run_meta SET mutations_issued = mutations_issued + ? WHERE id = 1`, effectUnits); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

// AbortUnfiredApplyIntent deletes an admitted in_flight intent before any external write was sent
// and rolls back its reserved mutations_issued increment in one fenced BEGIN IMMEDIATE transaction.
func (s *Store) AbortUnfiredApplyIntent(ctx context.Context, ownerID string, epoch int64, repo string, num int, nowMs int64) error {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if conn != nil {
			if !committed {
				_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
			}
			_ = conn.Close()
		}
	}()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	var curOwner string
	var curEpoch, curExp int64
	err = conn.QueryRowContext(ctx, `SELECT owner_id, epoch, expires_at_ms FROM coordinator_lease WHERE id = 1`).Scan(&curOwner, &curEpoch, &curExp)
	if err != nil || curOwner != ownerID || curEpoch != epoch || curExp <= nowMs {
		return fmt.Errorf("%w (owner=%s epoch=%d activeOwner=%s activeEpoch=%d)", ErrCoordinatorLost, ownerID, epoch, curOwner, curEpoch)
	}
	res, err := conn.ExecContext(ctx, `DELETE FROM apply_intents WHERE repo = ? AND issue_number = ? AND status = 'in_flight' AND owner_id = ? AND owner_epoch = ?`, repo, num, ownerID, epoch)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		if _, err := conn.ExecContext(ctx, `UPDATE run_meta SET mutations_issued = CASE WHEN mutations_issued > 0 THEN mutations_issued - 1 ELSE 0 END WHERE id = 1`); err != nil {
			return err
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

// ReconcileApplyOutcome commits apply_intents (status, comment_status, close_confirmed, close_receipt_id)
// and item verified_result/blocker in a single atomic BEGIN IMMEDIATE transaction, fenced by current coordinator ownership.
func (s *Store) ReconcileApplyOutcome(ctx context.Context, ownerID string, epoch int64, ttl time.Duration, repo string, num int, intentStatus string, closeRes CloseResult, verifiedResult, blocker string, nowMs int64) error {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if conn != nil {
			if !committed {
				_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
			}
			_ = conn.Close()
		}
	}()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	var curOwner string
	var curEpoch, curExp int64
	err = conn.QueryRowContext(ctx, `SELECT owner_id, epoch, expires_at_ms FROM coordinator_lease WHERE id = 1`).Scan(&curOwner, &curEpoch, &curExp)
	if err != nil || curOwner != ownerID || curEpoch != epoch || curExp <= nowMs {
		return fmt.Errorf("%w (owner=%s epoch=%d activeOwner=%s activeEpoch=%d)", ErrCoordinatorLost, ownerID, epoch, curOwner, curEpoch)
	}
	if _, err := conn.ExecContext(ctx,
		`UPDATE coordinator_lease SET expires_at_ms = ? WHERE id = 1 AND owner_id = ? AND epoch = ?`,
		nowMs+ttl.Milliseconds(), ownerID, epoch,
	); err != nil {
		return err
	}
	if intentStatus != "" {
		closeConf := 0
		if closeRes.CloseConfirmed {
			closeConf = 1
		}
		commentOut := closeRes.CommentOutcome
		if commentOut == "" {
			commentOut = CommentOutcomeNone
		}
		if _, err := conn.ExecContext(ctx,
			`UPDATE apply_intents
			 SET status = ?,
			     comment_status = CASE WHEN ? != 'none' THEN ? ELSE comment_status END,
			     close_confirmed = CASE WHEN ? != 0 THEN 1 ELSE close_confirmed END,
			     close_receipt_id = CASE WHEN ? != '' THEN ? ELSE close_receipt_id END,
			     updated_at_ms = ?
			 WHERE repo = ? AND issue_number = ?`,
			intentStatus, commentOut, commentOut, closeConf, closeRes.CloseReceiptID, closeRes.CloseReceiptID, nowMs, repo, num,
		); err != nil {
			return err
		}
		if commentOut != CommentOutcomeNone {
			if _, err := conn.ExecContext(ctx, `UPDATE run_meta SET mutations_issued = mutations_issued + 1 WHERE id = 1`); err != nil {
				return err
			}
		}
	}
	if _, err := conn.ExecContext(ctx,
		`UPDATE items SET verified_result = ?, blocker = CASE WHEN ? != '' THEN ? ELSE blocker END, updated_at = ?
		 WHERE repo = ? AND issue_number = ?`,
		verifiedResult, blocker, blocker, nowMs, repo, num,
	); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

func (s *Store) recordApplyIntent(ctx context.Context, in applyIntent, nowMs int64) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO apply_intents (repo, issue_number, action, target_ref, before_state, owner_id, owner_epoch, run_marker, status, created_at_ms, updated_at_ms)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'in_flight', ?, ?)
		 ON CONFLICT(repo, issue_number) DO UPDATE SET status = 'in_flight', before_state = excluded.before_state, owner_id = excluded.owner_id, owner_epoch = excluded.owner_epoch, run_marker = excluded.run_marker, updated_at_ms = excluded.updated_at_ms`,
		in.Repo, in.IssueNumber, in.Action, in.TargetRef, in.BeforeState, in.OwnerID, in.OwnerEpoch, in.RunMarker, nowMs, nowMs,
	)
	return err
}

func (s *Store) RecordQualityReviews(ctx context.Context, reviews []QualityReview, nowMs int64) (QualitySummary, error) {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return QualitySummary{}, err
	}
	defer tx.Rollback()
	for _, r := range reviews {
		if strings.TrimSpace(r.Repo) == "" || r.IssueNumber <= 0 || strings.TrimSpace(r.Reviewer) == "" {
			return QualitySummary{}, fmt.Errorf("triage: invalid quality review row %+v", r)
		}
		agreed, wrong := 0, 0
		if r.Agreed {
			agreed = 1
		}
		if r.WrongClosure {
			wrong = 1
		}
		ts := r.ReviewedAtMs
		if ts <= 0 {
			ts = nowMs
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO quality_reviews (repo, issue_number, reviewer, category, agreed, wrong_closure, notes, reviewed_at_ms)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(repo, issue_number, reviewer) DO UPDATE SET category = excluded.category, agreed = excluded.agreed, wrong_closure = excluded.wrong_closure, notes = excluded.notes, reviewed_at_ms = excluded.reviewed_at_ms`,
			r.Repo, r.IssueNumber, r.Reviewer, r.Category, agreed, wrong, r.Notes, ts,
		); err != nil {
			return QualitySummary{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return QualitySummary{}, err
	}
	return s.qualitySummary(ctx)
}

func (s *Store) qualitySummary(ctx context.Context) (QualitySummary, error) {
	var q QualitySummary
	rows, err := s.db.QueryContext(ctx, `SELECT agreed, wrong_closure FROM quality_reviews`)
	if err != nil {
		return q, err
	}
	defer rows.Close()
	for rows.Next() {
		var agreed, wrong int
		if err := rows.Scan(&agreed, &wrong); err != nil {
			return q, err
		}
		q.Sampled++
		if agreed != 0 {
			q.Agreed++
		} else {
			q.Disagreed++
		}
		if wrong != 0 {
			q.WrongClosureCandidates++
		}
	}
	if err := rows.Err(); err != nil {
		return q, err
	}
	if q.Sampled > 0 {
		q.AgreementRate = float64(q.Agreed) / float64(q.Sampled)
	}
	return q, nil
}

// ExtendLeases pushes out the expiry of rows a live worker still holds.
func (s *Store) ExtendLeases(ctx context.Context, items []AssignedItem, ttl time.Duration, nowMs int64) error {
	for _, it := range items {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE items SET lease_expires_at = ? WHERE repo = ? AND issue_number = ? AND attempt_id = ? AND state = 'leased'`,
			nowMs+ttl.Milliseconds(), it.Repo, it.IssueNumber, it.AttemptID,
		); err != nil {
			return err
		}
	}
	return nil
}

// ReleaseLeases returns rows a worker never attempted (quota) without spending a retry.
func (s *Store) ReleaseLeases(ctx context.Context, items []AssignedItem, nowMs int64) error {
	for _, it := range items {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE items SET state = 'ready', attempts = attempts - 1, lease_expires_at = 0, worker_id = '', updated_at = ?
			 WHERE repo = ? AND issue_number = ? AND attempt_id = ? AND state = 'leased'`,
			nowMs, it.Repo, it.IssueNumber, it.AttemptID,
		); err != nil {
			return err
		}
	}
	return nil
}
