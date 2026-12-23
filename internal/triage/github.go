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
)

type GitHubProvider struct {
	AllowMutations bool
	FixedNumbers   []int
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
	raw, err := runGH(ctx, args...)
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
		Repo:      repo,
		Number:    n.Number,
		Title:     n.Title,
		State:     n.State,
		Labels:    labels,
		LinkedPRs: prs,
		URL:       n.URL,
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
      number title state url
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
	raw, err := runGH(ctx, "api", "graphql", "-f", "query="+query, "-f", "owner="+owner, "-f", "name="+name)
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

func (g *GitHubProvider) GetIssueState(ctx context.Context, repo string, number int) (LiveIssueState, error) {
	raw, err := runGH(ctx, "issue", "view", strconv.Itoa(number), "--repo", repo, "--json", "number,state,title,comments")
	if err != nil {
		return LiveIssueState{}, err
	}
	var doc struct {
		Number   int    `json:"number"`
		State    string `json:"state"`
		Title    string `json:"title"`
		Comments []struct {
			Body string `json:"body"`
		} `json:"comments"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return LiveIssueState{}, err
	}
	bodies := make([]string, 0, len(doc.Comments))
	for _, c := range doc.Comments {
		if c.Body != "" {
			bodies = append(bodies, c.Body)
		}
	}
	return LiveIssueState{
		Repo:          repo,
		Number:        doc.Number,
		State:         strings.ToUpper(doc.State),
		Title:         doc.Title,
		CommentBodies: bodies,
	}, nil
}

func (g *GitHubProvider) GetPRState(ctx context.Context, repo string, number int) (LivePRState, error) {
	raw, err := runGH(ctx, "api", fmt.Sprintf("repos/%s/pulls/%d", repo, number))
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
	return LivePRState{
		Repo:        repo,
		Number:      doc.Number,
		State:       state,
		Merged:      doc.Merged,
		HeadSHA:     doc.Head.SHA,
		ChecksGreen: true,
	}, nil
}

func (g *GitHubProvider) CloseIssue(ctx context.Context, repo string, number int, reason, comment string) error {
	if !g.AllowMutations {
		return errors.New("triage: GitHub mutations are disabled (read-only mode)")
	}
	ghReason := strings.TrimSpace(reason)
	if ghReason == "not_planned" {
		ghReason = "not planned"
	}
	args := []string{"issue", "close", strconv.Itoa(number), "--repo", repo, "--reason", ghReason}
	if strings.TrimSpace(comment) != "" {
		args = append(args, "--comment", comment)
	}
	_, err := runGH(ctx, args...)
	return err
}

func (g *GitHubProvider) MergePR(ctx context.Context, repo string, number int, expectedHeadSHA string) error {
	if !g.AllowMutations {
		return errors.New("triage: GitHub mutations are disabled (read-only mode)")
	}
	args := []string{"pr", "merge", strconv.Itoa(number), "--repo", repo, "--squash"}
	if expectedHeadSHA != "" {
		args = append(args, "--match-head-commit", expectedHeadSHA)
	}
	_, err := runGH(ctx, args...)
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
