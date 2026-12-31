package triage

// This file is the closed adapter for the reconciled #304 queue and #305
// delivery worker. It is deliberately not wired to the regular triage CLI:
// callers must opt into ScratchOnly and provide a disposable provider/run
// directory. It performs no GitHub mutation, landing, hook dispatch, or issue
// closure.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	ScratchDeliverySchema         = "legion.triage.scratch-delivery.v1"
	CandidateDelivered            = "delivered"
	CandidateBlocked              = "blocked"
	CandidateFailed               = "failed"
	CandidateUnknown              = "unknown"
	JudgePass                     = "pass"
	JudgeFail                     = "fail"
	JudgeBlocked                  = "blocked"
	JudgeUnknown                  = "unknown"
	CandidateDeliveredDisposition = "candidate_delivered"
	ScratchIntegrationSchema      = "legion.triage.scratch-integration.v1"
)

// ScratchDeliverySpec binds a queue run to one immutable source revision.
// ScratchOnly must be true; the adapter has no production/landing mode.
type ScratchDeliverySpec struct {
	ScratchOnly    bool
	RunID          string
	PlanRevision   int
	OrderRevision  int
	Repo           string
	RepoDir        string
	Base           string
	ExpectedTree   string
	RunDir         string
	Provider       Provider
	DependencySpec string
	Filter         string
	WorkerID       string
	ClaudeBin      string
	Model          string
	Budget         string
	AttemptTimeout time.Duration
	CheckTimeout   time.Duration
	BatchSize      int
	Concurrency    int
	MaxAttempts    int
	CombinedCheck  string
}

// ScratchDeliveryReceipt is the adapter's durable typed result. A queue
// receipt is submitted only after this identity and independent check pass.
type ScratchDeliveryReceipt struct {
	Schema             string    `json:"schema"`
	RequestID          string    `json:"requestId"`
	RunID              string    `json:"runId"`
	PlanRevision       int       `json:"planRevision"`
	OrderID            string    `json:"orderId"`
	Repo               string    `json:"repo"`
	IssueNumber        int       `json:"issueNumber"`
	OrderRevision      int       `json:"orderRevision"`
	AttemptID          int64     `json:"attemptId"`
	Base               string    `json:"base"`
	Candidate          string    `json:"candidate,omitempty"`
	CandidateTree      string    `json:"candidateTree,omitempty"`
	CandidateState     string    `json:"candidateState"`
	JudgeState         string    `json:"judgeState"`
	Disposition        string    `json:"disposition"`
	Evidence           string    `json:"evidence,omitempty"`
	Reason             string    `json:"reason,omitempty"`
	Files              []string  `json:"files,omitempty"`
	RecordedAt         time.Time `json:"recordedAt"`
	IssueContentDigest string    `json:"issueContentDigest"`
}

// ScratchIntegrationReceipt records independent proof for an exact candidate
// and the integrated outcomes that were already accepted before it. It has no
// landing or provider effect.
type ScratchIntegrationReceipt struct {
	Schema             string                     `json:"schema"`
	RequestID          string                     `json:"requestId"`
	RunID              string                     `json:"runId"`
	PlanRevision       int                        `json:"planRevision"`
	OrderRevision      int                        `json:"orderRevision"`
	OrderID            string                     `json:"orderId"`
	Repo               string                     `json:"repo"`
	IssueNumber        int                        `json:"issueNumber"`
	Base               string                     `json:"base"`
	Candidate          string                     `json:"candidate"`
	CandidateTree      string                     `json:"candidateTree"`
	IssueContentDigest string                     `json:"issueContentDigest"`
	Prior              []ScratchIntegratedOutcome `json:"prior,omitempty"`
	JudgeState         string                     `json:"judgeState"`
	Disposition        string                     `json:"disposition"`
	Evidence           string                     `json:"evidence,omitempty"`
	Reason             string                     `json:"reason,omitempty"`
	RecordedAt         time.Time                  `json:"recordedAt"`
}

