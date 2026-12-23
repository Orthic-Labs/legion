package triage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type GitHubProvider struct {
	AllowMutations bool
	// DedicatedWriter is false by default (shared human/agent identity such as bogusyogi),
	// so CloseIssue leaves CloseReceiptID empty and outcomes record closed_attribution_unknown
	// without timestamp heuristics. Set true only for an exclusively dedicated writer account.
	DedicatedWriter bool
	FixedNumbers    []int
	ViewerLogin     string
	mu              sync.Mutex
	cachedViewer    string
	runGHFn         func(ctx context.Context, args ...string) ([]byte, error)
}

func (g *GitHubProvider) execGH(ctx context.Context, args ...string) ([]byte, error) {
	if g.runGHFn != nil {
		return g.runGHFn(ctx, args...)
	}
	return runGH(ctx, args...)
}

func (g *GitHubProvider) ListIssuesPage(ctx context.Context, repo, filter, cursor string) (Page, error) {
	if len(g.FixedNumbers) > 0 {
		start := 0
		if cursor != "" {
			n, err := strconv.Atoi(cursor)
			if err != nil || n < 0 {
				return Page{}, fmt.Errorf("invalid fixed-cohort cursor %q", cursor)
			}
			start = n
		}
		if start >= len(g.FixedNumbers) {
			return Page{}, nil
		}
		end := start + 25
		if end > len(g.FixedNumbers) {
			end = len(g.FixedNumbers)
		}
		items, err := g.fetchFixedBatch(ctx, repo, g.FixedNumbers[start:end])
		if err != nil {
			return Page{}, err
		}
		next := ""
		hasMore := end < len(g.FixedNumbers)
		if hasMore {
			next = strconv.Itoa(end)
		}
		return Page{Items: items, NextCursor: next, HasNextPage: hasMore}, nil
	}

	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" {
		return Page{}, fmt.Errorf("invalid repo %q (want owner/name)", repo)
	}
	states := "[OPEN]"
	if strings.Contains(strings.ToLower(filter), "state:all") {
		states = "[OPEN, CLOSED]"
	} else if strings.Contains(strings.ToLower(filter), "state:closed") {
		states = "[CLOSED]"
	}
	query := fmt.Sprintf(`query($owner: String!, $name: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    issues(first: 100, after: $after, states: %s, orderBy: {field: CREATED_AT, direction: ASC}) {
      pageInfo { hasNextPage endCursor }
      nodes {
        number
        title
        body
        state
        url
        labels(first: 20) { nodes { name } }
        timelineItems(first: 15, itemTypes: [CROSS_REFERENCED_EVENT, CONNECTED_EVENT]) {
          nodes {
            ... on CrossReferencedEvent {
              source { ... on PullRequest { number } }
            }
            ... on ConnectedEvent {
              subject { ... on PullRequest { number } }
            }
          }
        }
      }
    }
  }
}`, states)
	args := []string{"api", "graphql", "-f", "query=" + query, "-f", "owner=" + owner, "-f", "name=" + name}
	if cursor != "" {
		args = append(args, "-f", "after="+cursor)
	}
	raw, err := g.execGH(ctx, args...)
	if err != nil {
		return Page{}, err
	}
	var resp struct {
		Data struct {
			Repository struct {
				Issues struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []ghIssueNode `json:"nodes"`
				} `json:"issues"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return Page{}, err
	}
	var out []IssueSummary
	for _, n := range resp.Data.Repository.Issues.Nodes {
		out = append(out, nodeToSummary(repo, n))
	}
	return Page{
		Items:       out,
		NextCursor:  resp.Data.Repository.Issues.PageInfo.EndCursor,
		HasNextPage: resp.Data.Repository.Issues.PageInfo.HasNextPage,
	}, nil
}

type ghIssueNode struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	State  string `json:"state"`
	URL    string `json:"url"`
	Labels struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"labels"`
	TimelineItems struct {
		Nodes []struct {
			Source struct {
				Number int `json:"number"`
			} `json:"source"`
			Subject struct {
				Number int `json:"number"`
			} `json:"subject"`
		} `json:"nodes"`
	} `json:"timelineItems"`
}

func nodeToSummary(repo string, n ghIssueNode) IssueSummary {
	var labels []string
	for _, l := range n.Labels.Nodes {
		if l.Name != "" {
			labels = append(labels, l.Name)
		}
	}
	prSet := map[int]bool{}
	for _, t := range n.TimelineItems.Nodes {
		if t.Source.Number > 0 {
			prSet[t.Source.Number] = true
		}
		if t.Subject.Number > 0 {
			prSet[t.Subject.Number] = true
		}
	}
	var prs []int
	for num := range prSet {
		prs = append(prs, num)
	}
	sort.Ints(prs)
	return IssueSummary{
		Repo:               repo,
		Number:             n.Number,
		Title:              n.Title,
		Body:               n.Body,
		IssueContentDigest: ComputeIssueContentDigest(n.Title, n.Body),
		State:              n.State,
		Labels:             labels,
		LinkedPRs:          prs,
		URL:                n.URL,
	}
}

func (g *GitHubProvider) fetchFixedBatch(ctx context.Context, repo string, numbers []int) ([]IssueSummary, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" {
		return nil, fmt.Errorf("invalid repo %q", repo)
	}
	var fields strings.Builder
	for i, num := range numbers {
		fmt.Fprintf(&fields, `
    i%d: issue(number: %d) {
      number title body state url
      labels(first: 20) { nodes { name } }
      timelineItems(first: 15, itemTypes: [CROSS_REFERENCED_EVENT, CONNECTED_EVENT]) {
        nodes {
          ... on CrossReferencedEvent { source { ... on PullRequest { number } } }
          ... on ConnectedEvent { subject { ... on PullRequest { number } } }
        }
      }
    }`, i, num)
	}
	query := fmt.Sprintf(`query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) { %s } }`, fields.String())
	raw, err := g.execGH(ctx, "api", "graphql", "-f", "query="+query, "-f", "owner="+owner, "-f", "name="+name)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Data struct {
			Repository map[string]*ghIssueNode `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	var out []IssueSummary
	for i := range numbers {
		key := fmt.Sprintf("i%d", i)
		if node := resp.Data.Repository[key]; node != nil && node.Number > 0 {
			out = append(out, nodeToSummary(repo, *node))
		}
	}
	return out, nil
}

type ghCloseEvent struct {
	ID          string
	ActorLogin  string
	CommitID    string
	StateReason string
}

func (g *GitHubProvider) fetchCloseEvents(ctx context.Context, repo string, number int) ([]ghCloseEvent, error) {
	raw, err := g.execGH(ctx, "api", "--paginate", "--slurp", fmt.Sprintf("repos/%s/issues/%d/events?per_page=100", repo, number))
	if err != nil {
		return nil, err
	}
	type rawEvent struct {
		ID          int64  `json:"id"`
		NodeID      string `json:"node_id"`
		Event       string `json:"event"`
		CommitID    string `json:"commit_id"`
		StateReason string `json:"state_reason"`
		Actor       struct {
			Login string `json:"login"`
		} `json:"actor"`
	}
	var pages [][]rawEvent
	if err := json.Unmarshal(raw, &pages); err != nil {
		var single []rawEvent
		if serr := json.Unmarshal(raw, &single); serr != nil {
			return nil, err
		}
		pages = [][]rawEvent{single}
	}
	var out []ghCloseEvent
	for _, page := range pages {
		for _, ev := range page {
			if !strings.EqualFold(ev.Event, "closed") {
				continue
			}
			id := strings.TrimSpace(ev.NodeID)
			if id == "" && ev.ID > 0 {
				id = strconv.FormatInt(ev.ID, 10)
			}
			if id == "" {
				continue
			}
			out = append(out, ghCloseEvent{
				ID:          id,
				ActorLogin:  strings.TrimSpace(ev.Actor.Login),
				CommitID:    strings.TrimSpace(ev.CommitID),
				StateReason: strings.TrimSpace(ev.StateReason),
			})
		}
	}
	return out, nil
}

func (g *GitHubProvider) viewerLogin(ctx context.Context) (string, error) {
	if strings.TrimSpace(g.ViewerLogin) != "" {
		return strings.TrimSpace(g.ViewerLogin), nil
	}
	g.mu.Lock()
	if g.cachedViewer != "" {
		v := g.cachedViewer
		g.mu.Unlock()
		return v, nil
	}
	g.mu.Unlock()
	raw, err := g.execGH(ctx, "api", "user")
	if err != nil {
		return "", err
	}
	var doc struct {
		Login string `json:"login"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || strings.TrimSpace(doc.Login) == "" {
		return "", fmt.Errorf("triage: could not determine authenticated GitHub login")
	}
	login := strings.TrimSpace(doc.Login)
	g.mu.Lock()
	g.cachedViewer = login
	g.mu.Unlock()
	return login, nil
}

func (g *GitHubProvider) GetIssueState(ctx context.Context, repo string, number int) (LiveIssueState, error) {
	raw, err := g.execGH(ctx, "issue", "view", strconv.Itoa(number), "--repo", repo, "--json", "number,state,title,body,comments")
	if err != nil {
		return LiveIssueState{}, err
	}
	var doc struct {
		Number   int    `json:"number"`
		State    string `json:"state"`
		Title    string `json:"title"`
		Body     string `json:"body"`
		Comments []struct {
			Body string `json:"body"`
		} `json:"comments"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return LiveIssueState{}, err
	}
	closeEvents, err := g.fetchCloseEvents(ctx, repo, number)
	if err != nil {
		return LiveIssueState{}, err
	}
	receiptIDs := make([]string, 0, len(closeEvents))
	for _, ev := range closeEvents {
		receiptIDs = append(receiptIDs, ev.ID)
	}
	bodies := make([]string, 0, len(doc.Comments))
	for _, c := range doc.Comments {
		if c.Body != "" {
			bodies = append(bodies, c.Body)
		}
	}
	return LiveIssueState{
		Repo:            repo,
		Number:          doc.Number,
		State:           strings.ToUpper(doc.State),
		Title:           doc.Title,
		Body:            doc.Body,
		CommentBodies:   bodies,
		CloseReceiptIDs: receiptIDs,
	}, nil
}

func (g *GitHubProvider) GetPRState(ctx context.Context, repo string, number int) (LivePRState, error) {
	raw, err := g.execGH(ctx, "api", fmt.Sprintf("repos/%s/pulls/%d", repo, number))
	if err != nil {
		return LivePRState{}, err
	}
	var doc struct {
		Number int    `json:"number"`
		State  string `json:"state"`
		Merged bool   `json:"merged"`
		Head   struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return LivePRState{}, err
	}
	state := strings.ToUpper(doc.State)
	if doc.Merged {
		state = "MERGED"
	}
	// Required status-check verification is not implemented yet; keep ChecksGreen fail-closed (false)
	// while PR merges remain disabled in the close-only triage flow.
	return LivePRState{
		Repo:        repo,
		Number:      doc.Number,
		State:       state,
		Merged:      doc.Merged,
		HeadSHA:     doc.Head.SHA,
		ChecksGreen: false,
	}, nil
}

// CloseIssue executes the issue-close mutation directly via the GitHub Issues REST PATCH endpoint.
// Because GitHub REST PATCH offers no request-bound close receipt and a shared GitHub account cannot
// distinguish this run's PATCH from another human/agent closing as the same login between the event
// snapshot and PATCH, CloseReceiptID is populated ONLY when g.DedicatedWriter is true (a dedicated
// non-shared writer identity). Under a shared identity (the default), CloseReceiptID remains empty
// so the driver records closed_attribution_unknown without retrying.
func (g *GitHubProvider) CloseIssue(ctx context.Context, repo string, number int, reason, comment string) (CloseResult, error) {
	if !g.AllowMutations {
		return CloseResult{CommentOutcome: CommentOutcomeNone}, errors.New("triage: GitHub mutations are disabled (read-only mode)")
	}
	var stateReason string
	switch strings.TrimSpace(reason) {
	case "", "completed":
		stateReason = "completed"
	case "not_planned", "not planned":
		stateReason = "not_planned"
	case "duplicate":
		stateReason = "duplicate"
	default:
		return CloseResult{CommentOutcome: CommentOutcomeNone}, fmt.Errorf("triage: unsupported close reason %q", reason)
	}

	var viewer string
	var verr, berr error
	var beforeIDs map[string]bool
	if g.DedicatedWriter {
		viewer, verr = g.viewerLogin(ctx)
		var beforeEvents []ghCloseEvent
		beforeEvents, berr = g.fetchCloseEvents(ctx, repo, number)
		beforeIDs = make(map[string]bool, len(beforeEvents))
		for _, ev := range beforeEvents {
			beforeIDs[ev.ID] = true
		}
	}

	raw, err := g.execGH(ctx, "api", "--method", "PATCH",
		fmt.Sprintf("repos/%s/issues/%d", repo, number),
		"-f", "state=closed",
		"-f", "state_reason="+stateReason,
	)
	if err != nil {
		return CloseResult{CloseConfirmed: false, CommentOutcome: CommentOutcomeNone}, err
	}
	var closedDoc struct {
		Number   int    `json:"number"`
		State    string `json:"state"`
		ClosedBy struct {
			Login string `json:"login"`
		} `json:"closed_by"`
	}
	if uerr := json.Unmarshal(raw, &closedDoc); uerr != nil || !strings.EqualFold(closedDoc.State, "closed") {
		return CloseResult{CloseConfirmed: false, CommentOutcome: CommentOutcomeNone}, fmt.Errorf("triage: close response did not confirm closed state (err=%v state=%q)", uerr, closedDoc.State)
	}

	res := CloseResult{CommentOutcome: CommentOutcomeNone}
	if g.DedicatedWriter && verr == nil && viewer != "" && berr == nil {
		if afterEvents, aerr := g.fetchCloseEvents(ctx, repo, number); aerr == nil {
			var newEvents []ghCloseEvent
			for _, ev := range afterEvents {
				if !beforeIDs[ev.ID] {
					newEvents = append(newEvents, ev)
				}
			}
			// No timestamp heuristics: credit only when a dedicated writer sees exactly one new API close event
			// authored by that dedicated writer login with a non-conflicting state_reason.
			if len(newEvents) == 1 {
				ev := newEvents[0]
				actorOK := strings.EqualFold(ev.ActorLogin, viewer) &&
					(closedDoc.ClosedBy.Login == "" || strings.EqualFold(closedDoc.ClosedBy.Login, viewer))
				reasonOK := ev.StateReason == "" || strings.EqualFold(ev.StateReason, stateReason)
				if actorOK && ev.CommitID == "" && reasonOK {
					res.CloseConfirmed = true
					res.CloseReceiptID = ev.ID
				}
			}
		}
	}

	// Only post an optional closing comment when this run's close event was positively attributed.
	if res.CloseConfirmed && res.CloseReceiptID != "" && strings.TrimSpace(comment) != "" {
		if _, cerr := g.execGH(ctx, "issue", "comment", strconv.Itoa(number), "--repo", repo, "--body", comment); cerr != nil {
			res.CommentOutcome = CommentOutcomeFailed
			return res, fmt.Errorf("issue closed (event %s) but comment failed: %w", res.CloseReceiptID, cerr)
		}
		res.CommentOutcome = CommentOutcomePosted
	}
	return res, nil
}

func (g *GitHubProvider) MergePR(ctx context.Context, repo string, number int, expectedHeadSHA string) error {
	if !g.AllowMutations {
		return errors.New("triage: GitHub mutations are disabled (read-only mode)")
	}
	args := []string{"pr", "merge", strconv.Itoa(number), "--repo", repo, "--squash"}
	if expectedHeadSHA != "" {
		args = append(args, "--match-head-commit", expectedHeadSHA)
	}
	_, err := g.execGH(ctx, args...)
	return err
}

func runGH(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("gh %s: %v (%s)", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}
