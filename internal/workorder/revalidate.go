package workorder

import (
	"fmt"
	"slices"
	"strings"
)

// Revalidation reports which frozen orders lost eligibility after a base or
// planning input changed. An empty Affected set means the graph remains valid
// for the supplied change. This is deterministic and does not query a model.
type Revalidation struct {
	Affected     []string          `json:"affected"`
	Reasons      map[string]string `json:"reasons"`
	Held         []string          `json:"held"`
	ChangedPaths []string          `json:"changed_paths,omitempty"`
	Previous     string            `json:"previous_commit,omitempty"`
	Next         string            `json:"next_commit,omitempty"`
}

// Revalidate compares a new observation with a frozen graph. It deliberately
// errs toward holding work when relevant repository or input identity changed.
// A Blueprint graph-generation advance by itself does not invalidate work
// whose frozen paths and inputs remain unchanged.
func Revalidate(previous Graph, next Evidence, changedPaths []string) (Revalidation, error) {
	if err := validateContractSeal(previous.Plan); err != nil {
		return Revalidation{}, err
	}
	if previous.Digest != digest(previous.Plan) && previous.Plan.Contract != nil {
		return Revalidation{}, fmt.Errorf("contract graph identity changed")
	}
	if previous.Schema != "legion.workorder.v1" {
		return Revalidation{}, fmt.Errorf("unsupported graph schema %q", previous.Schema)
	}
	if next.Commit == "" || next.Tree == "" {
		return Revalidation{}, fmt.Errorf("new evidence lacks commit or tree identity")
	}
	if previous.Evidence.Workspace != next.Workspace || previous.Evidence.Query != next.Query {
		return Revalidation{}, fmt.Errorf("repository or query changed, create a new plan revision")
	}
	paths := make([]string, 0, len(changedPaths))
	for _, p := range changedPaths {
		if !exact(p) {
			return Revalidation{}, fmt.Errorf("changed path is not an exact repository path %q", p)
		}
		paths = append(paths, key(p))
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)
	known := map[string]bool{}
	for _, o := range previous.Plan.Orders {
		for _, p := range orderPaths(o) {
			known[key(p)] = true
		}
	}
	// A Gate input is shared by all orders in this workspace. A searched
	// path without an explicit owner/read scope is also not evidence of
	// independence. Do not whitelist either merely because it was observed.
	outsideScope := false
	gateInputChanged := false
	for _, p := range paths {
		if !known[p] {
			outsideScope = true
		}
		if slices.ContainsFunc(previous.Evidence.GateReads, func(read string) bool { return key(read) == p }) ||
			slices.ContainsFunc(next.GateReads, func(read string) bool { return key(read) == p }) {
			gateInputChanged = true
		}
	}
	graphInputsChanged := !samePaths(previous.Evidence.Matches, next.Matches)
	gateInputsChanged := gateInputChanged || !samePaths(previous.Evidence.GateReads, next.GateReads) ||
		previous.Evidence.GateDigest != next.GateDigest
	result := Revalidation{Reasons: map[string]string{}}
	for _, order := range previous.Plan.Orders {
		material := outsideScope
		reason := "changed path is outside frozen evidence scopes; possible new caller or dependency"
		for _, path := range orderPaths(order) {
			if slices.Contains(paths, key(path)) {
				material = true
				reason = "changed path intersects source, read or write scope"
				break
			}
		}
		if !material && len(paths) == 0 && previous.Evidence.Tree != next.Tree {
			material = true
			reason = "tree changed but no bounded changed-path set was supplied"
		}
		if !material && previous.Evidence.Commit != next.Commit && len(paths) == 0 {
			material = true
			reason = "commit advanced without bounded changed-path evidence"
		}
		// A graph generation can advance while its relevant repository facts stay
		// unchanged. V5 explicitly keeps unchanged work eligible in that case.
		// Generation is retained in the evidence record for audit and is compared
		// only by a caller that has identified a changed dependency or input.
		if gateInputsChanged {
			material = true
			reason = "Gate input evidence changed"
		}
		if graphInputsChanged {
			material = true
			reason = "Blueprint matched input set changed; review dependencies"
		}
		if next.Blueprint != "fresh" || next.Gate != "observed" || strings.TrimSpace(next.Generation) == "" {
			material = true
			reason = "required planning evidence is stale or unavailable"
		}
		if material {
			result.Affected = append(result.Affected, order.ID)
			result.Reasons[order.ID] = reason
			result.Held = append(result.Held, order.ID)
		}
	}
	// Orders that consume an invalidated predecessor need its new milestone.
	for changed := true; changed; {
		changed = false
		for _, order := range previous.Plan.Orders {
			if result.Reasons[order.ID] != "" {
				continue
			}
			for _, edge := range order.After {
				if result.Reasons[edge.Order] != "" {
					result.Reasons[order.ID] = "prerequisite " + edge.Order + " lost eligibility"
					result.Affected = append(result.Affected, order.ID)
					result.Held = append(result.Held, order.ID)
					changed = true
					break
				}
			}
		}
	}
	slices.Sort(result.Affected)
	slices.Sort(result.Held)
	return result, nil
}