type ScratchIntegratedOutcome struct {
	OrderID   string `json:"orderId"`
	Candidate string `json:"candidate"`
	Base      string `json:"base"`
	Tree      string `json:"tree"`
}

func (s ScratchDeliverySpec) validate() error {
	switch {
	case !s.ScratchOnly:
		return errors.New("triage scratch delivery: ScratchOnly is required")
	case strings.TrimSpace(s.RunID) == "" || s.PlanRevision < 1 || s.OrderRevision < 1:
		return errors.New("triage scratch delivery: run ID and positive plan/order revisions are required")
	case strings.TrimSpace(s.Repo) == "" || strings.TrimSpace(s.RepoDir) == "" || strings.TrimSpace(s.Base) == "" || strings.TrimSpace(s.ExpectedTree) == "":
		return errors.New("triage scratch delivery: repo, repository directory, base, and expected source tree are required")
	case strings.TrimSpace(s.ClaudeBin) == "":
		return errors.New("triage scratch delivery: explicit fixture worker executable is required")
	case s.Provider == nil:
		return errors.New("triage scratch delivery: closed provider is required")
	case strings.TrimSpace(s.RunDir) == "":
		return errors.New("triage scratch delivery: run directory is required")
	}
	if strings.TrimSpace(s.CombinedCheck) != "" {
		if _, err := safeCommand(context.Background(), s.CombinedCheck); err != nil {
			return fmt.Errorf("triage scratch delivery: combined check: %w", err)
		}
	}
	if s.Filter == "" {
		s.Filter = "state:open"
	}
	return nil
}

// RunScratchDelivery runs the actual triage queue and #305 worker in a
// disposable-only envelope. Dependency edges are frozen before leasing;
// RunDriverOnce reuses the queue's leases, receipts, retry and recovery code.
func RunScratchDelivery(ctx context.Context, spec ScratchDeliverySpec) (ReconcileReport, error) {
	if err := spec.validate(); err != nil {
		return ReconcileReport{}, err
	}
	if err := os.MkdirAll(spec.RunDir, 0o700); err != nil {
		return ReconcileReport{}, err
	}
	store, err := OpenStore(spec.RunDir)
	if err != nil {
		return ReconcileReport{}, err
	}
	defer store.Close()
	filter := spec.Filter
	if filter == "" {
		filter = "state:open"
	}
	d := deliverer{bin: spec.ClaudeBin, model: spec.Model, budget: spec.Budget, repoDir: spec.RepoDir, base: spec.Base, runDir: spec.RunDir,
		attemptTimeout: spec.AttemptTimeout, checkTimeout: spec.CheckTimeout, safeChecks: true, planRevision: spec.PlanRevision, orderRevision: spec.OrderRevision}
	if d.attemptTimeout <= 0 {
		d.attemptTimeout = 20 * time.Minute
	}
	if d.checkTimeout <= 0 {
		d.checkTimeout = 30 * time.Minute
	}
	for {
		rep, err := RunDriverOnce(ctx, store, spec.Provider, func(workerCtx context.Context, batch WorkerBatch) ([]Receipt, error) {
			return runScratchBatch(workerCtx, spec, d, batch)
		}, DriverConfig{
			RunID: spec.RunID, Repo: spec.Repo, Filter: filter, Deps: spec.DependencySpec,
			BatchSize: spec.BatchSize, Concurrency: spec.Concurrency, MaxAttempts: spec.MaxAttempts,
			WorkerTimeout: maxDuration(spec.AttemptTimeout, 30*time.Minute),
		})
		if err != nil || strings.TrimSpace(spec.CombinedCheck) == "" {
			return rep, err
		}
		candidate, ok, err := nextScratchCandidate(ctx, store, spec)
		if err != nil || !ok {
			return rep, err
		}
		integrated, err := integrateScratchCandidate(ctx, store, spec, candidate)
		if err != nil {
			return rep, err
		}
		if !integrated {
			rep.Complete = false
			return rep, nil
		}
		// Successor work must be based on the exact integrated tip, not the
		// original request base. Its expected source tree is updated together.
		spec.Base = candidate.Candidate
		spec.ExpectedTree = candidate.CandidateTree
		d.base, d.planRevision, d.orderRevision = spec.Base, spec.PlanRevision, spec.OrderRevision
		if err := store.OpenMetDependencies(ctx, time.Now().UnixMilli()); err != nil {
			return rep, err
		}
	}
}

