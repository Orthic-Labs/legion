package audit

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"
)

// Gate stored identifies artifacts by workspace. Its read-only dry run
// supplies the independent input closure for each of those workspaces.
// Discard command strings, environment and all other unrelated fields.
func workspaceReads(runner GateRunner, root, commit string, stored map[string]GateWorkspace) map[string][]string {
	raw, code, found := runner(root, "preflight", root, "--commit", commit, "--dry-run")
	var plan struct {
		Commit     string
		Workspaces []struct {
			ID    string
			Reads []string
		}
	}
	if !found || code != 0 || ValidateEvidenceJSON([]byte(raw)) != nil || json.Unmarshal([]byte(raw), &plan) != nil ||
		plan.Commit != commit || len(stored) != len(plan.Workspaces) {
		return nil
	}
	reads := map[string][]string{}
	for _, w := range plan.Workspaces {
		if _, ok := stored[w.ID]; !ok || w.ID == "" || reads[w.ID] != nil || len(w.Reads) == 0 {
			return nil
		}
		for _, name := range w.Reads {
			if name != "." && !safeReasoningPath(name) {
				return nil
			}
		}
		slices.Sort(w.Reads)
		reads[w.ID] = slices.Compact(w.Reads)
	}
	return reads
}

func (g GateFacts) workspaceReadsFile(ws, name string) bool {
	if _, ok := g.Workspaces[ws]; !ok {
		return false
	}
	if len(g.Workspaces) == 1 {
		return true
	}
	for _, dir := range g.reads[ws] {
		if dir == "." || dir == name || strings.HasPrefix(name, dir+"/") {
			return true
		}
	}
	return false
}

type workspaceInput struct{ workspace, file string }

// A dependency shared by two workspaces needs observations from both.
// A file with no owner must not be credited to whichever report included it.
func (g GateFacts) requiredWorkspaceInputs(files []string) (map[workspaceInput]bool, []string) {
	if len(g.Workspaces) == 0 || (len(g.Workspaces) > 1 && len(g.reads) != len(g.Workspaces)) {
		return nil, []string{"gate-workspace-scope-unverified"}
	}
	required := map[workspaceInput]bool{}
	var gaps []string
	for _, file := range files {
		matched := false
		for ws := range g.Workspaces {
			if g.workspaceReadsFile(ws, file) {
				required[workspaceInput{ws, file}] = true
				matched = true
			}
		}
		if !matched {
			gaps = append(gaps, "target-input-without-workspace:"+file)
		}
	}
	sort.Strings(gaps)
	return required, gaps
}