func orderPaths(order Order) []string {
	return append(append(append(append([]string{}, order.Source...), order.Reads...), order.PinnedReads...), order.Writes...)
}

func samePaths(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// RevalidateGit derives the changed-path set from the two exact Git commits.
// A path absent from all frozen scopes holds every order conservatively, which
// catches a newly added caller before any dependent work is released.
func RevalidateGit(root string, previous Graph, next Evidence) (Revalidation, error) {
	if previous.Evidence.Commit == "" || next.Commit == "" {
		return Revalidation{}, fmt.Errorf("revalidation requires both commit identities")
	}
	if err := checkContractBlobs(root, next.Commit, previous.Plan.Contract); err != nil {
		return Revalidation{}, err
	}
	paths, err := gitChangedPaths(root, previous.Evidence.Commit, next.Commit)
	if err != nil {
		return Revalidation{}, err
	}
	result, err := Revalidate(previous, next, paths)
	if err != nil {
		return Revalidation{}, err
	}
	result.ChangedPaths = paths
	result.Previous = previous.Evidence.Commit
	result.Next = next.Commit
	return result, nil
}

func gitChangedPaths(root, previous, next string) ([]string, error) {
	raw, err := command(root, "git", "diff", "--name-only", "-z", "--no-renames", previous, next)
	if err != nil {
		return nil, fmt.Errorf("read Git diff: %w", err)
	}
	paths := []string{}
	for _, p := range strings.Split(string(raw), "\x00") {
		if p == "" {
			continue
		}
		if !exact(p) {
			return nil, fmt.Errorf("Git diff contains invalid path %q", p)
		}
		paths = append(paths, p)
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}

// ReadyAfter returns ready orders from a graph after completed milestones are
// applied. It does not mutate the graph or accept a receipt. A caller must
// separately validate the receipt's exact order revision and target.
func ReadyAfter(g Graph, completed map[string]int) []string {
	ready := make([]string, 0, len(g.Plan.Orders))
	for _, order := range g.Plan.Orders {
		if _, held := g.Held[order.ID]; held {
			continue
		}
		ok := true
		for _, edge := range order.After {
			if completed[edge.Order] < edge.Revision {
				ok = false
				break
			}
		}
		if ok {
			ready = append(ready, order.ID)
		}
	}
	slices.Sort(ready)
	return ready
}

// IsFreshEvidence is a small guard for coordinators admitting a graph.
func IsFreshEvidence(e Evidence) bool {
	return e.Commit != "" && e.Tree != "" && e.Blueprint == "fresh" && e.Gate == "observed" && strings.TrimSpace(e.Generation) != ""
}