func maxDuration(value, fallback time.Duration) time.Duration {
	if value > 0 {
		return value
	}
	return fallback
}

func runScratchBatch(ctx context.Context, spec ScratchDeliverySpec, d deliverer, batch WorkerBatch) ([]Receipt, error) {
	receipts := make([]Receipt, 0, len(batch.Items))
	for _, item := range batch.Items {
		ticket, err := ticketFromItem(item)
		if err != nil {
			receipts = append(receipts, blockedReceipt(item, err.Error()))
			continue
		}
		result, err := d.deliver(ctx, ticket)
		if err != nil {
			receipts = append(receipts, blockedReceipt(item, err.Error()))
			continue
		}
		identity, err := deliveryCandidate(ctx, d, spec, ticket, item, result)
		if err != nil {
			receipts = append(receipts, blockedReceipt(item, err.Error()))
			continue
		}
		if err := persistScratchReceipt(spec.RunDir, identity); err != nil {
			return receipts, err
		}
		r := Receipt{Repo: item.Repo, IssueNumber: item.IssueNumber, AttemptID: item.AttemptID,
			IssueContentDigest: item.IssueContentDigest, Disposition: DispKeepOpen,
			EvidenceURL: identity.Evidence, Notes: identity.Reason}
		if identity.CandidateState != CandidateDelivered || identity.JudgeState != JudgePass {
			r.Disposition, r.Blocker = DispBlocked, firstNonEmpty(identity.Reason, "candidate or independent judge did not pass")
		}
		receipts = append(receipts, r)
	}
	return receipts, nil
}

func ticketFromItem(item AssignedItem) (Ticket, error) {
	var ticket Ticket
	if err := json.Unmarshal([]byte(item.Body), &ticket); err != nil {
		return Ticket{}, fmt.Errorf("item %s#%d is not a ticket: %w", item.Repo, item.IssueNumber, err)
	}
	if ticket.Number != item.IssueNumber {
		return Ticket{}, errors.New("ticket number does not match the issue")
	}
	if err := ticket.validate(); err != nil {
		return Ticket{}, err
	}
	return ticket, nil
}

func blockedReceipt(item AssignedItem, reason string) Receipt {
	return Receipt{Repo: item.Repo, IssueNumber: item.IssueNumber, AttemptID: item.AttemptID,
		IssueContentDigest: item.IssueContentDigest, Disposition: DispBlocked, Blocker: firstNonEmpty(strings.TrimSpace(reason), "scratch delivery blocked")}
}

