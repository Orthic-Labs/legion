package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// GateRunner runs the gate in dir. found is false when the gate is not installed. It has the shape of delivery.Runner.Gate.
type GateRunner func(dir string, args ...string) (out string, code int, found bool)

// GateWorkspace is one workspace of the gate's stored result.
type GateWorkspace struct {
	Stored    []string `json:"stored"`
	NotStored []string `json:"notStored"`
}

// GateFacts is what the audit read from the gate. The audit never runs a build, a test or a project script.
type GateFacts struct {
	reports      map[string][]gateReport
	reads        map[string][]string
	commit       string
	Configured   bool                     `json:"configured"`
	Command      []string                 `json:"command,omitempty"`
	ScopeCommand []string                 `json:"scopeCommand,omitempty"`
	Installed    bool                     `json:"installed"`
	Stored       bool                     `json:"stored"`
	ClassA       string                   `json:"classA,omitempty"`
	TestsStatus  string                   `json:"testsStatus,omitempty"`
	Tree         string                   `json:"tree,omitempty"`
	Workspaces   map[string]GateWorkspace `json:"workspaces,omitempty"`
	Note         string                   `json:"note,omitempty"`
}

var gateRowIDs = []string{"gate.preflight", "gate.build", "gate.tests"}

// Gate used to return a list of step names. Current releases return artifact
// objects. Keep the step, never the machine-local output directory.
type storedSteps struct {
	names     []string
	artifacts []gateArtifact
}
type gateArtifact struct {
	Step   string            `json:"step"`
	Folder string            `json:"folder"`
	SHA256 map[string]string `json:"sha256"`
}
type gateReport struct{ folder, path, digest, workspace, step string }

func (s *storedSteps) UnmarshalJSON(raw []byte) error {
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return err
	}
	for _, entry := range entries {
		var step string
		if err := json.Unmarshal(entry, &step); err != nil {
			var artifact gateArtifact
			if err := json.Unmarshal(entry, &artifact); err != nil {
				return err
			}
			step = artifact.Step
			s.artifacts = append(s.artifacts, artifact)
		}
		if strings.TrimSpace(step) == "" {
			return fmt.Errorf("gate returned an empty step")
		}
		s.names = append(s.names, step)
	}
	return nil
}

type gateStored struct {
	Commit      string `json:"commit"`
	ClassA      string `json:"class_a"`
	TestsStatus string `json:"tests_status"`
	Tree        string `json:"tree"`
	Workspaces  map[string]struct {
		Stored    storedSteps `json:"stored"`
		NotStored []string    `json:"not_stored"`
		// BuildStatus is the gate's build record for the workspace: pass, fail or missing. Older gates omit it.
		BuildStatus string `json:"build_status"`
	} `json:"workspaces"`
}

