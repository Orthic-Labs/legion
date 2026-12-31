package triage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DepsFromBody reads each issue's own "Depends on: #12, #15" or "Blocked by: owner/repo#3" lines.
// Any other non-empty value is the path of a JSON file {"15": [12, 13]} that replaces the lines of the issues it lists.
const DepsFromBody = "body"

const (
	depInternal = "internal"
	depOpen     = "open"
	depClosed   = "closed"
)

var (
	depLineRE = regexp.MustCompile(`(?im)^[\s>*_-]*(?:depends on|blocked by)[*_\s]*:[*_\s]*(.+)$`)
	depRefRE  = regexp.MustCompile(`(?:github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/issues/|(?:([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+))?#)([0-9]+)`)
)

func parseDependencies(self nodeKey, body string) []nodeKey {
	var out []nodeKey
	for _, line := range depLineRE.FindAllStringSubmatch(body, -1) {
		for _, m := range depRefRE.FindAllStringSubmatch(line[1], -1) {
			n, err := strconv.Atoi(m[3])
			if err != nil || n <= 0 {
				continue
			}
			k := nodeKey{self.repo, n}
			if m[1]+m[2] != "" {
				k.repo = m[1] + m[2]
			}
			if k != self && !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}

func readDependencyFile(path string) (map[int][]int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("triage: --deps takes %q or a JSON file: %w", DepsFromBody, err)
	}
	listed := map[int][]int{}
	if err := json.Unmarshal(raw, &listed); err != nil {
		return nil, fmt.Errorf("triage: dependency file %s: %w", path, err)
	}
	return listed, nil
}

// RecordDependencies stores which issues each frozen issue waits for. An issue outside the run counts as
// done only when the provider reports it closed; it is read again at every start.
func (s *Store) RecordDependencies(ctx context.Context, provider Provider, source string) error {
	if source == "" {
		return nil
	}
	listed := map[int][]int{}
	if source != DepsFromBody {
		var err error
		if listed, err = readDependencyFile(source); err != nil {
			return err
		}
	}
	items, err := s.ListItems(ctx)
	if err != nil {
		return err
	}
	inRun := map[nodeKey]bool{}
	for _, it := range items {
		inRun[nodeKey{it.Repo, it.IssueNumber}] = true
	}
	deps := map[nodeKey][]nodeKey{}
	outside := map[nodeKey]string{}
	for _, it := range items {
		self := nodeKey{it.Repo, it.IssueNumber}
		if nums, ok := listed[it.IssueNumber]; ok {
			for _, n := range nums {
				if k := (nodeKey{it.Repo, n}); n > 0 && k != self && !slices.Contains(deps[self], k) {
					deps[self] = append(deps[self], k)
				}
			}
		} else {
			deps[self] = parseDependencies(self, it.Body)
		}
		for _, d := range deps[self] {
			if inRun[d] || outside[d] != "" {
				continue
			}
			if provider == nil {
				return fmt.Errorf("triage: %s depends on %s outside this run and no provider can read it", self, d)
			}
			live, err := provider.GetIssueState(ctx, d.repo, d.num)
			if err != nil {
				return fmt.Errorf("triage: %s depends on %s outside this run: %w", self, d, err)
			}
			outside[d] = depOpen
			if live.State == "CLOSED" {
				outside[d] = depClosed
			}
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM issue_deps`); err != nil {
		return err
	}
	for self, ds := range deps {
		for _, d := range ds {
			state := depInternal
			if !inRun[d] {
				state = outside[d]
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO issue_deps (repo, issue_number, dep_repo, dep_number, dep_state) VALUES (?, ?, ?, ?, ?)`,
				self.repo, self.num, d.repo, d.num, state); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// unmetDepSQL is true for a row of items that waits for a dependency without a finished result.
const unmetDepSQL = `EXISTS (
	SELECT 1 FROM issue_deps d WHERE d.repo = items.repo AND d.issue_number = items.issue_number AND d.dep_state != 'closed'
	AND NOT EXISTS (SELECT 1 FROM items t WHERE t.repo = d.dep_repo AND t.issue_number = d.dep_number
	AND t.state = 'accepted' AND t.disposition = 'implemented'))`

type depRow struct {
	from, to nodeKey
	state    string
}

func (s *Store) loadDependencies(ctx context.Context) ([]depRow, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT repo, issue_number, dep_repo, dep_number, dep_state FROM issue_deps ORDER BY repo, issue_number, dep_repo, dep_number`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []depRow
	for rows.Next() {
		var d depRow
		if err := rows.Scan(&d.from.repo, &d.from.num, &d.to.repo, &d.to.num, &d.state); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// waitingBehind lists, for every issue, the issues that cannot start before it, however far down the chain.
func waitingBehind(deps []depRow) map[nodeKey][]nodeKey {
	next := map[nodeKey][]nodeKey{}
	for _, d := range deps {
		if d.state != depClosed {
			next[d.to] = append(next[d.to], d.from)
		}
	}
	out := map[nodeKey][]nodeKey{}
	for root := range next {
		seen := map[nodeKey]bool{root: true}
		queue := []nodeKey{root}
		for len(queue) > 0 {
			k := queue[0]
			queue = queue[1:]
			for _, n := range next[k] {
				if !seen[n] {
					seen[n] = true
					queue = append(queue, n)
					out[root] = append(out[root], n)
				}
			}
		}
	}
	return out
}

func dependencyCycle(deps []depRow) []nodeKey {
	pending := map[nodeKey]int{}
	next := map[nodeKey][]nodeKey{}
	for _, d := range deps {
		if d.state == depInternal {
			pending[d.from]++
			if _, ok := pending[d.to]; !ok {
				pending[d.to] = 0
			}
			next[d.to] = append(next[d.to], d.from)
		}
	}
	var free []nodeKey
	for k, n := range pending {
		if n == 0 {
			free = append(free, k)
		}
	}
	for len(free) > 0 {
		k := free[0]
		free = free[1:]
		delete(pending, k)
		for _, n := range next[k] {
			if pending[n]--; pending[n] == 0 {
				free = append(free, n)
			}
		}
	}
	stuck := make([]nodeKey, 0, len(pending))
	behind := waitingBehind(deps)
	for k := range pending {
		if slices.ContainsFunc(next[k], func(n nodeKey) bool { return n == k || slices.Contains(behind[n], k) }) {
			stuck = append(stuck, k)
		}
	}
	sortKeys(stuck)
	return stuck
}

func sortKeys(ks []nodeKey) {
	sort.Slice(ks, func(i, j int) bool {
		if ks[i].repo != ks[j].repo {
			return ks[i].repo < ks[j].repo
		}
		return ks[i].num < ks[j].num
	})
}

// OpenMetDependencies makes issues ready again when what they waited for has finished since.
func (s *Store) OpenMetDependencies(ctx context.Context, nowMs int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE items SET state = 'ready', disposition = '', verified_result = 'pending', blocker = '', waiting = 0, updated_at = ?
		 WHERE waiting = 1 AND state = 'blocked' AND NOT `+unmetDepSQL, nowMs)
	return err
}

// BlockWaiting closes the run for issues that nothing left in it can open, and names what each waits for.
// Requeue opens them again. The caller makes sure no lease is running.
func (s *Store) BlockWaiting(ctx context.Context, nowMs int64) (int, error) {
	deps, err := s.loadDependencies(ctx)
	if err != nil || len(deps) == 0 {
		return 0, err
	}
	items, err := s.ListItems(ctx)
	if err != nil {
		return 0, err
	}
	byKey := map[nodeKey]ItemRow{}
	for _, it := range items {
		byKey[nodeKey{it.Repo, it.IssueNumber}] = it
	}
	waits := map[nodeKey][]string{}
	for _, d := range deps {
		if d.state == depClosed {
			continue
		}
		dep, ok := byKey[d.to]
		switch {
		case !ok:
			waits[d.from] = append(waits[d.from], d.to.String()+" (open, outside this run)")
		case dep.State == StateReady:
			waits[d.from] = append(waits[d.from], d.to.String()+" (waiting too)")
		case dep.State == StateBlocked || !finishedIntegrated(dep):
			waits[d.from] = append(waits[d.from], fmt.Sprintf("%s (%s)", d.to, dep.Disposition))
		}
	}
	n := 0
	for _, it := range items {
		w := waits[nodeKey{it.Repo, it.IssueNumber}]
		if it.State != StateReady || len(w) == 0 {
			continue
		}
		res, err := s.db.ExecContext(ctx,
			`UPDATE items SET state = 'blocked', disposition = 'blocked', verified_result = 'blocked', waiting = 1, blocker = ?, updated_at = ?
			 WHERE repo = ? AND issue_number = ? AND state = 'ready'`,
			"never started: depends on "+strings.Join(w, ", "), nowMs, it.Repo, it.IssueNumber)
		if err != nil {
			return n, err
		}
		c, _ := res.RowsAffected()
		n += int(c)
	}
	return n, nil
}

func finished(it ItemRow) bool {
	return finishedIntegrated(it)
}

// Dependency release requires integrated proof. Candidate delivery, pending
// qualification, and PR-ready states remain visible but cannot open children.
func finishedIntegrated(it ItemRow) bool {
	return it.State == StateAccepted && it.Disposition == DispImplemented
}

// Requeue gives settled issues a fresh set of attempts on their live text, tells the next worker why, and
// opens every issue that was only waiting. It refuses while a coordinator is running.
func (s *Store) Requeue(ctx context.Context, provider Provider, repo string, numbers []int, reason string, nowMs int64) (int, error) {
	if len(numbers) == 0 || strings.TrimSpace(reason) == "" {
		return 0, errors.New("triage requeue: issue numbers and a reason are required")
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	owner := fmt.Sprintf("requeue-%d", nowMs)
	epoch, err := s.AcquireCoordinator(ctx, owner, time.Minute, nowMs)
	if err != nil {
		return 0, err
	}
	defer func() { _ = s.ReleaseCoordinator(context.Background(), owner, epoch) }()
	live := make([]LiveIssueState, 0, len(numbers))
	for _, n := range numbers {
		is, err := provider.GetIssueState(ctx, repo, n)
		if err != nil {
			return 0, fmt.Errorf("triage requeue: read #%d: %w", n, err)
		}
		live = append(live, is)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for i, n := range numbers {
		res, err := tx.ExecContext(ctx,
			`UPDATE items
			 SET title = ?, body = ?, content_digest = ?, reviewed_content_digest = '',
			     state = 'ready', attempts = 0, lease_expires_at = 0, worker_id = '', waiting = 0, feedback = ?,
			     disposition = '', evidence_url = '', proposed_target = '', pr_head_sha = '', pr_checks_green = 0,
			     required_effect = 'none', verified_result = 'pending', blocker = '', updated_at = ?
			 WHERE repo = ? AND issue_number = ? AND state IN ('accepted', 'blocked')
			   AND NOT EXISTS (SELECT 1 FROM apply_intents a WHERE a.repo = items.repo AND a.issue_number = items.issue_number)`,
			live[i].Title, live[i].Body, ComputeIssueContentDigest(live[i].Title, live[i].Body), strings.TrimSpace(reason), nowMs, repo, n)
		if err != nil {
			return 0, err
		}
		if c, _ := res.RowsAffected(); c != 1 {
			return 0, fmt.Errorf("triage requeue: #%d is not a settled issue of this run without a pending write", n)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM edges WHERE from_repo = ? AND from_issue = ?`, repo, n); err != nil {
			return 0, err
		}
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE items SET state = 'ready', disposition = '', verified_result = 'pending', blocker = '', waiting = 0, updated_at = ?
		 WHERE waiting = 1 AND state = 'blocked'`, nowMs)
	if err != nil {
		return 0, err
	}
	opened, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(numbers) + int(opened), s.refreshCompactIndex(ctx)
}

type PlannedIssue struct {
	Repo   string   `json:"repo"`
	Number int      `json:"number"`
	Title  string   `json:"title"`
	Waits  []string `json:"waitsFor,omitempty"`
	Behind int      `json:"behind"`
}

type RunPlan struct {
	Total        int            `json:"total"`
	StartNow     int            `json:"startNow"`
	Waiting      int            `json:"waiting"`
	OpenOutside  []string       `json:"openOutsideRun,omitempty"`
	Cycle        []string       `json:"cycle,omitempty"`
	CannotFinish []string       `json:"cannotFinish,omitempty"`
	NeverStarts  int            `json:"neverStarts"`
	CanFinish    int            `json:"canFinish"`
	Issues       []PlannedIssue `json:"issues"`
}

// Plan reports what the recorded dependencies allow before any worker is paid. cannotFinish names issues
// the operator already knows this machine cannot finish.
func (s *Store) Plan(ctx context.Context, cannotFinish []int) (RunPlan, error) {
	items, err := s.ListItems(ctx)
	if err != nil {
		return RunPlan{}, err
	}
	deps, err := s.loadDependencies(ctx)
	if err != nil {
		return RunPlan{}, err
	}
	behind := waitingBehind(deps)
	cycle := dependencyCycle(deps)
	waits := map[nodeKey][]string{}
	lost := map[nodeKey]bool{}
	dead := map[nodeKey]bool{}
	plan := RunPlan{Total: len(items)}
	lose := func(root nodeKey) {
		for _, k := range behind[root] {
			lost[k] = true
		}
	}
	for _, d := range deps {
		if d.state == depClosed {
			continue
		}
		waits[d.from] = append(waits[d.from], d.to.String())
		if d.state == depOpen {
			if !slices.Contains(plan.OpenOutside, d.to.String()) {
				plan.OpenOutside = append(plan.OpenOutside, d.to.String())
			}
			lose(d.to)
		}
	}
	for _, k := range cycle {
		plan.Cycle = append(plan.Cycle, k.String())
		lost[k] = true
		lose(k)
	}
	for _, it := range items {
		k := nodeKey{it.Repo, it.IssueNumber}
		if slices.Contains(cannotFinish, it.IssueNumber) {
			dead[k] = true
			plan.CannotFinish = append(plan.CannotFinish, k.String())
			lose(k)
		}
	}
	for _, it := range items {
		k := nodeKey{it.Repo, it.IssueNumber}
		if len(waits[k]) == 0 {
			plan.StartNow++
		} else {
			plan.Waiting++
		}
		if lost[k] {
			plan.NeverStarts++
		} else if !dead[k] {
			plan.CanFinish++
		}
		plan.Issues = append(plan.Issues, PlannedIssue{Repo: it.Repo, Number: it.IssueNumber, Title: it.Title, Waits: waits[k], Behind: len(behind[k])})
	}
	sort.SliceStable(plan.Issues, func(i, j int) bool { return plan.Issues[i].Behind > plan.Issues[j].Behind })
	return plan, nil
}