func deliveryCandidate(ctx context.Context, d deliverer, spec ScratchDeliverySpec, ticket Ticket, item AssignedItem, result deliveryResult) (ScratchDeliveryReceipt, error) {
	receipt := ScratchDeliveryReceipt{Schema: ScratchDeliverySchema, RequestID: fmt.Sprintf("%s/%s/p%d/o%d/a%d", spec.RunID, ticket.ID, spec.PlanRevision, spec.OrderRevision, item.AttemptID), RunID: spec.RunID, PlanRevision: spec.PlanRevision, OrderID: ticket.ID, Repo: item.Repo, IssueNumber: item.IssueNumber, OrderRevision: spec.OrderRevision, AttemptID: item.AttemptID, Base: spec.Base, CandidateState: CandidateUnknown, JudgeState: JudgeUnknown, Disposition: DispBlocked, RecordedAt: time.Now().UTC()}
	receipt.IssueContentDigest = item.IssueContentDigest
	tree := filepath.Join(spec.RunDir, "worktrees", ticket.ID)
	if result.Commit == "" || result.Disposition != DispDelivered {
		receipt.CandidateState, receipt.Reason = CandidateFailed, "delivery returned no passing candidate commit"
		return receipt, nil
	}
	if result.TicketID != ticket.ID || result.TicketHash != digestTicket(ticket) || result.Base != spec.Base || result.PlanRevision != spec.PlanRevision || result.OrderRevision != spec.OrderRevision {
		receipt.CandidateState, receipt.Reason = CandidateUnknown, "candidate result is not bound to ticket, source revision, or order revision"
		return receipt, nil
	}
	head, err := git(ctx, tree, "rev-parse", "HEAD")
	if err != nil || head != result.Commit {
		receipt.CandidateState, receipt.Reason = CandidateUnknown, "candidate result is not the current worktree head"
		return receipt, nil
	}
	commit, err := git(ctx, tree, "rev-parse", result.Commit+"^{commit}")
	if err != nil || commit != result.Commit {
		receipt.CandidateState, receipt.Reason = CandidateUnknown, "candidate commit cannot be read back"
		return receipt, nil
	}
	if spec.Base != "" {
		if base, e := git(ctx, tree, "rev-parse", spec.Base+"^{commit}"); e != nil || base != spec.Base {
			receipt.CandidateState, receipt.Reason = CandidateUnknown, "candidate base changed"
			return receipt, nil
		}
		if _, e := git(ctx, tree, "merge-base", "--is-ancestor", spec.Base, result.Commit); e != nil {
			receipt.CandidateState, receipt.Reason = CandidateUnknown, "candidate is not based on requested source revision"
			return receipt, nil
		}
	}
	if spec.ExpectedTree != "" {
		baseTree, e := git(ctx, tree, "rev-parse", spec.Base+"^{tree}")
		if e != nil || baseTree != spec.ExpectedTree {
			receipt.CandidateState, receipt.Reason = CandidateUnknown, "candidate source tree does not match request"
			return receipt, nil
		}
	}
	candidateTree, err := git(ctx, tree, "rev-parse", result.Commit+"^{tree}")
	if err != nil {
		receipt.CandidateState, receipt.Reason = CandidateUnknown, "candidate tree cannot be read back"
		return receipt, nil
	}
	files, err := git(ctx, tree, "diff", "--name-only", spec.Base+".."+result.Commit)
	if err != nil {
		receipt.CandidateState, receipt.Reason = CandidateUnknown, "candidate scope cannot be read"
		return receipt, nil
	}
	receipt.Files = splitSortedLines(files)
	if err := allowedDeliveryScope(receipt.Files, ticket.Files); err != nil {
		receipt.CandidateState, receipt.Reason = CandidateBlocked, err.Error()
		return receipt, nil
	}
	receipt.Candidate, receipt.CandidateTree, receipt.CandidateState = result.Commit, candidateTree, CandidateDelivered
	code, output, err := d.check(ctx, ticket, tree)
	if err != nil {
		receipt.Reason, receipt.JudgeState = err.Error(), JudgeUnknown
		return receipt, nil
	}
	switch {
	case code == 0:
		receipt.JudgeState, receipt.Disposition, receipt.Evidence = JudgePass, CandidateDeliveredDisposition, "scratch:"+result.Commit
	case code == checkBlockedExit:
		receipt.JudgeState, receipt.Reason = JudgeBlocked, strings.TrimSpace(string(output))
	default:
		receipt.JudgeState, receipt.Reason = JudgeFail, lastLine(output)
	}
	return receipt, nil
}