// ImportGate turns the gate's stored result for the audited commit into gate rows; a missing or stale result is a GAP.
func ImportGate(runner GateRunner, root string, git GitFacts) (GateFacts, []CheckRow) {
	facts := GateFacts{}
	if info, err := os.Stat(filepath.Join(root, ".gate.toml")); err != nil || !info.Mode().IsRegular() {
		rows := make([]CheckRow, 0, len(gateRowIDs))
		for _, id := range gateRowIDs {
			rows = append(rows, CheckRow{ID: id, Kind: "gate", Required: true, Status: CheckNA, Reason: "the repository has no .gate.toml"})
		}
		return facts, rows
	}
	facts.Configured = true
	gaps := func(code, closeCmd string) []CheckRow {
		rows := make([]CheckRow, 0, len(gateRowIDs))
		for _, id := range gateRowIDs {
			rows = append(rows, CheckRow{ID: id, Kind: "gate", Required: true, Status: CheckGap, Gaps: []string{code}, Rerun: "legion audit " + FolderToken, Close: closeCmd, Evidence: "facts.json#gate"})
		}
		return rows
	}
	switch {
	case !git.Available:
		facts.Note = "the folder is not a git repository with a commit"
		return facts, gaps("no-git-commit", "put the folder under git and commit, run: gate build "+FolderToken+" --workspace <name>, then rerun: legion audit "+FolderToken)
	case git.Dirty:
		facts.Note = "the working tree differs from commit " + git.Commit
		return facts, gaps("uncommitted-changes", "commit or stash the changes, run: gate build "+FolderToken+" --workspace <name>, then rerun: legion audit "+FolderToken)
	}
	facts.Command = []string{"gate", "stored", FolderToken, "--commit", git.Commit, "--to", "build"}
	out, code, found := runner(root, "stored", root, "--commit", git.Commit, "--to", "build")
	if !found {
		facts.Note = "the gate is not installed"
		return facts, gaps("gate-not-installed", "install the gate, run: gate build "+FolderToken+" --workspace <name>, then rerun: legion audit "+FolderToken)
	}
	facts.Installed = true
	var s gateStored
	if json.Unmarshal([]byte(out), &s) != nil || s.ClassA == "" {
		first := strings.TrimSpace(strings.SplitN(strings.TrimSpace(out), "\n", 2)[0])
		facts.Note = fmt.Sprintf("the gate gave no stored result for %s (exit %d): %s", git.Commit, code, first)
		return facts, gaps("gate-no-stored-result", "run: gate build "+FolderToken+" --workspace <name>, then rerun: legion audit "+FolderToken)
	}
	facts.Stored, facts.ClassA, facts.TestsStatus, facts.Tree = true, s.ClassA, s.TestsStatus, s.Tree
	facts.Workspaces = map[string]GateWorkspace{}
	var ids, missing, failed []string
	for id, w := range s.Workspaces {
		if w.BuildStatus == "fail" {
			failed = append(failed, id)
		}
		facts.Workspaces[id] = GateWorkspace{Stored: nonNilStrings(w.Stored.names), NotStored: nonNilStrings(w.NotStored)}
		ids = append(ids, id)
		for _, step := range w.NotStored {
			missing = append(missing, id+" "+step)
		}
	}
	sort.Strings(ids)
	sort.Strings(missing)
	sort.Strings(failed)
	if s.Commit != "" && s.Commit != git.Commit {
		facts.Note = "the gate returned a different commit"
		return facts, gaps("gate-result-for-another-commit", "run: gate build "+FolderToken+" --workspace <name>, then rerun: legion audit "+FolderToken)
	}
	if s.Tree == "" || git.Tree == "" || s.Tree != git.Tree {
		facts.Note = "the stored result is for tree " + s.Tree + ", the commit's tree is " + git.Tree
		return facts, gaps("gate-result-for-another-tree", "run: gate build "+FolderToken+" --workspace <name>, then rerun: legion audit "+FolderToken)
	}
	buildCmd := "gate build " + FolderToken
	if len(ids) == 0 {
		buildCmd += " --workspace <name>"
	}
	for _, id := range ids {
		buildCmd += " --workspace " + id
	}
	row := func(id string) CheckRow {
		return CheckRow{ID: id, Kind: "gate", Required: true, Evidence: "facts.json#gate"}
	}
	gap := func(r CheckRow, code string, cmd string) CheckRow {
		r.Status, r.Gaps, r.Rerun, r.Close = CheckGap, []string{code}, "legion audit "+FolderToken, "run: "+cmd+", then rerun: legion audit "+FolderToken
		return r
	}
	preflight, build, tests := row("gate.preflight"), row("gate.build"), row("gate.tests")
	switch s.ClassA {
	case "pass":
		preflight.Status = CheckChecked
	case "fail":
		preflight.Status, preflight.Failed, preflight.Reason = CheckChecked, true, "the gate's stored preflight failed"
	default:
		preflight = gap(preflight, "gate-preflight-not-stored", "gate preflight "+FolderToken)
	}
	if code == 0 && s.ClassA == "pass" && len(ids) > 0 && len(missing) == 0 {
		build.Status = CheckChecked
		// Tool reports are admitted only from the gate artifact manifest for
		// this exact commit. Do not expose its machine-local folder in facts.
		if s.Commit == git.Commit && git.Commit != "" {
			facts.commit = git.Commit
			facts.reports = map[string][]gateReport{}
			for _, id := range ids {
				for _, a := range s.Workspaces[id].Stored.artifacts {
					for name, digest := range a.SHA256 {
						if !strings.HasPrefix(name, "audit/") || !strings.HasSuffix(name, ".json") || !safeReasoningPath(name) {
							continue
						}
						provider := strings.TrimSuffix(strings.TrimPrefix(name, "audit/"), ".json")
						if !lensIDPattern.MatchString(provider) {
							continue
						}
						facts.reports[provider] = append(facts.reports[provider], gateReport{a.Folder, name, digest, id, a.Step})
					}
				}
			}
			if len(facts.reports) > 0 {
				facts.ScopeCommand = []string{"gate", "preflight", FolderToken, "--commit", git.Commit, "--dry-run"}
				facts.reads = workspaceReads(runner, root, git.Commit, facts.Workspaces)
			}
		}
	} else if len(failed) > 0 {
		// The gate ran this commit's build and it failed: a finding, not a build that never ran.
		build.Status, build.Failed, build.Reason = CheckChecked, true, "the gate's stored build failed in: "+strings.Join(failed, ", ")
	} else {
		build = gap(build, "gate-build-not-stored", buildCmd)
		if len(missing) > 0 {
			build.Reason = "not stored: " + strings.Join(missing, ", ")
		}
	}
	switch s.TestsStatus {
	case "pass":
		tests.Status = CheckChecked
	case "not-required":
		tests.Status, tests.Reason = CheckNA, "the gate requires no tests for this tree"
	case "fail":
		tests.Status, tests.Failed, tests.Reason = CheckChecked, true, "the gate's stored tests failed"
	default:
		tests = gap(tests, "gate-tests-not-stored", buildCmd)
	}
	return facts, []CheckRow{preflight, build, tests}
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
