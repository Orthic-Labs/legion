package workorder

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Evidence describes a planning observation. A ranked search is never an
// exhaustive caller inventory, and dry-run inputs never establish a pass.
type Evidence struct {
	Commit     string   `json:"commit"`
	Tree       string   `json:"tree"`
	Workspace  string   `json:"workspace"`
	Query      string   `json:"query"`
	Blueprint  string   `json:"blueprint"`
	Generation string   `json:"generation,omitempty"`
	Matches    []string `json:"matches,omitempty"`
	Gate       string   `json:"gate"`
	GateReads  []string `json:"gate_reads,omitempty"`
	GateDigest string   `json:"gate_digest,omitempty"`
}

type limitBuffer struct{ buf bytes.Buffer }

func (b *limitBuffer) Write(p []byte) (int, error) {
	if len(p)+b.buf.Len() > 16<<20 {
		return 0, fmt.Errorf("observation too large")
	}
	return b.buf.Write(p)
}
func command(root, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = root
	cmd.WaitDelay = time.Second
	var b limitBuffer
	cmd.Stdout = &b
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return b.buf.Bytes(), nil
}
func blueprintTool() string {
	for _, s := range []string{"membrane", "pulse"} {
		if p, err := exec.LookPath(s); err == nil {
			return p
		}
	}
	if runtime.GOOS == "darwin" {
		return "/Applications/Pulse.app/Contents/Helpers/pulse"
	}
	return ""
}
func (e *Evidence) queryGraph(root string) {
	e.Blueprint = "unavailable"
	home, _ := os.UserHomeDir()
	if _, err := os.Stat(filepath.Join(home, ".legion", "blueprint.off")); err == nil || os.Getenv("LEGION_BLUEPRINT") == "off" {
		e.Blueprint = "disabled"
		return
	}
	tool := blueprintTool()
	if tool == "" {
		return
	}
	raw, err := command(root, tool, "blueprint", "status", "--repo", root)
	if err != nil {
		return
	}
	var status struct {
		Schema, RepoRoot, CurrentHead, IndexedRevision, GenerationID string
		Fresh, Complete                                              bool
	}
	if json.Unmarshal(raw, &status) != nil || status.Schema != "membrane.blueprint.v1" || filepath.Clean(status.RepoRoot) != root {
		return
	}
	e.Generation = status.GenerationID
	e.Blueprint = "stale-or-incomplete"
	if !status.Fresh || !status.Complete || status.CurrentHead != e.Commit || status.IndexedRevision != e.Commit || status.GenerationID == "" {
		return
	}
	raw, err = command(root, tool, "blueprint", "search", e.Query, "--repo", root, "--limit", "20")
	if err != nil {
		return
	}
	var answer struct {
		Schema, GenerationID, RequestedQuery, State string
		Candidates                                  []struct{ Path string }
		AnswerLabel                                 struct {
			Freshness struct{ State string }
			Coverage  struct{ Known, Complete bool }
		}
	}
	if json.Unmarshal(raw, &answer) != nil || answer.Schema != "membrane.blueprint.search.v1" || answer.GenerationID != e.Generation || answer.RequestedQuery != e.Query {
		return
	}
	for _, hit := range answer.Candidates {
		if exact(hit.Path) {
			e.Matches = append(e.Matches, hit.Path)
		}
	}
	slices.Sort(e.Matches)
	e.Matches = slices.Compact(e.Matches)
	label := answer.AnswerLabel
	if label.Freshness.State == "fresh" && label.Coverage.Known && label.Coverage.Complete && answer.State != "partial" && len(e.Matches) > 0 {
		e.Blueprint = "fresh"
	}
}
func (e *Evidence) queryGate(root string) {
	e.Gate = "unavailable"
	raw, err := command(root, "gate", "preflight", root, "--commit", e.Commit, "--workspace", e.Workspace, "--dry-run")
	if err != nil {
		return
	}
	var doc struct {
		Commit     string
		Workspaces []json.RawMessage
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Commit != e.Commit {
		return
	}
	for _, data := range doc.Workspaces {
		var ws struct {
			ID    string
			Reads []string
		}
		if json.Unmarshal(data, &ws) != nil || ws.ID != e.Workspace {
			continue
		}
		e.Gate = "observed"
		e.GateDigest = digest(data)
		e.GateReads = ws.Reads
		slices.Sort(e.GateReads)
		return
	}
	e.Gate = "unknown-workspace"
}
func revision(root string) (string, string, error) {
	b, err := command(root, "git", "rev-parse", "HEAD", "HEAD^{tree}")
	f := strings.Fields(string(b))
	if err != nil || len(f) != 2 {
		return "", "", fmt.Errorf("cannot resolve HEAD and tree")
	}
	return f[0], f[1], nil
}
func inspect(root, workspace, query string) (Evidence, error) {
	if !identifier.MatchString(workspace) || strings.TrimSpace(query) == "" || strings.HasPrefix(query, "-") || len(query) > 256 {
		return Evidence{}, fmt.Errorf("expected a named workspace and bounded search term")
	}
	commit, tree, err := revision(root)
	if err != nil {
		return Evidence{}, err
	}
	e := Evidence{Commit: commit, Tree: tree, Workspace: workspace, Query: query}
	e.queryGraph(root)
	e.queryGate(root)
	return e, nil
}

// Inspect captures the exact repository, Blueprint and Gate observations used
// to prepare a plan. It is read-only and does not refresh external services.
func Inspect(root, workspace, query string) (Evidence, error) {
	return inspect(root, workspace, query)
}

// CheckFiles validates source citations and output scopes against the frozen
// commit recorded by a graph.
func CheckFiles(root string, g Graph) error { return checkFiles(root, g) }

// Validate source citations against Git objects at the recorded revision.
// Untracked output paths can be new, but cannot stand in for source evidence.
func checkFiles(root string, g graph) error {
	if err := checkContractBlobs(root, g.Evidence.Commit, g.Plan.Contract); err != nil {
		return err
	}
	raw, err := command(root, "git", "ls-tree", "-rz", g.Evidence.Commit)
	if err != nil {
		return fmt.Errorf("cannot read source tree: %w", err)
	}
	files := map[string]string{}
	for _, line := range bytes.Split(raw, []byte{0}) {
		info, path, ok := strings.Cut(string(line), "\t")
		if ok {
			mode, _, _ := strings.Cut(info, " ")
			files[path] = mode
		}
	}
	for _, o := range g.Plan.Orders {
		for _, p := range o.Source {
			if !strings.HasPrefix(files[p], "100") {
				return fmt.Errorf("%s: no source file %s at base", o.ID, p)
			}
		}
		for _, p := range o.Reads {
			if !strings.HasPrefix(files[p], "100") && g.Owners[p] == "" {
				return fmt.Errorf("%s: no source or producer for %s", o.ID, p)
			}
		}
		for _, p := range o.PinnedReads {
			if !strings.HasPrefix(files[p], "100") {
				return fmt.Errorf("%s: pinned read must exist at base: %s", o.ID, p)
			}
		}
		for _, p := range o.Writes {
			for dir := p; dir != "."; dir = filepath.ToSlash(filepath.Dir(dir)) {
				if mode := files[dir]; mode != "" && (dir != p || !strings.HasPrefix(mode, "100")) {
					return fmt.Errorf("%s: invalid output under %s", o.ID, dir)
				}
			}
		}
	}
	return nil
}

const usage = "usage: legion workorder inspect WORKSPACE QUERY | freeze WORKSPACE QUERY DRAFT.json [APPROVAL-SHA256] | generate APPROVED.json | revalidate GRAPH.json | ledger-check LEDGER.json | contract-check APPROVED.json TRACE.json DRAFT.json APPROVAL-SHA256 TEST_ROOT"

// Run only prepares a graph on stdout. No submitted command is executed.
func Run(args []string, out, diag io.Writer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprintln(out, usage)
		return 0
	}
	if !(len(args) == 6 && args[0] == "contract-check" || len(args) == 3 && args[0] == "inspect" || (len(args) == 4 || len(args) == 5) && args[0] == "freeze" || len(args) == 2 && (args[0] == "generate" || args[0] == "revalidate" || args[0] == "ledger-check")) {
		fmt.Fprintln(diag, usage)
		return 2
	}
	if err := run(args, out); err != nil {
		fmt.Fprintln(diag, "workorder:", err)
		return 1
	}
	return 0
}
func run(args []string, out io.Writer) error {
	if args[0] == "contract-check" {
		return runContractCheck(args, out)
	}
	if args[0] == "ledger-check" {
		data, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		ledger, err := DecodeLedger(data)
		if err != nil {
			return err
		}
		result, err := ValidateLedger(ledger)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(result)
	}

	if args[0] == "generate" {
		data, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		in, err := DecodeApprovedPlan(data)
		if err != nil {
			return err
		}
		result, err := Generate(in)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(result)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	raw, err := command(cwd, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return fmt.Errorf("run inside a Git repository")
	}
	root := strings.TrimSpace(string(raw))
	if args[0] == "revalidate" {
		data, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		g, err := DecodeGraph(data)
		if err != nil {
			return err
		}
		next, err := inspect(root, g.Evidence.Workspace, g.Evidence.Query)
		if err != nil {
			return err
		}
		result, err := RevalidateGit(root, g, next)
		if err != nil {
			return err
		}
		if commit, tree, err := revision(root); err != nil || commit != next.Commit || tree != next.Tree {
			return fmt.Errorf("repository moved during revalidation")
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(struct {
			Schema   string       `json:"schema"`
			Evidence Evidence     `json:"evidence"`
			Result   Revalidation `json:"result"`
		}{Schema: "legion.workorder.revalidation.v1", Evidence: next, Result: result})
	}
	e, err := inspect(root, args[1], args[2])
	if err != nil {
		return err
	}
	var result any = struct {
		ID       string   `json:"evidence_id"`
		Evidence Evidence `json:"evidence"`
	}{digest(e), e}
	if args[0] == "freeze" {
		if e.Gate == "unknown-workspace" {
			return fmt.Errorf("unknown Gate workspace %s", e.Workspace)
		}
		data, err := os.ReadFile(args[3])
		if err != nil {
			return err
		}
		p, err := decodePlan(data)
		if err != nil {
			return err
		}
		if p.Contract != nil {
			if len(args) != 5 || args[4] != p.Contract.ApprovalSHA {
				return fmt.Errorf("contract freeze requires independent exact approval SHA")
			}
		} else if len(args) != 4 {
			return fmt.Errorf("approval SHA supplied for non-contract plan")
		}
		g, err := freeze(p, e)
		if err != nil {
			return err
		}
		if err := checkFiles(root, g); err != nil {
			return err
		}
		result = g
	}
	if rev, tree, err := revision(root); err != nil || rev != e.Commit || tree != e.Tree {
		return fmt.Errorf("repository moved during planning")
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(result)
}