func nextScratchCandidate(ctx context.Context, store *Store, spec ScratchDeliverySpec) (ScratchDeliveryReceipt, bool, error) {
	items, err := store.ListItems(ctx)
	if err != nil {
		return ScratchDeliveryReceipt{}, false, err
	}
	byNumber := map[int]ItemRow{}
	for _, item := range items {
		byNumber[item.IssueNumber] = item
	}
	receipts, err := loadScratchDeliveryReceipts(spec.RunDir)
	if err != nil {
		return ScratchDeliveryReceipt{}, false, err
	}
	integrations, err := loadScratchIntegrationReceipts(spec.RunDir)
	if err != nil {
		return ScratchDeliveryReceipt{}, false, err
	}
	for _, candidate := range receipts {
		if candidate.RunID != spec.RunID || candidate.PlanRevision != spec.PlanRevision || candidate.OrderRevision != spec.OrderRevision || candidate.Base != spec.Base || candidate.CandidateState != CandidateDelivered || candidate.JudgeState != JudgePass {
			continue
		}
		item := byNumber[candidate.IssueNumber]
		var ticket Ticket
		if json.Unmarshal([]byte(item.Body), &ticket) != nil || ticket.ID != candidate.OrderID || item.Repo != candidate.Repo || item.AttemptID != candidate.AttemptID || item.State != StateAccepted || item.Disposition != DispKeepOpen || item.IssueContentDigest != candidate.IssueContentDigest || item.EvidenceURL != candidate.Evidence {
			continue
		}
		alreadyJudged := false
		for _, integration := range integrations {
			if integration.RunID == candidate.RunID && integration.OrderID == candidate.OrderID && integration.Candidate == candidate.Candidate && integration.Base == candidate.Base {
				alreadyJudged = true
				break
			}
		}
		if !alreadyJudged {
			return candidate, true, nil
		}
	}
	return ScratchDeliveryReceipt{}, false, nil
}

func integrateScratchCandidate(ctx context.Context, store *Store, spec ScratchDeliverySpec, candidate ScratchDeliveryReceipt) (bool, error) {
	tree := filepath.Join(spec.RunDir, "worktrees", candidate.OrderID)
	head, err := git(ctx, tree, "rev-parse", "HEAD")
	if err != nil || head != candidate.Candidate {
		return false, fmt.Errorf("scratch integration: candidate %s is not current worktree head", candidate.OrderID)
	}
	prior, err := integratedScratchOutcomes(ctx, store, spec)
	if err != nil {
		return false, err
	}
	for _, outcome := range prior {
		if _, err := git(ctx, spec.RepoDir, "merge-base", "--is-ancestor", outcome.Candidate, candidate.Candidate); err != nil {
			return false, recordScratchIntegrationFailure(spec, candidate, prior, "candidate does not contain every prior integrated outcome")
		}
	}
	request := struct {
		Schema        string                     `json:"schema"`
		RunID         string                     `json:"runId"`
		PlanRevision  int                        `json:"planRevision"`
		OrderRevision int                        `json:"orderRevision"`
		Candidate     ScratchDeliveryReceipt     `json:"candidate"`
		Prior         []ScratchIntegratedOutcome `json:"prior"`
	}{ScratchIntegrationSchema, spec.RunID, spec.PlanRevision, spec.OrderRevision, candidate, prior}
	raw, err := json.MarshalIndent(request, "", "  ")
	if err != nil {
		return false, err
	}
	dir := filepath.Join(spec.RunDir, "scratch-integration")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	requestPath := filepath.Join(dir, strings.NewReplacer("/", "_", "\\", "_").Replace(candidate.RequestID)+".in.json")
	if err := os.WriteFile(requestPath, raw, 0o600); err != nil {
		return false, err
	}
	judgeCtx, cancel := context.WithTimeout(ctx, maxDuration(spec.CheckTimeout, 30*time.Minute))
	defer cancel()
	cmd, err := safeCommand(judgeCtx, spec.CombinedCheck)
	if err != nil {
		return false, err
	}
	cmd.Dir = tree
	cmd.Env = append(os.Environ(),
		"LEGION_TRIAGE_COMBINED_REQUEST_FILE="+requestPath,
		"LEGION_TRIAGE_RUN_DIR="+spec.RunDir,
		"LEGION_TRIAGE_CANDIDATE_SHA="+candidate.Candidate,
		"LEGION_TRIAGE_BASE_SHA="+candidate.Base,
	)
	output, runErr := cmd.CombinedOutput()
	if runErr != nil {
		reason := strings.TrimSpace(string(output))
		if reason == "" {
			reason = runErr.Error()
		}
		return false, recordScratchIntegrationFailure(spec, candidate, prior, reason)
	}
	tip, headErr := git(ctx, tree, "rev-parse", "HEAD")
	state, stateErr := git(ctx, tree, "status", "--porcelain")
	treeID, treeErr := git(ctx, tree, "rev-parse", "HEAD^{tree}")
	if headErr != nil || stateErr != nil || treeErr != nil || tip != candidate.Candidate || state != "" || treeID != candidate.CandidateTree {
		return false, recordScratchIntegrationFailure(spec, candidate, prior, "combined check changed the candidate")
	}
	integration := ScratchIntegrationReceipt{
		Schema: ScratchIntegrationSchema, RequestID: candidate.RequestID + "/combined", RunID: spec.RunID,
		PlanRevision: spec.PlanRevision, OrderRevision: spec.OrderRevision, OrderID: candidate.OrderID,
		Repo: candidate.Repo, IssueNumber: candidate.IssueNumber,
		Base: candidate.Base, Candidate: candidate.Candidate, CandidateTree: candidate.CandidateTree,
		IssueContentDigest: candidate.IssueContentDigest, Prior: prior, JudgeState: JudgePass,
		Disposition: DispImplemented, Evidence: "scratch-integrated:" + candidate.Candidate, RecordedAt: time.Now().UTC(),
	}
	if err := persistScratchIntegration(spec.RunDir, integration); err != nil {
		return false, err
	}
	if err := releaseScratchIntegration(ctx, store, integration); err != nil {
		return false, err
	}
	return true, nil
}

