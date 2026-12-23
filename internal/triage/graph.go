package triage

import (
	"context"
	"fmt"
	"sort"
	"time"
)

type nodeKey struct {
	repo string
	num  int
}

func (k nodeKey) String() string { return fmt.Sprintf("%s#%d", k.repo, k.num) }

type storedEdge struct {
	fromRepo     string
	fromIssue    int
	kind         string
	targetRepo   string
	targetNumber int
	headSHA      string
}

type ValidatedPlan struct {
	OrderedApply []ItemRow
	Blocked      map[string]string
}

func (s *Store) loadEdges(ctx context.Context) ([]storedEdge, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT from_repo, from_issue, kind, target_repo, target_number, head_sha FROM edges ORDER BY from_repo, from_issue`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storedEdge
	for rows.Next() {
		var e storedEdge
		if err := rows.Scan(&e.fromRepo, &e.fromIssue, &e.kind, &e.targetRepo, &e.targetNumber, &e.headSHA); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) quarantineItem(ctx context.Context, repo string, num int, reason string, nowMs int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE items
		 SET state = 'blocked', disposition = 'blocked', required_effect = 'none', verified_result = 'blocked', blocker = ?, updated_at = ?
		 WHERE repo = ? AND issue_number = ?`,
		reason, nowMs, repo, num,
	)
	return err
}

func (s *Store) ValidateGraph(ctx context.Context, provider Provider, nowMs int64) (ValidatedPlan, error) {
	return s.evaluateGraph(ctx, provider, nowMs, true, "", 0, 0)
}

func (s *Store) ValidateGraphFenced(ctx context.Context, ownerID string, epoch int64, ttl time.Duration, provider Provider, nowMs int64) (ValidatedPlan, error) {
	return s.evaluateGraph(ctx, provider, nowMs, true, ownerID, epoch, ttl)
}

func (s *Store) PreviewGraph(ctx context.Context, provider Provider, nowMs int64) (ValidatedPlan, error) {
	return s.evaluateGraph(ctx, provider, nowMs, false, "", 0, 0)
}