func integratedScratchOutcomes(ctx context.Context, store *Store, spec ScratchDeliverySpec) ([]ScratchIntegratedOutcome, error) {
	integrations, err := loadScratchIntegrationReceipts(spec.RunDir)
	if err != nil {
		return nil, err
	}
	items, err := store.ListItems(ctx)
	if err != nil {
		return nil, err
	}
	byKey := map[string]ItemRow{}
	for _, item := range items {
		byKey[fmt.Sprintf("%s#%d", item.Repo, item.IssueNumber)] = item
	}
	var out []ScratchIntegratedOutcome
	for _, integration := range integrations {
		if integration.RunID != spec.RunID || integration.PlanRevision != spec.PlanRevision || integration.JudgeState != JudgePass || integration.Disposition != DispImplemented {
			continue
		}
		var row ItemRow
		for _, item := range byKey {
			var ticket Ticket
			if json.Unmarshal([]byte(item.Body), &ticket) == nil && ticket.ID == integration.OrderID {
				row = item
				break
			}
		}
		if row.IssueNumber == 0 || row.State != StateAccepted || row.Disposition != DispImplemented || row.ReviewedContentDigest != integration.IssueContentDigest {
			return nil, fmt.Errorf("scratch integration: stored outcome for %s is no longer valid", integration.OrderID)
		}
		out = append(out, ScratchIntegratedOutcome{OrderID: integration.OrderID, Candidate: integration.Candidate, Base: integration.Base, Tree: integration.CandidateTree})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OrderID < out[j].OrderID })
	return out, nil
}

func releaseScratchIntegration(ctx context.Context, store *Store, integration ScratchIntegrationReceipt) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var state, disposition, digest string
	if err := tx.QueryRowContext(ctx, `SELECT state, disposition, content_digest FROM items WHERE repo = ? AND issue_number = ?`, integration.Repo, integration.IssueNumber).Scan(&state, &disposition, &digest); err != nil {
		return fmt.Errorf("scratch integration: order %s is not in this run: %w", integration.OrderID, err)
	}
	if state != StateAccepted || disposition != DispKeepOpen || digest != integration.IssueContentDigest {
		return fmt.Errorf("scratch integration: order %s is not the matching accepted candidate", integration.OrderID)
	}
	res, err := tx.ExecContext(ctx, `UPDATE items SET disposition = ?, evidence_url = ?, reviewed_content_digest = ?, required_effect = 'none', verified_result = 'pending', notes = ?, blocker = '', waiting = 0, updated_at = ? WHERE repo = ? AND issue_number = ? AND state = ? AND disposition = ? AND content_digest = ?`, DispImplemented, integration.Evidence, integration.IssueContentDigest, "independent combined scratch proof for "+integration.Candidate, time.Now().UnixMilli(), integration.Repo, integration.IssueNumber, StateAccepted, DispKeepOpen, integration.IssueContentDigest)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("scratch integration: candidate changed before release")
	}
	return tx.Commit()
}

func recordScratchIntegrationFailure(spec ScratchDeliverySpec, candidate ScratchDeliveryReceipt, prior []ScratchIntegratedOutcome, reason string) error {
	return persistScratchIntegration(spec.RunDir, ScratchIntegrationReceipt{
		Schema: ScratchIntegrationSchema, RequestID: candidate.RequestID + "/combined", RunID: spec.RunID,
		PlanRevision: spec.PlanRevision, OrderRevision: spec.OrderRevision, OrderID: candidate.OrderID,
		Repo: candidate.Repo, IssueNumber: candidate.IssueNumber,
		Base: candidate.Base, Candidate: candidate.Candidate, CandidateTree: candidate.CandidateTree,
		IssueContentDigest: candidate.IssueContentDigest, Prior: prior, JudgeState: JudgeFail,
		Disposition: DispKeepOpen, Reason: reason, RecordedAt: time.Now().UTC(),
	})
}

func loadScratchDeliveryReceipts(runDir string) ([]ScratchDeliveryReceipt, error) {
	return loadScratchJSON(runDir, "scratch-receipts", func(raw []byte) (ScratchDeliveryReceipt, error) {
		var r ScratchDeliveryReceipt
		err := json.Unmarshal(raw, &r)
		return r, err
	})
}

func loadScratchIntegrationReceipts(runDir string) ([]ScratchIntegrationReceipt, error) {
	return loadScratchJSON(runDir, "scratch-integration", func(raw []byte) (ScratchIntegrationReceipt, error) {
		var r ScratchIntegrationReceipt
		err := json.Unmarshal(raw, &r)
		return r, err
	})
}

func loadScratchJSON[T any](runDir, subdir string, decode func([]byte) (T, error)) ([]T, error) {
	entries, err := os.ReadDir(filepath.Join(runDir, subdir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []T
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || strings.HasSuffix(entry.Name(), ".in.json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(runDir, subdir, entry.Name()))
		if err != nil {
			return nil, err
		}
		value, err := decode(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

func splitSortedLines(raw string) []string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, filepath.ToSlash(line))
		}
	}
	sort.Strings(out)
	return out
}

func allowedDeliveryScope(files, allowed []string) error {
	if len(allowed) == 0 {
		return errors.New("candidate scope is empty")
	}
	for _, file := range files {
		ok := false
		for _, root := range allowed {
			root = filepath.ToSlash(filepath.Clean(root))
			if root == ".." || strings.HasPrefix(root, "../") || filepath.IsAbs(root) {
				return fmt.Errorf("ticket scope is not relative: %s", root)
			}
			if root == "." || file == root || strings.HasPrefix(file, root+"/") {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("candidate changed file outside ticket scope: %s", file)
		}
	}
	return nil
}

func persistScratchReceipt(runDir string, receipt ScratchDeliveryReceipt) error {
	dir := filepath.Join(runDir, "scratch-receipts")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name := strings.NewReplacer("/", "_", "\\", "_", "#", "_").Replace(receipt.RequestID) + ".json"
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, name+".tmp")
	path := filepath.Join(dir, name)
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func persistScratchIntegration(runDir string, receipt ScratchIntegrationReceipt) error {
	dir := filepath.Join(runDir, "scratch-integration")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name := strings.NewReplacer("/", "_", "\\", "_", "#", "_").Replace(receipt.RequestID) + ".json"
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, name+".tmp")
	path := filepath.Join(dir, name)
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