func (s *Store) evaluateGraph(ctx context.Context, provider Provider, nowMs int64, persist bool, ownerID string, epoch int64, ttl time.Duration) (ValidatedPlan, error) {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	items, err := s.ListItems(ctx)
	if err != nil {
		return ValidatedPlan{}, err
	}
	edges, err := s.loadEdges(ctx)
	if err != nil {
		return ValidatedPlan{}, err
	}

	byKey := map[nodeKey]ItemRow{}
	for _, it := range items {
		byKey[nodeKey{it.Repo, it.IssueNumber}] = it
	}

	supTargets := map[nodeKey][]nodeKey{}
	prDeps := map[nodeKey][]storedEdge{}
	for _, e := range edges {
		fk := nodeKey{e.fromRepo, e.fromIssue}
		switch e.kind {
		case EdgeSupersededBy:
			supTargets[fk] = append(supTargets[fk], nodeKey{e.targetRepo, e.targetNumber})
		case EdgeDependsOnPR:
			prDeps[fk] = append(prDeps[fk], e)
		}
	}

	quarantined := map[nodeKey]string{}

	for fk, targets := range supTargets {
		uniq := map[nodeKey]bool{}
		for _, t := range targets {
			uniq[t] = true
		}
		if len(uniq) > 1 {
			quarantined[fk] = "conflicting superseded_by targets proposed"
			continue
		}
		target := targets[0]
		if target == fk {
			quarantined[fk] = "self-referential superseded_by cycle"
		}
	}

	// Detect cycles in superseded_by chains (e.g. C <-> D or A -> B -> C -> A).
	color := map[nodeKey]int{} // 0=unvisited, 1=visiting, 2=done
	var stack []nodeKey
	var dfs func(u nodeKey)
	dfs = func(u nodeKey) {
		color[u] = 1
		stack = append(stack, u)
		for _, v := range supTargets[u] {
			if _, already := quarantined[u]; already {
				continue
			}
			if color[v] == 1 {
				for i := len(stack) - 1; i >= 0; i-- {
					quarantined[stack[i]] = fmt.Sprintf("cycle detected in superseded_by graph involving %s", v.String())
					if stack[i] == v {
						break
					}
				}
			} else if color[v] == 0 {
				dfs(v)
			}
		}
		stack = stack[:len(stack)-1]
		color[u] = 2
	}
	var keys []nodeKey
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].repo != keys[j].repo {
			return keys[i].repo < keys[j].repo
		}
		return keys[i].num < keys[j].num
	})
	for _, k := range keys {
		if color[k] == 0 {
			dfs(k)
		}
	}

	// Verify target existence, canonical survival (open obligations preserved before duplicate closure),
	// and forbid blind transitive closure across contested/blocked targets.
	changed := true
	for changed {
		changed = false
		for _, fk := range keys {
			if _, bad := quarantined[fk]; bad {
				continue
			}
			it := byKey[fk]
			if it.State != StateAccepted || it.Disposition != DispSupersededBy {
				continue
			}
			targets := supTargets[fk]
			if len(targets) == 0 {
				quarantined[fk] = "superseded_by missing canonical target edge"
				changed = true
				continue
			}
			tk := targets[0]
			if reason, bad := quarantined[tk]; bad {
				quarantined[fk] = fmt.Sprintf("canonical target %s quarantined: %s", tk.String(), reason)
				changed = true
				continue
			}
			if targetRow, inManifest := byKey[tk]; inManifest {
				if targetRow.State == StateBlocked || targetRow.Disposition == DispBlocked {
					quarantined[fk] = fmt.Sprintf("canonical target %s is blocked", tk.String())
					changed = true
					continue
				}
				// Hold contested/transitive chains open if the target itself tries to close as a duplicate
				// instead of surviving as a canonical record (keep_open or verified implemented).
				if targetRow.Disposition == DispSupersededBy {
					quarantined[fk] = fmt.Sprintf("transitive superseded_by chain %s -> %s held open for human review", fk.String(), tk.String())
					changed = true
					continue
				}
			} else if provider != nil {
				live, err := provider.GetIssueState(ctx, tk.repo, tk.num)
				if err != nil || live.State != "OPEN" {
					quarantined[fk] = fmt.Sprintf("canonical target %s is not open on provider", tk.String())
					changed = true
					continue
				}
			}
		}
	}

	// Validate depends_on_pr edges where dependent closure requires merged PR, or PR merge requires matching SHA + green checks.
	if provider != nil {
		for _, fk := range keys {
			if _, bad := quarantined[fk]; bad {
				continue
			}
			it := byKey[fk]
			if it.State != StateAccepted {
				continue
			}
			for _, dep := range prDeps[fk] {
				pr, err := provider.GetPRState(ctx, dep.targetRepo, dep.targetNumber)
				if err != nil {
					quarantined[fk] = fmt.Sprintf("PR %s#%d verification failed: %v", dep.targetRepo, dep.targetNumber, err)
					break
				}
				if it.Disposition == DispPRReadyForAuthorizedMerge {
					if dep.headSHA != "" && pr.HeadSHA != dep.headSHA {
						quarantined[fk] = fmt.Sprintf("PR %s#%d head SHA drifted from %s to %s", dep.targetRepo, dep.targetNumber, dep.headSHA, pr.HeadSHA)
						break
					}
					if !pr.Merged && !pr.ChecksGreen {
						quarantined[fk] = fmt.Sprintf("PR %s#%d checks are not green", dep.targetRepo, dep.targetNumber)
						break
					}
				} else if !pr.Merged {
					quarantined[fk] = fmt.Sprintf("dependent PR %s#%d is not merged", dep.targetRepo, dep.targetNumber)
					break
				}
			}
		}
	}

	blockedOut := map[string]string{}
	for k, reason := range quarantined {
		blockedOut[k.String()] = reason
		if persist {
			var qerr error
			if ownerID != "" {
				qerr = s.QuarantineItemFenced(ctx, ownerID, epoch, ttl, k.repo, k.num, reason, nowMs)
			} else {
				qerr = s.quarantineItem(ctx, k.repo, k.num, reason, nowMs)
			}
			if qerr != nil {
				return ValidatedPlan{}, qerr
			}
		}
	}

	refreshed, err := s.ListItems(ctx)
	if err != nil {
		return ValidatedPlan{}, err
	}
	refMap := map[nodeKey]ItemRow{}
	for _, r := range refreshed {
		k := nodeKey{r.Repo, r.IssueNumber}
		if reason, bad := quarantined[k]; bad && !persist {
			r.State = StateBlocked
			r.Disposition = DispBlocked
			r.RequiredEffect = EffectNone
			r.VerifiedResult = VerifyBlocked
			r.Blocker = reason
		}
		refMap[k] = r
	}

	// Order canonical targets before duplicates that point to them so canonical survival is checked/applied first.
	emitted := map[nodeKey]bool{}
	var ordered []ItemRow
	emit := func(k nodeKey) {
		if emitted[k] {
			return
		}
		row, ok := refMap[k]
		if !ok || row.State != StateAccepted {
			return
		}
		emitted[k] = true
		ordered = append(ordered, row)
	}
	for _, k := range keys {
		row := refMap[k]
		if row.State != StateAccepted {
			continue
		}
		if row.Disposition == DispSupersededBy {
			for _, tk := range supTargets[k] {
				emit(tk)
			}
		}
		emit(k)
	}

	return ValidatedPlan{OrderedApply: ordered, Blocked: blockedOut}, nil
}
